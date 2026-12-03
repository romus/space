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

	"github.com/romus/space/internal/recipes/simulators"
	"github.com/romus/space/internal/ui/theme"
	"github.com/romus/space/pkg/recipe"
)

// recordedSimctl answers simctl from the recipe's recorded output.
type recordedSimctl struct{ developer, runtimes, devices string }

func (recordedSimctl) LookPath(name string) (string, error) { return "/usr/bin/" + name, nil }

func (r recordedSimctl) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	file := ""
	switch {
	case line == "xcode-select -p":
		return []byte(r.developer + "\n"), nil
	case line == "xcrun simctl runtime list -j":
		file = r.runtimes
	case strings.HasPrefix(line, "xcrun simctl ") && strings.HasSuffix(line, " list devices -j"):
		file = r.devices
	default:
		return nil, errors.New("unexpected: " + line)
	}
	return os.ReadFile(filepath.Join("../../recipes/simulators/testdata", file))
}

// simScreen opens the screen on recorded simulators. The home is a
// temporary folder. Unless the run is to be a sandboxed one, HOME names it
// too, which is how the recipe tells the real home from a sandbox; nothing
// is run either way.
func simScreen(t *testing.T, sandboxed bool, runtimes, devices string) (*Simulators, *Ctx) {
	t.Helper()
	home, developer := t.TempDir(), t.TempDir()
	for _, dir := range []string{
		filepath.Join(home, "Library/Developer/CoreSimulator/Devices"),
		filepath.Join(developer, "usr/bin"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(developer, "usr/bin/simctl"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if !sandboxed {
		t.Setenv("HOME", home)
	}
	c := testCtx(theme.DarkTheme())
	c.Paths.Home = home
	c.Env = recipe.Env{
		Home: home, Run: recordedSimctl{developer, runtimes, devices},
		Now: func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) },
	}
	r := &simulators.Recipe{}
	if !r.Detect(context.Background(), c.Env) {
		t.Fatal("not detected")
	}
	if r.Sandboxed() != sandboxed {
		t.Fatalf("sandboxed = %v, want %v", r.Sandboxed(), sandboxed)
	}
	items, err := r.Inspect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return NewSimulators(c, &RecipeState{R: r, Items: items, Loaded: true}), c
}

// planOf presses enter and returns the plan screen it opens.
func planOf(t *testing.T, s Screen, c *Ctx) string {
	t.Helper()
	_, cmd := s.Update(pressMsg("enter"))
	if cmd == nil {
		t.Fatal("enter did not open a plan")
	}
	msg, ok := cmd().(PushMsg)
	if !ok {
		t.Fatalf("enter returned %T", cmd())
	}
	return text(t, msg.Screen, c)
}

func TestSimulatorsList(t *testing.T) {
	s, c := simScreen(t, false, "runtimes.json", "devices.json")
	golden(t, "simulators.golden", plain(t, s, c))

	// Nothing is marked when the screen opens, and enter says so.
	if strings.Contains(text(t, s, c), "[✓]") {
		t.Fatal("something is marked before the user marked it")
	}
	if _, cmd := s.Update(pressMsg("enter")); cmd != nil {
		t.Fatal("enter with nothing marked must not open a plan")
	}
	wantAll(t, text(t, s, c), "Nothing is marked.")

	for _, size := range [][2]int{{80, 20}, {96, 24}, {160, 50}} {
		c.W, c.H = size[0], size[1]
		text(t, s, c)
	}
}

func TestSimulatorsDevices(t *testing.T) {
	s, c := simScreen(t, false, "runtimes.json", "devices.json")
	// Two of the three devices of iOS 26.5; the runtime stays.
	var scr Screen = s
	scr = press(press(press(press(press(scr, "j"), "j"), "l"), " "), " ")
	golden(t, "simulators_devices.golden", plain(t, scr, c))
	scr = press(scr, "esc")
	wantAll(t, text(t, scr, c), "[–] iOS 26.5", "2 of 3", "0 runtimes · 2 devices · 6.2 GB")
	plan := planOf(t, scr, c)
	wantAll(t, plan, "Recipes › Simulators › Plan", "Remove 2 iOS 26.5 devices", "xcrun simctl delete D0000007")
	if strings.Contains(plan, "runtime") {
		t.Fatalf("a runtime is in a plan for devices alone:\n%s", plan)
	}
	// n on the list takes every mark back.
	wantAll(t, text(t, press(scr, "n"), c), "nothing is marked")
}

func TestSimulatorsRuntime(t *testing.T) {
	s, c := simScreen(t, false, "runtimes.json", "devices.json")
	var scr Screen = s
	// ␣ on iOS 27.1 takes the runtime and its one device.
	scr = press(scr, " ")
	wantAll(t, text(t, scr, c), "[✓] iOS 27.1", "1 runtime · 1 device · 11.9 GB")
	wantAll(t, planOf(t, scr, c), "Remove 1 iOS 27.1 device", "Remove the iOS 27.1 runtime",
		"xcrun simctl runtime delete A0000004", "IRREVERSIBLE")

	// Its devices all show as going, and cannot be unmarked one by one.
	scr = press(press(scr, "k"), "l")
	wantAll(t, text(t, scr, c), "Simulators › iOS 27.1", "[✓] iPhone Duo", "goes with the runtime", "every device here goes with it")
	scr = press(scr, " ")
	wantAll(t, text(t, scr, c), "They go with the runtime — unmark iOS 27.1 on the list first", "[✓] iPhone Duo")

	// ␣ on the list again takes the mark back.
	scr = press(press(scr, "esc"), " ")
	wantAll(t, text(t, scr, c), "[ ] iOS 27.1")
}

func TestSimulatorsSandboxed(t *testing.T) {
	s, c := simScreen(t, true, "runtimes.json", "devices.json")
	var scr Screen = s
	wantAll(t, text(t, scr, c), "A sandboxed run")
	// The image stays in a sandboxed run, so it is not counted as freed.
	scr = press(scr, " ")
	wantAll(t, text(t, scr, c), "[✓] iOS 27.1", "1 runtime · 1 device · 4.1 GB")
	plan := planOf(t, scr, c)
	wantAll(t, plan, "Would remove the iOS 27.1 runtime", "--dry-run", "--set")
	if strings.Contains(plan, "Remove the iOS 27.1 runtime") {
		t.Fatalf("a sandboxed run would delete a runtime:\n%s", plan)
	}
}

func TestSimulatorsLocks(t *testing.T) {
	s, c := simScreen(t, false, "runtimes-odd.json", "devices-booted.json")
	var scr Screen = s
	// iOS 26.4.1 came with Xcode here and one of its simulators is running.
	wantAll(t, text(t, scr, c), " ○  iOS 26.4.1", "part of Xcode")
	scr = press(press(press(press(scr, "G"), " "), "G"), "l")
	wantAll(t, text(t, scr, c), " ○  iPhone 17 Pro ", "booted")

	// "a" marks what is free to go; the running one stays.
	scr = press(scr, "a")
	wantAll(t, text(t, scr, c), " ○  iPhone 17 Pro ", "[✓] iPhone 17 Pro Max", "[✓] iPhone 17e", "0 runtimes · 2 devices")
	scr = press(scr, "esc")
	wantAll(t, text(t, scr, c), "[–] iOS 26.4.1", "2 of 3")
}

func TestSimulatorsWithoutARuntime(t *testing.T) {
	s, c := simScreen(t, false, "runtimes.json", "devices-orphans.json")
	var scr Screen = s
	wantAll(t, text(t, scr, c), "iOS 18.2", "runtime not installed")
	// ␣ there marks the devices: there is no image to remove.
	scr = press(press(scr, "G"), " ")
	wantAll(t, text(t, scr, c), "[✓] iOS 18.2", "0 runtimes · 2 devices")
	scr = press(scr, " ")
	wantAll(t, text(t, scr, c), "[ ] iOS 18.2", "nothing is marked")
}
