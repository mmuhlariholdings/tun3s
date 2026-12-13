// Package archtest enforces the layer rules of ADR-0012 on the import graph.
//
//	core   imports only the standard library (and other core packages)
//	app    must not import infra, tui or cli
//	infra  must not import tui or cli
//	tui    must not import infra or cli
//	cli    must not import infra (it may start the tui)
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

// Violations returns one message per import that breaks a layer rule.
func Violations(pkgs []Package) []string {
	var out []string
	for _, p := range pkgs {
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
