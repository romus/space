//go:build darwin

package screens

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/suggest"
	"github.com/romus/space/internal/ui/kit"
)

// suggestGroup is how a group is announced.
type suggestGroup struct{ title, note string }

var suggestGroups = map[suggest.Group]suggestGroup{
	suggest.Safe:  {"SAFE TO CLEAR", "rebuilt when needed · preselected"},
	suggest.Look:  {"WORTH A LOOK", "you decide · not marked"},
	suggest.Yours: {"YOURS", "only shown · open in Finder"},
}

func (o *Overview) suggestView() (body, bottom []string) {
	c, t := o.c, o.c.Theme
	w := c.W
	s := &o.sug

	// Headings take lines too, so the window scrolls over lines, not rows.
	var lines []string
	head, at := 0, 0 // the lines of the current row's heading and of the row
	for i, f := range s.list {
		first := i == 0 || s.list[i-1].Group != f.Group
		if first {
			if i > 0 {
				lines = append(lines, kit.Blank(t, w))
			}
			lines = append(lines, o.suggestHeading(f.Group))
		}
		if i == s.cur {
			head, at = len(lines), len(lines)
			if first {
				head--
			}
		}
		lines = append(lines, o.suggestRow(f, i == s.cur))
	}
	visible := max(1, c.H-9)
	s.off = kit.Window(head, s.off, len(lines), visible)
	s.off = kit.Window(at, s.off, len(lines), visible)
	body = lines[s.off:min(len(lines), s.off+visible)]
	if len(s.list) == 0 {
		body = []string{kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{
			kit.Sp(t.S(t.Muted), "  Everything found here is hidden. Press "), kit.Sp(t.S(t.Text), "h"),
			kit.Sp(t.S(t.Muted), " to see it."),
		}, nil)}
	}
	return body, o.suggestBottom()
}

func (o *Overview) suggestHeading(g suggest.Group) string {
	t := o.c.Theme
	fg := map[suggest.Group]color.Color{suggest.Safe: t.Safe, suggest.Look: t.Text, suggest.Yours: t.Muted}[g]
	var bytes int64
	for _, f := range o.sug.offered() {
		if f.Group == g {
			bytes += f.Bytes
		}
	}
	text := suggestGroups[g]
	return kit.Row(o.c.W, t.Base(), []kit.Span{
		kit.Sp(t.S(fg), " "+text.title), kit.Sp(t.S(t.Faint), "  "+text.note),
	}, []kit.Span{kit.Sp(t.S(t.Muted), humanize.Bytes(bytes)+" ")})
}

func (o *Overview) suggestRow(f suggest.Finding, cur bool) string {
	c, t := o.c, o.c.Theme
	w := c.W
	st := func(fg color.Color) lipgloss.Style {
		if cur {
			return t.Sel(fg)
		}
		return t.S(fg)
	}
	hidden := o.sug.hidden[f.ID]

	box, bc := "[ ]", t.Muted
	glyph, gc := "", t.Text
	name := t.Text
	why := f.Why
	switch {
	case f.Group == suggest.Yours:
		box, bc, name = " ○ ", t.Faint, t.Muted
	case f.Kind == suggest.Recipe:
		box, glyph, gc = "", "◆", t.Recipe
	case f.Kind == suggest.Cache:
		glyph, gc = "●", t.Safe
	}
	if o.sug.marks[f.ID] {
		box, bc = "[✓]", t.Strong
	}
	if hidden {
		box, name, why = "", t.Faint, "hidden · press x to suggest it again"
	}
	title := st(name)
	if cur {
		title = st(t.Strong).Bold(true)
	}

	const boxW, glyphW, sizeW, gap = 5, 2, 11, 3
	nameW := min(42, max(20, (w-boxW-glyphW-sizeW-gap)/2))
	return kit.Row(w, st(t.Text), []kit.Span{
		kit.Cell(st(bc), " "+box, boxW),
		kit.Cell(st(gc), glyph, glyphW),
		kit.Cell(title, f.Title, nameW),
		kit.CellR(st(name), humanize.Bytes(f.Bytes), sizeW),
		kit.Cell(st(t.Text), "", gap),
		kit.Cell(st(t.Muted), why, max(0, w-boxW-glyphW-nameW-sizeW-gap)),
	}, nil)
}

// suggestBottom says more about the current row, then the keys.
func (o *Overview) suggestBottom() []string {
	c, t := o.c, o.c.Theme
	w := c.W
	s := &o.sug
	muted, strong := t.S(t.Muted), t.S(t.Strong)
	bottom := []string{kit.Rule(t, w)}
	hints := []kit.Hint{}
	if s.cur < len(s.list) {
		f := s.list[s.cur]
		first := []kit.Span{kit.Sp(strong, f.Title)}
		if len(f.Entries) > 1 {
			var names []string
			for _, e := range f.Entries {
				names = append(names, e.Name)
			}
			first = append(first, kit.Sp(muted, " · "+suggest.Few(names, 3)))
		} else if len(f.Entries) == 1 {
			first = append(first, kit.Sp(muted, " · "+c.Tilde(f.Entries[0].Path)))
		}
		bottom = append(bottom, kit.Row(w, t.Base(), first, nil),
			kit.Row(w, t.Base(), []kit.Span{kit.Sp(muted, f.About)}, nil))

		switch {
		case f.Kind == suggest.Recipe:
			hints = append(hints, kit.Hint{Key: "→", Label: "open the recipe"})
		case f.Group == suggest.Yours:
			hints = append(hints, kit.Hint{Key: "o", Label: "open in Finder"}, kit.Hint{Key: "→", Label: "why"})
		default:
			hints = append(hints, kit.Hint{Key: "␣", Label: "mark"}, kit.Hint{Key: "→", Label: "why"})
		}
		if s.hidden[f.ID] {
			hints = append(hints, kit.Hint{Key: "x", Label: "suggest again"})
		} else {
			hints = append(hints, kit.Hint{Key: "x", Label: "don’t suggest again"})
		}
	} else {
		bottom = append(bottom, kit.Blank(t, w), kit.Blank(t, w))
	}
	if line, ok := o.toastLine(); ok {
		bottom[len(bottom)-1] = line // in place of the explanation
	}
	if len(s.hidden) > 0 {
		label := "hidden"
		if s.showHidden {
			label = "hide them again"
		}
		hints = append(hints, kit.Hint{Key: "h", Label: label})
	}

	var sum []kit.Span
	key, action := "", ""
	if sel := s.marked(); len(sel) > 0 {
		sum = []kit.Span{
			kit.Sp(muted, humanize.Count(int64(len(sel)))+" marked · "),
			kit.Sp(strong, humanize.Bytes(suggest.Sum(sel))),
		}
		key, action = "⏎", "plan"
	}
	return append(bottom, kit.Blank(t, w), kit.Footer(t, w, hints, sum, key, action))
}
