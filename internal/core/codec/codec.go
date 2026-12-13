// Package codec reads and writes single ROM elements by layout: 8-, 16- or
// 32-bit integers, signed or unsigned, either byte order, and IEEE-754
// 32-bit floats. Raw values travel as float64, which holds every 32-bit
// integer exactly.
package codec

import (
	"errors"
	"fmt"
	"math"
)

// Domain errors. Wrapped errors carry the details.
var (
	ErrLayout      = errors.New("invalid element layout")
	ErrOutOfBounds = errors.New("address outside the image")
	ErrRange       = errors.New("raw value doesn't fit the layout")
)

// Layout describes how one element is stored.
type Layout struct {
	SizeBits     int  // 8, 16 or 32
	Signed       bool // two's complement; ignored for floats
	Float        bool // IEEE-754; 32-bit only
	LittleEndian bool // least significant byte first
}

// Validate reports whether the layout can be read.
func (l Layout) Validate() error {
	switch {
	case l.SizeBits != 8 && l.SizeBits != 16 && l.SizeBits != 32:
		return fmt.Errorf("%w: %d-bit elements aren't supported (8, 16 or 32)", ErrLayout, l.SizeBits)
	case l.Float && l.SizeBits != 32:
		return fmt.Errorf("%w: float elements must be 32-bit, not %d", ErrLayout, l.SizeBits)
	}
	return nil
}

// Bytes is the element size in bytes.
func (l Layout) Bytes() int { return l.SizeBits / 8 }

// Integer reports whether only whole raw values occur.
func (l Layout) Integer() bool { return !l.Float }

// Range returns the smallest and largest raw value.
func (l Layout) Range() (lo, hi float64) {
	switch {
	case l.Float:
		return -math.MaxFloat32, math.MaxFloat32
	case l.Signed:
		half := math.Ldexp(1, l.SizeBits-1)
		return -half, half - 1
	default:
		return 0, math.Ldexp(1, l.SizeBits) - 1
	}
}

// String is a short description such as "u16 LE", "s8" or "f32 BE".
func (l Layout) String() string {
	if l.Validate() != nil {
		return fmt.Sprintf("invalid layout (%d bits)", l.SizeBits)
	}
	kind := "u"
	switch {
	case l.Float:
		kind = "f"
	case l.Signed:
		kind = "s"
	}
	s := fmt.Sprintf("%s%d", kind, l.SizeBits)
	if l.SizeBits > 8 {
		if l.LittleEndian {
			s += " LE"
		} else {
			s += " BE"
		}
	}
	return s
}

func span(b []byte, addr int64, l Layout) ([]byte, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	n := int64(l.Bytes())
	if addr < 0 || addr > int64(len(b))-n {
		return nil, fmt.Errorf("%w: %d bytes at 0x%X, image is 0x%X bytes", ErrOutOfBounds, n, addr, len(b))
	}
	return b[addr : addr+n], nil
}

// Read decodes the element at addr.
func Read(b []byte, addr int64, l Layout) (float64, error) {
	e, err := span(b, addr, l)
	if err != nil {
		return 0, err
	}
	var u uint32
	for i := range e {
		if l.LittleEndian {
			u |= uint32(e[i]) << (8 * i)
		} else {
			u = u<<8 | uint32(e[i])
		}
	}
	switch {
	case l.Float:
		return float64(math.Float32frombits(u)), nil
	case l.Signed:
		shift := 32 - l.SizeBits
		return float64(int32(u<<shift) >> shift), nil
	default:
		return float64(u), nil
	}
}

// Write encodes raw at addr. Integer layouts need a whole number in range;
// float layouts need a finite value that fits a float32.
func Write(b []byte, addr int64, l Layout, raw float64) error {
	e, err := span(b, addr, l)
	if err != nil {
		return err
	}
	var u uint32
	if l.Float {
		if math.IsNaN(raw) || math.IsInf(raw, 0) || math.Abs(raw) > math.MaxFloat32 {
			return fmt.Errorf("%w: %v as %v", ErrRange, raw, l)
		}
		u = math.Float32bits(float32(raw))
	} else {
		lo, hi := l.Range()
		if math.IsNaN(raw) || raw != math.Trunc(raw) || raw < lo || raw > hi {
			return fmt.Errorf("%w: %v as %v (%v to %v)", ErrRange, raw, l, lo, hi)
		}
		u = uint32(int64(raw))
	}
	for i := range e {
		if l.LittleEndian {
			e[i] = byte(u >> (8 * i))
		} else {
			e[len(e)-1-i] = byte(u >> (8 * i))
		}
	}
	return nil
}
