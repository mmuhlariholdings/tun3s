package workbench

import (
	"fmt"

	"github.com/gdamore/tcell/v2"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/core/datalog"
	"github.com/mmuhlariholdings/tun3s/internal/core/finding"
	"github.com/mmuhlariholdings/tun3s/internal/tui/logview"
)

// logFindings are a log tab's findings (ADR-0024 §1): marked on the
// viewer's overview bar, listed in the inspector, and stepped through with
// f and F.
type logFindings struct {
	l       *app.Log
	r       finding.Result
	profile string // the mapping profile, or "" when none mapped the log
	sel     int    // the finding f last jumped to; -1 before the first
}

// findLog maps a log, with the workspace's profile when there is one, and
// scans it. Without profiles it has no findings and every check skipped.
func (s *Shell) findLog(f *datalog.Frame) *logFindings {
	fd := &logFindings{sel: -1}
	if f == nil {
		return fd
	}
	var l *app.Log
	if w := s.workspace(); w != nil {
		l, _ = w.MapFrame(f)
	} else if s.st.Profiles != nil {
		if ps, err := s.st.Profiles(); err == nil {
			l, _ = app.MapLog(f, ps, "")
		}
	}
	if l == nil {
		l = &app.Log{Frame: f}
	}
	fd.l, fd.r, fd.profile = l, app.Findings(l), l.Profile.Name
	if len(l.Mapping) == 0 {
		fd.profile = ""
	}
	return fd
}

func severityColor(sv finding.Severity) tcell.Color {
	if sv == finding.Severe {
		return colError
	}
	return colAccent
}

func (fd *logFindings) marks() []logview.Mark {
	if fd == nil {
		return nil
	}
	var ms []logview.Mark
	// Warnings first, so a severe finding's mark wins where they overlap.
	for _, sv := range []finding.Severity{finding.Warn, finding.Severe} {
		for _, f := range fd.r.Findings {
			if f.Severity != sv {
				continue
			}
			for _, w := range f.Windows {
				ms = append(ms, logview.Mark{From: w.From, To: w.To, Color: severityColor(sv)})
			}
		}
	}
	return ms
}

// jump moves to the next (or previous) finding and says what it is.
func (fd *logFindings) jump(v *logview.View, next bool) string {
	if fd == nil || len(fd.r.Findings) == 0 {
		if fd != nil && fd.profile == "" {
			return "No findings: no mapping profile matched this log's columns."
		}
		return "No findings in the checks that ran."
	}
	n := len(fd.r.Findings)
	switch {
	case fd.sel < 0 && !next:
		fd.sel = n - 1
	case next:
		fd.sel = (fd.sel + 1) % n
	default:
		fd.sel = (fd.sel + n - 1) % n
	}
	f := fd.r.Findings[fd.sel]
	w := f.Windows[0]
	v.Reveal(w.From, w.To)
	return fmt.Sprintf("%d of %d · %s: %s", fd.sel+1, n, f.Title, f.Detail)
}

// inspectFindings lists a log's findings in the inspector.
func inspectFindings(pn *pen, fd *logFindings) {
	if fd == nil {
		return
	}
	n := len(fd.r.Findings)
	switch {
	case fd.profile == "":
		pn.heading("Findings")
		pn.wrapped("None: no mapping profile matched this log's columns.", fg(colDim))
	case n == 0:
		pn.heading("Findings")
		pn.wrapped("None in the checks that ran.", fg(colDim))
	default:
		pn.heading(fmt.Sprintf("Findings · %d · f next", n))
		for i, f := range fd.r.Findings {
			if pn.full() {
				return
			}
			style := fg(severityColor(f.Severity))
			if i == fd.sel {
				style = style.Bold(true)
			}
			pn.line("▀ "+f.Title, style)
		}
	}
	if k := len(fd.r.Skipped); k > 0 && !pn.full() {
		pn.line(plural(k, "check")+" not run: channels missing", fg(colDim))
	}
	pn.gap()
}

// troubleshootLogAI is AI → Troubleshoot this log: the open log's
// summary, findings and samples around them, previewed in the AI tab.
func (s *Shell) troubleshootLogAI() {
	t := s.activeTab()
	if t == nil || t.lv == nil || t.fd == nil || t.fd.l == nil {
		s.toastInfo("Open a log first: Space f l opens one, then Space a l troubleshoots it.")
		return
	}
	var sess *app.Session
	if s.be != nil {
		sess = s.be.s
	}
	s.openAI(app.PromptLog(t.fd.l, t.fd.r, sess, s.aiVehicle()))
}
