//go:build darwin

package suggest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/scan"
)

// What would be suggested in a real folder. Read-only, and skipped unless a
// folder is given: SPACE_REAL_SCAN=$HOME go test ./internal/suggest -run TestReal -v
func TestRealSuggestions(t *testing.T) {
	root := os.Getenv("SPACE_REAL_SCAN")
	if root == "" {
		t.Skip("set SPACE_REAL_SCAN to a folder to look at")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	cls := classify.New(home, nil)
	s, err := scan.New(root, scan.Options{Opaque: cls.Opaque})
	if err != nil {
		t.Fatal(err)
	}
	s.Run(context.Background())
	start := time.Now()
	list := Analyze(Input{Scan: s, Class: cls, Home: home, Now: start, Min: 50_000_000})
	t.Logf("%d files scanned, analysed in %v", s.Progress().Files, time.Since(start))
	for _, f := range list {
		t.Logf("%d %5d MB  %s — %s (%d paths)", f.Group, f.Bytes/1e6, f.Title, f.Why, len(f.Entries))
	}
}
