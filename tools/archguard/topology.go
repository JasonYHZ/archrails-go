package main

import (
	"fmt"
	"sort"
	"strings"
)

const maxActionTaskFanOut = 10

// TopologyReport summarizes graph-level architectural topology verification results.
type TopologyReport struct {
	Passed      bool                 `json:"passed"`
	NodeCount   int                  `json:"nodeCount"`
	EdgeCount   int                  `json:"edgeCount"`
	MaxDepth    int                  `json:"maxDepth"`
	CycleCount  int                  `json:"cycleCount"`
	OrphanCount int                  `json:"orphanCount"`
	MaxFanOut   int                  `json:"maxFanOut"`
	LayerCounts map[string]int       `json:"layerCounts"`
	Rules       []TopologyRuleResult `json:"rules"`
	Violations  []string             `json:"violations"`
	NodeMetrics []NodeTopologyMetric `json:"nodeMetrics"`
}

// TopologyRuleResult represents the audit status of one topological invariant.
type TopologyRuleResult struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Status      string   `json:"status"` // PASS, FAIL, SKIP
	Details     []string `json:"details"`
}

// NodeTopologyMetric captures degree, depth, and reachability metrics for a node.
type NodeTopologyMetric struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Layer                string `json:"layer"`
	Domain               string `json:"domain"`
	InDegree             int    `json:"inDegree"`
	OutDegree            int    `json:"outDegree"`
	MaxDepth             int    `json:"maxDepth"`
	ReachableFromIngress bool   `json:"reachableFromIngress"`
}

// CheckTopology runs all graph-level topological invariants on the extracted CallGraph.
func CheckTopology(g *CallGraph, checkReachability, hasAppWire bool) TopologyReport {
	nodeByID := make(map[string]GraphNode, len(g.Nodes))
	outAdj := make(map[string][]GraphEdge, len(g.Nodes))
	inAdj := make(map[string][]GraphEdge, len(g.Nodes))
	layerCounts := make(map[string]int)
	hasAnyAdapter := false

	for _, n := range g.Nodes {
		nodeByID[n.ID] = n
		layerCounts[n.Layer]++
		if n.Layer == "ADAPTER" {
			hasAnyAdapter = true
		}
	}
	for _, e := range g.Edges {
		if _, ok1 := nodeByID[e.From]; !ok1 {
			continue
		}
		if _, ok2 := nodeByID[e.To]; !ok2 {
			continue
		}
		outAdj[e.From] = append(outAdj[e.From], e)
		inAdj[e.To] = append(inAdj[e.To], e)
	}

	// T1: Acyclic graph (DAG) verification.
	t1Violations := checkAcyclic(g.Nodes, outAdj, nodeByID)

	// T2: Porto layer monotonicity verification.
	t2Violations := checkLayerMonotonicity(g.Edges, nodeByID)

	// T3: Single Action per business HTTP route.
	t3Violations := checkSingleActionPerRoute(g.Routes)

	// T4: Cross-container graph isolation (no path between containers without Inbound Port).
	t4Violations := checkCrossContainerIsolation(g.Nodes, outAdj, nodeByID)

	// T5: God-component fan-out guardrail on Actions and Tasks.
	t5Violations, maxFanOut := checkFanOutGuardrail(g.Nodes, outAdj)

	// T6: Orphan Action/Task reachability from ingress entrypoints.
	reachable := computeIngressReachable(g.Nodes, outAdj)
	var t6Violations []string
	t6Status := "SKIP"
	if checkReachability {
		t6Violations = checkOrphanComponents(g.Nodes, reachable)
		if len(t6Violations) == 0 {
			t6Status = "PASS"
		} else {
			t6Status = "FAIL"
		}
	}

	// T7: Outbound port implementation completeness.
	var t7Violations []string
	t7Status := "SKIP"
	if hasAppWire && hasAnyAdapter {
		t7Violations = checkOutboundPortBindings(g.Nodes, outAdj)
		if len(t7Violations) == 0 {
			t7Status = "PASS"
		} else {
			t7Status = "FAIL"
		}
	}

	// Compute longest path depths & node metrics (safe even if cycles exist).
	depths := computeNodeDepths(g.Nodes, outAdj)
	maxDepth := 0
	metrics := make([]NodeTopologyMetric, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		d := depths[n.ID]
		if d > maxDepth {
			maxDepth = d
		}
		metrics = append(metrics, NodeTopologyMetric{
			ID:                   n.ID,
			Name:                 n.Name,
			Layer:                n.Layer,
			Domain:               n.Domain,
			InDegree:             len(inAdj[n.ID]),
			OutDegree:            len(outAdj[n.ID]),
			MaxDepth:             d,
			ReachableFromIngress: reachable[n.ID],
		})
	}

	rules := []TopologyRuleResult{
		makeRuleResult("T1", "全局有向无环图 (DAG)", "禁止任意长度的组件级循环调用与循环依赖", statusFor(t1Violations), t1Violations),
		makeRuleResult("T2", "Porto 泳道单调递增", "调用边只能沿 UI → Action → Task → Domain/Port → Adapter → External 前进，禁止同层互调与逆向回边", statusFor(t2Violations), t2Violations),
		makeRuleResult("T3", "单业务路由单 Action", "每个业务 HTTP 接口方法有且仅调用一个同容器 Action，禁止在 Handler 中编排多用例或绕过 Action", statusFor(t3Violations), t3Violations),
		makeRuleResult("T4", "跨容器图不可达性", "业务容器节点在未经过 Inbound Port 契约时，图路径上不可抵达另一业务容器", statusFor(t4Violations), t4Violations),
		makeRuleResult("T5", "用例扇出上限防上帝类", fmt.Sprintf("单个 Action 或 Task 直接依赖出度上限为 %d，防止职责膨胀", maxActionTaskFanOut), statusFor(t5Violations), t5Violations),
		makeRuleResult("T6", "孤立死用例可达性检查", "存在入口时，每个 Action 与 Task 必须可从 HTTP/Scheduler/Inbound 入口抵达", t6Status, t6Violations),
		makeRuleResult("T7", "出站端口实现闭环", "存在装配与适配器时，每个 Outbound Port 必须至少有一个基础设施适配器实现", t7Status, t7Violations),
	}

	allViolations := make([]string, 0)
	for _, r := range rules {
		allViolations = append(allViolations, r.Details...)
	}
	sort.Strings(allViolations)

	return TopologyReport{
		Passed:      len(allViolations) == 0,
		NodeCount:   len(g.Nodes),
		EdgeCount:   len(g.Edges),
		MaxDepth:    maxDepth,
		CycleCount:  len(t1Violations),
		OrphanCount: len(t6Violations),
		MaxFanOut:   maxFanOut,
		LayerCounts: layerCounts,
		Rules:       rules,
		Violations:  allViolations,
		NodeMetrics: metrics,
	}
}

