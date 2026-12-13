// Package checksum reports an image's checksum status behind a provider
// interface (ADR-0007). tun3s ships no ECU-specific algorithm: the only
// provider is "delegated", which says the flash tool corrects checksums.
package checksum

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/core/image"
)

// ErrUnknownProvider is returned by For for a provider tun3s doesn't have.
var ErrUnknownProvider = errors.New("unknown checksum provider")

// State is what a provider knows about an image's checksums.
type State int

// Checksum states (FR-CHK-1).
const (
	StateUnknown   State = iota
	StateDelegated       // the flash tool corrects checksums
	StateVerified
	StateInvalid
)

// Status is a provider's verdict on an image.
type Status struct {
	State  State
	By     string // StateDelegated: who corrects them, e.g. "MHD"
	Detail string
}

func (s Status) String() string {
	switch s.State {
	case StateDelegated:
		return "delegated (" + s.By + ")"
	case StateVerified:
		return "verified"
	case StateInvalid:
		return "invalid"
	default:
		return "unknown"
	}
}

// Provider checks and fixes an image's checksums.
type Provider interface {
	Name() string
	Status(img *image.Image) Status
	Fix(img *image.Image) (image.PatchSet, error)
}

// tools are the flash tools that correct checksums, by their workspace name.
var tools = map[string]string{"mhd": "MHD", "ds1": "DS1"}

type delegated struct{ by string }

// Delegated is the provider for images whose checksums the flash tool
// corrects. flashTool is the workspace's flash_tool: mhd, ds1, or anything
// else, which is shown as given ("other" and "" read "your flash tool").
func Delegated(flashTool string) Provider {
	by, ok := tools[strings.ToLower(flashTool)]
	switch {
	case ok:
	case flashTool == "" || strings.EqualFold(flashTool, "other"):
		by = "your flash tool"
	default:
		by = flashTool
	}
	return delegated{by}
}

func (delegated) Name() string { return "delegated" }

func (d delegated) Status(*image.Image) Status { return Status{State: StateDelegated, By: d.by} }

func (delegated) Fix(*image.Image) (image.PatchSet, error) {
	return image.PatchSet{Label: "checksums are corrected by the flash tool"}, nil
}

// For returns the workspace's provider: name is its checksum setting, and
// "" means delegated, the default.
func For(name, flashTool string) (Provider, error) {
	switch strings.ToLower(name) {
	case "", "delegated":
		return Delegated(flashTool), nil
	default:
		return nil, fmt.Errorf("%w %q: only \"delegated\" is available (ADR-0007)", ErrUnknownProvider, name)
	}
}
