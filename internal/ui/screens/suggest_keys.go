//go:build darwin

package screens

import (
	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/engine"
	"github.com/romus/space/internal/suggest"
	"github.com/romus/space/pkg/recipe"
)

// confirmWord is what the user types before a suggested step that cannot be
// undone: these rows were picked by space, not by hand.
const confirmWord = "delete"

func (o *Overview) suggestKey(k string) (Screen, tea.Cmd) {
	s := &o.sug
	if move(&s.cur, k, len(s.list), max(1, o.c.H-10)) {
		return o, nil
	}
	if k == "h" {
		s.showHidden = !s.showHidden && len(s.hidden) > 0
		o.rebuildSuggest()
		return o, nil
	}
	if s.cur >= len(s.list) {
		return o, nil
	}
	f := s.list[s.cur]
	switch k {
	case "space":
		if f.Kind == suggest.Recipe {
			return o, o.openRecipe(f.RecipeID)
		}
		o.markFinding(f)
	case "right", "l":
		if f.Kind == suggest.Recipe {
			return o, o.openRecipe(f.RecipeID)
		}
		return o, push(newWhy(o.c, f))
	case "r":
		if f.Kind == suggest.Recipe {
			return o, o.openRecipe(f.RecipeID)
		}
	case "x":
		o.dontSuggest(f)
	case "o":
		if len(f.Entries) > 0 {
			return o, reveal(f.Entries[0].Path)
		}
	case "enter":
		if len(s.marks) == 0 && f.Kind == suggest.Recipe {
			return o, o.openRecipe(f.RecipeID)
		}
		return o, o.planFindings()
	}
	return o, nil
}

func (o *Overview) markFinding(f suggest.Finding) {
	s := &o.sug
	switch {
	case s.hidden[f.ID]:
		o.toast.set("Hidden — press x to suggest it again")
		return
	case !f.Removable():
		o.toast.set("This one is yours: space only shows it. Press o to see it in Finder")
		return
	case s.marks[f.ID]:
		delete(s.marks, f.ID)
	default:
		s.marks[f.ID] = true
	}
	s.cur = min(s.cur+1, len(s.list)-1)
}

// dontSuggest hides a finding for good, or brings a hidden one back. It is
// remembered at once: it changes what space says, not the disk.
func (o *Overview) dontSuggest(f suggest.Finding) {
	back := o.sug.hidden[f.ID]
	o.c.State.SetSuggested(f.ID, back)
	if err := o.c.State.Save(); err != nil {
		o.toast.set("Could not remember that: " + err.Error())
	} else if back {
		o.toast.set("Will be suggested again")
	} else {
		o.toast.set("Won’t be suggested again. Press h to see what is hidden")
	}
	o.rebuildSuggest()
}

// planFindings opens the plan for the marked findings.
func (o *Overview) planFindings() tea.Cmd {
	sel := o.sug.marked()
	if len(sel) == 0 {
		o.toast.set("Nothing is marked — press space on a row first")
		return nil
	}
	if o.onlyLooks() {
		return nil
	}
	root := o.c.Root
	build := func(opt recipe.Options) (recipe.Plan, error) { return suggest.Plan(sel, root, opt) }
	p, err := build(recipe.Options{})
	if err != nil {
		o.toast.set(err.Error())
		return nil
	}
	engine.Prepare(&p)
	return push(NewPlan(o.c, PlanSpec{Plan: p, Crumbs: []string{"Suggestions"}, Rebuild: build, Word: confirmWord}))
}
