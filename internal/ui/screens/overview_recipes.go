//go:build darwin

package screens

import (
	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/recipes/agents"
	"github.com/romus/space/internal/recipes/docker"
	"github.com/romus/space/internal/recipes/git"
	"github.com/romus/space/internal/recipes/podman"
	"github.com/romus/space/internal/recipes/simulators"
)

// visibleRecipes are the recipes shown on the Recipes tab.
func (o *Overview) visibleRecipes() []*RecipeState {
	var out []*RecipeState
	for _, rs := range o.recipes {
		if o.showHidden || !o.c.State.IsHidden(rs.R.ID()) {
			out = append(out, rs)
		}
	}
	return out
}

func (o *Overview) hiddenCount() int {
	n := 0
	for _, rs := range o.recipes {
		if o.c.State.IsHidden(rs.R.ID()) {
			n++
		}
	}
	return n
}

func (o *Overview) recipesKey(k string) (Screen, tea.Cmd) {
	list := o.visibleRecipes()
	if move(&o.rcur, k, len(list), 3) {
		o.info = false
		return o, nil
	}
	if o.rcur >= len(list) {
		if k == "X" || k == "shift+x" {
			o.showHidden = !o.showHidden
		}
		return o, nil
	}
	rs := list[o.rcur]
	switch k {
	case "right", "l", "enter", "r":
		return o, o.openRecipe(rs.R.ID())
	case "i":
		o.info = !o.info
	case "x":
		hidden := o.c.State.IsHidden(rs.R.ID())
		o.c.State.SetHidden(rs.R.ID(), !hidden)
		_ = o.c.State.Save()
		o.rcur = min(o.rcur, max(0, len(o.visibleRecipes())-1))
	case "X", "shift+x":
		o.showHidden = !o.showHidden
	}
	return o, nil
}

// openRecipe opens the screen of a recipe.
func (o *Overview) openRecipe(id string) tea.Cmd {
	rs := o.state(id)
	if rs == nil {
		return nil
	}
	if !rs.Loaded {
		o.toast.set("Still looking inside " + rs.R.Info().Name + "…")
		return nil
	}
	if rs.Err != nil {
		o.toast.set(rs.R.Info().Name + ": " + rs.Err.Error())
		return nil
	}
	switch id {
	case podman.ID:
		return push(NewPodman(o.c, rs))
	case docker.ID:
		return push(NewDocker(o.c, rs))
	case git.ID:
		return push(NewGit(o.c, rs))
	case simulators.ID:
		return push(NewSimulators(o.c, rs))
	case agents.ClaudeID, agents.CodexID:
		var list []*RecipeState
		for _, s := range o.recipes {
			if _, ok := s.R.(agents.Source); ok && s.Loaded && s.Err == nil {
				list = append(list, s)
			}
		}
		return push(NewAgents(o.c, list, id))
	}
	o.toast.set("No screen for this recipe yet")
	return nil
}
