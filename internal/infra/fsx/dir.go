package fsx

import (
	"os"
	"sort"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// ReadDir lists a directory for the file picker: folders first, then files,
// each sorted by name ignoring case. Hidden entries (a leading dot) are left
// out. It only reads.
func ReadDir(dir string) ([]app.DirEntry, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]app.DirEntry, 0, len(es))
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		d := app.DirEntry{Name: e.Name(), Dir: e.IsDir()}
		if info, err := os.Stat(dir + string(os.PathSeparator) + e.Name()); err == nil { // follow links
			d.Dir, d.Size = info.IsDir(), info.Size()
		}
		if d.Dir {
			d.Size = 0
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}
