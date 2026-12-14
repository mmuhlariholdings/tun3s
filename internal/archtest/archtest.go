// Package archtest enforces the layer rules of ADR-0012 on the import graph.
//
//	core   imports only the standard library (and other core packages)
//	app    must not import infra, tui or cli
//	infra  must not import tui or cli
//	tui    must not import infra or cli
//	cli    must not import infra (it may start the tui)
//
// And ADR-0018: only infra/ai may import the network (net, net/...) or a
// model provider's SDK.
//
// Concrete infra is wired up in cmd/tun3s.
package archtest

import (
	"fmt"
	"strings"
)

// Module is the Go module path of tun3s.
const Module = "github.com/mmuhlariholdings/tun3s"

// Package is the subset of `go list -json` output the rules need.
type Package struct {
	ImportPath string
	Imports    []string
}

var forbidden = map[string][]string{
	"app":   {"infra", "tui", "cli"},
	"infra": {"tui", "cli"},
	"tui":   {"infra", "cli"},
	"cli":   {"infra"},
}

// layer returns the layer of an import path inside this module ("core",
// "app", …), or "" for anything else.
func layer(path string) string {
	rest, ok := strings.CutPrefix(path, Module+"/internal/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// isStdlib reports whether an import path belongs to the standard library:
// standard library paths have no dot in their first element.
func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

// isNetwork reports whether an import reaches the network: the standard
// library's net packages, or a model provider's SDK.
func isNetwork(path string) bool {
	return path == "net" || strings.HasPrefix(path, "net/") || strings.HasPrefix(path, "github.com/anthropics/")
}

// mayUseNetwork reports whether a package of this module may import the
// network: only infra/ai and the packages under it (ADR-0018).
func mayUseNetwork(path string) bool {
	ai := Module + "/internal/infra/ai"
	return path == ai || strings.HasPrefix(path, ai+"/")
}

// Violations returns one message per import that breaks a layer rule.
func Violations(pkgs []Package) []string {
	var out []string
	for _, p := range pkgs {
		if strings.HasPrefix(p.ImportPath, Module) && !mayUseNetwork(p.ImportPath) {
			for _, imp := range p.Imports {
				if isNetwork(imp) {
					out = append(out, fmt.Sprintf("%s imports %s: only infra/ai may reach the network (ADR-0018)", p.ImportPath, imp))
				}
			}
		}
		from := layer(p.ImportPath)
		if from == "" {
			continue
		}
		for _, imp := range p.Imports {
			to := layer(imp)
			if from == "core" {
				if to != "core" && !isStdlib(imp) {
					out = append(out, fmt.Sprintf("%s imports %s: core may import only the standard library", p.ImportPath, imp))
				}
				continue
			}
			for _, bad := range forbidden[from] {
				if to == bad {
					out = append(out, fmt.Sprintf("%s imports %s: %s must not import %s (ADR-0012)", p.ImportPath, imp, from, bad))
				}
			}
		}
	}
	return out
}
