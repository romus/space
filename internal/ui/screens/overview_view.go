//go:build darwin

package screens

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/pkg/recipe"
)

// kindColor is the colour of a row's glyph and hint.
func kindColor(c *Ctx, k recipe.Kind) color.Color {
	t := c.Theme
	switch k {
	case recipe.Cache:
		return t.Safe
	case recipe.Special:
		return t.Recipe
	}
	return t.Text
}

// glyphColor is the colour of the mark in front of a row.
func glyphColor(c *Ctx, cl classify.Class) color.Color {
	if cl.Protected {
		return c.Theme.Muted
	}
	return kindColor(c, cl.Kind)
}

func (o *Overview) Lines() []string {
	c, t := o.c, o.c.Theme
	w := c.W
	if o.err != nil {
		top := []string{
			header(c, nil, nil), kit.Blank(t, w),
			kit.Row(w, t.Base(), []kit.Span{kit.Sp(t.S(t.Danger), "Cannot scan: "+o.err.Error())}, nil),
		}
		return kit.Frame(t, w, c.H, top, []string{kit.Footer(t, w, []kit.Hint{{"q", "quit"}}, nil, "", "")})
	}

	// A long path keeps its end: that is the folder you are looking at.
	gauge := diskGauge(c, o.vol)
	room := w - len("space  ") - 2
	for _, s := range gauge {
		room -= kit.Width(s.Text)
	}
	path := strings.TrimSuffix(c.Tilde(o.cwdPath()), "/") + "/"
	if kit.Width(path) > room {
		path = strings.TrimRight(kit.FitLeft(path, max(8, room)), " ")
	}
	crumb := []kit.Span{kit.Sp(t.S(t.Muted), path)}
	top := []string{header(c, crumb, gauge), kit.Blank(t, w)}

	badge := ""
	if n := len(o.visibleRecipes()); n > 0 {
		badge = fmt.Sprint(n)
	}
	tabs := []kit.Tab{{Label: "Folders"}, {Label: "Files"}, {Label: "Recipes", Badge: badge, Mark: true}, o.suggestTab()}
	line, rule := kit.Tabs(t, w, tabs, o.tab, o.tabStatus())
	top = append(top, line, rule)

	if o.help {
		return kit.Frame(t, w, c.H, append(top, o.helpLines()...),
			[]string{kit.Footer(t, w, []kit.Hint{{"any key", "close"}}, nil, "", "")})
	}

	var body, bottom []string
	switch o.tab {
	case TabFolders:
		body, bottom = o.foldersView()
	case TabFiles:
		body, bottom = o.filesView()
	case TabSuggest:
		body, bottom = o.suggestView()
	default:
		body, bottom = o.recipesView()
	}
	return kit.Frame(t, w, c.H, append(top, body...), bottom)
}

// tabStatus is the right side of the tab bar.
func (o *Overview) tabStatus() []kit.Span {
	c, t := o.c, o.c.Theme
	muted := t.S(t.Muted)
	if o.searching || o.search != "" {
		cursor := ""
		if o.searching {
			cursor = "▍"
		}
		return []kit.Span{kit.Sp(muted, "/"), kit.Sp(t.S(t.Strong), o.search+cursor)}
	}
	switch o.tab {
	case TabFiles:
		labels := []string{
			"≥ " + humanize.Bytes(sizeFilters[o.fsize]),
			"any age",
			classify.FileType(o.ftype).String(),
		}
		if d := ageFilters[o.fage]; d > 0 {
			labels[1] = fmt.Sprintf("%d+ days", d)
			if d >= 365 {
				labels[1] = "1+ year"
			}
		}
		var out []kit.Span
		for i, l := range labels {
			if i > 0 {
				out = append(out, kit.Sp(t.Base(), " "))
			}
			out = append(out, kit.Chip(t, l, o.ffocus == i)...)
		}
		return out
	case TabRecipes:
		var total int64
		for _, rs := range o.visibleRecipes() {
			total += rs.Reclaim()
		}
		if total == 0 {
			return nil
		}
		return []kit.Span{
			kit.Sp(muted, "up to "), kit.Sp(t.S(t.Strong), "≈ "+humanize.Bytes(total)), kit.Sp(muted, " reclaimable"),
		}
	}
	if o.tab == TabSuggest {
		return []kit.Span{kit.Sp(muted, o.sug.status(c.Now()))}
	}
	p := o.prog
	if !p.Done {
		return []kit.Span{
			kit.Sp(t.S(t.Strong), kit.Spinner(c.Frame)),
			kit.Sp(muted, fmt.Sprintf(" scanning · %s files · %.1f s", humanize.Short(p.Files), p.Elapsed.Seconds())),
		}
	}
	text := fmt.Sprintf("%s files · %.1f s · by size on disk ↓", humanize.Short(p.Files), p.Elapsed.Seconds())
	if o.sug.ready {
		text = o.sug.found(o.suggestMin())
	}
	if p.Unreadable > 0 {
		text = humanize.Plural(int(p.Unreadable), "folder") + " not readable · " + text
	}
	return []kit.Span{kit.Sp(muted, text)}
}

func (o *Overview) toastLine() (string, bool) {
	t := o.c.Theme
	if msg := o.toast.get(); msg != "" {
		return kit.Row(o.c.W, t.Base(), []kit.Span{kit.Sp(t.S(t.Strong), msg)}, nil), true
	}
	return "", false
}
