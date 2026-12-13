// Command tun3s is a terminal-first editor for ECU calibration files.
package main

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/mmuhlariholdings/tun3s/internal/cli"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
)

// Set at build time with -ldflags "-X main.version=… -X main.commit=… -X main.date=…".
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return cli.Execute(ctx, buildInfo(), os.Args[1:], os.Stdout, os.Stderr,
		cli.WithLogLoader(logcsv.Load),
		cli.WithDefinitionLoader(xdf.Load),
		cli.WithBinLoader(fsx.ReadBin),
		cli.WithSaver(saveWorking))
}

// saveWorking writes the working ROM atomically; it is never one of the
// opened files (app.Session.Save refuses those).
func saveWorking(path string, data []byte) error { return fsx.AtomicWrite(path, data, 0o644) }

// buildInfo fills in the commit and date from the Go toolchain's VCS stamp
// when they weren't set with -ldflags (for example, after `go install`).
func buildInfo() cli.BuildInfo {
	info := cli.BuildInfo{Version: version, Commit: commit, Date: date}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if info.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			info.Version = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch {
			case s.Key == "vcs.revision" && info.Commit == "":
				info.Commit = s.Value
			case s.Key == "vcs.time" && info.Date == "":
				info.Date = s.Value
			case s.Key == "vcs.modified" && s.Value == "true" && info.Commit != "":
				info.Dirty = true
			}
		}
	}
	return info
}
