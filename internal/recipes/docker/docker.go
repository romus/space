//go:build darwin

// Package docker cleans Docker Desktop.
//
// Docker Desktop keeps every image, container and volume in one sparse disk
// file on the Mac. Removing things frees blocks inside its Linux VM, and
// Docker Desktop hands them back to macOS by itself, so unlike a Podman
// machine nothing has to be trimmed or restarted.
//
// Every command names the Docker Desktop context: whatever DOCKER_HOST or the
// current context point at, a remote engine is never touched.
package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

// ID is the recipe id.
const ID = "docker"

// Context is the Docker context that Docker Desktop creates for itself.
const Context = "desktop-linux"

// Groups of items, one per section of the screen.
const (
	Images     = "images"
	Containers = "containers"
	Volumes    = "volumes"
	BuildCache = "cache"
)

func init() { recipe.Register(ID, func() recipe.Recipe { return &Recipe{} }) }

// Status is what the screen shows about Docker Desktop.
type Status struct {
	Version  string // "29.9"
	Running  bool
	CPUs     int
	Memory   int64    // bytes
	DiskSize int64    // the most the disk file may grow to
	DiskPath string   // the disk file on the Mac
	OnDisk   int64    // what the disk file really takes on the Mac
	Active   []string // running containers
}

// Recipe is the Docker recipe.
type Recipe struct {
	env    recipe.Env
	status Status
}

func (r *Recipe) ID() string { return ID }

func (r *Recipe) dataDir() string {
	return filepath.Join(r.env.Home, "Library", "Containers", "com.docker.docker")
}

func (r *Recipe) Info() recipe.Info {
	return recipe.Info{
		Name:   "Docker",
		Path:   r.dataDir(),
		Source: "built-in",
		Hint:   "docker desktop",
		Advice: "Don’t rm this — it is one disk file with every image and volume inside. Press r for the recipe: " +
			"remove what you pick, Docker Desktop gives the space back.",
		About: "Removes the images, containers, volumes and build cache you pick, in Docker Desktop on this Mac only. " +
			"Docker Desktop then hands the freed blocks of its disk file back to macOS by itself. Deleting the disk " +
			"file by hand would destroy every image and volume at once.",
	}
}

// Status returns what the last Inspect learned about Docker Desktop.
func (r *Recipe) Status() Status { return r.status }

// Detect reports Docker Desktop: the docker command and its data folder.
// Another engine behind the same command (Colima, a remote host) is not it.
func (r *Recipe) Detect(ctx context.Context, env recipe.Env) bool {
	r.env = env
	if _, err := env.Run.LookPath("docker"); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(r.dataDir(), "Data", "vms"))
	return err == nil
}

// docker builds the argv of a command for Docker Desktop.
func docker(args ...string) []string {
	return append([]string{"docker", "--context", Context}, args...)
}

func (r *Recipe) findDisk() string {
	base := filepath.Join(r.dataDir(), "Data", "vms")
	for _, p := range []string{
		filepath.Join(base, "*", "data", "Docker.raw"),
		filepath.Join(base, "*", "data", "*.raw"),
	} {
		if m, _ := filepath.Glob(p); len(m) > 0 {
			sort.Strings(m)
			return m[0]
		}
	}
	return ""
}

// diskSizes returns what a file takes on the Mac and its full length.
func diskSizes(path string) (onDisk, length int64) {
	var st syscall.Stat_t
	if path == "" || syscall.Lstat(path, &st) != nil {
		return 0, 0
	}
	return st.Blocks * 512, st.Size
}

func short(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func (r *Recipe) Summary(items []recipe.Item) string {
	if !r.status.Running {
		return "Docker Desktop is stopped — start it to see what is inside"
	}
	var images, stopped int
	var cache int64
	for _, it := range items {
		switch {
		case it.Group == Images:
			images++
		case it.Group == Containers && it.Locked == "":
			stopped++
		case it.Group == BuildCache:
			cache += it.Bytes
		}
	}
	s := fmt.Sprintf("%s · %s", humanize.Plural(images, "image"), humanize.Plural(stopped, "stopped container"))
	if cache > 0 {
		s += " · build cache " + humanize.Bytes(cache)
	}
	return s
}

func (r *Recipe) Measure(ctx context.Context) (string, int64, bool) {
	if r.status.DiskPath == "" {
		return "", 0, false
	}
	onDisk, _ := diskSizes(r.status.DiskPath)
	return "Docker disk on Mac", onDisk, true
}
