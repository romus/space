//go:build darwin

package screens

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/romus/space/internal/config"
	"github.com/romus/space/internal/engine"
	"github.com/romus/space/internal/recipes/podman"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/internal/suggest"
	"github.com/romus/space/internal/ui/theme"
	"github.com/romus/space/pkg/recipe"
)

// drawn are the findings of the Suggestions artboard.
func drawn(home string, now time.Time) []suggest.Finding {
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }
	one := func(id string, g suggest.Group, k suggest.Kind, title, why, path string, bytes int64, days int) suggest.Finding {
		name := path[strings.LastIndex(path, "/")+1:]
		return suggest.Finding{ID: id, Group: g, Kind: k, Title: title, Why: why, Bytes: bytes, About: "About " + title + ".",
			Entries: []suggest.Entry{{Name: name, Path: home + path, Bytes: bytes, When: ago(days)}}}
	}
	many := func(f suggest.Finding, days int, each []int64, names ...string) suggest.Finding {
		for i, n := range names {
			f.Entries = append(f.Entries, suggest.Entry{Name: n, Path: home + strings.ReplaceAll(f.About, "*", n), Bytes: each[i], When: ago(days + i)})
			f.Bytes += each[i]
		}
		return f
	}
	installers := many(suggest.Finding{ID: "installers", Group: suggest.Look, Kind: suggest.Installers,
		Title: "Installers in Downloads × 3", Why: ".dmg .iso .xip · none opened in 45 days", About: "/Downloads/*"},
		45, []int64{6e9, 2.4e9, 1e9}, "Xcode_16.1.xip", "ubuntu.iso", "tool.dmg")
	installers.About = "Needed once."
	modules := many(suggest.Finding{ID: "node_modules", Group: suggest.Look, Kind: suggest.Modules,
		Title: "node_modules in 4 projects", Why: "projects not touched for 8 months", About: "/work/*/node_modules"},
		240, []int64{2e9, 1.5e9, 1e9, 6e8}, "old-landing", "next-demo", "pdf-tool", "shop")
	modules.About = "Nothing in them changed since April 2026. An install with their lock files brings them back."
	list := []suggest.Finding{
		one("npm", suggest.Safe, suggest.Cache, "npm cache", "~/.npm/_cacache · refilled on the next install", "/.npm/_cacache", 4.2e9, 1),
		one("xcode", suggest.Safe, suggest.Cache, "Xcode build output", "DerivedData · Xcode rebuilds it", "/Library/Developer/Xcode/DerivedData", 2.9e9, 1),
		one("pip", suggest.Safe, suggest.Cache, "pip cache", "~/Library/Caches/pip · refilled on the next install", "/Library/Caches/pip", 9e8, 1),
		installers, modules,
		one("file:~/Movies/march.mov", suggest.Yours, suggest.File, "march.mov", "not opened in 241 days · ~/Movies", "/Movies/march.mov", 14.2e9, 241),
	}
	suggest.Sort(list)
	return list
}

// suggestScreen is the overview with a finished scan and the drawn findings.
func suggestScreen(t *testing.T, found []suggest.Finding) (*Overview, *Ctx) {
	t.Helper()
	c := testCtx(theme.DarkTheme())
	c.State = config.LoadState(config.Paths{StateDir: t.TempDir()})
	rec := &podman.Recipe{}
	rec.Detect(t.Context(), recipe.Env{Home: c.Home(), Run: recorded{}, Now: c.Now})
	o := &Overview{c: c, ffocus: -1, marks: map[string]recipe.Item{}, sc: &scan.Scanner{}, cwd: &scan.Dir{Name: c.Root}, wasDone: true,
		listing: map[string][]scan.Entry{}, nm: map[*scan.Dir]string{}}
	o.recipes = []*RecipeState{{R: rec, Loaded: true, Items: []recipe.Item{{ID: "img", Group: podman.Images, Bytes: 6.4e9, Default: true}}}}
	o.sug.reset()
	if found != nil {
		o.Update(suggestMsg{sc: o.sc, found: found, at: c.Now()})
	}
	return o, c
}

