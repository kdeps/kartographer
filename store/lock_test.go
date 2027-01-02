package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLockKeepsEveryChange(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nested", "n.json")
	const writers = 20
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			unlock, err := Lock(file)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			n := 0
			_ = ReadJSON(file, &n)
			if err := WriteJSON(file, n+1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	n := 0
	if err := ReadJSON(file, &n); err != nil || n != writers {
		t.Errorf("n = %d, %v; want %d", n, err, writers)
	}
}

func TestWriteJSONLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	// The target is a directory, so the rename fails.
	if err := os.MkdirAll(filepath.Join(dir, "x.json", "child"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(filepath.Join(dir, "x.json"), 1); err == nil {
		t.Error("the write must fail")
	}
	if err := WriteJSON(filepath.Join(dir, "ok.json"), 1); err != nil {
		t.Error(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Errorf("entries = %v, %v", entries, err)
	}
}

func TestLockFailsWithoutADirectory(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(filepath.Join(parent, "n.json")); err == nil {
		t.Error("want an error")
	}
}
