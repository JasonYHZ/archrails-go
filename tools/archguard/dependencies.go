package main

import (
	"fmt"
	"strings"
)

var persistencePackages = []string{
	"database/sql",
	"github.com/jackc/pgx",
	"gorm.io/",
	"github.com/jmoiron/sqlx",
	"entgo.io/",
	"github.com/uptrace/bun",
	"github.com/go-jet/",
	"github.com/stephenafamo/bob",
	"github.com/lib/pq",
	"github.com/go-sql-driver/mysql",
}

var uiAllowedExternalPrefixes = []string{
	"github.com/go-chi/chi/v5",
	"github.com/danielgtaylor/huma/v2",
}

type layerInfo struct {
	kind      string // cmd, application, ship, container, infrastructure
	container string // domain name under internal/containers/<domain>
	section   string // ui, contracts, actions, tasks, domain
}

func classifyDir(dirRel string) layerInfo {
	switch {
	case strings.HasPrefix(dirRel, "cmd/"):
		return layerInfo{kind: "cmd"}
	case dirRel == "internal/application" || strings.HasPrefix(dirRel, "internal/application/"):
		return layerInfo{kind: "application"}
	case dirRel == "internal/ship" || strings.HasPrefix(dirRel, "internal/ship/"):
		return layerInfo{kind: "ship"}
	case dirRel == "internal/infrastructure" || strings.HasPrefix(dirRel, "internal/infrastructure/"):
		return layerInfo{kind: "infrastructure"}
	case strings.HasPrefix(dirRel, "internal/containers/"):
		rest := strings.TrimPrefix(dirRel, "internal/containers/")
		parts := strings.Split(rest, "/")
		info := layerInfo{kind: "container"}
		if len(parts) >= 1 {
			info.container = parts[0]
		}
		if len(parts) >= 2 {
			info.section = parts[1]
		}
		return info
	default:
		return layerInfo{kind: "unknown"}
	}
}

func inspectFileDependencies(pf *parsedFile, modulePath string, findings *[]string) {
	owner := classifyDir(pf.dirRel)
	reject := func(reason, ref string) {
		*findings = append(*findings, fmt.Sprintf("%s: %s: %s", pf.relPath, reason, ref))
	}

	if owner.kind == "container" {
		switch owner.section {
		case "ui", "contracts", "actions", "tasks", "domain":
		default:
			reject("unknown container section", pf.dirRel)
		}
	}

	modPrefix := modulePath + "/"
	for _, imp := range pf.astFile.Imports {
		ref := strings.Trim(imp.Path.Value, `"`)
		if imp.Name != nil && imp.Name.Name == "." {
			reject("dot import is not allowed", ref)
		}

		internalRel := ""
		isInternal := strings.HasPrefix(ref, modPrefix)
		if isInternal {
			internalRel = strings.TrimPrefix(ref, modPrefix)
		}

		switch owner.kind {
		case "cmd":
			inspectCmdImport(ref, isInternal, internalRel, reject)
		case "ship":
			inspectShipImport(ref, isInternal, internalRel, reject)
		case "container":
			inspectContainerImport(owner, ref, isInternal, internalRel, reject)
		case "infrastructure":
			inspectInfrastructureImport(pf.dirRel, ref, isInternal, internalRel, reject)
		}
	}
}

func inspectCmdImport(ref string, isInternal bool, internalRel string, reject func(string, string)) {
	if isStdlib(ref, isInternal) {
		return
	}
	if isInternal && (internalRel == "internal/application" || strings.HasPrefix(internalRel, "internal/application/")) {
		return
	}
	reject("cmd entry may only import standard library and internal/application", ref)
}

func inspectShipImport(ref string, isInternal bool, internalRel string, reject func(string, string)) {
	if isPersistenceImport(ref) {
		reject("business imports persistence technology", ref)
		return
	}
	if isInternal {
		if internalRel == "internal/ship" || strings.HasPrefix(internalRel, "internal/ship/") {
			return
		}
		if strings.HasPrefix(internalRel, "internal/infrastructure") {
			reject("ship imports infrastructure", ref)
			return
		}
		if strings.HasPrefix(internalRel, "internal/containers") {
			reject("ship imports container", ref)
			return
		}
		reject("ship imports disallowed internal package", ref)
		return
	}
	if !isStdlib(ref, false) {
		reject("ship imports external technology", ref)
	}
}