func trimmed(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestSuggestionsScreen(t *testing.T) {
	o, c := suggestScreen(t, drawn("/Users/me", testCtx(nil).Now()))
	press(o, "4")
	for range 5 {
		press(o, "j") // onto node_modules, the row the artboard highlights
	}
	s := text(t, o, c)
	golden(t, "suggest.golden", trimmed(s))
	wantAll(t, s, "Suggestions 7", "checked just now",
		"SAFE TO CLEAR", "[✓] ● npm cache", "WORTH A LOOK", "◆ Unused Podman images", "opens the recipe",
		"[ ]   node_modules in 4 projects", "YOURS", " ○    march.mov",
		"old-landing, next-demo, pdf-tool, +1", "3 marked · 8.0 GB", "plan")

	for _, size := range [][2]int{{76, 20}, {92, 24}, {160, 50}} {
		c.W, c.H = size[0], size[1]
		text(t, o, c)
		wantAll(t, text(t, o, c), "Suggestions 7", "node_modules in 4")
	}
}

func TestSuggestionsTabOpensOnlyWithSomethingToShow(t *testing.T) {
	// Looking: a spinner, and tab goes round it.
	o, c := suggestScreen(t, nil)
	wantAll(t, text(t, o, c), "Suggestions ⠋")
	for _, k := range []string{"4", "tab", "tab", "tab"} {
		o.stepOrPress(k)
		if o.tab == TabSuggest {
			t.Fatalf("%q opened the tab while it is still looking", k)
		}
	}
	if o.tab != TabFolders {
		t.Fatalf("three tabs forward end on tab %d, want Folders again", o.tab)
	}

	// Nothing found: grey for good, without a zero.
	o.recipes = nil
	o.Update(suggestMsg{sc: o.sc, at: c.Now()})
	s := text(t, o, c)
	press(o, "4")
	if o.tab == TabSuggest || strings.Contains(s, "Suggestions 0") || strings.Contains(s, "Suggestions ⠋") {
		t.Fatalf("nothing to open:\n%s", s)
	}

	// Found: a count, and nothing else changes on the screen.
	o, c = suggestScreen(t, drawn("/Users/me", c.Now()))
	if o.tab != TabFolders {
		t.Fatal("findings must not take the user anywhere")
	}
	o.prog.Done = true
	wantAll(t, text(t, o, c), "Suggestions 7", "7 suggestions · 28.9 GB")
	o.stepOrPress("shift+tab")
	if o.tab != TabSuggest {
		t.Fatal("shift+tab from Folders opens the last tab")
	}

	// Findings of a scan that has been replaced are about old sizes.
	o.sc = &scan.Scanner{}
	o.sug.reset()
	o.Update(suggestMsg{sc: &scan.Scanner{}, found: drawn("/Users/me", c.Now())})
	if o.sug.ready {
		t.Fatal("took findings of another scan")
	}
}

// stepOrPress presses a key that pressMsg does not know by name.
func (o *Overview) stepOrPress(k string) {
	switch k {
	case "tab":
		o.stepTab(1)
	case "shift+tab":
		o.stepTab(-1)
	default:
		press(o, k)
	}
}

// onto moves the cursor to the first finding of a kind.
func onto(t *testing.T, o *Overview, k suggest.Kind) {
	t.Helper()
	for range o.sug.list {
		if o.sug.list[o.sug.cur].Kind == k {
			return
		}
		press(o, "j")
	}
	t.Fatalf("no finding of kind %v", k)
}

func TestDontSuggestAgainIsRemembered(t *testing.T) {
	o, c := suggestScreen(t, drawn("/Users/me", testCtx(nil).Now()))
	press(o, "4")
	press(o, "x") // npm, marked in advance
	s := text(t, o, c)
	wantAll(t, s, "Suggestions 6", "1 hidden", "2 marked · 3.8 GB", "Won’t be suggested again")
	if strings.Contains(s, "npm cache") {
		t.Fatalf("still listed:\n%s", s)
	}
	press(o, "h")
	wantAll(t, text(t, o, c), "npm cache", "hidden · press x to suggest it again")
	if press(o, "g"); o.sug.list[o.sug.cur].ID != "npm" {
		t.Fatalf("the cursor is on %q", o.sug.list[o.sug.cur].ID)
	}
	press(o, " ")
	if o.sug.marks["npm"] {
		t.Fatal("something hidden cannot be marked")
	}
	if o.c.State.IsSuggested("npm") {
		t.Fatal("not remembered")
	}
	press(o, "x")
	if !o.c.State.IsSuggested("npm") || len(o.sug.hidden) != 0 {
		t.Fatal("x on a hidden row brings it back")
	}

	// With everything hidden the tab stays open: it is the way back.
	press(o, "h") // back to the plain list: x takes the row away each time
	for range len(o.sug.all) {
		press(o, "x")
	}
	wantAll(t, text(t, o, c), "Everything found here is hidden", "7 hidden")
	if !o.sug.open() {
		t.Fatal("there would be no way to bring anything back")
	}
}

func TestWhatSuggestionsDoNotMark(t *testing.T) {
	o, c := suggestScreen(t, drawn("/Users/me", testCtx(nil).Now()))
	press(o, "4")
	onto(t, o, suggest.Recipe)
	_, cmd := o.Update(pressMsg(" "))
	if cmd == nil || len(o.sug.marks) != 3 {
		t.Fatal("space on a recipe opens it and marks nothing")
	}
	if msg, ok := cmd().(PushMsg); !ok {
		t.Fatal("want the recipe's screen")
	} else if _, ok := msg.Screen.(*Podman); !ok {
		t.Fatalf("got %T", msg.Screen)
	}
	press(o, "G")
	press(o, " ")
	wantAll(t, text(t, o, c), "This one is yours", "3 marked")
}

func TestWhyListsEveryPath(t *testing.T) {
	o, c := suggestScreen(t, drawn("/Users/me", testCtx(nil).Now()))
	press(o, "4")
	onto(t, o, suggest.Modules)
	_, cmd := o.Update(pressMsg("l"))
	s := text(t, cmd().(PushMsg).Screen, c)
	wantAll(t, s, "Suggestions › node_modules in 4 projects", "projects not touched for 8 months", "since April 2026",
		"LAST CHANGED", "~/work/old-landing/node_modules", "~/work/shop/node_modules", "600 MB", "243 days ago")
}

// suggestPlan opens the plan with the installers marked.
func suggestPlan(t *testing.T) (*Plan, *Ctx) {
	t.Helper()
	o, c := suggestScreen(t, drawn("/Users/me", testCtx(nil).Now()))
	press(o, "4")
	for _, id := range []string{"installers", "node_modules"} {
		o.sug.marks[id] = true
	}
	_, cmd := o.Update(pressMsg("enter"))
	return cmd().(PushMsg).Screen.(*Plan), c
}

func TestPlanAsksForAWord(t *testing.T) {
	p, c := suggestPlan(t)
	p.cur = 2
	for _, k := range []string{"d", "e", "l", "e"} {
		press(p, k)
	}
	s := text(t, p, c)
	golden(t, "suggest_plan.golden", trimmed(s))
	wantAll(t, s, "Suggestions › Plan", "Clear 3 caches", "Remove node_modules in 4 projects", "Delete 3 installers",
		"IRREVERSIBLE", "Step 3 can’t be undone: 9.4 GB will not go to the Trash.", "Type delete to allow it", "dele▍",
		"or 1 — installers to the Trash instead", "⏎ run and reclaim ≈ 22.5 GB")

	if _, cmd := p.Update(pressMsg("enter")); cmd != nil {
		t.Fatal("half a word must not run the plan")
	}
	wantAll(t, text(t, p, c), "Type delete first")
	if !p.Typing() {
		t.Fatal("t belongs to the field now, not to the theme")
	}
	press(p, "t")
	press(p, "e")
	press(p, "e") // one letter too many is not taken
	if !p.allowed() {
		t.Fatalf("typed %q", p.word)
	}
	if _, cmd := p.Update(pressMsg("enter")); cmd == nil {
		t.Fatal("the whole word runs the plan with one enter")
	}
}

func TestThePlanFieldLeavesOtherKeysAlone(t *testing.T) {
	p, c := suggestPlan(t)
	if p.Typing() {
		t.Fatal("before its first letter the field takes nothing")
	}
	if _, cmd := p.Update(pressMsg("c")); cmd == nil || p.word != "" {
		t.Fatal("c copies the script")
	}
	press(p, "d")
	press(p, "x")
	press(p, "backspace")
	press(p, "e")
	if p.word != "de" {
		t.Fatalf("typed %q", p.word)
	}
	if _, cmd := p.Update(pressMsg("esc")); cmd != nil || p.word != "" {
		t.Fatal("the first esc clears the field")
	}
	if _, cmd := p.Update(pressMsg("esc")); cmd == nil {
		t.Fatal("the second goes back")
	}

	// To the Trash instead: nothing is irreversible, so nothing to type.
	press(p, "d")
	press(p, "1")
	p.toast = toast{} // "copied" stands where the switch is
	s := text(t, p, c)
	wantAll(t, s, "Move 3 installers to the Trash", "REVERSIBLE", "1 [✓] installers to the Trash")
	if strings.Contains(s, "to allow it") {
		t.Fatalf("still asks:\n%s", s)
	}
	if _, cmd := p.Update(pressMsg("enter")); cmd == nil {
		t.Fatal("one enter is enough")
	}
	script := engine.Script(p.spec.Plan, c.Now())
	wantAll(t, script, "rm -rf -- \\\n  /Users/me/.npm/_cacache", "trash \\\n  /Users/me/Downloads/Xcode_16.1.xip")
}

func TestEveryPlanStillFitsNarrowWindows(t *testing.T) {
	p, c := suggestPlan(t)
	for _, size := range [][2]int{{76, 20}, {92, 24}, {160, 50}} {
		c.W, c.H = size[0], size[1]
		wantAll(t, text(t, p, c), "Type delete to allow it", "Clear 3 caches")
	}
}

func TestHelpFitsTheWindow(t *testing.T) {
	o, c := suggestScreen(t, nil)
	press(o, "?")
	wantAll(t, text(t, o, c), "SUGGESTIONS", "don’t suggest it again", "MARKS", "yours, only shown", "Nothing runs without a plan")
	if strings.Contains(ansi.Strip(strings.Join(o.Lines(), "\n")), "\x1b") {
		t.Fatal("unexpected escape")
	}
}
