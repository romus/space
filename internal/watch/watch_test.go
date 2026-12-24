//go:build darwin

package watch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/romus/space/internal/config"
	"github.com/romus/space/internal/ui/theme"
)

func TestPlistIsWhatLaunchdReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "job.plist")
	for _, s := range Schedules {
		text := plist("/Applications/A & B/space", s, map[string]string{"XDG_STATE_HOME": "/Users/me/<state>"})
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("/usr/bin/plutil", "-lint", path).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", s.ID, out)
		}
	}
	read := func(key string) string {
		out, err := exec.Command("/usr/bin/plutil", "-extract", key, "raw", path).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %s", key, out)
		}
		return strings.TrimSpace(string(out))
	}
	_ = os.WriteFile(path, []byte(plist("/Applications/A & B/space", Schedules[0], map[string]string{"XDG_STATE_HOME": "/Users/me/<state>"})), 0o644)
	for key, want := range map[string]string{
		"Label": Label, "ProgramArguments.0": "/Applications/A & B/space", "ProgramArguments.2": "--check",
		"StartCalendarInterval.Weekday": "1", "StartCalendarInterval.Hour": "10",
		"EnvironmentVariables.XDG_STATE_HOME": "/Users/me/<state>",
	} {
		if got := read(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if strings.Contains(plist("/x", Schedules[0], nil), "RunAtLoad") {
		t.Error("turning it on must not run it")
	}
}

func TestLastingPathSurvivesAnUpdate(t *testing.T) {
	prefix := t.TempDir()
	exe := filepath.Join(prefix, "Cellar/space/1.2.3/bin/space")
	if got := lasting(exe); got != exe {
		t.Fatalf("no link, yet %q", got)
	}
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(prefix, "bin/space")
	if err := os.WriteFile(link, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := lasting(exe); got != link {
		t.Fatalf("got %q, want the link Homebrew keeps", got)
	}
	if got := lasting("/usr/local/bin/space"); got != "/usr/local/bin/space" {
		t.Fatalf("got %q", got)
	}
}

func TestJobStartsAndStops(t *testing.T) {
	var calls []string
	busy := 2
	j := Job{Path: filepath.Join(t.TempDir(), "LaunchAgents", Label+".plist"), Exe: "/usr/local/bin/space",
		Launchctl: func(args ...string) error {
			calls = append(calls, args[0])
			if args[0] == "bootstrap" && busy > 0 {
				busy--
				return errors.New("Input/output error") // the old job is still going away
			}
			return nil
		}}
	if j.On() {
		t.Fatal("on before anything was done")
	}
	if err := j.Start(Schedules[0]); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(calls, " "); got != "bootout bootstrap bootstrap bootstrap" || !j.On() {
		t.Fatalf("calls %q, on %v", got, j.On())
	}
	if err := j.Stop(); err != nil || j.On() {
		t.Fatalf("stop: %v, on %v", err, j.On())
	}
	if err := j.Stop(); err != nil {
		t.Fatal("stopping twice is not an error:", err)
	}

	busy = 100
	if err := j.Start(Schedules[0]); err == nil || j.On() {
		t.Fatalf("launchd refused, yet err = %v and on = %v", err, j.On())
	}
}

func TestSandboxNeverReachesLaunchd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SPACE_HOME", home)
	paths, err := config.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	j, err := NewJob(paths)
	if err != nil {
		t.Fatal(err)
	}
	if j.Launchctl != nil || !strings.HasPrefix(j.Path, paths.Home+"/") {
		t.Fatalf("a sandbox must keep to itself: %+v", j)
	}
}

func TestCheckCountsWhatTheTabWouldMark(t *testing.T) {
	home := t.TempDir()
	put := func(rel string, size int) {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(".npm/_cacache/blob", 400<<10)
	put("Library/Caches/pip/x", 300<<10)
	put("Library/Caches/Google/x", 900<<10) // not vouched for
	put("Library/Caches/Homebrew/x", 4<<10) // too small
	st := &config.State{}

	r := check(home, st, 500<<10, 100<<10)
	if len(r.Caches) != 2 || !r.Enough || r.Bytes < 700<<10 {
		t.Fatalf("%+v", r)
	}
	if got := r.Details(); got != "npm cache, pip cache. Run space to look: nothing is removed until you do." {
		t.Fatalf("details: %q", got)
	}
	st.SetSuggested("npm", false)
	if r = check(home, st, 500<<10, 100<<10); r.Enough || len(r.Caches) != 1 {
		t.Fatalf("npm was hidden: %+v", r)
	}
	if r = check(t.TempDir(), st, 0, 1); r.Enough {
		t.Fatal("nothing found is never worth a notification")
	}
}

func key(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	}
	return tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
}

func TestForm(t *testing.T) {
	st := &config.State{}
	f := NewForm(Load(st), false, "~/Library/LaunchAgents/dev.space.watch.plist", theme.Dark)
	s := ansi.Strip(f.text())
	for _, want := range []string{"check      ◂ weekly · Mon 10:00 ▸", "tell me if ◂ ≥ 5 GB is safe to clear ▸",
		"it only looks, then notifies", "launchd · ~/Library/LaunchAgents/dev.space.watch.plist", "⏎ turn on"} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q in:\n%s", want, s)
		}
	}
	f.Update(key("o"))
	if f.done {
		t.Fatal("o has nothing to turn off")
	}
	for _, k := range []string{"left", "down", "right"} {
		f.Update(key(k))
	}
	if f.Settings.Schedule.ID != "daily" || f.Settings.GB != 10 {
		t.Fatalf("%+v", f.Settings)
	}
	if _, cmd := f.Update(key("enter")); cmd == nil || f.Choice != TurnOn {
		t.Fatal("enter turns it on")
	}
	if strings.Contains(ansi.Strip(f.text()), "turn on") {
		t.Fatal("what stays on the screen has no keys to press")
	}
	if got := Load(&config.State{Watch: config.Watch{Every: "daily", GB: 10}}); got.Schedule.ID != "daily" || got.GB != 10 {
		t.Fatalf("%+v", got)
	}

	f = NewForm(Load(st), true, "x", theme.Light)
	if s := ansi.Strip(f.text()); !strings.Contains(s, "o turn off") || !strings.Contains(s, "⏎ save") {
		t.Fatalf("it is on already:\n%s", s)
	}
	if f.Update(key("o")); f.Choice != TurnOff {
		t.Fatal("o turns it off")
	}
	f = NewForm(Load(st), true, "x", theme.Light)
	if f.Update(key("esc")); f.Choice != Cancelled || !f.done {
		t.Fatal("esc leaves everything as it is")
	}
}
