//go:build darwin

package screens

import (
	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/engine"
	"github.com/romus/space/pkg/recipe"
)

// plan builds the plan for what is marked and shows it. The plan has no
// switches, so there is nothing to rebuild it from.
func (s *Simulators) plan() tea.Cmd {
	sel := s.selection()
	if len(sel) == 0 {
		s.toast.set("Nothing is marked. ␣ marks a runtime with its devices, → lists the devices")
		return nil
	}
	plan, err := s.rs.R.Plan(sel, recipe.Options{})
	if err != nil {
		s.toast.set("No plan: " + err.Error())
		return nil
	}
	engine.Prepare(&plan)
	return push(NewPlan(s.c, PlanSpec{Plan: plan, Crumbs: []string{"Recipes", "Simulators"}}))
}
