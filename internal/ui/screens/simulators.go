//go:build darwin

package screens

import (
	"time"

	"github.com/romus/space/internal/recipes/simulators"
	"github.com/romus/space/pkg/recipe"
)

// simGroup is one runtime: its images, usually one, and the devices made
// for it. A group without an image holds the devices of a runtime that is
// no longer installed.
type simGroup struct {
	id      string // the runtime identifier
	name    string // "iOS 26.5"
	images  []recipe.Item
	devices []recipe.Item
}

// Simulators lets the user choose simulator runtimes and devices to remove.
// It has two views: every runtime, and the devices of one. Nothing is
// marked when it opens.
type Simulators struct {
	c  *Ctx
	rs *RecipeState

	groups []simGroup
	whole  map[string]bool // runtimes that go with all their devices, by identifier
	marks  map[string]bool // devices marked on their own, by simulators.Key

	cur, off   int
	open       int // the runtime whose devices are shown, or -1 for the list
	dcur, doff int

	toast toast
}

// NewSimulators opens the simulators recipe.
func NewSimulators(c *Ctx, rs *RecipeState) *Simulators {
	s := &Simulators{c: c, rs: rs, open: -1, whole: map[string]bool{}, marks: map[string]bool{}}
	at := map[string]int{}
	for _, it := range rs.Items {
		i, ok := at[it.Group]
		if !ok {
			i = len(s.groups)
			at[it.Group] = i
			s.groups = append(s.groups, simGroup{id: it.Group, name: it.Meta[simulators.MetaName]})
		}
		if it.Meta[simulators.MetaKind] == simulators.KindRuntime {
			s.groups[i].images = append(s.groups[i].images, it)
		} else {
			s.groups[i].devices = append(s.groups[i].devices, it)
		}
	}
	return s
}

func (s *Simulators) Title() string { return "simulators" }
func (s *Simulators) Typing() bool  { return false }

// sandboxed reports a run that leaves the runtimes of the Mac alone.
func (s *Simulators) sandboxed() bool {
	r, ok := s.rs.R.(interface{ Sandboxed() bool })
	return ok && r.Sandboxed()
}

// locked says why a runtime cannot go, or "".
func (g simGroup) locked() string {
	for _, im := range g.images {
		if im.Locked != "" {
			return im.Locked
		}
	}
	return ""
}

// image is the size of a runtime's images.
func (g simGroup) image() int64 { return recipe.Sum(g.images) }

// items is everything of the runtime: its images, then its devices.
func (g simGroup) items() []recipe.Item {
	return append(append([]recipe.Item(nil), g.images...), g.devices...)
}

// lastUsed is when the runtime or one of its devices was last started.
func (g simGroup) lastUsed() time.Time { return simulators.LastUsed(g.id, g.items()) }

// taken returns the devices of a group that go: all of them with the
// runtime, else the ones marked by hand.
func (s *Simulators) taken(g simGroup) []recipe.Item {
	var out []recipe.Item
	for _, d := range g.devices {
		if s.whole[g.id] || s.marks[simulators.Key(d)] {
			out = append(out, d)
		}
	}
	return out
}

// selection is what a plan takes, in the order of the screen.
func (s *Simulators) selection() []recipe.Item {
	var sel []recipe.Item
	for _, g := range s.groups {
		if s.whole[g.id] {
			sel = append(sel, g.images...)
		}
		sel = append(sel, s.taken(g)...)
	}
	return sel
}

// totals counts what is marked and what it gives back. In a sandboxed run a
// runtime stays, so its image is not counted.
func (s *Simulators) totals() (runtimes, devices int, bytes int64) {
	for _, g := range s.groups {
		taken := s.taken(g)
		devices += len(taken)
		bytes += recipe.Sum(taken)
		if s.whole[g.id] {
			runtimes += len(g.images)
			if !s.sandboxed() {
				bytes += g.image()
			}
		}
	}
	return runtimes, devices, bytes
}

// clear unmarks everything of one group.
func (s *Simulators) clear(g simGroup) {
	delete(s.whole, g.id)
	for _, d := range g.devices {
		delete(s.marks, simulators.Key(d))
	}
}

// markDevices marks every device of a group that is free to go and reports
// how many stay because they are running.
func (s *Simulators) markDevices(g simGroup) (stay int) {
	for _, d := range g.devices {
		if d.Locked != "" {
			stay++
			continue
		}
		s.marks[simulators.Key(d)] = true
	}
	return stay
}