func makeRuleResult(id, title, desc, status string, details []string) TopologyRuleResult {
	if details == nil {
		details = []string{}
	}
	return TopologyRuleResult{
		ID:          id,
		Title:       title,
		Description: desc,
		Status:      status,
		Details:     details,
	}
}

func statusFor(violations []string) string {
	if len(violations) == 0 {
		return "PASS"
	}
	return "FAIL"
}

func checkAcyclic(nodes []GraphNode, outAdj map[string][]GraphEdge, nodeByID map[string]GraphNode) []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(nodes))
	var stack []string
	seenCycles := make(map[string]bool)
	var violations []string

	var dfs func(u string)
	dfs = func(u string) {
		color[u] = gray
		stack = append(stack, u)
		for _, e := range outAdj[u] {
			v := e.To
			switch color[v] {
			case gray:
				// Extract cycle slice from v to u -> v.
				idx := 0
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i] == v {
						idx = i
						break
					}
				}
				parts := make([]string, 0, len(stack)-idx+1)
				for _, id := range stack[idx:] {
					parts = append(parts, nodeByID[id].Name)
				}
				parts = append(parts, nodeByID[v].Name)
				cycleStr := strings.Join(parts, " -> ")
				if !seenCycles[cycleStr] {
					seenCycles[cycleStr] = true
					violations = append(violations, "topology cycle detected: "+cycleStr)
				}
			case white:
				dfs(v)
			}
		}
		stack = stack[:len(stack)-1]
		color[u] = black
	}

	for _, n := range nodes {
		if color[n.ID] == white {
			dfs(n.ID)
		}
	}
	return violations
}

func checkLayerMonotonicity(edges []GraphEdge, nodeByID map[string]GraphNode) []string {
	var violations []string
	for _, e := range edges {
		u, ok1 := nodeByID[e.From]
		v, ok2 := nodeByID[e.To]
		if !ok1 || !ok2 {
			continue
		}
		if !isAllowedTopologyEdge(u, v, e.Kind) {
			violations = append(violations, fmt.Sprintf(
				"topology layer violation: %s (%s) -> %s (%s) [%s] breaks Porto monotonicity",
				u.Name, u.Layer, v.Name, v.Layer, e.Kind,
			))
		}
	}
	return violations
}

func isAllowedTopologyEdge(u, v GraphNode, kind string) bool {
	switch u.Layer {
	case "UI_HTTP", "UI_SCHEDULER":
		if v.Layer == "ACTION" {
			return true
		}
		return v.Layer == "PORT" && v.Subtitle == "Inbound Port"
	case "TECH_UI":
		return v.Layer == "PORT"
	case "ACTION":
		return v.Layer == "TASK" || v.Layer == "DOMAIN" || v.Layer == "PORT"
	case "TASK":
		return v.Layer == "DOMAIN" || v.Layer == "PORT"
	case "DOMAIN":
		return v.Layer == "DOMAIN" && u.Domain == v.Domain
	case "PORT":
		return kind == "implements" && v.Layer == "ADAPTER"
	case "ADAPTER":
		return v.Layer == "EXTERNAL" || v.Layer == "PORT" || v.Layer == "ADAPTER"
	default:
		return false
	}
}

