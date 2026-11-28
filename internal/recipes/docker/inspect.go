//go:build darwin

package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

// Docker prints every value as text, numbers included.
type infoJSON struct {
	ServerVersion   string
	OperatingSystem string
	NCPU            int
	MemTotal        int64
}

type imageJSON struct {
	ID         string
	Repository string
	Tag        string
	Size       string
	CreatedAt  string
	Containers string
}

type containerJSON struct {
	ID        string
	Image     string
	Names     string
	State     string
	Size      string
	CreatedAt string
}

type dfVerbose struct {
	Volumes []struct {
		Name  string
		Links string
		Size  string
	}
}

type dfRow struct {
	Type        string
	Reclaimable string
}

// image is one image under all its names.
type image struct {
	id      string
	names   []string
	size    int64
	created string
	users   int // containers the engine counts on it, -1 when it does not say
}

// read runs a docker command and decodes what it prints: one JSON value, or
// one per line. each is called with a fresh value to fill.
func (r *Recipe) read(ctx context.Context, each func() any, args ...string) error {
	argv := docker(args...)
	out, err := r.env.Run.Output(ctx, argv[0], argv[1:]...)
	if err != nil {
		return fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var raw json.RawMessage
		err := dec.Decode(&raw)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = json.Unmarshal(raw, each())
		}
		if err != nil {
			return fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
		}
	}
}

// version reads "Docker version 29.9.3, build 5457199" as "29.9".
func (r *Recipe) version(ctx context.Context) string {
	out, err := r.env.Run.Output(ctx, "docker", "--version")
	if err != nil {
		return ""
	}
	for _, f := range strings.Fields(string(out)) {
		v := strings.Split(strings.TrimRight(f, ","), ".")
		if len(v) >= 2 && v[0] != "" && strings.Trim(v[0]+v[1], "0123456789") == "" {
			return v[0] + "." + v[1]
		}
	}
	return ""
}

