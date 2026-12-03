//go:build darwin

package simulators

import (
	"errors"
	"fmt"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

// Plan removes the devices and runtimes that are marked. Inside one runtime
// the devices go first: once the runtime is gone they could only be listed
// as unavailable.
func (r *Recipe) Plan(sel []recipe.Item, opt recipe.Options) (recipe.Plan, error) {
	sel = Expand(sel, r.Items())
	if len(sel) == 0 {
		return recipe.Plan{}, errors.New("nothing is marked")
	}
	for _, it := range sel {
		if it.Locked != "" {
			return recipe.Plan{}, fmt.Errorf("%s stays: %s", it.Title, it.Locked)
		}
	}

	p := recipe.Plan{RecipeID: ID, Title: "Simulators"}
	var runtimes, devices int
	for start := 0; start < len(sel); {
		end := start
		for end < len(sel) && sel[end].Group == sel[start].Group {
			end++
		}
		n, m := r.group(&p, sel[start:end])
		devices, runtimes = devices+n, runtimes+m
		start = end
	}
	if runtimes > 0 {
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Check the result", Cmd: runtimeCmd("list"),
			Why: "Lists the runtimes that are still installed.", ReadOnly: true,
		})
	}
	p.Seconds = 5 + devices + 20*runtimes
	if devices > 0 {
		p.Summary = append(p.Summary, fmt.Sprintf("devices removed\t%d", devices))
	}
	if runtimes > 0 && !r.Sandboxed() {
		p.Summary = append(p.Summary, fmt.Sprintf("runtimes removed\t%d", runtimes))
	}
	return p, nil
}

// group adds the steps for what is marked of one runtime and reports how
// many devices and images they take.
func (r *Recipe) group(p *recipe.Plan, sel []recipe.Item) (devices, runtimes int) {
	name := sel[0].Meta[MetaName]
	remove := r.simctl("delete")
	var data int64
	for _, it := range sel {
		if it.Meta[MetaKind] == KindDevice {
			remove = append(remove, it.ID)
			data += it.Bytes
			devices++
		}
	}
	if devices > 0 {
		word := "devices"
		if devices == 1 {
			word = "device"
		}
		p.Steps = append(p.Steps, recipe.Step{
			Title: fmt.Sprintf("Remove %d %s %s", devices, name, word), Cmd: remove,
			Why: "The apps and data inside these simulators are deleted, " + humanize.Bytes(data) +
				". A device can be created again, empty.",
		})
		p.Reclaim += data
	}
	for _, it := range sel {
		if it.Meta[MetaKind] != KindRuntime {
			continue
		}
		runtimes++
		p.Steps = append(p.Steps, r.runtimeStep(it))
		if !r.Sandboxed() {
			p.Reclaim += it.Bytes
		}
	}
	return devices, runtimes
}

// runtimeStep deletes one image. In a sandboxed run it only asks simctl
// what it would delete: the runtimes are those of the whole Mac.
func (r *Recipe) runtimeStep(it recipe.Item) recipe.Step {
	if r.Sandboxed() {
		return recipe.Step{
			Title: "Would remove the " + it.Title + " runtime", Cmd: runtimeCmd("delete", it.ID, "--dry-run"),
			Why:      "A sandboxed run: runtimes belong to the whole Mac, so simctl only says what it would delete.",
			ReadOnly: true,
		}
	}
	return recipe.Step{
		Title: "Remove the " + it.Title + " runtime", Cmd: runtimeCmd("delete", it.ID),
		Why: "The system image is deleted, " + humanize.Bytes(it.Bytes) +
			". Xcode can download it again: Settings › Components.",
	}
}
