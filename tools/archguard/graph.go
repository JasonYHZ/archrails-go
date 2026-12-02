package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// CallGraph holds the full architectural topology extracted from Go production AST.
type CallGraph struct {
	ModulePath         string                   `json:"modulePath"`
	RootPath           string                   `json:"rootPath"`
	Containers         map[string]ContainerMeta `json:"containers"`
	ContainerStats     map[string]ContainerStat `json:"containerStats"`
	ContainerExternals map[string][]string      `json:"containerExternals"`
	Nodes              []GraphNode              `json:"nodes"`
	Edges              []GraphEdge              `json:"edges"`
	Routes             []RouteEntry             `json:"routes"`
	Workers            []WorkerEntry            `json:"workers"`
	Topology           TopologyReport           `json:"topology"`
}

// ContainerMeta describes display metadata for each business container or system ingress.
type ContainerMeta struct {
	Name    string `json:"name"`
	En      string `json:"en"`
	Color   string `json:"color"`
	Bg      string `json:"bg"`
	Summary string `json:"summary"`
}

// ContainerStat aggregates code and component counts per container.
type ContainerStat struct {
	Files       int `json:"files"`
	Controllers int `json:"controllers"`
	Workers     int `json:"workers"`
	Actions     int `json:"actions"`
	Tasks       int `json:"tasks"`
	Domains     int `json:"domains"`
	Routes      int `json:"routes"`
	Lines       int `json:"lines"`
}

// GraphNode represents an architectural component in the call graph.
type GraphNode struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Layer    string   `json:"layer"` // UI_HTTP, UI_SCHEDULER, TECH_UI, ACTION, TASK, DOMAIN, PORT, ADAPTER, EXTERNAL
	Domain   string   `json:"domain"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Doc      string   `json:"doc"`
	Subtitle string   `json:"subtitle,omitempty"`
	Routes   []string `json:"routes,omitempty"`
	Methods  []string `json:"-"` // exported method names for interface matching
	PkgDir   string   `json:"-"`
}

// GraphEdge represents a directed dependency, call, or implementation relationship.
type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"` // calls, implements, external, wired
}

// RouteEntry represents an HTTP endpoint extracted from Huma operation registrations.
type RouteEntry struct {
	Method     string   `json:"method"`
	Path       string   `json:"path"`
	Summary    string   `json:"summary"`
	Controller string   `json:"controller"`
	Fn         string   `json:"fn"`
	File       string   `json:"file"`
	Line       int      `json:"line"`
	Domain     string   `json:"domain"`
	Actions    []string `json:"actions"`
}

