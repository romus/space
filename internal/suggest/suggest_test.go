//go:build darwin

package suggest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

const (
	kb  = 1 << 10
	day = 24 * time.Hour
)

// home is a home directory made of files with an age.
type home struct {
	t   *testing.T
	dir string
	now time.Time
}

func newHome(t *testing.T) *home {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &home{t: t, dir: dir, now: time.Now()}
}

// file writes a file and gives it an age; its folders get the same age when
// aged is called.
func (h *home) file(rel string, size, days int) {
	h.t.Helper()
	path := filepath.Join(h.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.age(rel, days)
}

func (h *home) age(rel string, days int) {
	h.t.Helper()
	when := h.now.Add(-time.Duration(days) * day)
	if err := os.Chtimes(filepath.Join(h.dir, rel), when, when); err != nil {
		h.t.Fatal(err)
	}
}

// aged gives every folder below rel an age, deepest first.
func (h *home) aged(rel string, days int) {
	h.t.Helper()
	_ = filepath.WalkDir(filepath.Join(h.dir, rel), func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			sub, _ := filepath.Rel(h.dir, path)
			h.age(sub, days)
		}
		return nil
	})
}

// node makes a project with a lock file and node_modules, all of one age.
func (h *home) node(rel string, days int) {
	h.file(rel+"/package.json", 10, days)
	h.file(rel+"/package-lock.json", 10, days)
	h.file(rel+"/src/index.js", 10, days)
	h.file(rel+"/node_modules/lib/index.js", 200*kb, days)
	h.aged(rel, days)
}

func (h *home) analyzeAt(rel string, min int64, recipes ...recipe.Recipe) []Finding {
	h.t.Helper()
	cls := classify.New(h.dir, recipes)
	s, err := scan.New(filepath.Join(h.dir, rel), scan.Options{Opaque: cls.Opaque})
	if err != nil {
		h.t.Fatal(err)
	}
	s.Run(context.Background())
	return Analyze(Input{Scan: s, Class: cls, Home: h.dir, Now: h.now, Min: min})
}

func (h *home) analyze() []Finding { h.t.Helper(); return h.analyzeAt("", 100*kb) }

