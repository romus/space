//go:build darwin

package screens

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/ui/kit"
)

func (o *Overview) recipesView() (body, bottom []string) {
	c, t := o.c, o.c.Theme
	w := c.W
	list := o.visibleRecipes()
	o.rcur = min(o.rcur, max(0, len(list)-1))

	nameW := 30
	foundW := max(10, w-(2+nameW+12+12))
	faint := t.S(t.Faint)
	body = append(body, kit.Row(w, t.Base(), []kit.Span{
		kit.Cell(faint, "", 2), kit.Cell(faint, "RECIPE", nameW), kit.Cell(faint, "FOUND", foundW),
		kit.CellR(faint, "RECLAIM ≈", 12), kit.CellR(faint, "SOURCE", 12),
	}, nil))

	for i, rs := range list {
		info := rs.R.Info()
		cur := i == o.rcur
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
		found, gain := "looking…", ""
		switch {
		case rs.Err != nil:
			found = rs.Err.Error()
		case rs.Loaded:
			found = rs.R.Summary(rs.Items)
			if n := rs.Reclaim(); n > 0 {
				gain = humanize.Bytes(n)
			} else {
				gain = "—"
			}
		}
		source := info.Source
		if c.State.IsHidden(rs.R.ID()) {
			source = "hidden"
		}
		body = append(body,
			kit.Row(w, st(t.Text), []kit.Span{
				kit.Cell(st(t.Recipe), "◆", 2), kit.Cell(st(name), info.Name, nameW),
				kit.Cell(st(t.Found), found, foundW),
				kit.CellR(st(name), gain, 12), kit.CellR(st(t.Faint), source, 12),
			}, nil),
			kit.Row(w, st(t.Text), []kit.Span{
				kit.Cell(st(t.Faint), "", 2), kit.Cell(st(t.Faint), c.Tilde(info.Path), nameW),
			}, nil),
			kit.Blank(t, w))
	}
	if len(list) == 0 {
		body = append(body, kit.Blank(t, w), kit.Row(w, t.Base(), []kit.Span{
			kit.Sp(t.S(t.Muted), "  Nothing here needs a recipe: no Docker Desktop, no Podman machine, no simulators, no Git repositories, no Claude Code or Codex sessions."),
		}, nil))
	}

	bottom = append(bottom, kit.Rule(t, w))
	muted := t.S(t.Muted)
	switch {
	case o.toast.get() != "":
		line, _ := o.toastLine()
		bottom = append(bottom, line, kit.Blank(t, w))
	case o.info && o.rcur < len(list):
		lines := wrap(list[o.rcur].R.Info().About, w-3)
		for i, l := range lines {
			glyph := ""
			if i == 0 {
				glyph = "◆"
			}
			bottom = append(bottom, kit.Row(w, t.Base(), []kit.Span{kit.Cell(t.S(t.Recipe), glyph, 3), kit.Sp(muted, l)}, nil))
		}
	default:
		bottom = append(bottom,
			kit.Row(w, t.Base(), []kit.Span{
				kit.Cell(t.S(t.Recipe), "◆", 3), kit.Sp(muted, "A "), kit.Sp(t.S(t.Strong), "recipe"),
				kit.Sp(muted, " handles what you can’t just delete. It knows the right order of commands and shows it before running."),
			}, nil),
			kit.Row(w, t.Base(), []kit.Span{
				kit.Sp(muted, "   Add your own: "), kit.Sp(t.S(t.Text), c.Tilde(c.Paths.RecipeDir())+"/*.toml"),
				kit.Sp(muted, " or a "), kit.Sp(t.S(t.Text), "space-recipe-*"), kit.Sp(muted, " binary on PATH (coming later)."),
			}, nil))
	}

	hints := []kit.Hint{{"→", "open"}, {"i", "what it does"}, {"x", "hide"}}
	if n := o.hiddenCount(); n > 0 {
		label := fmt.Sprintf("show %d hidden", n)
		if o.showHidden {
			label = "hide them again"
		}
		hints = append(hints, kit.Hint{Key: "X", Label: label})
	}
	key, action := "", ""
	if o.rcur < len(list) {
		key, action = "→", list[o.rcur].R.Info().Name
	}
	bottom = append(bottom, kit.Blank(t, w), kit.Footer(t, w, hints, nil, key, action))
	return body, bottom
}