// WorkerEntry represents a background scheduler or daemon worker under ui/scheduler.
type WorkerEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Domain string `json:"domain"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Doc    string `json:"doc"`
}

type graphBuilder struct {
	absRoot    string
	modulePath string
	files      []*parsedFile
	nodeMap    map[string]*GraphNode
	edgeSet    map[string]GraphEdge
	routes     []RouteEntry
	workers    []WorkerEntry
	stats      map[string]*ContainerStat
	hasCmd     bool
	hasAppWire bool
	hasUI      bool
}

var palette = [][2]string{
	{"#0284c7", "#f0f9ff"},
	{"#7c3aed", "#f5f3ff"},
	{"#059669", "#ecfdf5"},
	{"#d97706", "#fffbeb"},
	{"#dc2626", "#fef2f2"},
	{"#0891b2", "#ecfeff"},
	{"#4f46e5", "#eef2ff"},
}

// BuildCallGraph parses repository Go production files and builds the architectural call graph.
func BuildCallGraph(root string) (*CallGraph, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}
	modulePath, err := readModulePath(filepath.Join(absRoot, "go.mod"))
	if err != nil {
		return nil, err
	}

	b := &graphBuilder{
		absRoot:    absRoot,
		modulePath: modulePath,
		nodeMap:    make(map[string]*GraphNode),
		edgeSet:    make(map[string]GraphEdge),
		routes:     make([]RouteEntry, 0),
		workers:    make([]WorkerEntry, 0),
		stats:      make(map[string]*ContainerStat),
	}

	if err := b.collectFiles(); err != nil {
		return nil, err
	}
	b.extractNodes()
	b.extractEdgesAndRoutes()
	return b.finalize(), nil
}

func (b *graphBuilder) collectFiles() error {
	var rels []string
	err := filepath.WalkDir(b.absRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(b.absRoot, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if shouldSkipDir(rel, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rels = append(rels, rel)
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk repository: %w", err)
	}
	sort.Strings(rels)

	for _, rel := range rels {
		dirRel := filepath.ToSlash(filepath.Dir(rel))
		if !isRegisteredProductionDir(dirRel) || isPersistenceGenDir(dirRel) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(b.absRoot, filepath.FromSlash(rel)))
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, rel, raw, parser.ParseComments)
		if err != nil {
			continue
		}
		b.files = append(b.files, &parsedFile{
			relPath:  rel,
			dirRel:   dirRel,
			fileName: filepath.Base(rel),
			src:      string(raw),
			fset:     fset,
			astFile:  af,
		})
	}
	return nil
}

func (b *graphBuilder) ensureStat(dom string) *ContainerStat {
	st, ok := b.stats[dom]
	if !ok {
		st = &ContainerStat{}
		b.stats[dom] = st
	}
	return st
}

func (b *graphBuilder) addNode(n GraphNode) {
	if existing, ok := b.nodeMap[n.ID]; ok {
		if existing.Doc == "" && n.Doc != "" {
			existing.Doc = n.Doc
		}
		return
	}
	cp := n
	b.nodeMap[n.ID] = &cp
}

func (b *graphBuilder) addEdge(from, to, kind string) {
	if from == "" || to == "" || from == to {
		return
	}
	key := from + "->" + to + "|" + kind
	b.edgeSet[key] = GraphEdge{From: from, To: to, Kind: kind}
}

func (b *graphBuilder) extractNodes() {
	// Collect exported methods per package+receiver so we can match Adapter -> Port implementations.
	methodsByPkgRecv := make(map[string][]string)
	for _, pf := range b.files {
		for _, decl := range pf.astFile.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || !fn.Name.IsExported() {
				continue
			}
			recv := receiverTypeName(fn.Recv.List[0].Type)
			if recv != "" {
				k := pf.dirRel + "::" + recv
				methodsByPkgRecv[k] = append(methodsByPkgRecv[k], fn.Name.Name)
			}
		}
	}

	for _, pf := range b.files {
		info := classifyDir(pf.dirRel)
		lines := physicalLines(pf.src)
		switch info.kind {
		case "cmd":
			b.hasCmd = true
		case "application":
			b.hasAppWire = true
		case "container":
			st := b.ensureStat(info.container)
			st.Files++
			st.Lines += lines
			b.extractContainerNodes(pf, info, st, methodsByPkgRecv)
		case "ship":
			if pf.dirRel == "internal/ship/contracts/ports" || strings.HasPrefix(pf.dirRel, "internal/ship/contracts/ports/") {
				b.extractPortNodes(pf)
			}
		case "infrastructure":
			b.extractInfraNodes(pf, lines, methodsByPkgRecv)
		}
	}
}

func (b *graphBuilder) extractContainerNodes(pf *parsedFile, info layerInfo, st *ContainerStat, methodsByPkgRecv map[string][]string) {
	if info.section == "domain" {
		// Represent each domain file as a domain module node if it declares exported functions or types.
		hasExported := false
		var firstLine int
		var firstDoc string
		for _, decl := range pf.astFile.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() {
					hasExported = true
					if firstLine == 0 {
						firstLine = pf.fset.Position(d.Pos()).Line
						firstDoc = firstLineDoc(d.Doc)
					}
				}
			case *ast.GenDecl:
				if d.Tok == token.TYPE {
					for _, sp := range d.Specs {
						if ts, ok := sp.(*ast.TypeSpec); ok && ts.Name.IsExported() {
							hasExported = true
							if firstLine == 0 {
								firstLine = pf.fset.Position(ts.Pos()).Line
								firstDoc = firstLineDoc(pickDoc(ts.Doc, d.Doc))
							}
						}
					}
				}
			}
		}
		if hasExported {
			name := strings.TrimSuffix(pf.fileName, ".go")
			b.addNode(GraphNode{
				ID:     "dom:" + pf.dirRel + "." + name,
				Name:   name,
				Layer:  "DOMAIN",
				Domain: info.container,
				File:   pf.relPath,
				Line:   max(firstLine, 1),
				Doc:    firstDoc,
				PkgDir: pf.dirRel,
			})
			st.Domains++
		}
		return
	}

	for _, decl := range pf.astFile.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || !ts.Name.IsExported() {
				continue
			}
			if _, isStruct := ts.Type.(*ast.StructType); !isStruct {
				continue
			}
			name := ts.Name.Name
			line := pf.fset.Position(ts.Pos()).Line
			doc := firstLineDoc(pickDoc(ts.Doc, gen.Doc))
			id := "go:" + pf.dirRel + "." + name
			methods := methodsByPkgRecv[pf.dirRel+"::"+name]

			switch info.section {
			case "ui":
				b.hasUI = true
				isSched := strings.Contains(pf.dirRel, "/ui/scheduler")
				if isSched {
					b.addNode(GraphNode{
						ID: id, Name: name, Layer: "UI_SCHEDULER", Domain: info.container,
						File: pf.relPath, Line: line, Doc: doc, PkgDir: pf.dirRel, Methods: methods,
					})
					b.workers = append(b.workers, WorkerEntry{
						ID: id, Name: name, Domain: info.container, File: pf.relPath, Line: line, Doc: doc,
					})
					st.Workers++
				} else if strings.Contains(pf.dirRel, "/ui/http") {
					b.addNode(GraphNode{
						ID: id, Name: name, Layer: "UI_HTTP", Domain: info.container,
						File: pf.relPath, Line: line, Doc: doc, PkgDir: pf.dirRel, Methods: methods,
					})
					st.Controllers++
				}
			case "actions":
				if strings.HasSuffix(name, "Action") {
					b.addNode(GraphNode{
						ID: id, Name: name, Layer: "ACTION", Domain: info.container,
						File: pf.relPath, Line: line, Doc: doc, PkgDir: pf.dirRel, Methods: methods,
					})
					st.Actions++
				}
			case "tasks":
				if strings.HasSuffix(name, "Task") {
					b.addNode(GraphNode{
						ID: id, Name: name, Layer: "TASK", Domain: info.container,
						File: pf.relPath, Line: line, Doc: doc, PkgDir: pf.dirRel, Methods: methods,
					})
					st.Tasks++
				}
			}
		}
	}
}

func (b *graphBuilder) extractPortNodes(pf *parsedFile) {
	for _, decl := range pf.astFile.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || !ts.Name.IsExported() {
				continue
			}
			iface, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}
			var methods []string
			if iface.Methods != nil {
				for _, field := range iface.Methods.List {
					for _, nm := range field.Names {
						methods = append(methods, nm.Name)
					}
				}
			}
			subtitle := "Outbound Port"
			if strings.HasPrefix(pf.dirRel, "internal/ship/contracts/ports/inbound") {
				subtitle = "Inbound Port"
			}
			b.addNode(GraphNode{
				ID:       "go:" + pf.dirRel + "." + ts.Name.Name,
				Name:     ts.Name.Name,
				Layer:    "PORT",
				Domain:   "ship",
				File:     pf.relPath,
				Line:     pf.fset.Position(ts.Pos()).Line,
				Doc:      firstLineDoc(pickDoc(ts.Doc, gen.Doc)),
				Subtitle: subtitle,
				PkgDir:   pf.dirRel,
				Methods:  methods,
			})
		}
	}
}

func (b *graphBuilder) extractInfraNodes(pf *parsedFile, lines int, methodsByPkgRecv map[string][]string) {
	isInbound := strings.HasPrefix(pf.dirRel, "internal/infrastructure/adapters/inbound")
	if isInbound {
		st := b.ensureStat("system")
		st.Files++
		st.Lines += lines
	}
	for _, decl := range pf.astFile.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || !ts.Name.IsExported() {
				continue
			}
			if _, isStruct := ts.Type.(*ast.StructType); !isStruct {
				continue
			}
			name := ts.Name.Name
			id := "go:" + pf.dirRel + "." + name
			line := pf.fset.Position(ts.Pos()).Line
			doc := firstLineDoc(pickDoc(ts.Doc, gen.Doc))
			methods := methodsByPkgRecv[pf.dirRel+"::"+name]

			if isInbound {
				b.hasUI = true
				b.addNode(GraphNode{
					ID: id, Name: name, Layer: "TECH_UI", Domain: "system",
					File: pf.relPath, Line: line, Doc: doc, Subtitle: "Technical Inbound",
					PkgDir: pf.dirRel, Methods: methods,
				})
				b.ensureStat("system").Controllers++
			} else {
				sub := "Outbound Adapter"
				if strings.HasPrefix(pf.dirRel, "internal/infrastructure/persistence/") {
					sub = "Persistence Adapter (sqlc)"
				}
				b.addNode(GraphNode{
					ID: id, Name: name, Layer: "ADAPTER", Domain: "infra",
					File: pf.relPath, Line: line, Doc: doc, Subtitle: sub,
					PkgDir: pf.dirRel, Methods: methods,
				})
			}
		}
	}
}

func (b *graphBuilder) extractEdgesAndRoutes() {
	// Index nodes by package directory and symbol name.
	byPkgSym := make(map[string]*GraphNode)
	byPkg := make(map[string][]*GraphNode)
	for _, n := range b.nodeMap {
		if n.PkgDir != "" {
			byPkgSym[n.PkgDir+"::"+n.Name] = n
			byPkg[n.PkgDir] = append(byPkg[n.PkgDir], n)
		}
	}

	// 1. Structural & call edges from each file's imports, struct fields, and method bodies.
	for _, pf := range b.files {
		aliasToInternal := b.fileImportMap(pf)
		fileNodes := b.nodesInFile(pf.relPath)

		// Extract Huma routes & per-method action calls for UI/Tech HTTP handlers.
		b.extractHumaRoutes(pf, aliasToInternal, byPkgSym)

		for _, srcNode := range fileNodes {
			if srcNode.Layer == "PORT" || srcNode.Layer == "DOMAIN" || srcNode.Layer == "EXTERNAL" {
				continue
			}
			// Inspect struct fields and method bodies for references to other graph nodes.
			b.extractNodeReferences(pf, srcNode, aliasToInternal, byPkgSym, byPkg)

			// Detect external systems referenced by adapters.
			if srcNode.Layer == "ADAPTER" {
				b.detectExternals(pf, srcNode)
			}
		}
	}

	// 2. Match ADAPTER -> PORT implementations by exported method-set satisfaction.
	var ports, adapters []*GraphNode
	for _, n := range b.nodeMap {
		switch n.Layer {
		case "PORT":
			ports = append(ports, n)
		case "ADAPTER":
			adapters = append(adapters, n)
		}
	}
	for _, p := range ports {
		if len(p.Methods) == 0 {
			continue
		}
		for _, ad := range adapters {
			if satisfiesMethods(ad.Methods, p.Methods) {
				b.addEdge(p.ID, ad.ID, "implements")
			}
		}
	}
}

func (b *graphBuilder) fileImportMap(pf *parsedFile) map[string]string {
	m := make(map[string]string)
	prefix := b.modulePath + "/"
	for _, imp := range pf.astFile.Imports {
		raw := strings.Trim(imp.Path.Value, `"`)
		if !strings.HasPrefix(raw, prefix) {
			continue
		}
		rel := strings.TrimPrefix(raw, prefix)
		alias := filepath.Base(rel)
		if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
			alias = imp.Name.Name
		}
		m[alias] = rel
	}
	return m
}

