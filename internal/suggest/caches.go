//go:build darwin

package suggest

import (
	"path/filepath"
)

// known is a cache space can vouch for: the tool that made it fills it
// again without being asked, and nothing else lives in the folder.
type known struct {
	id    string
	title string
	why   string
	rels  []string // where it may be, relative to home
}

// The list is strict on purpose: these are marked before the user has read
// a word. Left out: ~/go/pkg/mod, whose folders are read-only, so that a
// plain removal fails on them, and the pnpm store, whose files are linked
// into projects, so that removing it frees little.
var knownCaches = []known{
	{"npm", "npm cache", "refilled on the next install", []string{".npm/_cacache"}},
	{"pip", "pip cache", "refilled on the next install", []string{"Library/Caches/pip", ".cache/pip"}},
	{"homebrew", "Homebrew downloads", "brew downloads them again", []string{"Library/Caches/Homebrew"}},
	{"yarn", "Yarn cache", "refilled on the next install", []string{"Library/Caches/Yarn"}},
	{"gradle", "Gradle cache", "the next build fills it again", []string{".gradle/caches"}},
	{"cocoapods", "CocoaPods cache", "refilled on the next install", []string{"Library/Caches/CocoaPods"}},
	{"go-build", "Go build cache", "the next build fills it again", []string{"Library/Caches/go-build"}},
	{"xcode", "Xcode build output", "Xcode rebuilds it", []string{"Library/Developer/Xcode/DerivedData"}},
	{"spotify", "Spotify offline cache", "the app downloads it again",
		[]string{"Library/Caches/com.spotify.client", "Library/Application Support/Spotify/PersistentCache"}},
}

// SafeCaches measures the caches space can vouch for. size says how much a
// path takes, 0 when it is not there: the tab asks the scan, the weekly
// check asks the disk.
func SafeCaches(home string, min int64, size func(path string) int64) []Finding {
	var out []Finding
	for _, k := range knownCaches {
		f := Finding{ID: k.id, Group: Safe, Kind: Cache, Title: k.title,
			About: "It is only a cache: " + k.why + ". Deleted right away, not moved to the Trash."}
		for _, rel := range k.rels {
			path := filepath.Join(home, filepath.FromSlash(rel))
			if n := size(path); n > 0 {
				f.Entries = append(f.Entries, Entry{Name: filepath.Base(path), Path: path, Bytes: n})
			}
		}
		if f = made(f); f.Bytes < min || len(f.Entries) == 0 {
			continue
		}
		f.Why = short(f.Entries[0].Path, home) + " · " + k.why
		out = append(out, f)
	}
	return out
}

func (in Input) safeCaches() []Finding {
	return SafeCaches(in.Home, in.Min, func(path string) int64 {
		if d := in.Scan.Lookup(path); d != nil && in.inside(path) {
			return d.Size()
		}
		return 0
	})
}
