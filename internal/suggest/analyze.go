//go:build darwin

package suggest

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

// Input is what an analysis works from.
type Input struct {
	Scan  *scan.Scanner // finished
	Class *classify.Classifier
	Home  string
	Now   time.Time
	Min   int64 // smaller findings are left out; 0 means DefaultMin
}

// Analyze lists what could go in the scanned folder, in the order it is
// shown. The scan must be finished: sizes are still growing before that.
func Analyze(in Input) []Finding {
	if in.Min <= 0 {
		in.Min = DefaultMin
	}
	var out []Finding
	out = append(out, in.safeCaches()...)
	out = append(out, in.otherCaches()...)
	out = append(out, in.modules()...)
	out = append(out, in.installers()...)
	out = append(out, in.files()...)
	out = append(out, in.backups()...)
	Sort(out)
	return out
}

// inside reports whether a path may be offered: it is strictly inside the
// scanned folder, and no recipe owns it.
func (in Input) inside(path string) bool {
	return path != in.Scan.Root.Name && in.Class.Path(path).Kind != recipe.Special
}

// home is a path inside the home directory.
func (in Input) home(rel string) string {
	return filepath.Join(in.Home, filepath.FromSlash(rel))
}

// private reports a path that belongs to a program rather than to the
// user's own work: anything in ~/Library or in a hidden folder.
func (in Input) private(path string) bool {
	if path == in.Home {
		return false
	}
	if rel, err := filepath.Rel(in.Home, path); err == nil && !strings.HasPrefix(rel, "..") {
		path = rel
	}
	for i, part := range strings.Split(path, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") || i == 0 && part == "Library" {
			return true
		}
	}
	return false
}