func (b *graphBuilder) nodesInFile(relPath string) []*GraphNode {
	var out []*GraphNode
	for _, n := range b.nodeMap {
		if n.File == relPath {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (b *graphBuilder) extractNodeReferences(
	pf *parsedFile,
	srcNode *GraphNode,
	aliasToInternal map[string]string,
	byPkgSym map[string]*GraphNode,
	byPkg map[string][]*GraphNode,
) {
	inspectSubtree := func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.SelectorExpr:
				ident, ok := node.X.(*ast.Ident)
				if !ok {
					return true
				}
				targetPkg, ok := aliasToInternal[ident.Name]
				if !ok {
					return true
				}
				if target, exists := byPkgSym[targetPkg+"::"+node.Sel.Name]; exists && target.ID != srcNode.ID {
					b.addEdge(srcNode.ID, target.ID, "calls")
					return true
				}
				// Package-level domain function call (e.g. domain.ValidateAndNormalize).
				if targetNodes := byPkg[targetPkg]; len(targetNodes) > 0 {
					for _, tn := range targetNodes {
						if tn.Layer == "DOMAIN" && tn.ID != srcNode.ID {
							b.addEdge(srcNode.ID, tn.ID, "calls")
						}
					}
				}
			case *ast.Ident:
				// Same-package peer reference (e.g. Action referencing another Action).
				if target, exists := byPkgSym[pf.dirRel+"::"+node.Name]; exists && target.ID != srcNode.ID {
					b.addEdge(srcNode.ID, target.ID, "calls")
				}
			}
			return true
		})
	}

	singleStructFile := len(b.nodesInFile(pf.relPath)) == 1
	for _, decl := range pf.astFile.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, sp := range d.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if ok && ts.Name.Name == srcNode.Name {
					inspectSubtree(ts.Type)
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil && len(d.Recv.List) > 0 {
				if receiverTypeName(d.Recv.List[0].Type) == srcNode.Name {
					inspectSubtree(d)
				}
			} else if d.Name.Name == "New"+srcNode.Name || (singleStructFile && !d.Name.IsExported()) {
				inspectSubtree(d)
			}
		}
	}
}

