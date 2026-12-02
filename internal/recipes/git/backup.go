//go:build darwin

package git

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BackupDir is the folder a bundle is written to on its way to the Trash:
// ~/.local/state/space/git. Nothing stays there after a run that went well.
func (r *Recipe) BackupDir() string { return filepath.Join(r.env.StateDir, "git") }

// bundlePath names the bundle of one repository for one run. Two
// repositories with the same folder name, or two runs on one repository,
// never share a file: the name carries a mark of the full path and the time.
func (r *Recipe) bundlePath(repo Repo, now time.Time) string {
	h := fnv.New32a()
	h.Write([]byte(repo.Path))
	slug := strings.Map(func(c rune) rune {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
			return c
		}
		return '-'
	}, filepath.Base(repo.Path))
	name := fmt.Sprintf("%s-%06x-%s.bundle", slug, h.Sum32()&0xffffff, now.Format("20060102-150405"))
	return filepath.Join(r.BackupDir(), name)
}

// leftovers lists the bundles still in the folder: those of a version that
// kept them there, and those a run could not move to the Trash.
func (r *Recipe) leftovers() []string {
	entries, err := os.ReadDir(r.BackupDir())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".bundle") {
			continue
		}
		out = append(out, filepath.Join(r.BackupDir(), e.Name()))
	}
	return out
}
