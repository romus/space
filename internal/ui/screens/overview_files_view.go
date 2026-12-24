//go:build darwin

package screens

import (
	"fmt"
	"image/color"
	"path/filepath"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/ui/kit"
)

func (o *Overview) filesView() (body, bottom []string) {
	c, t := o.c, o.c.Theme
	w := c.W

	viaW := 24
	if w < 100 {
		viaW = 0
	}
	fileW := max(16, w-(2+2+11+15)-viaW-3)

	faint := t.S(t.Faint)
	head := []kit.Span{
		kit.Cell(faint, "", 4), kit.Cell(faint, "FILE", fileW),
		kit.CellR(faint, "ON DISK", 11), kit.CellR(faint, "LAST OPENED", 15),
	}
	if viaW > 0 {
		head = append(head, kit.Cell(faint, "", 3), kit.Cell(faint, "REMOVED VIA", viaW))
	}
	body = append(body, kit.Row(w, t.Base(), head, nil))

	visible := max(1, (c.H-9)/2)
	o.foff = kit.Window(o.fcur, o.foff, len(o.files), visible)
	now := c.Now()

	for i := o.foff; i < len(o.files) && i < o.foff+visible; i++ {
		f := o.files[i]
		path := f.Path()
		cl := o.cls.Path(path)
		cur := i == o.fcur
		st := func(fg color.Color) lipgloss.Style {
			if cur {
				return t.Sel(fg)
			}
			return t.S(fg)
		}
		name := t.Text
		if cur {
			name = t.Strong
		}
		kc := kindColor(c, cl.Kind)
		mark := ""
		if _, ok := o.marks[path]; ok {
			mark = "✓"
		}
		label := f.Name
		if f.Bundle && f.Count > 0 {
			label = fmt.Sprintf("%s · %s", f.Name, humanize.Plural(int(f.Count), "file"))
		}
		first := []kit.Span{
			kit.Cell(st(t.Strong), mark, 2),
			kit.Cell(st(glyphColor(c, cl)), cl.Glyph(), 2),
			kit.Cell(st(name), label, fileW),
			kit.CellR(st(name), humanize.Bytes(f.Size), 11),
			kit.CellR(st(t.Muted), humanize.Ago(f.Atime, now), 15),
		}
		if viaW > 0 {
			first = append(first, kit.Cell(st(t.Text), "", 3), kit.Cell(st(kc), cl.How, viaW))
		}
		second := []kit.Span{
			kit.Cell(st(t.Faint), "", 4),
			kit.Sp(st(t.Faint), kit.FitLeft(c.Tilde(filepath.Dir(path)), fileW)),
		}
		body = append(body, kit.Row(w, st(t.Text), first, nil), kit.Row(w, st(t.Text), second, nil))
	}
	if len(o.files) == 0 {
		msg := "No files this large yet — still scanning"
		if o.prog.Done {
			msg = "No files match these filters. Press f to change them."
		}
		body = append(body, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{kit.Sp(t.S(t.Muted), "  "+msg)}, nil))
	}

	bottom = append(bottom, kit.Rule(t, w))
	if line, ok := o.toastLine(); ok {
		bottom = append(bottom, line)
	} else if o.fcur < len(o.files) {
		f := o.files[o.fcur]
		cl := o.cls.Path(f.Path())
		muted := t.S(t.Muted)
		switch {
		case !f.Bundle && f.Length > f.Size+f.Size/5 && f.Length-f.Size > 100e6:
			bottom = append(bottom, kit.Row(w, t.Base(), []kit.Span{
				kit.Cell(t.S(kindColor(c, cl.Kind)), "◆", 3),
				kit.Sp(muted, fmt.Sprintf("File size %s, %s on disk — it’s a sparse file. We always count space ",
					humanize.Bytes(f.Length), humanize.Bytes(f.Size))),
				kit.Sp(t.S(t.Text), "on disk"), kit.Sp(muted, "."),
			}, nil))
		default:
			glyph := cl.Glyph()
			if glyph == "" {
				glyph = "·"
			}
			advice := cl.Advice()
			if rs := o.state(cl.RecipeID); rs != nil {
				advice = rs.R.Info().Advice
			}
			bottom = append(bottom, kit.Row(w, t.Base(), []kit.Span{
				kit.Cell(t.S(glyphColor(c, cl)), glyph, 3), kit.Sp(muted, advice),
			}, nil))
		}
	} else {
		bottom = append(bottom, kit.Blank(t, w))
	}

	sorts := []string{"size", "least recently opened", "name"}
	hints := []kit.Hint{{"␣", "mark"}, {"o", "reveal in Finder"}, {"f", "filters"}, {"s", "sort: " + sorts[o.fsrt]}}
	if o.ffocus >= 0 {
		hints = []kit.Hint{{"←→", "filter"}, {"↑↓", "change"}, {"esc", "done"}}
	}
	sum, key, action := o.markSummary(" to Trash")
	bottom = append(bottom, kit.Blank(t, w), kit.Footer(t, w, hints, sum, key, action))
	return body, bottom
}
