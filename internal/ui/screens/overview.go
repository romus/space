//go:build darwin

package screens

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

// Tabs of the overview.
const (
	TabFolders = iota
	TabFiles
	TabRecipes
	TabSuggest
	tabs // how many there are
)

type recipeLoadedMsg struct {
	id    string
	items []recipe.Item
	err   error
}

// Overview is the main screen: folders by size, top files, recipes and what
// space suggests to remove.
type Overview struct {
	c      *Ctx
	sc     *scan.Scanner
	cancel context.CancelFunc
	cls    *classify.Classifier
	vol    scan.Volume
	prog   scan.Progress
	err    error

	recipes []*RecipeState
	tab     int

	cwd      *scan.Dir
	restore  string // folder to come back to once a rescan has reached it
	rows     []frow
	cur, off int
	listing  map[string][]scan.Entry
	nm       map[*scan.Dir]string
	marks    map[string]recipe.Item

	files                    []scan.File
	fcur, foff               int
	fsize, fage, ftype, fsrt int
	ffocus                   int // focused filter chip, or -1

	rcur       int
	showHidden bool
	info       bool
	help       bool

	sug suggestions

	search    string
	searching bool
	toast     toast
	ticks     int
	wasDone   bool
}

// NewOverview starts scanning and looks for recipes.
func NewOverview(c *Ctx, tab int) (*Overview, tea.Cmd) {
	o := &Overview{c: c, tab: tab, ffocus: -1, marks: map[string]recipe.Item{}}
	return o, o.start()
}

func (o *Overview) start() tea.Cmd {
	c := o.c
	if o.cancel != nil {
		o.cancel()
	}
	o.listing = map[string][]scan.Entry{}
	o.nm = map[*scan.Dir]string{}
	o.marks = map[string]recipe.Item{}
	o.wasDone = false
	o.cur, o.off, o.fcur, o.foff = 0, 0, 0, 0
	o.rows, o.files = nil, nil
	o.sug.reset()
	if o.tab == TabSuggest {
		o.tab = TabFolders // nothing to show there until the scan is over
	}

	ctx, cancel := context.WithCancel(context.Background())
	o.cancel = cancel

	// Recipes first: the classifier needs to know which folders they own.
	o.recipes = nil
	var cmds []tea.Cmd
	var detected []recipe.Recipe
	for _, r := range recipe.All() {
		if !r.Detect(ctx, c.Env) {
			continue
		}
		detected = append(detected, r)
		o.recipes = append(o.recipes, &RecipeState{R: r})
		r := r
		cmds = append(cmds, func() tea.Msg {
			items, err := r.Inspect(ctx)
			return recipeLoadedMsg{id: r.ID(), items: items, err: err}
		})
	}
	o.cls = classify.New(c.Home(), detected)

	sc, err := scan.New(c.Root, scan.Options{Opaque: o.cls.Opaque, First: o.restore})
	o.sc, o.err = sc, err
	if err != nil {
		o.restore = ""
		return tea.Batch(cmds...)
	}
	o.cwd = sc.Root
	o.vol, _ = scan.VolumeOf(c.Root)
	sc.Start(ctx)
	return tea.Batch(cmds...)
}

// Rescan reads the disk again, after something was removed, and comes back
// to the folder that was open.
func (o *Overview) Rescan() tea.Cmd {
	o.restore = o.surviving(o.cwdPath())
	return o.start()
}

// surviving is path, or the nearest folder above it that still exists: the
// open folder itself may be what was removed. It is "" for the root, where
// a rescan starts anyway.
func (o *Overview) surviving(path string) string {
	root := filepath.Clean(o.c.Root)
	for p := filepath.Clean(path); p != root && len(p) > len(root); p = filepath.Dir(p) {
		if fi, err := os.Lstat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

// Close stops the scan.
func (o *Overview) Close() {
	if o.cancel != nil {
		o.cancel()
	}
}

func (o *Overview) Title() string { return o.c.Tilde(o.cwdPath()) }

func (o *Overview) Typing() bool { return o.searching }

func (o *Overview) cwdPath() string {
	if o.restore != "" {
		return o.restore
	}
	if o.cwd == nil {
		return o.c.Root
	}
	return o.cwd.Path()
}

func (o *Overview) state(id string) *RecipeState {
	for _, rs := range o.recipes {
		if rs.R.ID() == id {
			return rs
		}
	}
	return nil
}

// forget drops a recipe that found nothing in this folder.
func (o *Overview) forget(id string) {
	out := o.recipes[:0:0]
	for _, rs := range o.recipes {
		if rs.R.ID() != id {
			out = append(out, rs)
		}
	}
	o.recipes = out
	o.rcur = min(o.rcur, max(0, len(o.visibleRecipes())-1))
}

func (o *Overview) rebuild() {
	if o.sc == nil {
		return
	}
	switch o.tab {
	case TabFolders:
		o.rebuildFolders()
	case TabFiles:
		o.rebuildFiles()
	}
}

func (o *Overview) match(name string) bool {
	return o.search == "" || strings.Contains(strings.ToLower(name), strings.ToLower(o.search))
}
