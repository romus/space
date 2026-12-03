//go:build darwin

package screens

import (
	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/simulators"
)

func (s *Simulators) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	if s.open >= 0 {
		return s, s.deviceKey(keyOf(key))
	}
	return s, s.listKey(keyOf(key))
}

// listKey handles the keys of the list of runtimes.
func (s *Simulators) listKey(k string) tea.Cmd {
	if move(&s.cur, k, len(s.groups), max(1, s.c.H-10)) {
		return nil
	}
	switch k {
	case "esc", "left", "h", "q", "backspace":
		return pop()
	case "space":
		if s.cur < len(s.groups) {
			s.toggleGroup(s.groups[s.cur])
			s.cur = min(s.cur+1, len(s.groups)-1)
		}
	case "right", "l":
		if s.cur < len(s.groups) {
			s.open, s.dcur, s.doff = s.cur, 0, 0
		}
	case "n":
		for _, g := range s.groups {
			s.clear(g)
		}
	case "enter":
		return s.plan()
	}
	return nil
}

// toggleGroup marks a runtime with all its devices, or takes the mark back.
// Where there is no image to remove, the devices alone are marked.
func (s *Simulators) toggleGroup(g simGroup) {
	if why := g.locked(); why != "" {
		s.toast.set(g.name + " stays: " + why + ". → lists its devices")
		return
	}
	if len(g.images) > 0 {
		on := !s.whole[g.id]
		s.clear(g)
		if on {
			s.whole[g.id] = true
		}
		return
	}
	if len(s.taken(g)) > 0 {
		s.clear(g)
		return
	}
	if stay := s.markDevices(g); stay > 0 {
		s.toast.set(humanize.Plural(stay, "device") + " of " + g.name + " stay: running")
	}
}

// deviceKey handles the keys of the devices of one runtime.
func (s *Simulators) deviceKey(k string) tea.Cmd {
	g := s.groups[s.open]
	if move(&s.dcur, k, len(g.devices), max(1, s.c.H-10)) {
		return nil
	}
	switch k {
	case "esc", "left", "h", "q", "backspace":
		s.open = -1
	case "space":
		if s.dcur < len(g.devices) && s.free(g) {
			s.toggleDevice(g, s.dcur)
			s.dcur = min(s.dcur+1, len(g.devices)-1)
		}
	case "a":
		if s.free(g) {
			if stay := s.markDevices(g); stay > 0 {
				s.toast.set(humanize.Plural(stay, "device") + " stay: running")
			}
		}
	case "n":
		if s.free(g) {
			s.clear(g)
		}
	case "enter":
		return s.plan()
	}
	return nil
}

// free reports whether the devices of a group can be marked one by one.
// With the runtime they all go, and it says so.
func (s *Simulators) free(g simGroup) bool {
	if s.whole[g.id] {
		s.toast.set("They go with the runtime — unmark " + g.name + " on the list first")
		return false
	}
	return true
}

func (s *Simulators) toggleDevice(g simGroup, i int) {
	d := g.devices[i]
	if d.Locked != "" {
		s.toast.set(d.Title + " stays: " + d.Locked)
		return
	}
	key := simulators.Key(d)
	if s.marks[key] {
		delete(s.marks, key)
		return
	}
	s.marks[key] = true
}
