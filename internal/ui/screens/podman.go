//go:build darwin

package screens

import (
	"github.com/romus/space/internal/recipes/podman"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/internal/ui/theme"
)

var podmanSections = []section{
	{group: podman.Images, label: "Images", column: "IMAGE"},
	{group: podman.Containers, label: "Containers", column: "CONTAINER"},
	{group: podman.Volumes, label: "Volumes", column: "VOLUME", keep: true},
	{group: podman.BuildCache, label: "Build cache", column: "CACHE", bySize: true},
}

// Podman lets the user pick images, containers and volumes to remove.
type Podman = containers

// NewPodman opens the Podman recipe.
func NewPodman(c *Ctx, rs *RecipeState) *Podman {
	rec, _ := rs.R.(*podman.Recipe)
	return newContainers(c, rs, podmanSections, func() engineView {
		var st podman.Status
		if rec != nil {
			st = rec.Status()
		}
		version := "podman"
		if st.Version != "" {
			version += " " + st.Version
		}
		if st.VMType != "" {
			version += " · " + st.VMType
		}
		return engineView{
			name: "Podman", version: version, unit: st.Machine, running: st.Running,
			cpus: st.CPUs, memory: st.Memory, onDisk: st.OnDisk, diskSize: st.DiskSize,
			stopped: [2]string{
				"The machine is stopped.",
				"Images and containers can only be listed, removed and trimmed while it runs.",
			},
			start: "plan: start the machine",
			note:  podmanNote,
		}
	})
}

func podmanNote(t *theme.Theme, freed string) [2][]kit.Span {
	muted := t.S(t.Muted)
	return [2][]kit.Span{
		{
			kit.Sp(t.S(t.Strong), freed),
			kit.Sp(muted, " will be freed inside the machine. On your Mac — only after "),
			kit.Sp(t.S(t.Text), "fstrim"), kit.Sp(muted, ":"),
		},
		{kit.Sp(muted, "the machine’s disk is sparse, and macOS won’t know blocks are free until Linux tells it. The plan does this for you.")},
	}
}
