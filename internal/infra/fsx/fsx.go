// Package fsx is the only place tun3s touches files for writing (ADR-0005).
// Inputs are opened read-only; outputs are written atomically.
package fsx

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrTooLarge is returned for files over the size limit.
var ErrTooLarge = errors.New("file is too large")

// MaxBin is the largest ROM image tun3s reads (ECU flashes are a few MiB).
const MaxBin = 64 << 20

// ReadFile reads a regular file opened read-only, refusing files over max bytes.
func ReadFile(path string, max int64) ([]byte, error) {
	f, err := os.Open(path) // read-only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if st.Size() > max {
		return nil, fmt.Errorf("%w: %s is %d bytes, the limit is %d", ErrTooLarge, path, st.Size(), max)
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%w: %s grew past %d bytes while reading", ErrTooLarge, path, max)
	}
	return b, nil
}

// ReadBin reads a ROM image read-only.
func ReadBin(path string) ([]byte, error) { return ReadFile(path, MaxBin) }

// AtomicWrite writes data to path: a temp file in the same directory,
// fsync, rename over path, then fsync the directory (NFR-5).
func AtomicWrite(path string, data []byte, perm os.FileMode) (err error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
