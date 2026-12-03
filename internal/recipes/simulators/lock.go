//go:build darwin

package simulators

import (
	"time"

	"github.com/romus/space/pkg/recipe"
)

// UnusedDays is how long a runtime may go without a simulator being started
// on it before the screen says so. It is a remark, never a selection.
const UnusedDays = 30

// lockRuntimes locks a runtime while one of its devices is running:
// deleting it would shut that simulator down in the middle of its work.
func lockRuntimes(items []recipe.Item) {
	busy := map[string]string{}
	for _, it := range items {
		if it.Meta[MetaKind] == KindDevice && it.Locked != "" && busy[it.Group] == "" {
			busy[it.Group] = it.Title + " is " + it.Locked
		}
	}
	for i, it := range items {
		if it.Meta[MetaKind] == KindRuntime && it.Locked == "" && busy[it.Group] != "" {
			items[i].Locked = busy[it.Group]
		}
	}
}

// LastUsed is when anything of a runtime was last started: its image or one
// of its devices. Zero: never, as far as simctl knows.
func LastUsed(group string, items []recipe.Item) time.Time {
	var last time.Time
	for _, it := range items {
		if it.Group == group && it.ModTime.After(last) {
			last = it.ModTime
		}
	}
	return last
}

// Unused reports whether a runtime was last started more than UnusedDays ago.
func Unused(group string, items []recipe.Item, now time.Time) bool {
	return LastUsed(group, items).Before(now.AddDate(0, 0, -UnusedDays))
}
