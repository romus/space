//go:build darwin

package screens

import (
	"fmt"
	"image/color"
	"path/filepath"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/agents"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/pkg/recipe"
)

func (o *Overview) foldersView() (body, bottom []string) {
	c, t := o.c, o.c.Theme
	w := c.W

	const barW = 30
	nameW := 26
	hintW := w - (2 + 2 + nameW + barW + 2 + 11 + 7) - 3
	if hintW < 14 {
		hintW = 0
		nameW = min(48, max(12, w-(2+2+barW+2+11+7)))
	}

	visible := max(1, c.H-9)
	o.off = kit.Window(o.cur, o.off, len(o.rows), visible)

	var maxSize int64
	for _, r := range o.rows {
		maxSize = max(maxSize, r.size)
	}
	total := o.cwd.Size()

	for i := o.off; i < len(o.rows) && i < o.off+visible; i++ {
		r := o.rows[i]
		cur := i == o.cur
		st := func(fg color.Color) lipgloss.Style {
			if cur {
				return t.Sel(fg)
			}
			return t.S(fg)
		}
		name, bar := t.Text, t.Bar
		if cur {
			name, bar = t.Strong, t.BarCur
		}
		kc := kindColor(c, r.class.Kind)
		mark := ""
		if _, ok := o.marks[r.path]; ok {
			mark = "✓"
		}
		label := r.name
		if r.dir != nil && !r.dir.Bundle {
			label += "/"
		}
		frac, pct := 0.0, ""
		if maxSize > 0 {
			frac = float64(r.size) / float64(maxSize)
		}
		if total > 0 {
			pct = fmt.Sprintf("%.0f%%", float64(r.size)/float64(total)*100)
		}
		spans := []kit.Span{
			kit.Cell(st(t.Strong), mark, 2),
			kit.Cell(st(glyphColor(c, r.class)), r.class.Glyph(), 2),
			kit.Cell(st(name), label, nameW),
			kit.Cell(st(bar), kit.Bar(frac, barW), barW+2),
			kit.CellR(st(name), humanize.Bytes(r.size), 11),
			kit.CellR(st(t.Muted), pct, 7),
		}
		if hintW > 0 {
			spans = append(spans, kit.Cell(st(t.Text), "", 3), kit.Cell(st(kc), o.hint(r), hintW))
		}
		body = append(body, kit.Row(w, st(t.Text), spans, nil))
	}
	if len(o.rows) == 0 {
		msg := "Reading…"
		switch {
		case o.search != "":
			msg = "Nothing matches “" + o.search + "”"
		case o.prog.Done:
			msg = "This folder is empty"
		}
		body = append(body, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{kit.Sp(t.S(t.Muted), "  "+msg)}, nil))
	}

	// Detail of the current row.
	bottom = append(bottom, kit.Rule(t, w))
	if o.cur < len(o.rows) {
		r := o.rows[o.cur]
		glyph := r.class.Glyph()
		if glyph == "" {
			glyph = "·"
		}
		what := r.class.Label()
		advice := r.class.Advice()
		if rs := o.state(r.class.RecipeID); rs != nil {
			info := rs.R.Info()
			what, advice = info.Name, info.Advice
		}
		desc := fmt.Sprintf("%s · %s on disk", what, humanize.Bytes(r.size))
		if r.dir != nil && r.files > 0 {
			desc += " · " + humanize.Plural(int(r.files), "file")
		}
		second := kit.Sp(t.S(t.Muted), "   "+advice)
		if msg := o.toast.get(); msg != "" {
			// A note takes the place of the advice; the path stays put.
			second = kit.Sp(t.S(t.Strong), "   "+msg)
		}
		bottom = append(bottom,
			kit.Row(w, t.Base(), []kit.Span{
				kit.Cell(t.S(glyphColor(c, r.class)), glyph, 3),
				kit.Sp(t.S(t.Strong), c.Tilde(r.path)),
				kit.Sp(t.S(t.Muted), "  "+desc),
			}, nil),
			kit.Row(w, t.Base(), []kit.Span{second}, nil))
	} else if line, ok := o.toastLine(); ok {
		bottom = append(bottom, line, kit.Blank(t, w))
	} else {
		bottom = append(bottom, kit.Blank(t, w), kit.Blank(t, w))
	}

	hints := []kit.Hint{{"↑↓", "move"}, {"→", "open"}, {"␣", "mark"}}
	if len(o.recipes) > 0 {
		hints = append(hints, kit.Hint{Key: "r", Label: "recipe"})
	}
	hints = append(hints, kit.Hint{Key: "tab", Label: "view"}, kit.Hint{Key: "/", Label: "search"}, kit.Hint{Key: "?", Label: "more"})
	sum, key, action := o.markSummary("")
	bottom = append(bottom, kit.Blank(t, w), kit.Footer(t, w, hints, sum, key, action))
	return body, bottom
}

// hint is the text in the last column of a folder row.
func (o *Overview) hint(r frow) string {
	if r.class.Hint != "" {
		if rs := o.state(r.class.RecipeID); rs != nil && rs.Loaded && rs.Err == nil {
			if n := sessions(rs.Items); n > 0 {
				return fmt.Sprintf("%s · %s", r.class.Hint, humanize.Plural(n, "session"))
			}
		}
		return r.class.Hint
	}
	if r.dir == nil {
		return ""
	}
	switch {
	case r.dir.Unreadable:
		return "not readable"
	case r.dir.Dataless:
		return "in iCloud, not downloaded"
	case r.dir.Bundle:
		return "bundle"
	}
	if !o.prog.Done {
		return ""
	}
	if h, ok := o.nm[r.dir]; ok {
		return h
	}
	h := ""
	if n, size := o.sc.NodeModules(r.dir); n > 0 && r.dir.Name != "node_modules" {
		h = fmt.Sprintf("node_modules × %d · %s", n, humanize.Bytes(size))
	} else if r.dir.OldFiles > 0 && filepath.Dir(r.path) == o.c.Home() {
		h = fmt.Sprintf("%s untouched for 1+ year", humanize.Plural(int(r.dir.OldFiles), "file"))
	}
	o.nm[r.dir] = h
	return h
}

func sessions(items []recipe.Item) int {
	n := 0
	for _, it := range items {
		if it.Kind == recipe.Special && it.Group != "" && !agents.IsExtra(it.Group) && it.Meta != nil {
			if _, isAgent := it.Meta["with"]; isAgent {
				n++
			}
		}
	}
	return n
}
