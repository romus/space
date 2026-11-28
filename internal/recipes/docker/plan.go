//go:build darwin

package docker

import (
	"fmt"
	"strings"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

// StartPlan starts Docker Desktop. Offered when it is stopped.
func (r *Recipe) StartPlan() recipe.Plan {
	return recipe.Plan{
		RecipeID: ID,
		Title:    "Docker",
		Steps: []recipe.Step{{
			Title:      "Start Docker Desktop",
			Cmd:        []string{"docker", "desktop", "start", "--timeout", "120"},
			Why:        "Images and containers can only be listed and removed while it runs.",
			Reversible: true,
		}},
		Seconds: 20,
	}
}

// StopPlan quits Docker Desktop. Offered after a cleanup that left nothing
// running.
func (r *Recipe) StopPlan() recipe.Plan {
	return recipe.Plan{
		RecipeID: ID,
		Title:    "Docker",
		Steps: []recipe.Step{{
			Title:      "Quit Docker Desktop",
			Cmd:        []string{"docker", "desktop", "stop"},
			Why:        "No container is running. Start it again whenever you need it.",
			Reversible: true,
		}},
		Seconds: 15,
	}
}

func (r *Recipe) Plan(sel []recipe.Item, opt recipe.Options) (recipe.Plan, error) {
	st := r.status
	if !st.Running {
		return r.StartPlan(), nil
	}

	var images, containers, volumes []recipe.Item
	var cache int64
	ctrSet := map[string]bool{}
	for _, it := range sel {
		if it.Locked != "" {
			return recipe.Plan{}, fmt.Errorf("%s is in use: %s", it.Title, it.Locked)
		}
		switch it.Group {
		case Images:
			images = append(images, it)
		case Containers:
			containers = append(containers, it)
			ctrSet[it.ID] = true
		case Volumes:
			volumes = append(volumes, it)
		case BuildCache:
			cache += it.Bytes
		}
	}
	// A stopped container that uses a selected image has to go first.
	var extra []string
	for _, im := range images {
		for _, id := range strings.Split(im.Meta["containers"], ",") {
			if id != "" && !ctrSet[id] {
				ctrSet[id] = true
				extra = append(extra, short(id))
			}
		}
	}

	p := recipe.Plan{RecipeID: ID, Title: "Docker"}
	var freed int64

	if n := len(containers) + len(extra); n > 0 {
		cmd := docker("rm")
		for _, c := range containers {
			cmd = append(cmd, short(c.ID))
			freed += c.Bytes
		}
		cmd = append(cmd, extra...)
		why := "Stopped containers. Their writable layers are deleted."
		if len(extra) > 0 {
			why = "Stopped containers, including those that still hold a selected image."
		}
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Remove " + humanize.Plural(n, "container"), Cmd: cmd, Why: why,
		})
	}
	// An image with several tags is removed by ID only when forced, so
	// those go in a step of their own and the rest are removed as usual.
	// There is no "image prune" after it: that would also take the unnamed
	// images that were left unmarked.
	removed := 0
	if len(images) > 0 {
		plain, forced := docker("rmi"), docker("rmi", "--force")
		nPlain, nForced := 0, 0
		seen := map[string]bool{}
		for _, im := range images {
			if seen[im.ID] {
				continue
			}
			seen[im.ID] = true
			freed += im.Bytes
			if im.Meta["tags"] != "" {
				forced = append(forced, short(im.ID))
				nForced++
			} else {
				plain = append(plain, short(im.ID))
				nPlain++
			}
		}
		removed = nPlain + nForced
		if nPlain > 0 {
			p.Steps = append(p.Steps, recipe.Step{
				Title: "Remove " + humanize.Plural(nPlain, "image"), Cmd: plain,
				Why: "Images no container is using.",
			})
		}
		if nForced > 0 {
			why := "Each has more than one tag."
			if nForced == 1 {
				why = "It has more than one tag."
			}
			p.Steps = append(p.Steps, recipe.Step{
				Title: "Remove " + humanize.Plural(nForced, "image") + " with several tags", Cmd: forced,
				Why: why + " Docker removes such an image by ID only with --force; all its tags go.",
			})
		}
	}
	if len(volumes) > 0 {
		cmd := docker("volume", "rm")
		for _, v := range volumes {
			cmd = append(cmd, v.ID)
			freed += v.Bytes
		}
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Remove " + humanize.Plural(len(volumes), "volume"), Cmd: cmd,
			Why: "The data stored in these volumes is deleted.",
		})
	}
	if cache > 0 {
		freed += cache
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Remove the build cache", Cmd: docker("builder", "prune", "-f"),
			Why: "Cached build layers no image shares. The next build starts from scratch.", Safe: true,
		})
	}
	if len(p.Steps) == 0 {
		return recipe.Plan{}, fmt.Errorf("nothing is marked")
	}

	if st.DiskPath != "" {
		p.Steps = append(p.Steps, recipe.Step{
			Title: "Check the result", Cmd: []string{"du", "-h", st.DiskPath},
			Why: "Docker Desktop hands the freed blocks back by itself; this shows the disk file now.", ReadOnly: true,
		})
		p.Metric = &recipe.Metric{Label: "Docker disk on Mac", Before: st.OnDisk, After: max(0, st.OnDisk-freed)}
	}

	p.Reclaim = freed
	p.Seconds = 10 + 5*len(p.Steps)
	if removed > 0 {
		p.Summary = append(p.Summary, fmt.Sprintf("images removed\t%d", removed))
	}
	if len(st.Active) == 0 {
		p.After = []recipe.Action{{Key: "s", Label: "quit Docker Desktop", Plan: r.StopPlan()}}
	}
	return p, nil
}
