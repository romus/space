//go:build darwin

package suggest

import (
	"errors"
	"fmt"
	"strings"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

const (
	// ID is the plan's recipe id.
	ID = "suggest"
	// ToggleTrash sends the installers to the Trash instead of deleting them.
	ToggleTrash = "trash"
)

// Plan turns the marked findings into steps, one for each kind. Caches and
// node_modules come back on their own, so they are deleted right away: in
// the Trash they would go on taking the space. Installers do not come back,
// so their step is irreversible unless the switch sends them to the Trash.
//
// root is the scanned folder: nothing outside it is ever removed.
func Plan(sel []Finding, root string, opt recipe.Options) (recipe.Plan, error) {
	by := map[Kind][]Finding{}
	paths := 0
	for _, f := range sel {
		if !f.Removable() {
			return recipe.Plan{}, fmt.Errorf("%s cannot be removed from here", f.Title)
		}
		by[f.Kind] = append(by[f.Kind], f)
		paths += len(f.Entries)
	}
	if paths == 0 {
		return recipe.Plan{}, errors.New("nothing is marked")
	}
	p := recipe.Plan{RecipeID: ID, Title: "Suggestions", Seconds: 1 + paths + int(Sum(sel)/2_000_000_000)}

	if list := by[Cache]; len(list) > 0 {
		r := removal(list, root)
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Clear " + humanize.Plural(len(list), "cache"), Safe: true, Remove: r,
			Why: humanize.Bytes(r.Bytes) + ". Filled again when it is needed.",
		})
		p.Reclaim += r.Bytes
	}
	if list := by[Modules]; len(list) > 0 {
		r := removal(list, root)
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Remove " + list[0].Title, Safe: true, Remove: r,
			Why: humanize.Bytes(r.Bytes) + ". Every project has its lock file: an install brings them back.",
		})
		p.Reclaim += r.Bytes
	}
	if list := by[Installers]; len(list) > 0 {
		r := removal(list, root)
		r.ToTrash = opt.Toggle(ToggleTrash, false)
		p.Toggles = []recipe.Toggle{{Key: ToggleTrash, Label: "installers to the Trash", On: r.ToTrash}}
		what := humanize.Plural(len(r.Paths), "installer")
		step := recipe.Step{Remove: r, Reversible: r.ToTrash}
		if r.ToTrash {
			step.Title = "Move " + what + " to the Trash"
			step.Why = humanize.Bytes(r.Bytes) + ". Space comes back when you empty the Trash."
			p.ToTrash += r.Bytes
		} else {
			step.Title = "Delete " + what
			step.Why = humanize.Bytes(r.Bytes) + ": " + names(list, 2) + ". They do not go to the Trash."
			p.Reclaim += r.Bytes
		}
		p.Steps = append(p.Steps, step)
	}
	return p, nil
}

func removal(list []Finding, root string) *recipe.Remove {
	r := &recipe.Remove{Root: root, Bytes: Sum(list)}
	for _, f := range list {
		for _, e := range f.Entries {
			r.Paths = append(r.Paths, e.Path)
		}
	}
	return r
}

// names lists the first few entries of some findings: "a.dmg, b.iso, +5".
func names(list []Finding, show int) string {
	var all []string
	for _, f := range list {
		for _, e := range f.Entries {
			all = append(all, e.Name)
		}
	}
	return Few(all, show)
}

// Few joins the first names of a list and counts the rest: "a, b, +5".
func Few(all []string, show int) string {
	if len(all) <= show {
		return strings.Join(all, ", ")
	}
	return fmt.Sprintf("%s, +%d", strings.Join(all[:show], ", "), len(all)-show)
}