func find(list []Finding, id string) *Finding {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func ids(list []Finding) string {
	var out []string
	for _, f := range list {
		out = append(out, f.ID)
	}
	return strings.Join(out, " ")
}

func TestKnownCachesAreSafeAndOthersAreNot(t *testing.T) {
	h := newHome(t)
	h.file(".npm/_cacache/blob", 300*kb, 1)
	h.file(".npm/_npx/tool/index.js", 300*kb, 1) // not the cache itself
	h.file("Library/Caches/pip/http/x", 200*kb, 1)
	h.file("Library/Caches/Google/x", 200*kb, 1)
	h.file("Library/Caches/com.apple.Music/x", 200*kb, 1)
	h.file(".cache/huggingface/model", 400*kb, 1)
	h.file("Library/Caches/Homebrew/tiny", 10*kb, 1) // under the limit
	h.file("go/pkg/mod/example.com/x", 300*kb, 1)

	list := h.analyze()
	if got, want := ids(list), "npm pip cache:~/.cache/huggingface cache:~/Library/Caches/Google"; got != want {
		t.Fatalf("found %q, want %q", got, want)
	}
	npm := find(list, "npm")
	if npm.Group != Safe || npm.Entries[0].Path != filepath.Join(h.dir, ".npm/_cacache") {
		t.Fatalf("npm: %+v", npm)
	}
	if npm.Why != "~/.npm/_cacache · refilled on the next install" {
		t.Fatalf("why: %q", npm.Why)
	}
	if other := find(list, "cache:~/.cache/huggingface"); other.Group != Look {
		t.Fatal("a cache space does not know is never marked in advance")
	}
}

// JetBrains keeps Local History among its caches: nothing brings it back.
func TestACacheWithMoreInItIsOnlyShown(t *testing.T) {
	h := newHome(t)
	h.file("Library/Caches/JetBrains/GoLand2026.2/LocalHistory/changes.storageData", 300*kb, 1)
	list := h.analyze()
	if len(list) != 1 || list[0].Group != Yours || list[0].Removable() {
		t.Fatalf("%+v", list)
	}
}

func TestOnlyTheOpenFolderIsLookedAt(t *testing.T) {
	h := newHome(t)
	h.file(".npm/_cacache/blob", 300*kb, 1)
	h.node("work/old", 300)
	if got := ids(h.analyzeAt("work", 100*kb)); got != "node_modules" {
		t.Fatalf("found %q in ~/work", got)
	}
	// The open folder itself cannot be removed, so it is not offered.
	if got := ids(h.analyzeAt(".npm/_cacache", 100*kb)); got != "" {
		t.Fatalf("offered %q: the folder that is open", got)
	}
	// Opened on the project itself, it is still a project.
	list := h.analyzeAt("work/old", 100*kb)
	if len(list) != 1 || list[0].Title != "node_modules in old" {
		t.Fatalf("opened on a project: %+v", list)
	}
}

func TestNodeModulesOnlyFromProjectsLeftAlone(t *testing.T) {
	h := newHome(t)
	h.node("work/old-landing", 300)
	h.node("work/next-demo", 250)
	h.node("work/active", 10)

	// Edited in place: the folder looks old, the file does not.
	h.node("work/edited", 300)
	h.file("work/edited/src/index.js", 10, 5)
	h.age("work/edited/src", 300)

	// A commit is work too.
	h.node("work/committed", 300)
	h.file("work/committed/.git/index", 10, 3)
	h.age("work/committed/.git", 3)
	h.age("work/committed", 300)

	// Nothing says how to bring these back.
	h.file("work/no-lock/package.json", 10, 300)
	h.file("work/no-lock/node_modules/lib/x", 200*kb, 300)
	h.aged("work/no-lock", 300)
	h.node(".vscode/extensions/tool", 300)
	h.node("Library/Application Support/App/plugin", 300)

	// A workspace: the lock file at the top covers its packages.
	h.node("work/mono", 300)
	h.file("work/mono/packages/ui/package.json", 10, 300)
	h.file("work/mono/packages/ui/node_modules/lib/x", 100*kb, 300)
	h.aged("work/mono", 300)

	f := find(h.analyze(), "node_modules")
	if f == nil {
		t.Fatal("nothing found")
	}
	var got []string
	for _, e := range f.Entries {
		got = append(got, e.Name)
	}
	if s := strings.Join(got, " "); s != "mono next-demo old-landing mono/packages/ui" {
		t.Fatalf("entries: %q", s)
	}
	if f.Title != "node_modules in 3 projects" || f.Group != Look {
		t.Fatalf("title %q, group %v", f.Title, f.Group)
	}
	if f.Why != "projects not touched for 8 months" {
		t.Fatalf("why: %q — the most recent one counts", f.Why)
	}
}

func TestInstallersInDownloads(t *testing.T) {
	h := newHome(t)
	h.file("Downloads/tool.PKG", 2<<20, 100)
	h.file("Downloads/linux.iso", 3<<20, 45)
	h.file("Downloads/fresh.iso", 3<<20, 5)
	h.file("Downloads/photos.zip", 3<<20, 100)
	h.file("Downloads/keep/linux.iso", 3<<20, 100)

	f := find(h.analyze(), "installers")
	if f == nil {
		t.Fatal("nothing found")
	}
	if f.Title != "Installers in Downloads × 2" || f.Entries[0].Name != "linux.iso" || f.Entries[1].Name != "tool.PKG" {
		t.Fatalf("%q %+v", f.Title, f.Entries)
	}
	if f.Why != ".iso .pkg · none opened in 45 days" {
		t.Fatalf("why: %q", f.Why)
	}
}

func TestOldFilesAreOnlyShown(t *testing.T) {
	h := newHome(t)
	h.file("Movies/march.mov", 3<<20, 241)
	h.file("Movies/new.mov", 3<<20, 20)
	h.file("Library/Application Support/App/data.db", 3<<20, 400)
	h.file("work/.git/objects/pack", 3<<20, 400)
	h.file("Downloads/old.dmg", 2<<20, 300) // an installer, not listed twice
	list := h.analyze()
	if got := ids(list); got != "installers file:~/Movies/march.mov" {
		t.Fatalf("found %q", got)
	}
	f := find(list, "file:~/Movies/march.mov")
	if f.Group != Yours || f.Removable() || f.Why != "not opened in 241 days · ~/Movies" {
		t.Fatalf("%+v", f)
	}

	for i := range 9 {
		h.file("Movies/more"+string(rune('a'+i))+".mov", 2<<20, 300)
	}
	n := 0
	for _, f := range h.analyze() {
		if f.Kind == File {
			n++
		}
	}
	if n != maxFiles {
		t.Fatalf("%d files, want at most %d", n, maxFiles)
	}
}

func TestBackupsReplacedByANewerOne(t *testing.T) {
	h := newHome(t)
	const dir = "Library/Application Support/MobileSync/Backup/"
	const phone, pad = "00008030-001A2B3C4D5E6F70", "00008112-000A11112222001E"
	h.file(dir+phone+"/Manifest.db", 300*kb, 5)
	h.file(dir+phone+"-20260314-101500/Manifest.db", 300*kb, 5)
	h.file(dir+pad+"-20250101-080000/Manifest.db", 300*kb, 400) // the only one of its device
	list := h.analyze()
	if got := ids(list); got != "backup:"+phone+"-20260314-101500" {
		t.Fatalf("found %q", got)
	}
	if list[0].Title != "iPhone backup, March 2026" || list[0].Removable() {
		t.Fatalf("%+v", list[0])
	}
}

// owned is a recipe that owns one folder.
type owned struct {
	recipe.Recipe
	path string
}

func (o owned) ID() string        { return "owned" }
func (o owned) Info() recipe.Info { return recipe.Info{Name: "Owned", Path: o.path} }

func TestWhatARecipeOwnsIsLeftToIt(t *testing.T) {
	h := newHome(t)
	h.file(".cache/engine/x", 300*kb, 1)
	h.file("vm/disk.raw", 3<<20, 400)
	if got := ids(h.analyzeAt("", 100*kb, owned{path: h.dir + "/vm"}, owned{path: h.dir + "/.cache/engine"})); got != "" {
		t.Fatalf("offered %q", got)
	}
	f := FromRecipe("podman", "Podman", "1 machine · 6 images", 6e9)
	if f.Removable() || f.Title != "Unused Podman images" || f.RecipeID != "podman" {
		t.Fatalf("%+v", f)
	}
}

func TestPlanHasOneStepForEachKind(t *testing.T) {
	cache := func(id string, n int64) Finding {
		return Finding{ID: id, Group: Safe, Kind: Cache, Title: id, Bytes: n, Entries: []Entry{{Name: id, Path: "/Users/me/" + id, Bytes: n}}}
	}
	inst := Finding{ID: "installers", Group: Look, Kind: Installers, Bytes: 9e9, Entries: []Entry{
		{Name: "a.xip", Path: "/Users/me/Downloads/a.xip", Bytes: 6e9}, {Name: "b.iso", Path: "/Users/me/Downloads/b.iso", Bytes: 2e9},
		{Name: "c.dmg", Path: "/Users/me/Downloads/c.dmg", Bytes: 1e9}}}
	mods := Finding{ID: "node_modules", Group: Look, Kind: Modules, Title: "node_modules in 2 projects", Bytes: 5e9, Entries: []Entry{
		{Path: "/Users/me/a/node_modules", Bytes: 3e9}, {Path: "/Users/me/b/node_modules", Bytes: 2e9}}}
	sel := []Finding{inst, cache("npm", 4e9), mods, cache("pip", 1e9)}

	p, err := Plan(sel, "/Users/me", recipe.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range p.Steps {
		got = append(got, s.Tag()+" "+s.Title)
		if s.Remove == nil || s.Remove.Root != "/Users/me" {
			t.Fatalf("the engine must do the removal, inside the open folder: %+v", s)
		}
	}
	want := "SAFE Clear 2 caches|SAFE Remove node_modules in 2 projects|IRREVERSIBLE Delete 3 installers"
	if s := strings.Join(got, "|"); s != want {
		t.Fatalf("steps: %s", s)
	}
	if p.Reclaim != 19e9 || p.ToTrash != 0 || !strings.Contains(p.Steps[2].Why, "a.xip, b.iso, +1") {
		t.Fatalf("reclaim %d, trash %d, why %q", p.Reclaim, p.ToTrash, p.Steps[2].Why)
	}

	p, _ = Plan(sel, "/Users/me", recipe.Options{Toggles: map[string]bool{ToggleTrash: true}})
	if last := p.Steps[2]; last.Tag() != "REVERSIBLE" || !last.Remove.ToTrash || p.Reclaim != 10e9 || p.ToTrash != 9e9 {
		t.Fatalf("with the switch on: %+v, reclaim %d, trash %d", last, p.Reclaim, p.ToTrash)
	}

	if _, err := Plan(nil, "/Users/me", recipe.Options{}); err == nil {
		t.Fatal("nothing marked is an error")
	}
	for _, f := range []Finding{{Group: Yours, Kind: File, Entries: inst.Entries}, FromRecipe("git", "Git", "", 1)} {
		if _, err := Plan([]Finding{f}, "/Users/me", recipe.Options{}); err == nil {
			t.Fatalf("%v must be refused", f.Kind)
		}
	}
}
