//go:build darwin

package screens

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romus/space/internal/recipes/docker"
	"github.com/romus/space/internal/ui/theme"
	"github.com/romus/space/pkg/recipe"
)

// recordedDocker answers docker commands from the recipe's recorded output.
type recordedDocker struct{ stopped bool }

func (recordedDocker) LookPath(name string) (string, error) { return "/usr/local/bin/" + name, nil }

func (r recordedDocker) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	if line == "docker --version" {
		return []byte("Docker version 29.9.3, build 5457199\n"), nil
	}
	const pre = "docker --context desktop-linux "
	if r.stopped || !strings.HasPrefix(line, pre) {
		return nil, errors.New("exit status 1")
	}
	files := map[string]string{
		"info --format json":                                       "info.json",
		"image ls --no-trunc --format json":                        "images.json",
		"image ls --no-trunc --filter dangling=true --format json": "images-dangling.json",
		"ps --all --no-trunc --size --format json":                 "ps.json",
		"system df --verbose --format json":                        "df-verbose.json",
		"system df --format json":                                  "df.json",
	}
	rest := strings.TrimPrefix(line, pre)
	if strings.HasPrefix(rest, "container inspect ") {
		return os.ReadFile("../../recipes/docker/testdata/container-inspect.txt")
	}
	if f, ok := files[rest]; ok {
		return os.ReadFile(filepath.Join("../../recipes/docker/testdata", f))
	}
	return nil, errors.New("unexpected: " + line)
}

func dockerScreen(t *testing.T, run recordedDocker) (*Docker, *Ctx) {
	t.Helper()
	home := t.TempDir()
	disk := filepath.Join(home, "Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw")
	if err := os.MkdirAll(filepath.Dir(disk), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(disk, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	c := testCtx(theme.DarkTheme())
	c.Paths.Home = home
	c.Env = recipe.Env{Home: home, Run: run, Now: func() time.Time { return time.Unix(1795500000, 0) }}

	r := &docker.Recipe{}
	if !r.Detect(context.Background(), c.Env) {
		t.Fatal("not detected")
	}
	items, err := r.Inspect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return NewDocker(c, &RecipeState{R: r, Items: items, Loaded: true}), c
}

func TestDockerScreen(t *testing.T) {
	p, c := dockerScreen(t, recordedDocker{})
	s := text(t, p, c)
	wantAll(t, s,
		"Recipes › ◆ Docker", "docker 29.9 · Docker Desktop",
		"● Docker Desktop", "running", "8 CPU · 7.7 GB", "disk on Mac",
		"Images 7", "Containers 3", "Volumes 2", "Build cache 18.3 GB",
		"IMAGE", "ID", "SIZE", "CREATED", "USED BY",
		"[✓] indexer:build-2041", "3f9a1c07be52", "2.3 GB",
		"[✓] <none>:<none>", "dangling",
		"[✓] node:20-bookworm  +1 tag",
		" ○  api:dev", "api-dev · running",
		"[ ] redis:7-alpine", "1 stopped container",
		"will be freed inside Docker Desktop", "hands the freed blocks back by itself",
		"␣ mark", "a all unused", "plan")
	// Four unused images, one stopped container and the build cache.
	wantAll(t, s, "6 items · 23.9 GB")
	if strings.Contains(s, "fstrim") || strings.Contains(s, "machine") {
		t.Fatalf("the Docker screen talks about Podman:\n%s", s)
	}

	// Volumes are not picked by "a": they hold data.
	var scr Screen = p
	scr = press(press(scr, "l"), "l")
	wantAll(t, text(t, scr, c), "VOLUME", "[ ] old-experiment", " ○  indexer_pgdata", "1 container")
	wantAll(t, text(t, press(scr, "a"), c), "[ ] old-experiment", "6 items · 23.9 GB")

	for _, size := range [][2]int{{80, 20}, {96, 24}, {160, 50}} {
		c.W, c.H = size[0], size[1]
		text(t, p, c)
	}
}

func TestDockerScreenBuildsTheRecipePlan(t *testing.T) {
	p, c := dockerScreen(t, recordedDocker{})
	_, cmd := p.Update(pressMsg("enter"))
	if cmd == nil {
		t.Fatal("enter should open the plan")
	}
	msg, ok := cmd().(PushMsg)
	if !ok {
		t.Fatalf("got %T, want a PushMsg", cmd())
	}
	s := text(t, msg.Screen, c)
	wantAll(t, s, "Recipes › Docker › Plan", "Remove 1 container", "Remove 3 images",
		"Remove 1 image with several tags", "docker --context desktop-linux rmi --force c81f2e4d9a07",
		"Docker disk on Mac")
	for _, gone := range []string{"fstrim", "stop when done", "image prune"} {
		if strings.Contains(s, gone) {
			t.Fatalf("%q does not belong in a Docker plan:\n%s", gone, s)
		}
	}
}

func TestDockerScreenWhileDockerDesktopIsStopped(t *testing.T) {
	p, c := dockerScreen(t, recordedDocker{stopped: true})
	s := text(t, p, c)
	wantAll(t, s, "● Docker Desktop", "stopped", "disk on Mac",
		"Docker Desktop is not running.", "plan: start Docker Desktop")

	_, cmd := p.Update(pressMsg("enter"))
	if cmd == nil {
		t.Fatal("enter should offer to start Docker Desktop")
	}
	msg, ok := cmd().(PushMsg)
	if !ok {
		t.Fatalf("got %T, want a PushMsg", cmd())
	}
	wantAll(t, text(t, msg.Screen, c), "Start Docker Desktop", "docker desktop start", "REVERSIBLE")
}
