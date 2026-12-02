package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	rawSQLPattern = regexp.MustCompile(
		`(?is)\b(?:SELECT\s+.+?\s+FROM|INSERT\s+INTO|UPDATE\s+.+?\s+SET|DELETE\s+FROM|CREATE\s+TABLE|ALTER\s+TABLE|DROP\s+TABLE)\b`,
	)
	rawSQLMethods = map[string]bool{
		"Query":           true,
		"QueryRow":        true,
		"QueryContext":    true,
		"QueryRowContext": true,
		"Exec":            true,
		"ExecContext":     true,
		"Raw":             true,
		"SendBatch":       true,
	}
	httpRouteCalls = map[string]bool{
		"Register":  true,
		"NewRouter": true,
	}
)

func inspectFileDeclarations(pf *parsedFile, findings *[]string) {
	owner := classifyDir(pf.dirRel)

	// 1. Disallow func init() in ship and containers to prevent hidden side effects.
	if owner.kind == "ship" || owner.kind == "container" {
		for _, decl := range pf.astFile.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "init" {
				*findings = append(*findings, pf.relPath+": init() is not allowed in ship or containers")
			}
		}
	}

	// 2. Enforce HTTP route registration placement.
	if !isHTTPPlacementAllowed(pf.dirRel) {
		inspectDisallowedHTTPPlacement(pf, findings)
	}

	// 3. Contract port interfaces require non-empty method GoDoc.
	if pf.dirRel == "internal/ship/contracts/ports" || strings.HasPrefix(pf.dirRel, "internal/ship/contracts/ports/") {
		inspectPortInterfaceDocs(pf, findings)
	}
}

func isHTTPPlacementAllowed(dirRel string) bool {
	if dirRel == "internal/application" || strings.HasPrefix(dirRel, "internal/application/") {
		return true
	}
	if dirRel == "internal/infrastructure/adapters/inbound/http" ||
		strings.HasPrefix(dirRel, "internal/infrastructure/adapters/inbound/http/") {
		return true
	}
	info := classifyDir(dirRel)
	if info.kind == "container" && info.section == "ui" {
		rest := strings.TrimPrefix(dirRel, "internal/containers/"+info.container+"/ui")
		return rest == "/http" || strings.HasPrefix(rest, "/http/")
	}
	return false
}

func inspectDisallowedHTTPPlacement(pf *parsedFile, findings *[]string) {
	httpAliases := make(map[string]bool)
	for _, imp := range pf.astFile.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if strings.HasPrefix(path, "github.com/danielgtaylor/huma/v2") {
			alias := "huma"
			if imp.Name != nil && imp.Name.Name != "_" {
				alias = imp.Name.Name
			}
			httpAliases[alias] = true
		}
		if strings.HasPrefix(path, "github.com/go-chi/chi/v5") {
			alias := "chi"
			if imp.Name != nil && imp.Name.Name != "_" {
				alias = imp.Name.Name
			}
			httpAliases[alias] = true
		}
	}
	if len(httpAliases) == 0 {
		return
	}
	reported := false
	ast.Inspect(pf.astFile, func(n ast.Node) bool {
		if reported {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok || !httpAliases[ident.Name] {
			return true
		}
		if httpRouteCalls[sel.Sel.Name] || sel.Sel.Name == "Router" || sel.Sel.Name == "API" {
			*findings = append(*findings, pf.relPath+": HTTP route registration placement must be container ui/http, infrastructure/adapters/inbound/http, or application")
			reported = true
			return false
		}
		return true
	})
}

func inspectPortInterfaceDocs(pf *parsedFile, findings *[]string) {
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
			if !ok || iface.Methods == nil {
				continue
			}
			for _, field := range iface.Methods.List {
				if len(field.Names) == 0 {
					continue // embedded interface
				}
				for _, name := range field.Names {
					if !hasMeaningfulDoc(field.Doc, name.Name) {
						*findings = append(*findings, fmt.Sprintf("%s: contract method requires documentation: %s", pf.relPath, name.Name))
					}
				}
			}
		}
	}
}

