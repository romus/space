//go:build darwin

package suggest

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

const (
	fileStale = 180 * 24 * time.Hour
	maxFiles  = 5 // the Files tab has the rest
)

// files are the largest of the user's own files that nobody has opened for
// half a year. space cannot know what they are worth, so it only shows them.
func (in Input) files() []Finding {
	var out []Finding
	downloads := in.home("Downloads")
	for _, f := range in.Scan.TopFiles() { // largest first
		if f.Size < in.Min || len(out) == maxFiles {
			break
		}
		path := f.Path()
		if f.Bundle || in.Now.Sub(f.Atime) < fileStale || in.private(path) ||
			in.Class.Path(path).Kind != recipe.Plain ||
			filepath.Dir(path) == downloads && installer(f.Name) {
			continue
		}
		out = append(out, made(Finding{
			ID: "file:" + humanize.Tilde(path, in.Home), Group: Yours, Kind: File, Title: f.Name,
			Why:     fmt.Sprintf("not opened in %d days · %s", humanize.Days(f.Atime, in.Now), humanize.Tilde(filepath.Dir(path), in.Home)),
			About:   "Only you know what it is worth, so space just shows it. The Files tab can remove it.",
			Entries: []Entry{{Name: f.Name, Path: path, Bytes: f.Size, When: f.Atime}},
		}))
	}
	return out
}
