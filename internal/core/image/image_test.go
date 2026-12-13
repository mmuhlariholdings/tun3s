package image

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/core/codec"
)

func TestImage(t *testing.T) {
	src := []byte{1, 2, 3, 4}
	img := New(src)
	src[0] = 9 // the image owns a copy
	if img.Len() != 4 {
		t.Fatalf("Len = %d", img.Len())
	}
	b := img.Bytes()
	if b[0] != 1 {
		t.Fatal("New didn't copy")
	}
	b[1] = 9 // Bytes returns a copy
	if img.Bytes()[1] != 2 {
		t.Fatal("Bytes didn't copy")
	}
	sum := sha256.Sum256([]byte{1, 2, 3, 4})
	if img.SHA256() != hex.EncodeToString(sum[:]) {
		t.Errorf("SHA256 = %s", img.SHA256())
	}
	v, err := img.Read(1, codec.Layout{SizeBits: 16})
	if err != nil || v != 0x0203 {
		t.Errorf("Read = %v, %v", v, err)
	}
	if _, err := img.Read(3, codec.Layout{SizeBits: 16}); !errors.Is(err, codec.ErrOutOfBounds) {
		t.Errorf("Read past the end: %v", err)
	}
}