func (r *Recipe) Inspect(ctx context.Context) ([]recipe.Item, error) {
	st := Status{Version: r.version(ctx), DiskPath: r.findDisk()}
	st.OnDisk, st.DiskSize = diskSizes(st.DiskPath)
	r.status = st

	// A stopped Docker Desktop answers nothing: that is a state, not an error.
	var info infoJSON
	if r.read(ctx, func() any { return &info }, "info", "--format", "json") != nil || info.ServerVersion == "" {
		return nil, nil
	}
	if !strings.Contains(info.OperatingSystem, "Docker Desktop") {
		return nil, fmt.Errorf("the %s context is not Docker Desktop: %s", Context, info.OperatingSystem)
	}
	st.Running, st.CPUs, st.Memory = true, info.NCPU, info.MemTotal
	r.status = st

	var rows []imageJSON
	add := func() any { rows = append(rows, imageJSON{}); return &rows[len(rows)-1] }
	if err := r.read(ctx, add, "image", "ls", "--no-trunc", "--format", "json"); err != nil {
		return nil, err
	}
	// Images without a name are left out of the plain list.
	if err := r.read(ctx, add, "image", "ls", "--no-trunc", "--filter", "dangling=true", "--format", "json"); err != nil {
		return nil, err
	}
	images := mergeImages(rows)

	var containers []containerJSON
	if err := r.read(ctx, func() any {
		containers = append(containers, containerJSON{})
		return &containers[len(containers)-1]
	}, "ps", "--all", "--no-trunc", "--size", "--format", "json"); err != nil {
		return nil, err
	}
	imageOf, err := r.imagesOf(ctx, containers)
	if err != nil {
		return nil, err
	}

	// Volume sizes and the build cache are nice to have, not essential.
	var verbose dfVerbose
	var df []dfRow
	_ = r.read(ctx, func() any { return &verbose }, "system", "df", "--verbose", "--format", "json")
	_ = r.read(ctx, func() any { df = append(df, dfRow{}); return &df[len(df)-1] }, "system", "df", "--format", "json")

	known := map[string]bool{}
	for _, im := range images {
		known[im.id] = true
	}

	var items []recipe.Item
	running := map[string]string{}   // image id → "api-dev · running"
	stopped := map[string][]string{} // image id → stopped containers on it
	mapped := map[string]int{}       // image id → containers found on it
	orphans := 0                     // containers whose image is not in the list
	for _, c := range containers {
		name := short(c.ID)
		if first, _, _ := strings.Cut(c.Names, ","); first != "" {
			name = first
		}
		img := imageOf[c.ID]
		if known[img] {
			mapped[img]++
		} else {
			orphans++
		}
		isRunning := c.State == "running" || c.State == "paused" || c.State == "restarting"
		if isRunning {
			running[img] = name + " · running"
			st.Active = append(st.Active, name)
		} else {
			stopped[img] = append(stopped[img], c.ID)
		}
		it := recipe.Item{
			ID:      c.ID,
			Group:   Containers,
			Title:   name,
			Bytes:   parseSize(c.Size),
			Kind:    recipe.Special,
			ModTime: parseTime(c.CreatedAt),
			Default: !isRunning,
			Meta:    map[string]string{"id": short(c.ID), "image": c.Image, "state": c.State},
		}
		if isRunning {
			it.Locked = "running"
		}
		items = append(items, it)
	}
	r.status.Active = st.Active

	for _, im := range images {
		title := "<none>:<none>"
		if len(im.names) > 0 {
			title = im.names[0]
		}
		it := recipe.Item{
			ID:      im.id,
			Group:   Images,
			Title:   title,
			Bytes:   im.size,
			Kind:    recipe.Special,
			ModTime: parseTime(im.created),
			Meta:    map[string]string{"id": short(im.id)},
		}
		if len(im.names) > 1 {
			it.Meta["tags"] = strings.Join(im.names, ",")
		}
		switch {
		case running[im.id] != "":
			it.Locked = running[im.id]
		// The engine knows of a container this list could not place: the
		// image is not free, whatever the list says.
		case im.users > mapped[im.id] || (im.users < 0 && orphans > 0):
			it.Locked = "a container"
		case len(stopped[im.id]) > 0:
			it.Meta["used"] = humanize.Plural(len(stopped[im.id]), "stopped container")
			it.Meta["containers"] = strings.Join(stopped[im.id], ",")
		default:
			it.Default = true
			if len(im.names) == 0 {
				it.Meta["used"] = "dangling"
			}
		}
		items = append(items, it)
	}

	for _, v := range verbose.Volumes {
		it := recipe.Item{
			ID:    v.Name,
			Group: Volumes,
			Title: v.Name,
			Bytes: parseSize(v.Size),
			Kind:  recipe.Special,
			Meta:  map[string]string{},
		}
		if n := parseCount(v.Links); n > 0 {
			it.Locked = humanize.Plural(n, "container")
		}
		items = append(items, it)
	}

	// "Reclaimable" is what pruning removes: cache no build is using and no
	// image shares.
	for _, row := range df {
		if n := parseSize(row.Reclaimable); n > 0 && strings.Contains(strings.ToLower(row.Type), "build") {
			items = append(items, recipe.Item{
				ID:      "build-cache",
				Group:   BuildCache,
				Title:   "Build cache",
				Bytes:   n,
				Kind:    recipe.Cache,
				Default: true,
				Meta:    map[string]string{"used": "rebuilt on the next build"},
			})
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if (a.Locked == "") != (b.Locked == "") {
			return a.Locked == ""
		}
		return a.Bytes > b.Bytes
	})
	return items, nil
}

// imagesOf asks which image each container was made from. The list of
// containers only has the name the image went by then, which may have moved
// to another image since.
func (r *Recipe) imagesOf(ctx context.Context, containers []containerJSON) (map[string]string, error) {
	out := map[string]string{}
	if len(containers) == 0 {
		return out, nil
	}
	args := []string{"container", "inspect", "--format", "{{json .Id}} {{json .Image}}"}
	for _, c := range containers {
		args = append(args, c.ID)
	}
	var pair []string
	err := r.read(ctx, func() any { pair = append(pair, ""); return &pair[len(pair)-1] }, args...)
	if err != nil {
		return nil, err
	}
	for i := 0; i+1 < len(pair); i += 2 {
		out[pair[i]] = pair[i+1]
	}
	return out, nil
}

// mergeImages folds the lines docker prints for one image into one.
// "docker image ls" repeats an image once for each of its tags, so without
// this an image with two tags would be listed, counted and removed twice.
func mergeImages(rows []imageJSON) []image {
	var out []image
	at := map[string]int{}
	for _, row := range rows {
		if row.ID == "" {
			continue
		}
		i, seen := at[row.ID]
		if !seen {
			i = len(out)
			at[row.ID] = i
			out = append(out, image{
				id: row.ID, size: parseSize(row.Size), created: row.CreatedAt, users: parseCount(row.Containers),
			})
		}
		if name := imageName(row); name != "" && !slices.Contains(out[i].names, name) {
			out[i].names = append(out[i].names, name)
		}
	}
	return out
}

// imageName is "repository:tag", or nothing for an image without a name.
func imageName(row imageJSON) string {
	const none = "<none>"
	switch {
	case row.Repository == "" || row.Repository == none:
		return ""
	case row.Tag == "" || row.Tag == none:
		return row.Repository
	}
	return row.Repository + ":" + row.Tag
}