func inspectPackageDeclarations(dirRel string, files []*parsedFile, findings *[]string) {
	owner := classifyDir(dirRel)
	if owner.kind != "container" || (owner.section != "actions" && owner.section != "tasks") {
		return
	}
	expectedSuffix := "Action"
	if owner.section == "tasks" {
		expectedSuffix = "Task"
	}

	// Collect exported methods per receiver type across the entire package.
	methodsByType := make(map[string][]string)
	for _, pf := range files {
		for _, decl := range pf.astFile.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || !fn.Name.IsExported() {
				continue
			}
			recv := receiverTypeName(fn.Recv.List[0].Type)
			if recv != "" {
				methodsByType[recv] = append(methodsByType[recv], fn.Name.Name)
			}
		}
	}

	for _, pf := range files {
		var coreTypes []string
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
				if !strings.HasSuffix(name, expectedSuffix) {
					continue
				}
				coreTypes = append(coreTypes, name)

				doc := ts.Doc
				if doc == nil && len(gen.Specs) == 1 {
					doc = gen.Doc
				}
				if !hasMeaningfulDoc(doc, name) {
					*findings = append(*findings, fmt.Sprintf("%s: Action/Task struct requires documentation: %s", pf.relPath, name))
				}

				expectedFile := toSnakeCase(name) + ".go"
				if pf.fileName != expectedFile {
					*findings = append(*findings, fmt.Sprintf("%s: %s file name must be %s", pf.relPath, expectedSuffix, expectedFile))
				}

				exported := methodsByType[name]
				if len(exported) != 1 || exported[0] != "Run" {
					*findings = append(*findings, fmt.Sprintf("%s: Action/Task exported methods must be exactly one Run(...) for %s", pf.relPath, name))
				}
			}
		}

		if len(coreTypes) > 1 {
			*findings = append(*findings, fmt.Sprintf("%s: one file may declare at most one %s", pf.relPath, expectedSuffix))
		}
		if len(coreTypes) == 1 {
			inspectPeerReferences(pf, coreTypes[0], expectedSuffix, findings)
		}
	}
}

func inspectPeerReferences(pf *parsedFile, selfName, suffix string, findings *[]string) {
	seen := make(map[string]bool)
	checkName := func(candidate string) {
		if candidate == "" || candidate == selfName || seen[candidate] {
			return
		}
		if strings.HasPrefix(candidate, "New") && strings.HasSuffix(candidate, suffix) {
			candidate = strings.TrimPrefix(candidate, "New")
		}
		if candidate == selfName || !strings.HasSuffix(candidate, suffix) {
			return
		}
		r := rune(candidate[0])
		if !unicode.IsUpper(r) {
			return
		}
		seen[candidate] = true
		*findings = append(*findings, fmt.Sprintf("%s: %s must not depend on another %s: %s", pf.relPath, suffix, suffix, candidate))
	}

	ast.Inspect(pf.astFile, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Ident:
			checkName(node.Name)
		case *ast.SelectorExpr:
			checkName(node.Sel.Name)
		}
		return true
	})
}

func inspectRawSQL(pf *parsedFile, findings *[]string) {
	reportedSQL := false
	ast.Inspect(pf.astFile, func(n ast.Node) bool {
		if reportedSQL {
			return false
		}
		switch node := n.(type) {
		case *ast.BasicLit:
			if node.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(node.Value)
			if err != nil {
				return true
			}
			if rawSQLPattern.MatchString(val) {
				*findings = append(*findings, pf.relPath+": handwritten SQL or raw persistence escape hatch in production source")
				reportedSQL = true
				return false
			}
		case *ast.CallExpr:
			if len(node.Args) == 0 {
				return true
			}
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if rawSQLMethods[sel.Sel.Name] {
				*findings = append(*findings, pf.relPath+": handwritten SQL or raw persistence escape hatch in production source: "+sel.Sel.Name)
				reportedSQL = true
				return false
			}
		}
		return true
	})
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	case *ast.IndexListExpr:
		return receiverTypeName(t.X)
	default:
		return ""
	}
}

func hasMeaningfulDoc(group *ast.CommentGroup, symbol string) bool {
	if group == nil {
		return false
	}
	text := strings.TrimSpace(group.Text())
	if text == "" {
		return false
	}
	// Reject trivial docs that only repeat the symbol name (e.g. "// CreateNoteAction.").
	cleaned := strings.Trim(text, " \t\r\n.:;!?。：；！？-—")
	return !strings.EqualFold(cleaned, symbol)
}

func toSnakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
