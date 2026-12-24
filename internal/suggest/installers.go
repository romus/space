//go:build darwin

package suggest

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/scan"
)

const installerStale = 30 * 24 * time.Hour

var installerExt = map[string]bool{".dmg": true, ".pkg": true, ".xip": true, ".iso": true}

func installer(name string) bool { return installerExt[strings.ToLower(filepath.Ext(name))] }

// installers finds what was downloaded to install something and has not been
// opened for a month. Only files right inside Downloads count: an image
// kept in a folder of its own was put there for a reason.
func (in Input) installers() []Finding {
	downloads := in.Scan.Lookup(in.home("Downloads"))
	if downloads == nil {
		return nil
	}
	f := Finding{ID: "installers", Group: Look, Kind: Installers,
		About: "Needed once. space can’t tell whether what they install is on this Mac: look before you delete."}
	exts := map[string]bool{}
	var newest time.Time
	for _, file := range in.Scan.TopFiles() {
		if file.Dir != downloads || !in.staleInstaller(file) {
			continue
		}
		f.Entries = append(f.Entries, Entry{Name: file.Name, Path: file.Path(), Bytes: file.Size, When: file.Atime})
		exts[strings.ToLower(filepath.Ext(file.Name))] = true
		if file.Atime.After(newest) {
			newest = file.Atime
		}
	}
	if f = made(f); len(f.Entries) == 0 || f.Bytes < in.Min {
		return nil
	}
	days := humanize.Days(newest, in.Now)
	if len(f.Entries) == 1 {
		f.Title = f.Entries[0].Name
		f.Why = fmt.Sprintf("installer in Downloads · not opened in %d days", days)
		return []Finding{f}
	}
	list := make([]string, 0, len(exts))
	for ext := range exts {
		list = append(list, ext)
	}
	sort.Strings(list)
	f.Title = fmt.Sprintf("Installers in Downloads × %d", len(f.Entries))
	f.Why = fmt.Sprintf("%s · none opened in %d days", strings.Join(list, " "), days)
	return []Finding{f}
}

func (in Input) staleInstaller(f scan.File) bool {
	return !f.Bundle && installer(f.Name) && in.Now.Sub(f.Atime) >= installerStale && in.inside(f.Path())
}