func (b *graphBuilder) detectExternals(pf *parsedFile, ad *GraphNode) {
	for _, imp := range pf.astFile.Imports {
		ref := strings.Trim(imp.Path.Value, `"`)
		switch {
		case strings.HasPrefix(ref, "github.com/jackc/pgx") || strings.Contains(ref, "/persistence/postgres/"):
			b.ensureExternal("ext:postgres", "PostgreSQL", "关系型持久化（sqlc + pgx/v5）")
			b.addEdge(ad.ID, "ext:postgres", "external")
		case strings.Contains(ref, "redis"):
			b.ensureExternal("ext:redis", "Redis", "缓存与实时状态存储")
			b.addEdge(ad.ID, "ext:redis", "external")
		case strings.Contains(ref, "clickhouse"):
			b.ensureExternal("ext:clickhouse", "ClickHouse", "列式分析存储")
			b.addEdge(ad.ID, "ext:clickhouse", "external")
		}
	}
	if strings.Contains(pf.dirRel, "/outbound/memory") {
		b.ensureExternal("ext:memory", "In-Memory Store", "隔离演示与本地测试内存存储")
		b.addEdge(ad.ID, "ext:memory", "external")
	}
}

func (b *graphBuilder) ensureExternal(id, name, doc string) {
	b.addNode(GraphNode{
		ID: id, Name: name, Layer: "EXTERNAL", Domain: "external", Doc: doc, Subtitle: "External System",
	})
}