func checkSingleActionPerRoute(routes []RouteEntry) []string {
	var violations []string
	for _, r := range routes {
		if r.Domain == "system" {
			continue
		}
		if len(r.Actions) == 0 {
			violations = append(violations, fmt.Sprintf(
				"topology route violation: business route %s %s (%s.%s) invokes no Action",
				r.Method, r.Path, r.Controller, r.Fn,
			))
		} else if len(r.Actions) > 1 {
			violations = append(violations, fmt.Sprintf(
				"topology route violation: business route %s %s (%s.%s) invokes multiple Actions (%s)",
				r.Method, r.Path, r.Controller, r.Fn, strings.Join(r.Actions, ", "),
			))
		}
	}
	return violations
}

func checkCrossContainerIsolation(nodes []GraphNode, outAdj map[string][]GraphEdge, nodeByID map[string]GraphNode) []string {
	var violations []string
	seen := make(map[string]bool)
	for _, start := range nodes {
		if !isBusinessDomain(start.Domain) {
			continue
		}
		visited := map[string]bool{start.ID: true}
		queue := []string{start.ID}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, e := range outAdj[cur] {
				nxt, ok := nodeByID[e.To]
				if !ok || visited[nxt.ID] {
					continue
				}
				// Stop traversal at explicit Inbound Port contract boundaries.
				if nxt.Layer == "PORT" && nxt.Subtitle == "Inbound Port" {
					continue
				}
				visited[nxt.ID] = true
				if isBusinessDomain(nxt.Domain) && nxt.Domain != start.Domain {
					key := start.Domain + "->" + nxt.Domain + ":" + start.Name + "->" + nxt.Name
					if !seen[key] {
						seen[key] = true
						violations = append(violations, fmt.Sprintf(
							"topology cross-container path: %s/%s reaches %s/%s without inbound port contract",
							start.Domain, start.Name, nxt.Domain, nxt.Name,
						))
					}
					continue
				}
				queue = append(queue, nxt.ID)
			}
		}
	}
	return violations
}

func isBusinessDomain(dom string) bool {
	return dom != "" && dom != "ship" && dom != "infra" && dom != "external" && dom != "system"
}

func checkFanOutGuardrail(nodes []GraphNode, outAdj map[string][]GraphEdge) ([]string, int) {
	var violations []string
	maxFan := 0
	for _, n := range nodes {
		deg := len(outAdj[n.ID])
		if deg > maxFan {
			maxFan = deg
		}
		if (n.Layer == "ACTION" || n.Layer == "TASK") && deg > maxActionTaskFanOut {
			violations = append(violations, fmt.Sprintf(
				"topology fan-out limit exceeded: %s (%s) has %d direct dependencies (maximum %d)",
				n.Name, n.Layer, deg, maxActionTaskFanOut,
			))
		}
	}
	return violations, maxFan
}

func computeIngressReachable(nodes []GraphNode, outAdj map[string][]GraphEdge) map[string]bool {
	reachable := make(map[string]bool)
	var queue []string
	for _, n := range nodes {
		if n.Layer == "UI_HTTP" || n.Layer == "UI_SCHEDULER" || n.Layer == "TECH_UI" ||
			(n.Layer == "PORT" && n.Subtitle == "Inbound Port") {
			reachable[n.ID] = true
			queue = append(queue, n.ID)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range outAdj[cur] {
			if !reachable[e.To] {
				reachable[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}
	return reachable
}

func checkOrphanComponents(nodes []GraphNode, reachable map[string]bool) []string {
	var violations []string
	for _, n := range nodes {
		if (n.Layer == "ACTION" || n.Layer == "TASK") && !reachable[n.ID] {
			violations = append(violations, fmt.Sprintf(
				"topology orphan component: %s %s (%s) is unreachable from any UI/scheduler entrypoint",
				n.Layer, n.Name, n.File,
			))
		}
	}
	return violations
}

func checkOutboundPortBindings(nodes []GraphNode, outAdj map[string][]GraphEdge) []string {
	var violations []string
	for _, n := range nodes {
		if n.Layer != "PORT" || n.Subtitle != "Outbound Port" {
			continue
		}
		bound := false
		for _, e := range outAdj[n.ID] {
			if e.Kind == "implements" {
				bound = true
				break
			}
		}
		if !bound {
			violations = append(violations, fmt.Sprintf(
				"topology unbound outbound port: %s (%s) has no infrastructure adapter implementation",
				n.Name, n.File,
			))
		}
	}
	return violations
}

func computeNodeDepths(nodes []GraphNode, outAdj map[string][]GraphEdge) map[string]int {
	memo := make(map[string]int, len(nodes))
	inStack := make(map[string]bool)
	var dfs func(id string) int
	dfs = func(id string) int {
		if v, ok := memo[id]; ok {
			return v
		}
		if inStack[id] {
			return 0
		}
		inStack[id] = true
		best := 0
		for _, e := range outAdj[id] {
			cand := 1 + dfs(e.To)
			if cand > best {
				best = cand
			}
		}
		delete(inStack, id)
		memo[id] = best
		return best
	}
	for _, n := range nodes {
		dfs(n.ID)
	}
	return memo
}
