package app

import (
	"errors"
	"testing"

	def "github.com/mmuhlariholdings/tun3s/internal/core/definition"
)

// TestSwitchDefinition keeps the ROM, its unsaved edits and their undo
// history when another definition is opened over it.
func TestSwitchDefinition(t *testing.T) {
	s := open(t)
	if _, err := s.SetFlag(s.Def.Lookup("xdf:0x3").(*def.Flag), false); err != nil {
		t.Fatal(err)
	}
	other := testDef()
	other.Title = "Other"
	l := loaders(other, nil)
	if err := s.SwitchDefinition(l, "other.xdf"); err != nil {
		t.Fatal(err)
	}
	if s.Def.Title != "Other" || s.DefPath != "other.xdf" {
		t.Fatalf("definition = %q from %q", s.Def.Title, s.DefPath)
	}
	if !s.Dirty() || !s.CanUndo() {
		t.Fatal("the edit and its undo were lost")
	}
	if _, err := s.Undo(); err != nil || s.Dirty() {
		t.Fatalf("undo after the switch: %v, dirty %v", err, s.Dirty())
	}
	if err := s.SwitchDefinition(l, "missing.xdf"); err == nil || s.DefPath != "other.xdf" {
		t.Fatalf("a failed switch must keep the definition: %v, %q", err, s.DefPath)
	}
	if err := s.SwitchDefinition(Loaders{}, "x.xdf"); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("no loader: %v", err)
	}
}

// TestAddRecent keeps sessions newest first, without duplicates, capped.
func TestAddRecent(t *testing.T) {
	var list []RecentSession
	for i := range MaxRecent + 3 {
		list = AddRecent(list, RecentSession{Def: "car.xdf", ROM: string(rune('a' + i))})
	}
	if len(list) != MaxRecent || list[0].ROM != string(rune('a'+MaxRecent+2)) {
		t.Fatalf("got %d, first %+v", len(list), list[0])
	}
	list = AddRecent(list, list[3])
	if len(list) != MaxRecent {
		t.Fatal("re-adding should move it to the front")
	}
	n := 0
	for _, r := range list {
		if r == list[0] {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("duplicate kept: %d", n)
	}
	ws := AddRecent(nil, RecentSession{Workspace: "m140i"})
	if ws[0].Label() != "m140i" {
		t.Fatalf("label = %q", ws[0].Label())
	}
	if got := (RecentSession{Def: "/a/car.xdf", ROM: "/a/tune.bin", Stock: "/a/stock.bin"}).Label(); got != "tune.bin vs stock.bin · car.xdf" {
		t.Fatalf("label = %q", got)
	}
}
