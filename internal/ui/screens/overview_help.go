//go:build darwin

package screens

import (
	"strings"

	"github.com/romus/space/internal/ui/kit"
)

// helpGroup is one block of keys.
type helpGroup struct {
	title string
	keys  [][2]string
}

func (o *Overview) helpGroups() []helpGroup {
	return []helpGroup{
		{"Moving", [][2]string{
			{"↑ ↓  j k", "move"}, {"→  l", "open folder"}, {"←  h", "parent folder"}, {"pgup pgdn  g G", "jump"},
			{"tab  1 2 3 4", "Folders · Files · Recipes · Suggestions"}, {"/", "search, esc clears"},
		}},
		{"Removing", [][2]string{
			{"space", "mark a row"}, {"u  esc", "clear marks"}, {"enter", "plan for marked rows"},
			{"d", "plan: move to the Trash"}, {"D", "plan: delete forever"}, {"r", "open the recipe of a ◆ row"},
		}},
		{"Suggestions", [][2]string{
			{"→", "why it is suggested, and every path"}, {"x", "don’t suggest it again"}, {"h", "show what is hidden"},
		}},
		{"Other", [][2]string{
			{"o", "reveal in Finder"}, {"f  s", "filters and sort on Files"},
			{"t", "theme: system → light → dark (now " + string(o.c.Mode) + ")"}, {"q", "quit"},
		}},
		{"Marks", [][2]string{
			{"·", "plain files — go to the Trash"}, {"●", "cache — safe, will be rebuilt"},
			{"◆", "recipe — the order of commands matters"}, {"○", "protected — open it, remove inside"},
			{"○", "on Suggestions: yours, only shown"},
		}},
	}
}

// helpLines lists every key: in two columns when there is room, since one
// column is taller than most windows.
func (o *Overview) helpLines() []string {
	c, t := o.c, o.c.Theme
	groups := o.helpGroups()
	const twoColumns = 110
	if c.W < twoColumns {
		return append([]string{kit.Blank(t, c.W)}, o.helpColumn(c.W, groups)...)
	}
	lw := c.W / 2
	left := o.helpColumn(lw, groups[:3])
	right := o.helpColumn(c.W-lw, groups[3:])
	lines := []string{kit.Blank(t, c.W)}
	for i := range max(len(left), len(right)) {
		l, r := kit.Blank(t, lw), kit.Blank(t, c.W-lw)
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines = append(lines, l+r)
	}
	return append(lines, kit.Row(c.W, t.Base(), []kit.Span{
		kit.Sp(t.S(t.Muted), "  Nothing runs without a plan. The plan is exactly what will run; c copies it as a shell script."),
	}, nil))
}

func (o *Overview) helpColumn(w int, groups []helpGroup) []string {
	t := o.c.Theme
	var lines []string
	for _, g := range groups {
		lines = append(lines, kit.Row(w, t.Base(), []kit.Span{kit.Sp(t.S(t.Faint), "  "+strings.ToUpper(g.title))}, nil))
		for _, k := range g.keys {
			lines = append(lines, kit.Row(w, t.Base(), []kit.Span{
				kit.Cell(t.Base(), "", 4), kit.Cell(t.S(t.Text), k[0], 16), kit.Sp(t.S(t.Muted), k[1]),
			}, nil))
		}
		lines = append(lines, kit.Blank(t, w))
	}
	return lines
}