func (b *graphBuilder) extractHumaRoutes(pf *parsedFile, aliasToInternal map[string]string, byPkgSym map[string]*GraphNode) {
	info := classifyDir(pf.dirRel)
	dom := info.container
	if info.kind == "infrastructure" {
		dom = "system"
	}
	if dom == "" {
		return
	}

	// Map receiver struct field names -> referenced Action names for accurate route-to-action extraction.
	structFieldAction := make(map[string]map[string]string) // recvType -> fieldName -> ActionName
	methodBodies := make(map[string]*ast.BlockStmt)         // recvType.Method -> body
	methodLines := make(map[string]int)

	for _, decl := range pf.astFile.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, sp := range d.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				fm := make(map[string]string)
				for _, field := range st.Fields.List {
					typeName := extractFieldActionName(field.Type, aliasToInternal, byPkgSym)
					if typeName == "" {
						continue
					}
					for _, nm := range field.Names {
						fm[nm.Name] = typeName
					}
				}
				if len(fm) > 0 {
					structFieldAction[ts.Name.Name] = fm
				}
			}
		case *ast.FuncDecl:
			if d.Recv == nil || len(d.Recv.List) == 0 || d.Body == nil {
				continue
			}
			recv := receiverTypeName(d.Recv.List[0].Type)
			key := recv + "." + d.Name.Name
			methodBodies[key] = d.Body
			methodLines[key] = pf.fset.Position(d.Pos()).Line
		}
	}

	// Inspect huma.Register(api, huma.Operation{...}, h.method) calls.
	for _, decl := range pf.astFile.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || fn.Body == nil {
			continue
		}
		ctrlName := receiverTypeName(fn.Recv.List[0].Type)
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 3 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Register" {
				return true
			}
			opLit, ok := call.Args[1].(*ast.CompositeLit)
			if !ok {
				return true
			}
			method, path, summary := parseHumaOperation(opLit)
			if path == "" {
				return true
			}
			handlerFn := ""
			if hSel, ok := call.Args[2].(*ast.SelectorExpr); ok {
				handlerFn = hSel.Sel.Name
			}
			line := pf.fset.Position(call.Pos()).Line
			if ml, ok := methodLines[ctrlName+"."+handlerFn]; ok {
				line = ml
			}

			actionsCalled := extractCalledActions(methodBodies[ctrlName+"."+handlerFn], structFieldAction[ctrlName])
			b.routes = append(b.routes, RouteEntry{
				Method:     method,
				Path:       path,
				Summary:    summary,
				Controller: ctrlName,
				Fn:         handlerFn,
				File:       pf.relPath,
				Line:       line,
				Domain:     dom,
				Actions:    actionsCalled,
			})
			b.ensureStat(dom).Routes++
			if ctrlNode, ok := byPkgSym[pf.dirRel+"::"+ctrlName]; ok {
				ctrlNode.Routes = append(ctrlNode.Routes, method+" "+path)
			}
			return true
		})
	}
}

