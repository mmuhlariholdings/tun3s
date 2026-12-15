// Command tun3s is a terminal-first editor for ECU calibration files.
package main

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/cli"
	"github.com/mmuhlariholdings/tun3s/internal/core/mission"
	"github.com/mmuhlariholdings/tun3s/internal/infra/ai"
	"github.com/mmuhlariholdings/tun3s/internal/infra/config"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
	"github.com/mmuhlariholdings/tun3s/internal/infra/gitstore"
	"github.com/mmuhlariholdings/tun3s/internal/infra/logcsv"
	"github.com/mmuhlariholdings/tun3s/internal/infra/xdf"
	"github.com/mmuhlariholdings/tun3s/training"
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
	return cli.Execute(ctx, buildInfo(), os.Args[1:], os.Stdout, os.Stderr, options()...)
}

// options wires infra into the CLI (ADR-0012: only main knows both).
func options() []cli.Option {
	opts := []cli.Option{
		cli.WithLogLoader(logcsv.Load),
		cli.WithDefinitionLoader(xdf.Load),
		cli.WithBinLoader(fsx.ReadBin),
		cli.WithSaver(saveWorking),
		cli.WithFiles(fsx.ReadDir),
	}
	// Without a home directory (or TUN3S_HOME) there is nowhere to keep
	// workspaces; the commands that need one then say so.
	if paths, err := config.Default(); err == nil {
		reg := config.Registry{P: paths}
		opts = append(opts, cli.WithWorkspaces(workspaceEnv(paths)), cli.WithUI(reg.UI, reg.SaveUI), cli.WithRecent(reg.Recent, reg.AddRecent),
			cli.WithTraining(trainingCar(reg)), cli.WithAI(aiPorts(reg)))
	}
	return opts
}

// trainingCar offers the missions (M8): the embedded car is copied into the
// state directory for the loaders, and the player's own missions follow
// the shipped ones.
func trainingCar(reg config.Registry) cli.Training {
	return cli.Training{
		Car: func() (string, string, string, error) {
			p, err := reg.TrainingCar(training.Files, training.XDF, training.Bin, training.Log)
			if err != nil {
				return "", "", "", err
			}
			return p[0], p[1], p[2], nil
		},
		Missions: func() ([]mission.Mission, error) {
			ms, err := config.LoadMissions(training.Files, "missions")
			if err != nil {
				return nil, err
			}
			user, err := reg.UserMissions()
			return append(ms, user...), err
		},
		Progress:     reg.Progress,
		SaveProgress: reg.SaveProgress,
	}
}

// aiPorts reaches AI explanations (ADR-0018): infra/ai is built only when
// ai: enabled is true and a key is found, so nothing connects otherwise.
func aiPorts(reg config.Registry) app.AI {
	return app.AI{
		Config:      reg.AI,
		SaveConfig:  reg.SaveAI,
		ClearConfig: reg.ClearAI,
		Key:         func(p string) (string, string, error) { return reg.AIKey(p, os.Getenv) },
		SaveKey:     reg.SaveAIKey,
		New:         ai.NewFor,
	}
}

func workspaceEnv(paths config.Paths) app.Env {
	return app.Env{
		Files:           fsx.Files{},
		Repos:           app.Repos{Init: gitstore.Init, Open: gitstore.Open},
		Registry:        config.Registry{P: paths},
		Codec:           config.Codec,
		Profiles:        config.Registry{P: paths}.Profiles,
		GuardLimits:     config.Registry{P: paths}.GuardLimits,
		ExpertBounds:    config.Registry{P: paths}.ExpertBounds,
		SaveExpertBound: config.Registry{P: paths}.SaveExpertBound,
	}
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
