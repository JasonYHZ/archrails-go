package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	root := flag.String("root", ".", "repository root directory to inspect")
	graphHTML := flag.String("graph-html", "", "write interactive Call Graph HTML to this path")
	graphJSON := flag.String("graph-json", "", "write structured Call Graph JSON to this path")
	checkDrift := flag.String("check-graph-drift", "", "fail if this Call Graph HTML file is out of sync with code")
	flag.Parse()

	if *graphHTML != "" || *graphJSON != "" {
		g, err := BuildCallGraph(*root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "archguard graph error: %v\n", err)
			os.Exit(2)
		}
		if *graphHTML != "" {
			if err := WriteCallGraphHTML(g, *graphHTML); err != nil {
				fmt.Fprintf(os.Stderr, "archguard write html error: %v\n", err)
				os.Exit(2)
			}
			fmt.Printf("archguard: wrote Call Graph HTML to %s (%d nodes, %d edges, topology passed=%v)\n",
				*graphHTML, g.Topology.NodeCount, g.Topology.EdgeCount, g.Topology.Passed)
		}
		if *graphJSON != "" {
			if err := WriteCallGraphJSON(g, *graphJSON); err != nil {
				fmt.Fprintf(os.Stderr, "archguard write json error: %v\n", err)
				os.Exit(2)
			}
			fmt.Printf("archguard: wrote Call Graph JSON to %s\n", *graphJSON)
		}
		return
	}

	findings, err := Inspect(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "archguard error: %v\n", err)
		os.Exit(2)
	}
	if *checkDrift != "" {
		g, gErr := BuildCallGraph(*root)
		if gErr != nil {
			fmt.Fprintf(os.Stderr, "archguard graph error: %v\n", gErr)
			os.Exit(2)
		}
		if driftErr := CheckCallGraphDrift(g, *checkDrift); driftErr != nil {
			findings = append(findings, driftErr.Error())
		}
	}

	for _, f := range findings {
		fmt.Fprintln(os.Stderr, f)
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
	fmt.Println("archguard: production sources and call-graph topology satisfy repository rules")
}
