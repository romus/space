//go:build darwin

package simulators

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

// The testdata has the shape simctl of Xcode 27.2 printed on a Mac with four
// iOS runtimes, cut down to a few devices, with made-up identifiers.

const (
	rt264 = "A0000001-0000-4000-8000-000000000000"
	rt265 = "A0000002-0000-4000-8000-000000000000"
	rt270 = "A0000003-0000-4000-8000-000000000000"
	rt271 = "A0000004-0000-4000-8000-000000000000"
	twin  = "A0000009-0000-4000-8000-000000000000"
)

func udid(n int) string {
	return "D000000" + string(rune('0'+n)) + "-0000-4000-8000-000000000000"
}

// fakeRunner answers simctl from recorded output. The device set of a
// sandboxed run is written as ~set in the command lines it compares.
type fakeRunner struct {
	developer string            // what xcode-select names; "" when it fails
	home      string            // the home folder of the test
	replies   map[string]string // command line → testdata file
	calls     []string
}

func (f *fakeRunner) LookPath(name string) (string, error) { return "/usr/bin/" + name, nil }

func (f *fakeRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	line = strings.ReplaceAll(line, filepath.Join(f.home, "Library/Developer/CoreSimulator/Devices"), "~set")
	f.calls = append(f.calls, line)
	if line == "xcode-select -p" {
		if f.developer == "" {
			return nil, errors.New("exit status 2")
		}
		return []byte(f.developer + "\n"), nil
	}
	file, ok := f.replies[line]
	if !ok {
		return nil, errors.New("unexpected command: " + line)
	}
	return os.ReadFile(filepath.Join("testdata", file))
}

func replies(runtimes, devices string) map[string]string {
	return map[string]string{
		"xcrun simctl runtime list -j":            runtimes,
		"xcrun simctl --set ~set list devices -j": devices,
		"xcrun simctl list devices -j":            devices,
	}
}

// setup makes a home folder with a device set and a developer folder that
// has simctl. The home is not the real one, so the run is a sandboxed one.
func setup(t *testing.T, runtimes, devices string) (*Recipe, *fakeRunner) {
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
	run := &fakeRunner{developer: developer, home: home, replies: replies(runtimes, devices)}
	r := &Recipe{}
	if !r.Detect(context.Background(), recipe.Env{Home: home, Run: run, Now: time.Now}) {
		t.Fatal("the recipe should detect the device set and simctl")
	}
	return r, run
}

func inspect(t *testing.T, runtimes, devices string) (*Recipe, []recipe.Item) {
	t.Helper()
	r, _ := setup(t, runtimes, devices)
	items, err := r.Inspect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r, items
}

// find returns the item with this ID.
func find(t *testing.T, items []recipe.Item, id string) recipe.Item {
	t.Helper()
	for _, it := range items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("no item %s", id)
	return recipe.Item{}
}

