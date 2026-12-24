//go:build darwin

package suggest

import (
	"path/filepath"
	"strings"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/scan"
)

// Folders where every subfolder is some program's cache.
var cacheParents = []string{"Library/Caches", ".cache"}

// Caches that come back, but not always whole or not quickly.
var slowCaches = []struct{ rel, title string }{
	{".m2/repository", "Maven repository"},
	{".cargo/registry", "Cargo registry"},
	{".bun/install/cache", "bun cache"},
	{".yarn/cache", "Yarn cache"},
}

// Folders among the caches that also hold what nothing brings back. They are
// shown and never removed from here.
var mixedCaches = map[string]struct{ why, about string }{
	"JetBrains": {"indexes come back, Local History does not",
		"The IDE keeps Local History next to its indexes. Clear it from the IDE: File › Invalidate Caches."},
}

// otherCaches are large caches space cannot vouch for: a model that takes an
// hour to download is a cache too. They are offered, not marked.
func (in Input) otherCaches() []Finding {
	var out []Finding
	add := func(d *scan.Dir, title string) {
		path := d.Path()
		if d.Size() < in.Min || !in.inside(path) || vouched(in.Home, path) {
			return
		}
		tilde := humanize.Tilde(path, in.Home)
		f := Finding{
			ID: "cache:" + tilde, Group: Look, Kind: Cache, Title: title,
			Why: short(path, in.Home) + " · what made it fills it again",
			About: "A cache, but not one space knows. Filling it again may take a long download: " +
				"check whose it is first.",
			Entries: []Entry{{Name: d.Name, Path: path, Bytes: d.Size()}},
		}
		if m, ok := mixedCaches[d.Name]; ok {
			f.Group, f.Why, f.About = Yours, m.why, m.about
		}
		out = append(out, made(f))
	}
	for _, rel := range cacheParents {
		parent := in.Scan.Lookup(in.home(rel))
		if parent == nil {
			continue
		}
		for _, d := range in.Scan.Children(parent) {
			// macOS looks after its own caches, and guards many of them.
			if !strings.HasPrefix(d.Name, "com.apple.") {
				add(d, d.Name+" cache")
			}
		}
	}
	for _, c := range slowCaches {
		if d := in.Scan.Lookup(in.home(c.rel)); d != nil {
			add(d, c.title)
		}
	}
	return out
}

// vouched reports a path that is on the list of known caches, large enough
// to be suggested or not.
func vouched(home, path string) bool {
	for _, k := range knownCaches {
		for _, rel := range k.rels {
			if path == filepath.Join(home, filepath.FromSlash(rel)) {
				return true
			}
		}
	}
	return false
}
