//go:build darwin

package screens

import (
	"image/color"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/suggest"
	"github.com/romus/space/internal/ui/kit"
)

// why explains one finding: the reason in full and every path it is made of.
type why struct {
	c        *Ctx
	f        suggest.Finding
	cur, off int
}

func newWhy(c *Ctx, f suggest.Finding) *why { return &why{c: c, f: f} }

func (y *why) Title() string { return "suggestions — why" }
func (y *why) Typing() bool  { return false }

func (y *why) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return y, nil
	}
	k := keyOf(key)
	if move(&y.cur, k, len(y.f.Entries), max(1, y.c.H-14)) {
		return y, nil
	}
	switch k {
	case "esc", "left", "h", "q", "enter":
		return y, pop()
	case "o":
		if y.cur < len(y.f.Entries) {
			return y, reveal(y.f.Entries[y.cur].Path)
		}
	}
	return y, nil
}

// when names the date an entry carries, or "" when it carries none.
func (y *why) when() string {
	switch y.f.Kind {
	case suggest.Modules:
		return "LAST CHANGED"
	case suggest.Installers, suggest.File:
		return "LAST OPENED"
	case suggest.Backup:
		return "MADE"
	}
	return ""
}

func (y *why) Lines() []string {
	c, t := y.c, y.c.Theme
	w := c.W
	muted, faint := t.S(t.Muted), t.S(t.Faint)

	top := []string{
		header(c, []kit.Span{kit.Sp(muted, "Suggestions › "), kit.Sp(t.S(t.Strong), y.f.Title)}, nil),
		kit.Blank(t, w),
		kit.Row(w, t.Base(), []kit.Span{
			kit.Sp(t.S(t.Strong).Bold(true), humanize.Bytes(y.f.Bytes)), kit.Sp(muted, "  "+y.f.Why),
		}, nil),
	}
	for _, line := range wrap(y.f.About, w) {
		top = append(top, kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, line)}, nil))
	}

	const sizeW, whenW, gap = 11, 15, 3
	when := y.when()
	dateW := 0
	if when != "" {
		dateW = whenW
	}
	pathW := max(10, w-1-sizeW-dateW-gap)
	top = append(top, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{
		kit.Cell(faint, " PATH", pathW+1), kit.CellR(faint, "ON DISK", sizeW), kit.CellR(faint, when, dateW),
	}, nil))

	bottom := []string{kit.Rule(t, w), kit.Footer(t, w,
		[]kit.Hint{{Key: "↑↓", Label: "move"}, {Key: "o", Label: "open in Finder"}, {Key: "esc", Label: "back"}}, nil, "", "")}
	visible := max(1, c.H-len(top)-len(bottom))
	y.off = kit.Window(y.cur, y.off, len(y.f.Entries), visible)
	for i := y.off; i < len(y.f.Entries) && i < y.off+visible; i++ {
		e := y.f.Entries[i]
		st := func(fg color.Color) lipgloss.Style {
			if i == y.cur {
				return t.Sel(fg)
			}
			return t.S(fg)
		}
		date := ""
		if when != "" {
			date = humanize.Ago(e.When, c.Now())
		}
		top = append(top, kit.Row(w, st(t.Text), []kit.Span{
			kit.Sp(st(t.Text), " "), kit.Sp(st(t.Text), kit.FitLeft(c.Tilde(e.Path), pathW)),
			kit.CellR(st(t.Text), humanize.Bytes(e.Bytes), sizeW), kit.CellR(st(t.Muted), date, dateW),
		}, nil))
	}
	return kit.Frame(t, w, c.H, top, bottom)
}
