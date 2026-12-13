package app

// UI holds the workbench settings kept in config.yaml (SPEC §7, ADR-0011).
// infra/config reads and writes it; the workbench applies it.
type UI struct {
	Theme   string             // "dark" (default) or "light": the workbench colours
	Heatmap string             // "thermal" (default), "viridis" or "mono" (ADR-0009)
	Steps   map[string]float64 // unit → the step of ] and [, e.g. hPa: 10
	Keymap  map[string]string  // action name → key, e.g. table.overlay: w
}
