package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The committed fixtures must match what the generator writes now.
func TestFixturesUpToDate(t *testing.T) {
	files, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "..", "testdata", "fixtures")
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%s: %v (run make fixtures)", name, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run make fixtures and commit the result", name)
		}
	}
}

func TestTrainingCarUpToDate(t *testing.T) {
	dir := filepath.Join("..", "..", "training", "car")
	for name, want := range generateTraining() {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%s: %v (run make fixtures)", name, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run make fixtures and commit the result", name)
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, _ := generate()
	b, _ := generate()
	for name := range a {
		if !bytes.Equal(a[name], b[name]) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	if err := write(filepath.Join(dir, "sub"), map[string][]byte{"a.txt": []byte("x")}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sub", "a.txt")); string(b) != "x" {
		t.Errorf("content = %q", b)
	}
}
