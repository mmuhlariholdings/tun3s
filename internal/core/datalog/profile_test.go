package datalog

import (
	"reflect"
	"testing"
)

func profileFrame() *Frame {
	ch := func(name, unit string) *Channel { return &Channel{Name: name, Unit: unit, Values: []float64{1, 2}} }
	return &Frame{
		Time: []float64{0, 0.1},
		Channels: []*Channel{
			ch("Engine Speed", "rpm"),
			ch("Boost  (Actual)", "hPa"),
			ch("Boost Target", "hPa"),
			ch("Timing Cyl 1", "°"),
			ch("Timing Cyl 2", "°"),
			ch("Gear", ""),
			{Name: "Empty", Values: []float64{nan, nan}},
		},
	}
}

var mhdLike = Profile{
	Name: "mhd", Unverified: true,
	Channels: map[string][]string{
		"rpm":           {"RPM", "engine speed"},
		"boost_actual":  {"Boost (Actual)", "Boost"},
		"boost_target":  {"boost target"},
		"timing_cyl[n]": {"Timing Cyl {n}"},
		"load":          {"Load"},
		"gear":          {"Gear (rpm)"}, // the unit is part of the match
		"iat":           {"Empty"},      // a column with no values isn't mapped
	},
}

func TestProfileMap(t *testing.T) {
	f := profileFrame()
	m := mhdLike.Map(f, nil)
	want := Mapping{"rpm": 0, "boost_actual": 1, "boost_target": 2, "timing_cyl[1]": 3, "timing_cyl[2]": 4}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("map = %v, want %v", m, want)
	}
	if got := m.Missing(mhdLike); !reflect.DeepEqual(got, []string{"gear", "iat", "load"}) {
		t.Errorf("missing = %v", got)
	}
	// Overrides pick a column by name; an unknown column is ignored.
	m = mhdLike.Map(f, map[string]string{"gear": "gear", "load": "nope"})
	if m["gear"] != 5 {
		t.Errorf("override: %v", m)
	}
	if _, ok := m["load"]; ok {
		t.Error("an override naming no column should map nothing")
	}
}

func TestMappingChannel(t *testing.T) {
	f := profileFrame()
	m := mhdLike.Map(f, nil)
	for ref, want := range map[string]string{
		"rpm": "Engine Speed", "boost_target": "Boost Target", "Gear": "Gear", "gear": "Gear", "timing_cyl[2]": "Timing Cyl 2",
	} {
		if c := m.Channel(f, ref); c == nil || c.Name != want {
			t.Errorf("Channel(%q) = %v, want %s", ref, c, want)
		}
	}
	if m.Channel(f, "load") != nil || m.Channel(f, "") != nil {
		t.Error("unmapped refs should give nil")
	}
	if m.Channel(nil, "rpm") != nil {
		t.Error("no frame")
	}
}

func TestBestProfile(t *testing.T) {
	f := profileFrame()
	weak := Profile{Name: "weak", Channels: map[string][]string{"rpm": {"rpm"}}}
	if got := Best([]Profile{weak, mhdLike}, f); got.Name != "mhd" {
		t.Errorf("best = %s", got.Name)
	}
	if got := Best(nil, f); got.Name != "" {
		t.Errorf("best of none = %+v", got)
	}
}

func TestSemanticNames(t *testing.T) {
	if !IsSemantic("rpm") || !IsSemantic("timing_cyl[3]") || IsSemantic("Engine Speed") {
		t.Error("IsSemantic")
	}
}
