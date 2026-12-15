package app

import (
	"fmt"

	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
)

// Findings scans a log for knock, boost, fuelling, heat and traction
// problems (ADR-0024 §1). It reads the log's mapped semantic channels, so
// a column the profile doesn't map is invisible to it; Skipped says which
// checks needed a channel the log didn't have.
func Findings(l *Log) finding.Result {
	if l == nil || l.Frame == nil {
		return finding.Result{}
	}
	return finding.Scan(FindingInput(l.Frame, l.Mapping), finding.Defaults())
}

// FindingInput is a frame's mapped semantic channels as finding.Input.
func FindingInput(f *datalog.Frame, m datalog.Mapping) finding.Input {
	in := finding.Input{Time: f.Time, Ch: map[string][]float64{}}
	for sem, i := range m {
		if i >= 0 && i < len(f.Channels) {
			in.Ch[sem] = f.Channels[i].Values
		}
	}
	return in
}

// MapLog maps a log outside a workspace: with the profile named, or else
// the one that maps the most columns.
func MapLog(f *datalog.Frame, ps []datalog.Profile, name string) (*Log, error) {
	p := datalog.Best(ps, f)
	if name != "" {
		found := false
		for _, q := range ps {
			if q.Name == name {
				p, found = q, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %s", ErrNoProfile, name)
		}
	}
	return &Log{Name: f.Name, Frame: f, Profile: p, Mapping: p.Map(f, nil)}, nil
}

// MapFrame maps a log with the workspace's profile and channel overrides,
// as OpenLog does for an imported log.
func (w *Workspace) MapFrame(f *datalog.Frame) (*Log, error) {
	p, err := w.profileFor(f, "")
	if err != nil {
		return nil, err
	}
	return &Log{Name: f.Name, Frame: f, Profile: p, Mapping: p.Map(f, w.Config.Channels)}, nil
}