func extractFieldActionName(expr ast.Expr, aliasToInternal map[string]string, byPkgSym map[string]*GraphNode) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	pkg, ok := aliasToInternal[ident.Name]
	if !ok {
		return ""
	}
	if n, ok := byPkgSym[pkg+"::"+sel.Sel.Name]; ok && n.Layer == "ACTION" {
		return n.Name
	}
	return ""
}

func extractCalledActions(body *ast.BlockStmt, fieldToAction map[string]string) []string {
	out := make([]string, 0)
	if body == nil || len(fieldToAction) == 0 {
		return out
	}
	seen := make(map[string]bool)
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if act, ok := fieldToAction[sel.Sel.Name]; ok && !seen[act] {
			seen[act] = true
			out = append(out, act)
		}
		return true
	})
	sort.Strings(out)
	return out
}

func parseHumaOperation(lit *ast.CompositeLit) (method, path, summary string) {
	method = "GET"
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		keyIdent, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch keyIdent.Name {
		case "Method":
			if bl, ok := kv.Value.(*ast.BasicLit); ok {
				if v, err := strconv.Unquote(bl.Value); err == nil {
					method = v
				}
			} else if sel, ok := kv.Value.(*ast.SelectorExpr); ok {
				method = strings.ToUpper(strings.TrimPrefix(sel.Sel.Name, "Method"))
			}
		case "Path":
			if bl, ok := kv.Value.(*ast.BasicLit); ok {
				if v, err := strconv.Unquote(bl.Value); err == nil {
					path = v
				}
			}
		case "Summary":
			if bl, ok := kv.Value.(*ast.BasicLit); ok {
				if v, err := strconv.Unquote(bl.Value); err == nil {
					summary = v
				}
			}
		}
	}
	return method, path, summary
}

