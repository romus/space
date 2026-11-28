//go:build darwin

package docker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/romus/space/pkg/recipe"
)

// The testdata has the shape Docker 29.9 printed on a Mac with Docker
// Desktop 4.100, with the names changed. The list of containers and
// "container inspect" follow Docker's source: that Mac had no container.

const pre = "docker --context desktop-linux "

// fakeRunner answers docker commands from recorded output.
type fakeRunner struct {
	installed bool
	stopped   bool              // Docker Desktop is not running
	replies   map[string]string // command line → testdata file
	calls     []string
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if f.installed {
		return "/usr/local/bin/" + name, nil
	}
	return "", errors.New("not found")
}

func (f *fakeRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, line)
	if line == "docker --version" {
		return []byte("Docker version 29.9.3, build 5457199\n"), nil
	}
	if !strings.HasPrefix(line, pre) {
		return nil, errors.New("a command that does not name the Docker Desktop context: " + line)
	}
	if f.stopped {
		return nil, errors.New("exit status 1")
	}
	// The container IDs follow the command; the reply does not depend on them.
	if strings.HasPrefix(line, pre+"container inspect ") {
		line = pre + "container inspect"
	}
	file, ok := f.replies[line]
	if !ok {
		return nil, errors.New("unexpected command: " + line)
	}
	if filepath.IsAbs(file) {
		return os.ReadFile(file)
	}
	return os.ReadFile(filepath.Join("testdata", file))
}

func running() map[string]string {
	return map[string]string{
		pre + "info --format json":                                       "info.json",
		pre + "image ls --no-trunc --format json":                        "images.json",
		pre + "image ls --no-trunc --filter dangling=true --format json": "images-dangling.json",
		pre + "ps --all --no-trunc --size --format json":                 "ps.json",
		pre + "container inspect":                                        "container-inspect.txt",
		pre + "system df --verbose --format json":                        "df-verbose.json",
		pre + "system df --format json":                                  "df.json",
	}
}

