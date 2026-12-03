//go:build darwin

// Package simulators cleans the simulators that Xcode installs.
//
// There are two kinds of things. A runtime is the system image of one iOS
// (or watchOS, tvOS, visionOS) version: about 8 GB, kept by macOS outside the
// home folder, downloadable again. A device is one simulated iPhone with the
// apps and data inside it, kept in the home folder. Both are removed through
// simctl, never by hand: CoreSimulator keeps its own list of them.
//
// Runtimes belong to the whole Mac. In a sandboxed run (SPACE_HOME) the
// device commands therefore name the sandbox's own device set, and a runtime
// is only ever asked what it would delete.
package simulators

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/pkg/recipe"
)

// ID is the recipe id.
const ID = "simulators"

// What an item is, in Item.Meta[MetaKind].
const (
	MetaKind    = "kind"
	KindRuntime = "runtime"
	KindDevice  = "device"
	MetaName    = "name"  // the runtime in words: "iOS 26.5"
	MetaBuild   = "build" // a runtime's build: "23F77"
)

func init() { recipe.Register(ID, func() recipe.Recipe { return &Recipe{} }) }

// Recipe is the simulators recipe.
type Recipe struct {
	env recipe.Env
	// set is the device set every device command names, or "" for the one
	// CoreSimulator uses by default. It is set in a sandboxed run.
	set string

	mu    sync.Mutex
	items []recipe.Item // what the last Inspect found
}

func (r *Recipe) ID() string { return ID }

func (r *Recipe) devicesDir() string {
	return filepath.Join(r.env.Home, "Library", "Developer", "CoreSimulator", "Devices")
}

func (r *Recipe) Info() recipe.Info {
	return recipe.Info{
		Name:   "Simulators",
		Path:   r.devicesDir(),
		Source: "built-in",
		Hint:   "xcode simulators",
		Advice: "Don’t rm this — CoreSimulator keeps its own list of these devices. Press r for the recipe: " +
			"it removes devices and runtimes through simctl.",
		About: "Removes the simulator runtimes and devices you pick, through xcrun simctl. A runtime is the system " +
			"image of one iOS version: it lives outside your home folder and Xcode can download it again. A device " +
			"holds the apps and data of one simulator. Nothing is picked for you.",
	}
}

// Sandboxed reports whether the recipe works on a device set of its own and
// leaves the runtimes of the Mac alone.
func (r *Recipe) Sandboxed() bool { return r.set != "" }

// Detect reports Xcode's simulators: a device set in the home folder and a
// simctl to ask. /usr/bin/xcrun is on every Mac and without the developer
// tools only opens a window offering to install them, so it is never run
// before xcode-select has named a developer folder that has simctl.
func (r *Recipe) Detect(ctx context.Context, env recipe.Env) bool {
	r.env = env
	if env.Run == nil {
		return false
	}
	if _, err := os.Stat(r.devicesDir()); err != nil {
		return false
	}
	out, err := env.Run.Output(ctx, "xcode-select", "-p")
	if err != nil {
		return false
	}
	developer := strings.TrimSpace(string(out))
	if _, err := os.Stat(filepath.Join(developer, "usr", "bin", "simctl")); err != nil {
		return false
	}
	r.set = ""
	if home, err := os.UserHomeDir(); err != nil || filepath.Clean(home) != filepath.Clean(env.Home) {
		r.set = r.devicesDir()
	}
	return true
}

// simctl builds the argv of a command that works on devices.
func (r *Recipe) simctl(args ...string) []string {
	argv := []string{"xcrun", "simctl"}
	if r.set != "" {
		argv = append(argv, "--set", r.set)
	}
	return append(argv, args...)
}

// runtimeCmd builds the argv of a command that works on runtimes. They are
// the same for every device set.
func runtimeCmd(args ...string) []string {
	return append([]string{"xcrun", "simctl", "runtime"}, args...)
}

func (r *Recipe) remember(items []recipe.Item) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = items
}

// Items returns what the last Inspect found.
func (r *Recipe) Items() []recipe.Item {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recipe.Item(nil), r.items...)
}

func (r *Recipe) Summary(items []recipe.Item) string {
	var runtimes, devices int
	for _, it := range items {
		switch it.Meta[MetaKind] {
		case KindRuntime:
			runtimes++
		case KindDevice:
			devices++
		}
	}
	if runtimes+devices == 0 {
		return "no simulator is installed"
	}
	return fmt.Sprintf("%s · %s · %s", humanize.Plural(runtimes, "runtime"),
		humanize.Plural(devices, "device"), humanize.Bytes(recipe.Sum(items)))
}
