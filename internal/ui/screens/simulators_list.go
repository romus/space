//go:build darwin

package screens

import (
	"fmt"
	"image/color"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/simulators"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/pkg/recipe"
)

func (s *Simulators) Lines() []string {
	if s.open >= 0 {
		return s.deviceLines()
	}
	return s.listLines()
}

// listLines draws every runtime: its image, its devices and when it last ran.
func (s *Simulators) listLines() []string {
	c, t := s.c, s.c.Theme
	w := c.W
	muted, faint := t.S(t.Muted), t.S(t.Faint)

	top := []string{
		header(c, []kit.Span{kit.Sp(muted, "Recipes ›"), kit.Sp(t.S(t.Recipe), " ◆ Simulators")},
			[]kit.Span{kit.Sp(muted, s.rs.R.Summary(s.rs.Items))}),
		kit.Blank(t, w),
	}
	const fixed = 4 + 11 + 10 + 11 + 10 + 11 + 3
	noteW := max(0, min(30, w-fixed-16))
	nameW := max(14, w-fixed-noteW)
	top = append(top, kit.Row(w, t.Base(), []kit.Span{
		kit.Cell(faint, "", 4), kit.Cell(faint, "RUNTIME", nameW), kit.Cell(faint, "BUILD", 11),
		kit.CellR(faint, "IMAGE", 10), kit.CellR(faint, "DEVICES", 11), kit.CellR(faint, "DATA", 10),
		kit.CellR(faint, "LAST USED", 11), kit.Cell(faint, "", 3), kit.Cell(faint, "NOTE", noteW),
	}, nil))

	visible := max(1, c.H-len(top)-5)
	s.off = kit.Window(s.cur, s.off, len(s.groups), visible)
	for i := s.off; i < len(s.groups) && i < s.off+visible; i++ {
		top = append(top, s.listRow(i, nameW, noteW))
	}
	if len(s.groups) == 0 {
		top = append(top, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, "  No simulator is installed.")}, nil))
	}

	notes := [2]string{
		"A runtime is the system image of one version. It goes with all its devices; Xcode can download it again.",
		"A device is one simulator with the apps and data in it. → lists them, to remove some and keep the runtime.",
	}
	if s.sandboxed() {
		notes[0] = "A sandboxed run: the devices are the sandbox's own, and a runtime is only asked what it would delete."
	}
	hints := []kit.Hint{{"␣", "runtime + devices"}, {"→", "its devices"}, {"n", "none"}, {"esc", "back"}}
	return kit.Frame(t, w, c.H, top, s.bottom(notes, hints))
}

// bottom is the lower part of both views: two lines of advice, or a toast,
// then what is marked and the keys.
func (s *Simulators) bottom(notes [2]string, hints []kit.Hint) []string {
	t, w := s.c.Theme, s.c.W
	muted := t.S(t.Muted)
	out := []string{kit.Rule(t, w)}
	if msg := s.toast.get(); msg != "" {
		out = append(out, kit.Row(w, t.Base(), []kit.Span{kit.Sp(t.S(t.Strong), msg)}, nil), kit.Blank(t, w))
	} else {
		out = append(out, kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, notes[0])}, nil),
			kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, notes[1])}, nil))
	}
	sum := []kit.Span{kit.Sp(muted, "nothing is marked")}
	if runtimes, devices, bytes := s.totals(); runtimes+devices > 0 {
		sum = []kit.Span{
			kit.Sp(muted, fmt.Sprintf("%s · %s · ", humanize.Plural(runtimes, "runtime"), humanize.Plural(devices, "device"))),
			kit.Sp(t.S(t.Strong), humanize.Bytes(bytes)),
		}
	}
	return append(out, kit.Blank(t, w), kit.Footer(t, w, hints, sum, "⏎", "plan"))
}

// listRow draws one runtime.
func (s *Simulators) listRow(i, nameW, noteW int) string {
	t := s.c.Theme
	g := s.groups[i]
	st := func(fg color.Color) lipgloss.Style {
		if i == s.cur {
			return t.Sel(fg)
		}
		return t.S(fg)
	}
	taken := len(s.taken(g))
	box, bc, nc := "[ ]", t.Muted, t.Text
	switch {
	case s.whole[g.id], len(g.images) == 0 && taken > 0 && taken == len(g.devices):
		box, bc = "[✓]", t.Strong
	case taken > 0:
		box, bc = "[–]", t.Strong
	case g.locked() != "":
		box, bc, nc = " ○ ", t.Faint, t.Muted
	}
	if i == s.cur && g.locked() == "" {
		nc = t.Strong
	}
	build, image := "—", "—"
	if len(g.images) > 0 {
		build, image = g.images[0].Meta[simulators.MetaBuild], humanize.Bytes(g.image())
	}
	devices, data := fmt.Sprint(len(g.devices)), "—"
	if taken > 0 && taken < len(g.devices) {
		devices = fmt.Sprintf("%d of %d", taken, len(g.devices))
	}
	if len(g.devices) > 0 {
		data = humanize.Bytes(recipe.Sum(g.devices))
	}
	note, notec := s.note(g)
	return kit.Row(s.c.W, st(t.Text), []kit.Span{
		kit.Cell(st(bc), box, 4), kit.Cell(st(nc), g.name, nameW), kit.Cell(st(t.Faint), build, 11),
		kit.CellR(st(nc), image, 10), kit.CellR(st(nc), devices, 11),
		kit.CellR(st(nc), data, 10),
		kit.CellR(st(t.Muted), age(g.lastUsed(), s.c.Now()), 11),
		kit.Cell(st(t.Text), "", 3), kit.Cell(st(notec), note, noteW),
	}, nil)
}

// note is the one thing worth knowing about a runtime.
func (s *Simulators) note(g simGroup) (string, color.Color) {
	t := s.c.Theme
	switch {
	case g.locked() != "":
		return g.locked(), t.Safe
	case len(g.images) == 0:
		return "runtime not installed", t.Muted
	case g.lastUsed().IsZero():
		return "never started", t.Muted
	case simulators.Unused(g.id, g.items(), s.c.Now()):
		return fmt.Sprintf("not started for %d days", simulators.UnusedDays), t.Muted
	}
	return "", t.Muted
}

// age is how long ago something was started, or a dash when it never was.
func age(at, now time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return humanize.Age(at, now)
}
