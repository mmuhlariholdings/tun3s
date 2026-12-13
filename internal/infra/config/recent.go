package config

import (
	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// Recent lists the sessions opened recently, newest first, from state.yaml.
func (r Registry) Recent() ([]app.RecentSession, error) {
	m, err := load(r.stateFile())
	if err != nil {
		return nil, err
	}
	list, _ := m["recent"].([]any)
	var out []app.RecentSession
	for _, v := range list {
		e, _ := v.(map[string]any)
		str := func(k string) string { s, _ := e[k].(string); return s }
		rs := app.RecentSession{Workspace: str("workspace"), Def: str("def"), ROM: str("rom"), Stock: str("stock")}
		if rs != (app.RecentSession{}) {
			out = append(out, rs)
		}
	}
	return out, nil
}

// AddRecent records a session as the most recent.
func (r Registry) AddRecent(s app.RecentSession) error {
	list, err := r.Recent()
	if err != nil {
		return err
	}
	m, err := load(r.stateFile())
	if err != nil {
		return err
	}
	var out []map[string]string
	for _, e := range app.AddRecent(list, s) {
		row := map[string]string{}
		for k, v := range map[string]string{"workspace": e.Workspace, "def": e.Def, "rom": e.ROM, "stock": e.Stock} {
			if v != "" {
				row[k] = v
			}
		}
		out = append(out, row)
	}
	m["recent"] = out
	return save(r.stateFile(), m)
}
