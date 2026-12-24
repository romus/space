//go:build darwin

package suggest

import (
	"regexp"
	"time"

	"github.com/romus/space/internal/scan"
)

// Finder names a backup after its device. When it keeps an older one, it
// adds the date to the name: 00008030-001A2B3C4D5E6F70-20260314-101500.
var archived = regexp.MustCompile(`^(.+)-(\d{8}-\d{6})$`)

// backupOf reads the device and the date from the folder of a backup.
func backupOf(d *scan.Dir) (device string, when time.Time) {
	if m := archived.FindStringSubmatch(d.Name); m != nil {
		if t, err := time.ParseInLocation("20060102-150405", m[2], time.Local); err == nil {
			return m[1], t
		}
	}
	return d.Name, d.ModTime
}

// backups finds device backups that a newer one of the same device has
// replaced. macOS guards the folder: without Full Disk Access it is empty
// here and nothing is found.
func (in Input) backups() []Finding {
	parent := in.Scan.Lookup(in.home("Library/Application Support/MobileSync/Backup"))
	if parent == nil {
		return nil
	}
	newest := map[string]time.Time{}
	list := in.Scan.Children(parent)
	for _, d := range list {
		if device, when := backupOf(d); when.After(newest[device]) {
			newest[device] = when
		}
	}
	var out []Finding
	for _, d := range list {
		device, when := backupOf(d)
		if d.Size() < in.Min || !when.Before(newest[device]) {
			continue
		}
		out = append(out, made(Finding{
			ID: "backup:" + d.Name, Group: Yours, Kind: Backup,
			Title: "iPhone backup, " + when.Format("January 2006"),
			Why:   "a newer backup of the same device exists",
			About: "Remove it in Finder, so that macOS knows: select the device, then Manage Backups.",
			Entries: []Entry{{
				Name: d.Name, Path: d.Path(), Bytes: d.Size(), When: when,
			}},
		}))
	}
	return out
}
