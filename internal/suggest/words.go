//go:build darwin

package suggest

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/romus/space/internal/humanize"
)

// idle is how long ago t was, in the largest unit that fits: "12 days",
// "8 months", "2 years".
func idle(t, now time.Time) string {
	days := humanize.Days(t, now)
	switch {
	case days < 60:
		return humanize.Plural(days, "day")
	case days < 365:
		return fmt.Sprintf("%d months", days/30)
	}
	return humanize.Plural(days/365, "year")
}

// short is a path for the narrow column of reasons: whole when it leaves room
// for the reason, else its last part. The line under the list has it whole.
func short(path, home string) string {
	const room = 30
	if tilde := humanize.Tilde(path, home); len(tilde) <= room {
		return tilde
	}
	return filepath.Base(path)
}
