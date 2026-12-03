//go:build darwin

package screens

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/simulators"
	"github.com/romus/space/internal/ui/kit"
)

// deviceLines draws the devices of one runtime, each with what it holds
// and when it last ran.
func (s *Simulators) deviceLines() []string {
	c, t := s.c, s.c.Theme
	w := c.W
	muted, faint := t.S(t.Muted), t.S(t.Faint)
	g := s.groups[s.open]

	about := "runtime not installed"
	if len(g.images) > 0 {
		about = "image " + humanize.Bytes(g.image()) + " · build " + g.images[0].Meta[simulators.MetaBuild]
	}
	top := []string{
		header(c, []kit.Span{
			kit.Sp(muted, "Recipes ›"), kit.Sp(t.S(t.Recipe), " ◆ Simulators"), kit.Sp(muted, " › "), kit.Sp(t.S(t.Strong), g.name),
		}, []kit.Span{kit.Sp(muted, about)}),
		kit.Blank(t, w),
	}
	const fixed = 4 + 10 + 11 + 3
	noteW := max(0, min(34, w-fixed-20))
	nameW := max(16, w-fixed-noteW)
	top = append(top, kit.Row(w, t.Base(), []kit.Span{
		kit.Cell(faint, "", 4), kit.Cell(faint, "DEVICE", nameW), kit.CellR(faint, "DATA", 10),
		kit.CellR(faint, "LAST USED", 11), kit.Cell(faint, "", 3), kit.Cell(faint, "NOTE", noteW),
	}, nil))

	s.dcur = min(s.dcur, max(0, len(g.devices)-1))
	visible := max(1, c.H-len(top)-5)
	s.doff = kit.Window(s.dcur, s.doff, len(g.devices), visible)
	for i := s.doff; i < len(g.devices) && i < s.doff+visible; i++ {
		top = append(top, s.deviceRow(g, i, nameW, noteW))
	}
	if len(g.devices) == 0 {
		top = append(top, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, "  No device was made for this runtime.")}, nil))
	}

	notes := [2]string{
		"Removing a device deletes the apps and data inside it. It can be created again, empty.",
		"The runtime stays unless it is marked on the list.",
	}
	if s.whole[g.id] {
		notes[1] = g.name + " is marked on the list: every device here goes with it."
	}
	hints := []kit.Hint{{"␣", "mark"}, {"a", "all"}, {"n", "none"}, {"esc", "all runtimes"}}
	return kit.Frame(t, w, c.H, top, s.bottom(notes, hints))
}

// deviceRow draws one device.
func (s *Simulators) deviceRow(g simGroup, i, nameW, noteW int) string {
	t := s.c.Theme
	d := g.devices[i]
	cur := i == s.dcur
	st := func(fg color.Color) lipgloss.Style {
		if cur {
			return t.Sel(fg)
		}
		return t.S(fg)
	}
	box, bc, nc := "[ ]", t.Muted, t.Text
	note, notec := "", t.Muted
	switch {
	case d.Locked != "":
		box, bc, nc = " ○ ", t.Faint, t.Muted
		note, notec = d.Locked, t.Safe
	case s.whole[g.id]:
		box, bc, note = "[✓]", t.Strong, "goes with the runtime"
	case s.marks[simulators.Key(d)]:
		box, bc = "[✓]", t.Strong
	}
	if cur && d.Locked == "" {
		nc = t.Strong
	}
	return kit.Row(s.c.W, st(t.Text), []kit.Span{
		kit.Cell(st(bc), box, 4), kit.Cell(st(nc), d.Title, nameW),
		kit.CellR(st(nc), humanize.Bytes(d.Bytes), 10),
		kit.CellR(st(t.Muted), age(d.ModTime, s.c.Now()), 11),
		kit.Cell(st(t.Text), "", 3), kit.Cell(st(notec), note, noteW),
	}, nil)
}