func satisfiesMethods(adapterMethods, portMethods []string) bool {
	set := make(map[string]bool, len(adapterMethods))
	for _, m := range adapterMethods {
		set[m] = true
	}
	for _, req := range portMethods {
		if !set[req] {
			return false
		}
	}
	return true
}

func pickDoc(primary, fallback *ast.CommentGroup) *ast.CommentGroup {
	if primary != nil {
		return primary
	}
	return fallback
}

func firstLineDoc(cg *ast.CommentGroup) string {
	if cg == nil {
		return ""
	}
	line := strings.TrimSpace(cg.Text())
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	return line
}

func (b *graphBuilder) finalize() *CallGraph {
	nodes := make([]GraphNode, 0, len(b.nodeMap))
	for _, n := range b.nodeMap {
		sort.Strings(n.Routes)
		nodes = append(nodes, *n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })

	edges := make([]GraphEdge, 0, len(b.edgeSet))
	for _, e := range b.edgeSet {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].Kind < edges[j].Kind
	})

	sort.Slice(b.routes, func(i, j int) bool {
		if b.routes[i].Path != b.routes[j].Path {
			return b.routes[i].Path < b.routes[j].Path
		}
		return b.routes[i].Method < b.routes[j].Method
	})
	sort.Slice(b.workers, func(i, j int) bool { return b.workers[i].ID < b.workers[j].ID })

	containers := make(map[string]ContainerMeta)
	containerStats := make(map[string]ContainerStat)
	var domainNames []string
	for dom := range b.stats {
		domainNames = append(domainNames, dom)
	}
	sort.Strings(domainNames)
	colorIdx := 0
	for _, dom := range domainNames {
		containerStats[dom] = *b.stats[dom]
		if dom == "system" {
			containers[dom] = ContainerMeta{
				Name: "系统技术入口", En: "system", Color: "#475569", Bg: "#f8fafc",
				Summary: "健康探测、统一错误映射与传输层基础设施入口",
			}
			continue
		}
		c := palette[colorIdx%len(palette)]
		colorIdx++
		containers[dom] = ContainerMeta{
			Name: dom, En: dom, Color: c[0], Bg: c[1],
			Summary: fmt.Sprintf("Porto 业务容器（%d 路由 / %d Action / %d Task）", b.stats[dom].Routes, b.stats[dom].Actions, b.stats[dom].Tasks),
		}
	}

	g := &CallGraph{
		ModulePath:         b.modulePath,
		RootPath:           b.absRoot,
		Containers:         containers,
		ContainerStats:     containerStats,
		ContainerExternals: computeContainerExternals(nodes, edges, containers),
		Nodes:              nodes,
		Edges:              edges,
		Routes:             b.routes,
		Workers:            b.workers,
	}
	g.Topology = CheckTopology(g, b.hasCmd || b.hasUI, b.hasAppWire)
	return g
}

func computeContainerExternals(nodes []GraphNode, edges []GraphEdge, containers map[string]ContainerMeta) map[string][]string {
	outAdj := make(map[string][]string)
	for _, e := range edges {
		outAdj[e.From] = append(outAdj[e.From], e.To)
	}
	res := make(map[string][]string)
	for cid := range containers {
		visited := make(map[string]bool)
		var stack []string
		for _, n := range nodes {
			if n.Domain == cid {
				visited[n.ID] = true
				stack = append(stack, n.ID)
			}
		}
		extSet := make(map[string]bool)
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if strings.HasPrefix(cur, "ext:") {
				extSet[cur] = true
			}
			for _, nxt := range outAdj[cur] {
				if !visited[nxt] {
					visited[nxt] = true
					stack = append(stack, nxt)
				}
			}
		}
		list := make([]string, 0, len(extSet))
		for k := range extSet {
			list = append(list, k)
		}
		sort.Strings(list)
		res[cid] = list
	}
	return res
}
