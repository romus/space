//go:build darwin

package simulators

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/romus/space/internal/engine"
	"github.com/romus/space/pkg/recipe"
)

// This test runs the real simctl and the real engine, on a device set of
// its own in a temporary folder. It is the proof that a sandboxed run
// removes the sandbox's devices and nothing else: the devices of the Mac
// and every runtime are counted before and after.
//
//	SPACE_REAL_SIMCTL=1 go test ./internal/recipes/simulators -run TestRealSimctl -v

// simctlJSON runs simctl and decodes what it prints.
func simctlJSON(t *testing.T, into any, args ...string) {
	t.Helper()
	out, err := exec.Command("xcrun", append([]string{"simctl"}, args...)...).Output()
	if err != nil {
		t.Fatalf("simctl %s: %v", strings.Join(args, " "), err)
	}
	if err := json.Unmarshal(out, into); err != nil {
		t.Fatalf("simctl %s: %v", strings.Join(args, " "), err)
	}
}

// machine lists the devices of the Mac's own set and its runtime images.
func machine(t *testing.T) []string {
	t.Helper()
	var devices struct {
		Devices map[string][]deviceJSON `json:"devices"`
	}
	simctlJSON(t, &devices, "list", "devices", "-j")
	images := map[string]runtimeJSON{}
	simctlJSON(t, &images, "runtime", "list", "-j")
	var ids []string
	for _, list := range devices.Devices {
		for _, d := range list {
			ids = append(ids, "device "+d.UDID)
		}
	}
	for id := range images {
		ids = append(ids, "runtime "+id)
	}
	sort.Strings(ids)
	return ids
}

// deviceType names a device that the runtime can run.
func deviceType(t *testing.T, group string) string {
	t.Helper()
	var listed struct {
		Runtimes []struct {
			Identifier string `json:"identifier"`
			Types      []struct {
				Identifier string `json:"identifier"`
			} `json:"supportedDeviceTypes"`
		} `json:"runtimes"`
	}
	simctlJSON(t, &listed, "list", "runtimes", "-j")
	for _, rt := range listed.Runtimes {
		if rt.Identifier == group && len(rt.Types) > 0 {
			return rt.Types[0].Identifier
		}
	}
	t.Skip("no device type for " + group)
	return ""
}

func TestRealSimctl(t *testing.T) {
	if os.Getenv("SPACE_REAL_SIMCTL") == "" {
		t.Skip("set SPACE_REAL_SIMCTL=1 to run simctl on a device set of its own")
	}
	ctx := context.Background()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPACE_HOME", home)
	set := filepath.Join(home, "Library/Developer/CoreSimulator/Devices")
	if err := os.MkdirAll(set, 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Recipe{}
	if !r.Detect(ctx, recipe.Env{Home: home, Run: engine.Reader{}, Now: time.Now}) {
		t.Skip("no Xcode with simctl")
	}
	if !r.Sandboxed() {
		t.Fatal("a temporary home was taken for the real one; nothing was run")
	}
	items, err := r.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(items, func(it recipe.Item) bool { return it.Meta[MetaKind] == KindRuntime && it.Locked == "" })
	if at < 0 {
		t.Skip("no runtime is installed")
	}
	runtime := items[at]
	before := machine(t)

	// One device in the sandbox's set, made for that runtime.
	t.Cleanup(func() { _ = exec.Command("xcrun", "simctl", "--set", set, "delete", "all").Run() })
	out, err := exec.Command("xcrun", "simctl", "--set", set, "create", "space test",
		deviceType(t, runtime.Group), runtime.Group).Output()
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	udid := strings.TrimSpace(string(out))
	if items, err = r.Inspect(ctx); err != nil {
		t.Fatal(err)
	}
	if device := find(t, items, udid); device.Group != runtime.Group || device.Bytes == 0 {
		t.Fatalf("the new device: %+v", device)
	}

	// The runtime is marked: its device goes, the runtime is only asked.
	plan, err := r.Plan([]recipe.Item{runtime}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	same(t, lines(r, plan), []string{
		"IRREVERSIBLE xcrun simctl --set ~set delete " + udid,
		"READ-ONLY xcrun simctl runtime delete " + runtime.ID + " --dry-run",
		"READ-ONLY xcrun simctl runtime list",
	})
	engine.Prepare(&plan)
	var said []string
	res := (&engine.Engine{Home: home, Volume: home}).Run(ctx, plan, func(ev engine.Event) {
		if o, ok := ev.(engine.StepOutput); ok {
			said = append(said, o.Line)
		}
	})
	if res.Err != nil || res.Failed >= 0 {
		t.Fatalf("the run failed at step %d: %v\n%s", res.Failed, res.Err, strings.Join(said, "\n"))
	}
	if text := strings.Join(said, "\n"); !strings.Contains(text, "Would delete") || !strings.Contains(text, runtime.ID) {
		t.Fatalf("simctl did not say what it would delete:\n%s", text)
	}

	if items, err = r.Inspect(ctx); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Meta[MetaKind] == KindDevice {
			t.Fatalf("%s is still in the sandbox's set", it.Title)
		}
	}
	same(t, machine(t), before)
}