func inspectContainerImport(owner layerInfo, ref string, isInternal bool, internalRel string, reject func(string, string)) {
	if isPersistenceImport(ref) {
		reject("business imports persistence technology", ref)
		return
	}
	if isInternal {
		inspectContainerInternalImport(owner, ref, internalRel, reject)
		return
	}

	if owner.section == "contracts" {
		if !isStdlib(ref, false) || isHTTPTransportStdlib(ref) {
			reject("contract imports non-passive type", ref)
		}
		return
	}

	if owner.section == "domain" {
		if !isStdlib(ref, false) || isHTTPTransportStdlib(ref) {
			reject("domain must not depend on ports or frameworks", ref)
		}
		return
	}

	if owner.section == "ui" {
		if isStdlib(ref, false) || isUIAllowedExternal(ref) {
			return
		}
		reject("container imports external technology", ref)
		return
	}

	// actions and tasks: zero third-party framework dependencies, no net/http
	if !isStdlib(ref, false) || isHTTPTransportStdlib(ref) {
		reject("container imports external technology", ref)
	}
}

func inspectContainerInternalImport(owner layerInfo, ref, internalRel string, reject func(string, string)) {
	if strings.HasPrefix(internalRel, "internal/infrastructure") {
		reject("container imports infrastructure", ref)
		return
	}
	if strings.HasPrefix(internalRel, "internal/application") {
		reject("container imports application assembly", ref)
		return
	}
	if strings.HasPrefix(internalRel, "internal/containers/") {
		target := classifyDir(internalRel)
		if target.container != owner.container {
			reject("cross-container import", ref)
			return
		}
		if owner.section == "contracts" && target.section != "contracts" {
			reject("contract imports non-passive type", ref)
			return
		}
		if owner.section != "ui" && target.section == "ui" {
			reject("business imports container UI", ref)
			return
		}
		if target.section == "contracts" && owner.section != "ui" && owner.section != "actions" {
			reject("only UI and actions may use container contracts", ref)
			return
		}
		if owner.section == "ui" && target.section == "tasks" {
			reject("business ingress imports task or port", ref)
			return
		}
		if owner.section == "ui" && target.section == "domain" {
			reject("business ingress imports domain", ref)
			return
		}
		if owner.section == "domain" && target.section != "domain" {
			reject("domain imports inward use-case implementation", ref)
			return
		}
		if owner.section == "tasks" && target.section == "actions" {
			reject("Task must not depend on an Action", ref)
			return
		}
		return
	}

	if strings.HasPrefix(internalRel, "internal/ship") {
		switch owner.section {
		case "contracts":
			if internalRel != "internal/ship/contracts/model" && !strings.HasPrefix(internalRel, "internal/ship/contracts/model/") {
				reject("contract imports non-passive type", ref)
			}
		case "domain":
			if strings.HasPrefix(internalRel, "internal/ship/contracts/ports") {
				reject("domain must not depend on ports or frameworks", ref)
			}
		case "ui":
			if strings.HasPrefix(internalRel, "internal/ship/contracts/ports") &&
				!strings.HasPrefix(internalRel, "internal/ship/contracts/ports/inbound") {
				reject("business ingress imports task or port", ref)
			}
		}
		return
	}

	reject("container imports disallowed internal package", ref)
}

func inspectInfrastructureImport(ownerDir, ref string, isInternal bool, internalRel string, reject func(string, string)) {
	if !isInternal {
		return
	}
	if strings.HasPrefix(internalRel, "internal/containers") {
		reject("infrastructure imports container", ref)
		return
	}
	if strings.HasPrefix(internalRel, "internal/application") {
		reject("infrastructure imports application assembly", ref)
		return
	}
	if strings.HasPrefix(ownerDir, "internal/infrastructure/adapters/inbound") &&
		strings.HasPrefix(internalRel, "internal/infrastructure/persistence") {
		reject("inbound imports persistence implementation", ref)
	}
}

func isStdlib(importPath string, isInternal bool) bool {
	if isInternal {
		return false
	}
	first := importPath
	if idx := strings.IndexByte(importPath, '/'); idx >= 0 {
		first = importPath[:idx]
	}
	return !strings.ContainsRune(first, '.')
}

func isHTTPTransportStdlib(importPath string) bool {
	return importPath == "net/http" || strings.HasPrefix(importPath, "net/http/")
}

func isPersistenceImport(importPath string) bool {
	for _, prefix := range persistencePackages {
		if importPath == prefix || strings.HasPrefix(importPath, prefix) {
			return true
		}
	}
	return false
}

func isUIAllowedExternal(importPath string) bool {
	for _, prefix := range uiAllowedExternalPrefixes {
		if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") {
			return true
		}
	}
	return false
}
