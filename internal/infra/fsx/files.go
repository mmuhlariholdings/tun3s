package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// MaxFile is the largest workspace file tun3s reads: bins, XDFs and config.
const MaxFile = MaxBin

// Files implements app.Files on the real file system.
type Files struct{}

var _ app.Files = Files{}

// ReadFile reads a file read-only.
func (Files) ReadFile(path string) ([]byte, error) { return ReadFile(path, MaxFile) }

// WriteFile writes atomically, leaving the file writable by its owner.
func (Files) WriteFile(path string, data []byte) error { return AtomicWrite(path, data, 0o644) }

// Import copies src to dst atomically and makes dst read-only (SPEC §9.1).
func (Files) Import(src, dst string) (string, error) {
	b, err := ReadFile(src, MaxFile)
	if err != nil {
		return "", err
	}
	if err := AtomicWrite(dst, b, 0o444); err != nil {
		return "", fmt.Errorf("import %s: %w", src, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// MkdirAll creates a directory and its parents.
func (Files) MkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }

// Exists reports whether path exists.
func (Files) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
