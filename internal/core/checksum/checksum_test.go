package checksum

import (
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/image"
)

func TestDelegated(t *testing.T) {
	img := image.New([]byte{1, 2, 3})
	for _, c := range []struct{ tool, by, text string }{
		{"mhd", "MHD", "delegated (MHD)"},
		{"ds1", "DS1", "delegated (DS1)"},
		{"bootmod3", "bootmod3", "delegated (bootmod3)"},
		{"", "your flash tool", "delegated (your flash tool)"},
		{"other", "your flash tool", "delegated (your flash tool)"},
	} {
		p := Delegated(c.tool)
		st := p.Status(img)
		if st.State != StateDelegated || st.By != c.by || st.String() != c.text {
			t.Errorf("%q: %+v %q", c.tool, st, st.String())
		}
		if p.Name() != "delegated" {
			t.Errorf("Name = %q", p.Name())
		}
		ps, err := p.Fix(img)
		if err != nil || !ps.Empty() {
			t.Errorf("Fix should do nothing: %+v %v", ps, err)
		}
	}
}

func TestStateStrings(t *testing.T) {
	for st, want := range map[Status]string{
		{State: StateVerified}:             "verified",
		{State: StateInvalid}:              "invalid",
		{State: StateUnknown}:              "unknown",
		{State: StateUnknown, Detail: "x"}: "unknown",
		{State: StateDelegated, By: "MHD"}: "delegated (MHD)",
	} {
		if st.String() != want {
			t.Errorf("%+v: %q, want %q", st, st.String(), want)
		}
	}
}

func TestForWorkspace(t *testing.T) {
	if p, err := For("delegated", "mhd"); err != nil || p.Status(nil).By != "MHD" {
		t.Errorf("delegated: %v %v", p, err)
	}
	if p, err := For("", "ds1"); err != nil || p.Status(nil).By != "DS1" {
		t.Errorf("default: %v %v", p, err)
	}
	if _, err := For("crc32", "mhd"); err == nil {
		t.Error("unknown provider")
	}
}