// setup makes a home directory with Docker Desktop's folder and disk file.
func setup(t *testing.T, run *fakeRunner) (*Recipe, string) {
	t.Helper()
	home := t.TempDir()
	disk := filepath.Join(home, "Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw")
	if err := os.MkdirAll(filepath.Dir(disk), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(disk, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Recipe{}
	if !r.Detect(context.Background(), recipe.Env{Home: home, Run: run, Now: time.Now}) {
		t.Fatal("the recipe should detect Docker Desktop's folder")
	}
	return r, disk
}

func inspect(t *testing.T, replies map[string]string) (*Recipe, map[string]recipe.Item, []recipe.Item) {
	t.Helper()
	r, _ := setup(t, &fakeRunner{installed: true, replies: replies})
	items, err := r.Inspect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]recipe.Item{}
	for _, it := range items {
		m[it.Group+":"+it.Title] = it
	}
	return r, m, items
}

func TestDetect(t *testing.T) {
	home := t.TempDir()
	env := recipe.Env{Home: home, Run: &fakeRunner{installed: true}, Now: time.Now}
	if (&Recipe{}).Detect(context.Background(), env) {
		t.Fatal("docker without Docker Desktop's folder is not detected")
	}
	if err := os.MkdirAll(filepath.Join(home, "Library/Containers/com.docker.docker/Data/vms"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !(&Recipe{}).Detect(context.Background(), env) {
		t.Fatal("docker with Docker Desktop's folder is detected")
	}
	env.Run = &fakeRunner{installed: false}
	if (&Recipe{}).Detect(context.Background(), env) {
		t.Fatal("the folder without docker on PATH is not detected")
	}
}

func TestInspect(t *testing.T) {
	r, m, items := inspect(t, running())

	st := r.Status()
	if !st.Running || st.Version != "29.9" || st.CPUs != 8 || st.Memory != 8317202432 {
		t.Fatalf("status: %+v", st)
	}
	if st.DiskSize != 1<<20 || st.OnDisk == 0 || !strings.HasSuffix(st.DiskPath, "Docker.raw") {
		t.Fatalf("disk: %+v", st)
	}
	if !slices.Equal(st.Active, []string{"api-dev", "db-dev"}) {
		t.Fatalf("running containers: %v", st.Active)
	}

	// An image nothing uses is offered; its size is what docker printed.
	idx := m["images:indexer:build-2041"]
	if !idx.Default || idx.Locked != "" || idx.Bytes != 2_280_000_000 || idx.Meta["id"] != "3f9a1c07be52" {
		t.Fatalf("free image: %+v", idx)
	}
	if got := idx.ModTime.UTC().Format(time.RFC3339); got != "2026-08-14T07:02:41Z" {
		t.Fatalf("created: %s", got)
	}
	// Two tags are one row.
	node := m["images:node:20-bookworm"]
	if node.Meta["tags"] != "node:20-bookworm,node:20" || !node.Default {
		t.Fatalf("image with two tags: %+v", node)
	}
	if _, twice := m["images:node:20"]; twice {
		t.Fatal("the second tag must not be a row of its own")
	}
	// An image without a name comes from the second listing.
	if d := m["images:<none>:<none>"]; !d.Default || d.Meta["used"] != "dangling" || d.Bytes != 1_400_000_000 {
		t.Fatalf("dangling image: %+v", d)
	}
	// The image of a running container stays.
	if api := m["images:api:dev"]; api.Locked != "api-dev · running" || api.Default {
		t.Fatalf("image in use: %+v", api)
	}
	// The image of a stopped container is not offered, but may be marked.
	redis := m["images:redis:7-alpine"]
	if redis.Default || redis.Locked != "" || redis.Meta["used"] != "1 stopped container" ||
		!strings.HasPrefix(redis.Meta["containers"], "a11ce0000003") {
		t.Fatalf("image of a stopped container: %+v", redis)
	}

	if c := m["containers:api-dev"]; c.Locked != "running" || c.Default {
		t.Fatalf("running container: %+v", c)
	}
	if c := m["containers:old-cache"]; !c.Default || c.Bytes != 12_300 || c.Meta["image"] != "redis:7-alpine" {
		t.Fatalf("stopped container: %+v", c)
	}

	// Volumes are never offered; one a container uses is locked.
	if v := m["volumes:old-experiment"]; v.Default || v.Locked != "" || v.Bytes != 1_200_000_000 {
		t.Fatalf("free volume: %+v", v)
	}
	if v := m["volumes:indexer_pgdata"]; v.Locked != "1 container" {
		t.Fatalf("volume in use: %+v", v)
	}
	// The build cache counts what pruning removes, not all of it.
	if bc := m["cache:Build cache"]; !bc.Default || bc.Bytes != 18_310_000_000 || bc.Kind != recipe.Cache {
		t.Fatalf("build cache: %+v", bc)
	}

	if got, want := r.Summary(items), "7 images · 1 stopped container · build cache 18.3 GB"; got != want {
		t.Fatalf("summary %q, want %q", got, want)
	}
	if label, n, ok := r.Measure(context.Background()); !ok || label != "Docker disk on Mac" || n != st.OnDisk {
		t.Fatalf("measure: %q %d %v", label, n, ok)
	}
}

func TestStoppedDockerDesktop(t *testing.T) {
	run := &fakeRunner{installed: true, stopped: true}
	r, _ := setup(t, run)
	items, err := r.Inspect(context.Background())
	if err != nil || len(items) != 0 {
		t.Fatalf("a stopped Docker Desktop is not an error: %v, %d items", err, len(items))
	}
	if st := r.Status(); st.Running || st.OnDisk == 0 || st.Version != "29.9" {
		t.Fatalf("status: %+v", st)
	}
	if got := r.Summary(nil); !strings.Contains(got, "stopped") {
		t.Fatalf("summary: %q", got)
	}
	plan, err := r.Plan(nil, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"docker", "desktop", "start", "--timeout", "120"}
	if len(plan.Steps) != 1 || !slices.Equal(plan.Steps[0].Cmd, want) || plan.Steps[0].Tag() != "REVERSIBLE" {
		t.Fatalf("plan: %+v", plan.Steps)
	}
}

func TestAnotherEngineIsRefused(t *testing.T) {
	replies := running()
	replies[pre+"info --format json"] = "info-other.json"
	r, _ := setup(t, &fakeRunner{installed: true, replies: replies})
	_, err := r.Inspect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not Docker Desktop") {
		t.Fatalf("an engine that is not Docker Desktop must be refused, got %v", err)
	}
}

// Every command that reaches an engine names the Docker Desktop context;
// fakeRunner fails any that does not.
func TestEveryCommandNamesTheContext(t *testing.T) {
	r, _, _ := inspect(t, running())
	plan, err := r.Plan(recipe.DefaultSelection(mustItems(t, r)), recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range plan.Steps {
		if s.Cmd[0] != "docker" {
			continue
		}
		if !slices.Equal(s.Cmd[:3], []string{"docker", "--context", Context}) {
			t.Fatalf("step %q does not name the context: %v", s.Title, s.Cmd)
		}
	}
}

func mustItems(t *testing.T, r *Recipe) []recipe.Item {
	t.Helper()
	items, err := r.Inspect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestAnImageWithAContainerNobodyFoundIsLocked(t *testing.T) {
	// The engine counts a container on golang:1.23, but no container in the
	// list was made from it.
	data, err := os.ReadFile("testdata/images.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	changed := strings.Replace(string(data), `{"Containers":"0","CreatedAt":"2026-07-18`, `{"Containers":"1","CreatedAt":"2026-07-18`, 1)
	if changed == string(data) {
		t.Fatal("the golang line was not found in images.json")
	}
	file := filepath.Join(dir, "images.json")
	if err := os.WriteFile(file, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	replies := running()
	replies[pre+"image ls --no-trunc --format json"] = file
	_, m, _ := inspect(t, replies)
	if g := m["images:golang:1.23"]; g.Locked != "a container" || g.Default {
		t.Fatalf("an image the engine says is used must be locked: %+v", g)
	}
}

func TestDefaultPlan(t *testing.T) {
	r, _, items := inspect(t, running())
	st := r.Status()
	plan, err := r.Plan(recipe.DefaultSelection(items), recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range plan.Steps {
		got = append(got, s.Tag()+" "+strings.Join(s.Cmd, " "))
	}
	want := []string{
		"IRREVERSIBLE " + pre + "rm a11ce0000003",
		"IRREVERSIBLE " + pre + "rmi 3f9a1c07be52 9e04d7aa1f30 0b7de5c3f812",
		"IRREVERSIBLE " + pre + "rmi --force c81f2e4d9a07",
		"SAFE " + pre + "builder prune -f",
		"READ-ONLY du -h " + st.DiskPath,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("steps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// 2.28 + 1.4 + 0.84 + 1.1 GB of images, 12.3 kB of container, the cache.
	if want := int64(2_280_000_000 + 1_400_000_000 + 840_000_000 + 1_100_000_000 + 12_300 + 18_310_000_000); plan.Reclaim != want {
		t.Fatalf("reclaim %d, want %d", plan.Reclaim, want)
	}
	if plan.Metric == nil || plan.Metric.Before != st.OnDisk || plan.Metric.After != 0 {
		t.Fatalf("metric: %+v", plan.Metric)
	}
	// Nothing is pruned: an unnamed image that was not marked would go too.
	for _, s := range plan.Steps {
		if slices.Contains(s.Cmd, "prune") && !slices.Contains(s.Cmd, "builder") {
			t.Fatalf("the plan prunes: %v", s.Cmd)
		}
	}
	// Containers are running, so quitting Docker Desktop is not offered.
	if len(plan.After) != 0 {
		t.Fatalf("after: %+v", plan.After)
	}
	if len(plan.Toggles) != 0 {
		t.Fatalf("toggles: %+v", plan.Toggles)
	}
}

func TestPlanRemovesTheContainerThatHoldsAnImage(t *testing.T) {
	r, m, _ := inspect(t, running())
	plan, err := r.Plan([]recipe.Item{m["images:redis:7-alpine"], m["volumes:old-experiment"]}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range plan.Steps[:3] {
		got = append(got, strings.Join(s.Cmd, " "))
	}
	want := []string{pre + "rm a11ce0000003", pre + "rmi f2d9b3c61e04", pre + "volume rm old-experiment"}
	if !slices.Equal(got, want) {
		t.Fatalf("steps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(plan.Steps[0].Why, "still hold a selected image") {
		t.Fatalf("why: %q", plan.Steps[0].Why)
	}
}

func TestPlanRefusesWhatIsInUseAndAnEmptySelection(t *testing.T) {
	r, m, _ := inspect(t, running())
	if _, err := r.Plan([]recipe.Item{m["images:api:dev"]}, recipe.Options{}); err == nil {
		t.Fatal("an image in use must not get a plan")
	}
	if _, err := r.Plan(nil, recipe.Options{}); err == nil {
		t.Fatal("nothing marked must not get a plan")
	}
}

func TestQuitIsOfferedWhenNothingRuns(t *testing.T) {
	replies := running()
	replies[pre+"ps --all --no-trunc --size --format json"] = "ps-none.json"
	replies[pre+"image ls --no-trunc --format json"] = "images-none.json"
	r, m, _ := inspect(t, replies)
	if len(r.Status().Active) != 0 {
		t.Fatalf("active: %v", r.Status().Active)
	}
	plan, err := r.Plan([]recipe.Item{m["cache:Build cache"]}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.After) != 1 || plan.After[0].Key != "s" ||
		!slices.Equal(plan.After[0].Plan.Steps[0].Cmd, []string{"docker", "desktop", "stop"}) {
		t.Fatalf("after: %+v", plan.After)
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"72.9MB": 72_900_000, "2.955GB (99%)": 2_955_000_000, "12.3kB (virtual 45MB)": 12_300,
		"1e+03kB": 1_000_000, "0B": 0, "63B": 63, "18.31GB": 18_310_000_000, "1.5TB": 1_500_000_000_000,
		"N/A": 0, "": 0, "big": 0,
	}
	for in, want := range cases {
		if got := parseSize(in); got != want {
			t.Errorf("parseSize(%q) = %d, want %d", in, got, want)
		}
	}
	if parseCount("N/A") != -1 || parseCount("3") != 3 {
		t.Error("parseCount")
	}
}
