package datalog

import (
	"sort"
	"strconv"
	"strings"
)

// Semantic channels that overlays and filters ask for (FR-LOG-2). "[n]"
// marks numbered channels such as timing_cyl[1].
var Semantic = []string{
	"rpm", "load", "throttle", "boost_actual", "boost_target", "iat", "afr", "lambda",
	"gear", "speed", "wgdc", "timing_cyl[n]", "knock_cyl[n]",
	// One channel for every cylinder, for loggers that record only that.
	"timing", "knock",
}

// maxNumbered is the highest n tried for numbered channels.
const maxNumbered = 12

// IsSemantic reports whether ref names a semantic channel.
func IsSemantic(ref string) bool {
	base := ref
	if i := strings.IndexByte(ref, '['); i > 0 && strings.HasSuffix(ref, "]") {
		if _, err := strconv.Atoi(ref[i+1 : len(ref)-1]); err == nil {
			base = ref[:i] + "[n]"
		}
	}
	for _, s := range Semantic {
		if s == base {
			return true
		}
	}
	return false
}

// Profile maps log columns to semantic channels for one logging tool
// (FR-LOG-2). Each semantic channel lists candidate column names, best
// first; they match a column's name, or its name and unit as "Name (unit)",
// ignoring case and repeated spaces. A semantic name with "[n]" lists
// candidates with "{n}" for the number.
type Profile struct {
	Name       string
	Unverified bool // the column names haven't been checked against real logs
	Channels   map[string][]string
}

// Mapping is semantic channel → index in Frame.Channels.
type Mapping map[string]int

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// find returns the first usable column matching name, or -1.
func find(f *Frame, name string) int {
	want := norm(name)
	for i, c := range f.Channels {
		if _, _, ok := c.Range(); !ok {
			continue
		}
		if norm(c.Name) == want || c.Unit != "" && norm(c.Name+" ("+c.Unit+")") == want {
			return i
		}
	}
	return -1
}

// Map finds each of the profile's channels in the log. overrides (semantic
// → column name) win over the profile; an override naming no column maps
// nothing.
func (p Profile) Map(f *Frame, overrides map[string]string) Mapping {
	m := Mapping{}
	for sem, cands := range p.Channels {
		if !strings.HasSuffix(sem, "[n]") {
			for _, c := range cands {
				if i := find(f, c); i >= 0 {
					m[sem] = i
					break
				}
			}
			continue
		}
		base := strings.TrimSuffix(sem, "[n]")
		for n := 1; n <= maxNumbered; n++ {
			num := strconv.Itoa(n)
			for _, c := range cands {
				if i := find(f, strings.ReplaceAll(c, "{n}", num)); i >= 0 {
					m[base+"["+num+"]"] = i
					break
				}
			}
		}
	}
	for sem, col := range overrides {
		delete(m, sem)
		if i := find(f, col); i >= 0 {
			m[sem] = i
		}
	}
	return m
}

// Missing lists the profile's channels the mapping lacks, sorted.
func (m Mapping) Missing(p Profile) []string {
	var out []string
	for sem := range p.Channels {
		found := false
		if base, ok := strings.CutSuffix(sem, "[n]"); ok {
			for k := range m {
				if strings.HasPrefix(k, base+"[") {
					found = true
				}
			}
		} else {
			_, found = m[sem]
		}
		if !found {
			out = append(out, sem)
		}
	}
	sort.Strings(out)
	return out
}

// Channel resolves a reference: a mapped semantic channel, or else a
// column by name. It returns nil when neither exists.
func (m Mapping) Channel(f *Frame, ref string) *Channel {
	if f == nil || ref == "" {
		return nil
	}
	if i, ok := m[ref]; ok && i < len(f.Channels) {
		return f.Channels[i]
	}
	if i := find(f, ref); i >= 0 {
		return f.Channels[i]
	}
	return nil
}

// Best picks the profile that maps the most channels of the log; ties keep
// the earlier profile. With no profiles it returns the zero Profile.
func Best(ps []Profile, f *Frame) Profile {
	var best Profile
	n := -1
	for _, p := range ps {
		if k := len(p.Map(f, nil)); k > n {
			best, n = p, k
		}
	}
	return best
}
