//go:build darwin

// Package suggest looks at a finished scan and says what could go, and why.
//
// It works from what the scan already knows and never removes anything: a
// finding is a list of paths with a reason. Only Plan turns the ones the
// user marked into steps, and only the engine runs those.
package suggest

import (
	"sort"
	"time"
)

// DefaultMin is the size below which a finding is not worth a line.
const DefaultMin = 500_000_000

// Group is how sure space is, and who decides.
type Group int

const (
	Safe  Group = iota // comes back on its own: marked to start with
	Look               // the user decides: not marked
	Yours              // personal: only shown, never removed from here
)

// Kind is what a finding is made of. It decides which step removes it.
type Kind int

const (
	Cache Kind = iota
	Modules
	Installers
	File
	Backup
	Recipe
)

// Entry is one path of a finding.
type Entry struct {
	Name  string // short: a project, a file name
	Path  string
	Bytes int64
	When  time.Time // last opened or changed; zero when it says nothing
}

// Finding is one line of the Suggestions tab.
type Finding struct {
	ID       string // stable between runs: what "don't suggest again" remembers
	Group    Group
	Kind     Kind
	Title    string // "npm cache"
	Why      string // one line: what it is and why it can go
	About    string // a sentence or two for the current row
	Bytes    int64
	Entries  []Entry // largest first; empty for a recipe
	RecipeID string  // set for a recipe: it is opened, not marked
}

// Removable reports whether the finding can be marked and planned here.
func (f Finding) Removable() bool {
	return f.Group != Yours && f.Kind != Recipe && len(f.Entries) > 0
}

// Sum adds up the sizes of findings.
func Sum(list []Finding) int64 {
	var n int64
	for _, f := range list {
		n += f.Bytes
	}
	return n
}

// Sort puts findings in the order they are shown: by group, largest first.
func Sort(list []Finding) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		return a.Title < b.Title
	})
}

// made sorts the entries of a finding and adds them up.
func made(f Finding) Finding {
	sort.SliceStable(f.Entries, func(i, j int) bool {
		a, b := f.Entries[i], f.Entries[j]
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		return a.Name < b.Name
	})
	f.Bytes = 0
	for _, e := range f.Entries {
		f.Bytes += e.Bytes
	}
	return f
}
