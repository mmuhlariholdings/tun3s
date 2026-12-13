// Package image holds a ROM image in memory (ADR-0005). It changes only
// through patch sets, which History records for undo and redo.
package image

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
)

// Image is a ROM image. The zero value is an empty image.
type Image struct{ b []byte }

// New returns an image holding a copy of b.
func New(b []byte) *Image { return &Image{b: bytes.Clone(b)} }

// Len is the image size in bytes.
func (i *Image) Len() int { return len(i.b) }

// Bytes returns a copy of the image.
func (i *Image) Bytes() []byte { return bytes.Clone(i.b) }

// SHA256 is the hex SHA-256 of the image (NFR-4 compares these).
func (i *Image) SHA256() string {
	sum := sha256.Sum256(i.b)
	return hex.EncodeToString(sum[:])
}

// Read decodes the element at addr.
func (i *Image) Read(addr int64, l codec.Layout) (float64, error) {
	return codec.Read(i.b, addr, l)
}
