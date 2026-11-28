//go:build darwin

package screens

import (
	"github.com/romus/space/internal/recipes/docker"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/internal/ui/theme"
)

var dockerSections = []section{
	{group: docker.Images, label: "Images", column: "IMAGE"},
	{group: docker.Containers, label: "Containers", column: "CONTAINER"},
	{group: docker.Volumes, label: "Volumes", column: "VOLUME", keep: true},
	{group: docker.BuildCache, label: "Build cache", column: "CACHE", bySize: true},
}

// Docker lets the user pick what to remove from Docker Desktop.
type Docker = containers

// NewDocker opens the Docker recipe.
func NewDocker(c *Ctx, rs *RecipeState) *Docker {
	rec, _ := rs.R.(*docker.Recipe)
	return newContainers(c, rs, dockerSections, func() engineView {
		var st docker.Status
		if rec != nil {
			st = rec.Status()
		}
		version := "docker"
		if st.Version != "" {
			version += " " + st.Version
		}
		return engineView{
			name: "Docker", version: version + " · Docker Desktop", unit: "Docker Desktop", running: st.Running,
			cpus: st.CPUs, memory: st.Memory, onDisk: st.OnDisk, diskSize: st.DiskSize,
			stopped: [2]string{
				"Docker Desktop is not running.",
				"Images and containers can only be listed and removed while it runs.",
			},
			start: "plan: start Docker Desktop",
			note:  dockerNote,
		}
	})
}

func dockerNote(t *theme.Theme, freed string) [2][]kit.Span {
	muted := t.S(t.Muted)
	return [2][]kit.Span{
		{
			kit.Sp(t.S(t.Strong), freed),
			kit.Sp(muted, " will be freed inside Docker Desktop. Its disk is one sparse file on your Mac:"),
		},
		{kit.Sp(muted, "Docker Desktop hands the freed blocks back by itself, a little after the removal.")},
	}
}
