//go:build darwin

package screens

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/engine"
	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/trash"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/pkg/recipe"
)

// mark toggles a mark. It reports whether the item is marked afterwards.
func (o *Overview) mark(it recipe.Item, cl classify.Class) bool {
	if _, ok := o.marks[it.Path]; ok {
		delete(o.marks, it.Path)
		return false
	}
	switch {
	case cl.Kind == recipe.Special:
		o.toast.set("This belongs to a recipe — press r instead of removing it by hand")
		return false
	case cl.Protected:
		o.toast.set("Too important to remove whole — open it and pick what to remove inside")
		return false
	}
	sep := string(filepath.Separator)
	for p := range o.marks {
		if strings.HasPrefix(it.Path, p+sep) {
			o.toast.set("Its parent folder is already marked")
			return false
		}
		if strings.HasPrefix(p, it.Path+sep) {
			delete(o.marks, p)
		}
	}
	o.marks[it.Path] = it
	return true
}

// clearMarks drops the marks of the open tab. It reports whether there were
// any. Folders and Files share theirs; Suggestions has its own.
func (o *Overview) clearMarks() bool {
	if o.tab == TabSuggest {
		had := len(o.sug.marks) > 0
		o.sug.marks = map[string]bool{}
		return had
	}
	had := len(o.marks) > 0
	o.marks = map[string]recipe.Item{}
	return had
}

// onlyLooks reports that nothing can be removed here and says why. Better
// before the plan than after it fails: above the home folder space only looks.
func (o *Overview) onlyLooks() bool {
	if _, err := engine.CheckRoot(o.c.Root, o.c.Home()); err != nil {
		o.toast.set("Here space only looks. To remove things, start it inside your home folder")
		return true
	}
	return false
}

func (o *Overview) marked() (n int, bytes int64) {
	for _, it := range o.marks {
		n++
		bytes += it.Bytes
	}
	return n, bytes
}

func (o *Overview) plan(permanent bool) tea.Cmd {
	if len(o.marks) == 0 {
		o.toast.set("Nothing is marked — press space on a row first")
		return nil
	}
	if o.onlyLooks() {
		return nil
	}
	items := make([]recipe.Item, 0, len(o.marks))
	for _, it := range o.marks {
		items = append(items, it)
	}
	p, err := trash.Plan(items, o.c.Root, permanent)
	if err != nil {
		o.toast.set(err.Error())
		return nil
	}
	engine.Prepare(&p)
	return push(NewPlan(o.c, PlanSpec{Plan: p, Crumbs: []string{o.c.Tilde(o.c.Root)}}))
}

func (o *Overview) markSummary(suffix string) ([]kit.Span, string, string) {
	t := o.c.Theme
	n, bytes := o.marked()
	if n == 0 {
		return nil, "", ""
	}
	return []kit.Span{
		kit.Sp(t.S(t.Muted), fmt.Sprintf("%d marked · ", n)),
		kit.Sp(t.S(t.Strong), humanize.Bytes(bytes)),
		kit.Sp(t.S(t.Muted), suffix),
	}, "⏎", "plan"
}
