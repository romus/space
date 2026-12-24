//go:build darwin

package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVisitSkipsWhatItIsToldTo(t *testing.T) {
	root := t.TempDir()
	mkfile(t, filepath.Join(root, "a/deep/x.bin"), 10)
	mkfile(t, filepath.Join(root, "b/deep/x.bin"), 10)
	s := scanDir(t, root, Options{})
	seen := map[string]bool{}
	s.Visit(s.Root, func(d *Dir) bool {
		rel, _ := filepath.Rel(root, d.Path())
		seen[rel] = true
		return d.Name != "a"
	})
	if len(seen) != 3 || !seen["a"] || !seen["b"] || !seen["b/deep"] {
		t.Fatalf("visited %v, want a, b and b/deep", seen)
	}
}

func TestTouchedSeesAFileEditedInPlace(t *testing.T) {
	root := t.TempDir()
	mkfile(t, filepath.Join(root, "p/main.go"), 10)
	old, edited := time.Now().Add(-400*24*time.Hour), time.Now().Add(-3*24*time.Hour)
	// An editor that writes in place changes the file, not the folder.
	if err := os.Chtimes(filepath.Join(root, "p/main.go"), edited, edited); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(root, "p"), old, old); err != nil {
		t.Fatal(err)
	}
	s := scanDir(t, root, Options{})
	d := s.Child(s.Root, "p")
	if got := d.Touched(); got.Unix() != edited.Unix() {
		t.Fatalf("touched %v, want the time the file was edited, %v", got, edited)
	}
	if s.Child(s.Root, "nope") != nil {
		t.Fatal("there is no such folder")
	}
}
