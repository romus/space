//go:build darwin

package watch

import (
	"os/exec"

	"github.com/romus/space/internal/config"
	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/internal/suggest"
)

// Report is what a check found.
type Report struct {
	Bytes  int64
	Caches []suggest.Finding
	Enough bool // at or over the limit: worth a notification
}

// Check measures the caches space can vouch for and nothing else. That takes
// seconds, and macOS has no reason to ask whether space may see Documents.
// What the user hid on the Suggestions tab does not count.
func Check(home string, st *config.State, s Settings) Report {
	return check(home, st, s.bytes(), suggest.DefaultMin)
}

func check(home string, st *config.State, limit, least int64) Report {
	var r Report
	for _, f := range suggest.SafeCaches(home, least, scan.SizeOf) {
		if st.IsSuggested(f.ID) {
			r.Caches = append(r.Caches, f)
			r.Bytes += f.Bytes
		}
	}
	suggest.Sort(r.Caches)
	r.Enough = len(r.Caches) > 0 && r.Bytes >= limit
	return r
}

// Headline is the number: "9.8 GB is safe to clear".
func (r Report) Headline() string { return humanize.Bytes(r.Bytes) + " is safe to clear" }

// Details name the caches and say what to do next.
func (r Report) Details() string {
	names := make([]string, len(r.Caches))
	for i, f := range r.Caches {
		names[i] = f.Title
	}
	return suggest.Few(names, 3) + ". Run space to look: nothing is removed until you do."
}

// notifyScript takes the texts as arguments, so nothing in them is code.
var notifyScript = []string{
	"-e", "on run argv",
	"-e", "display notification (item 1 of argv) with title (item 2 of argv) subtitle (item 3 of argv)",
	"-e", "end run",
}

// Notify shows the report as a macOS notification. It comes from the
// system's script runner, so it has no buttons and not the icon of space:
// macOS gives those to signed applications only.
func Notify(r Report) error {
	args := append(append([]string{}, notifyScript...), r.Details(), "space", r.Headline())
	return exec.Command("/usr/bin/osascript", args...).Run()
}