// lines writes a plan as "TAG command", the device set as ~set.
func lines(r *Recipe, p recipe.Plan) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Tag()+" "+strings.ReplaceAll(strings.Join(s.Cmd, " "), r.devicesDir(), "~set"))
	}
	return out
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestDetect(t *testing.T) {
	home, developer := t.TempDir(), t.TempDir()
	run := &fakeRunner{developer: developer, home: home}
	env := recipe.Env{Home: home, Run: run, Now: time.Now}
	r := &Recipe{}
	if r.Detect(context.Background(), env) {
		t.Fatal("detected without a device set")
	}
	if len(run.calls) != 0 {
		t.Fatalf("a home without simulators must not run anything, ran %v", run.calls)
	}
	if err := os.MkdirAll(filepath.Join(home, "Library/Developer/CoreSimulator/Devices"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r.Detect(context.Background(), env) {
		t.Fatal("detected with developer tools that have no simctl")
	}
	run.developer = ""
	if r.Detect(context.Background(), env) {
		t.Fatal("detected without developer tools")
	}
	for _, call := range run.calls {
		if strings.HasPrefix(call, "xcrun") {
			t.Fatalf("xcrun was run before the developer tools were found: %v", run.calls)
		}
	}
}

// On the real home the device set is the one CoreSimulator uses by itself,
// so no command names a set. HOME is what tells the real home from a
// sandbox; nothing is run here.
func TestTheRealHomeIsNotASandbox(t *testing.T) {
	r, run := setup(t, "runtimes.json", "devices.json")
	t.Setenv("HOME", run.home)
	if !r.Detect(context.Background(), recipe.Env{Home: run.home, Run: run, Now: time.Now}) || r.Sandboxed() {
		t.Fatalf("detected, sandboxed = %v; want the real home", r.Sandboxed())
	}
	run.calls = nil
	if _, err := r.Inspect(context.Background()); err != nil {
		t.Fatal(err)
	}
	same(t, run.calls, []string{"xcrun simctl runtime list -j", "xcrun simctl list devices -j"})
}

func TestInspect(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices.json")
	var titles []string
	for _, it := range items {
		if it.Default {
			t.Fatalf("%s is part of the default selection; nothing may be", it.Title)
		}
		if it.Meta[MetaKind] == KindRuntime {
			titles = append(titles, it.Title+" "+it.Meta[MetaBuild])
		}
	}
	same(t, titles, []string{"iOS 27.1 24A94425", "iOS 27.0 24A434", "iOS 26.5 23F77", "iOS 26.4.1 23E254a"})
	if len(recipe.DefaultSelection(items)) != 0 {
		t.Fatal("the default selection is not empty")
	}
	if got, want := r.Summary(items), "4 runtimes · 10 devices · 57.6 GB"; got != want {
		t.Fatalf("summary %q, want %q", got, want)
	}

	d := find(t, items, udid(7))
	if d.Title != "iPhone 17 Pro" || d.Meta[MetaName] != "iOS 26.5" || d.Bytes != 3693662208 || d.Locked != "" {
		t.Fatalf("device: %+v", d)
	}
	if want := "/Users/me/Library/Developer/CoreSimulator/Devices/" + udid(7); d.Path != want {
		t.Fatalf("device path %q, want %q", d.Path, want)
	}
	// Within a runtime: the image, then its devices by size.
	i := slices.IndexFunc(items, func(it recipe.Item) bool { return it.ID == rt265 })
	same(t, []string{items[i+1].ID, items[i+2].ID, items[i+3].ID}, []string{udid(7), udid(8), udid(9)})
}

func TestARuntimeTakesItsDevices(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices.json")
	r.set = "" // the real home: the default device set, runtimes are deleted
	p, err := r.Plan([]recipe.Item{find(t, items, rt265)}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	same(t, lines(r, p), []string{
		"IRREVERSIBLE xcrun simctl delete " + udid(7) + " " + udid(8) + " " + udid(9),
		"IRREVERSIBLE xcrun simctl runtime delete " + rt265,
		"READ-ONLY xcrun simctl runtime list",
	})
	if p.Steps[0].Title != "Remove 3 iOS 26.5 devices" || p.Steps[1].Title != "Remove the iOS 26.5 runtime" {
		t.Fatalf("titles: %q, %q", p.Steps[0].Title, p.Steps[1].Title)
	}
	if want := int64(8494282293 + 3693662208 + 2529828864 + 1631420416); p.Reclaim != want {
		t.Fatalf("reclaim %d, want %d", p.Reclaim, want)
	}
	same(t, p.Summary, []string{"devices removed\t3", "runtimes removed\t1"})
}

func TestDevicesAlone(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices.json")
	r.set = ""
	sel := []recipe.Item{find(t, items, udid(8)), find(t, items, udid(1))}
	p, err := r.Plan(sel, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// One step for each runtime, in the order of the screen; no runtime goes.
	same(t, lines(r, p), []string{
		"IRREVERSIBLE xcrun simctl delete " + udid(1),
		"IRREVERSIBLE xcrun simctl delete " + udid(8),
	})
	if p.Steps[0].Title != "Remove 1 iOS 27.0 device" {
		t.Fatalf("title %q", p.Steps[0].Title)
	}
	if want := int64(2790699008 + 2529828864); p.Reclaim != want {
		t.Fatalf("reclaim %d, want %d", p.Reclaim, want)
	}
}

func TestASandboxedRunLeavesTheRuntimes(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices.json")
	if !r.Sandboxed() {
		t.Fatal("a home that is not the real one must be a sandboxed run")
	}
	p, err := r.Plan([]recipe.Item{find(t, items, rt271)}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	same(t, lines(r, p), []string{
		"IRREVERSIBLE xcrun simctl --set ~set delete D0000010-0000-4000-8000-000000000000",
		"READ-ONLY xcrun simctl runtime delete " + rt271 + " --dry-run",
		"READ-ONLY xcrun simctl runtime list",
	})
	if p.Steps[1].Title != "Would remove the iOS 27.1 runtime" {
		t.Fatalf("title %q", p.Steps[1].Title)
	}
	if p.Reclaim != 4051390464 {
		t.Fatalf("reclaim %d: a runtime that stays frees nothing", p.Reclaim)
	}
	same(t, p.Summary, []string{"devices removed\t1"})
}

func TestARunningSimulatorLocksItsRuntime(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices-booted.json")
	device, runtime := find(t, items, udid(4)), find(t, items, rt264)
	if device.Locked != "booted" {
		t.Fatalf("device locked %q", device.Locked)
	}
	if runtime.Locked != "iPhone 17 Pro is booted" {
		t.Fatalf("runtime locked %q", runtime.Locked)
	}
	for _, sel := range [][]recipe.Item{{device}, {runtime}} {
		if _, err := r.Plan(sel, recipe.Options{}); err == nil {
			t.Fatalf("a plan was made for %s, which is locked", sel[0].Title)
		}
	}
	// Its other devices can still go, and so can another runtime.
	if _, err := r.Plan([]recipe.Item{find(t, items, udid(5)), find(t, items, rt265)}, recipe.Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestOddRuntimes(t *testing.T) {
	r, items := inspect(t, "runtimes-odd.json", "devices.json")
	r.set = ""
	if got := find(t, items, rt264).Locked; got != "part of Xcode" {
		t.Fatalf("a runtime that cannot be deleted is locked %q", got)
	}
	// Two images carry one identifier: both go, each under its own version.
	p, err := r.Plan([]recipe.Item{find(t, items, rt265)}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	same(t, lines(r, p), []string{
		"IRREVERSIBLE xcrun simctl delete " + udid(7) + " " + udid(8) + " " + udid(9),
		"IRREVERSIBLE xcrun simctl runtime delete " + twin,
		"IRREVERSIBLE xcrun simctl runtime delete " + rt265,
		"READ-ONLY xcrun simctl runtime list",
	})
	if p.Steps[0].Title != "Remove 3 iOS 26.5.1 devices" || p.Steps[1].Title != "Remove the iOS 26.5.1 runtime" ||
		p.Steps[2].Title != "Remove the iOS 26.5 runtime" {
		t.Fatalf("titles: %q, %q, %q", p.Steps[0].Title, p.Steps[1].Title, p.Steps[2].Title)
	}
}

func TestDevicesWithoutARuntime(t *testing.T) {
	r, items := inspect(t, "runtimes.json", "devices-orphans.json")
	r.set = ""
	orphan := find(t, items, udid(7))
	if orphan.Meta[MetaName] != "iOS 18.2" || orphan.Locked != "" {
		t.Fatalf("orphan: %+v", orphan)
	}
	if last := items[len(items)-1]; last.Group != orphan.Group {
		t.Fatalf("the oldest runtime goes last, got %s", last.Meta[MetaName])
	}
	p, err := r.Plan([]recipe.Item{orphan, find(t, items, rt271)}, recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// iOS 27.1 has no device here, iOS 18.2 has no image.
	same(t, lines(r, p), []string{
		"IRREVERSIBLE xcrun simctl runtime delete " + rt271,
		"IRREVERSIBLE xcrun simctl delete " + udid(7),
		"READ-ONLY xcrun simctl runtime list",
	})
}

func TestNothingMarked(t *testing.T) {
	r, _ := inspect(t, "runtimes.json", "devices.json")
	if _, err := r.Plan(nil, recipe.Options{}); err == nil || err.Error() != "nothing is marked" {
		t.Fatalf("err = %v", err)
	}
}

func TestUnused(t *testing.T) {
	_, items := inspect(t, "runtimes.json", "devices.json")
	group := func(id string) string { return find(t, items, id).Group }
	// iOS 27.0 has no date of its own; one of its devices ran on 2 December.
	if got := LastUsed(group(rt270), items).Format(time.DateOnly); got != "2026-12-02" {
		t.Fatalf("last used %s", got)
	}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	if Unused(group(rt271), items, now) {
		t.Fatal("iOS 27.1 ran eleven days ago")
	}
	if !Unused(group(rt271), items, now.AddDate(0, 0, 30)) {
		t.Fatal("iOS 27.1 would not have run for forty-one days")
	}
}

func TestNames(t *testing.T) {
	for group, want := range map[string]string{
		"com.apple.CoreSimulator.SimRuntime.iOS-26-5":     "iOS 26.5",
		"com.apple.CoreSimulator.SimRuntime.watchOS-11-2": "watchOS 11.2",
		"com.apple.CoreSimulator.SimRuntime.xrOS-2-0":     "visionOS 2.0",
	} {
		if got := nameOf(group); got != want {
			t.Errorf("nameOf(%s) = %q, want %q", group, got, want)
		}
	}
	if !older("26.5", "26.10") || older("27.0", "26.5") || !older("26.4", "26.4.1") {
		t.Error("versions are compared as text")
	}
}
