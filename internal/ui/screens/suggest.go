//go:build darwin

package screens

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/recipes/agents"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/internal/suggest"
	"github.com/romus/space/internal/ui/kit"
	"github.com/romus/space/pkg/recipe"
)

// suggestions is the state of the Suggestions tab.
type suggestions struct {
	ready bool // the finished scan has been analysed
	at    time.Time
	disk  []suggest.Finding // what the scan showed

	all        []suggest.Finding // with the recipes, hidden ones too
	list       []suggest.Finding // the rows: all, without what is hidden
	hidden     map[string]bool
	showHidden bool

	marks    map[string]bool // by finding id
	cur, off int
}

// suggestMsg brings the findings of one scan.
type suggestMsg struct {
	sc    *scan.Scanner
	found []suggest.Finding
	at    time.Time
}

func (s *suggestions) reset() { *s = suggestions{marks: map[string]bool{}, hidden: map[string]bool{}} }

// open reports whether the tab can be opened. It can when everything found
// is hidden: that is the only place to bring it back.
func (s *suggestions) open() bool { return s.ready && len(s.all) > 0 }

// offered are the findings that are not hidden.
func (s *suggestions) offered() []suggest.Finding {
	var out []suggest.Finding
	for _, f := range s.all {
		if !s.hidden[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

func (s *suggestions) marked() []suggest.Finding {
	var out []suggest.Finding
	for _, f := range s.all {
		if s.marks[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

// analyze looks through the finished scan in the background.
func (o *Overview) analyze() tea.Cmd {
	in := suggest.Input{Scan: o.sc, Class: o.cls, Home: o.c.Home(), Now: o.c.Now(), Min: o.suggestMin()}
	return func() tea.Msg { return suggestMsg{sc: in.Scan, found: suggest.Analyze(in), at: in.Now} }
}

func (o *Overview) suggestMin() int64 {
	if o.c.SuggestMin > 0 {
		return o.c.SuggestMin
	}
	return suggest.DefaultMin
}

// suggested takes the findings in, unless the disk is being read again and
// they are about the scan before.
func (o *Overview) suggested(msg suggestMsg) {
	if msg.sc != o.sc {
		return
	}
	o.sug.ready, o.sug.at, o.sug.disk = true, msg.at, msg.found
	for _, f := range msg.found {
		if f.Group == suggest.Safe && o.c.State.IsSuggested(f.ID) {
			o.sug.marks[f.ID] = true
		}
	}
	// Recipes may have come first: start at the top, not on one of them.
	o.sug.list, o.sug.cur = nil, 0
	o.rebuildSuggest()
}

// rebuildSuggest makes the rows again: after the analysis, when a recipe has
// loaded, and when something is hidden or shown.
func (o *Overview) rebuildSuggest() {
	s := &o.sug
	keep := ""
	if s.cur < len(s.list) {
		keep = s.list[s.cur].ID
	}
	s.all = append(append([]suggest.Finding{}, s.disk...), o.recipeFindings()...)
	suggest.Sort(s.all)
	s.hidden = map[string]bool{}
	s.list = nil
	for _, f := range s.all {
		if !o.c.State.IsSuggested(f.ID) {
			s.hidden[f.ID] = true
			delete(s.marks, f.ID)
			if !s.showHidden {
				continue
			}
		}
		s.list = append(s.list, f)
	}
	for i, f := range s.list {
		if f.ID == keep {
			s.cur = i
		}
	}
	s.cur = min(max(s.cur, 0), max(0, len(s.list)-1))
}

// recipeFindings are the recipes with something worth removing in the open
// folder.
func (o *Overview) recipeFindings() []suggest.Finding {
	var out []suggest.Finding
	for _, rs := range o.visibleRecipes() {
		info := rs.R.Info()
		if !rs.Loaded || rs.Err != nil || info.Path != "" && !strings.HasPrefix(info.Path, filepath.Clean(o.c.Root)+"/") {
			continue
		}
		if n := o.wouldRemove(rs); n >= o.suggestMin() {
			out = append(out, suggest.FromRecipe(rs.R.ID(), info.Name, rs.R.Summary(rs.Items), n))
		}
	}
	return out
}

// wouldRemove is how much the recipe's screen opens with. The agents pick
// sessions by age and by pinned project, which their items do not carry.
func (o *Overview) wouldRemove(rs *RecipeState) int64 {
	if _, ok := rs.R.(agents.Source); !ok {
		return rs.Reclaim()
	}
	days := o.c.State.KeepDays
	if days <= 0 {
		days = agents.DefaultKeepDays
	}
	return recipe.Sum(agents.Select(rs.Items, days, o.c.State.PinnedSet(rs.R.ID()), nil, o.c.Now()))
}

// suggestTab is the label: grey with a spinner while space looks, then with
// a count, or grey for good when there is nothing.
func (o *Overview) suggestTab() kit.Tab {
	tab := kit.Tab{Label: "Suggestions", Off: !o.sug.open()}
	switch n := len(o.sug.offered()); {
	case !o.sug.ready && o.sc != nil:
		tab.Badge = kit.Spinner(o.c.Frame)
	case n > 0 && o.sug.open():
		tab.Badge = fmt.Sprint(n)
	}
	return tab
}

// found is the status next to the tabs once the scan has been analysed.
func (s *suggestions) found(least int64) string {
	list := s.offered()
	if len(list) == 0 && len(s.hidden) > 0 {
		return "every suggestion is hidden"
	}
	if len(list) == 0 {
		return "nothing to suggest over " + humanize.Bytes(least)
	}
	var bytes int64
	for _, f := range list {
		if f.Group != suggest.Yours {
			bytes += f.Bytes
		}
	}
	text := humanize.Plural(len(list), "suggestion")
	if bytes > 0 {
		text += " · " + humanize.Bytes(bytes)
	}
	return text
}

// status is the right side of the tab bar on the tab itself.
func (s *suggestions) status(now time.Time) string {
	text := "checked just now"
	if d := now.Sub(s.at); d >= time.Minute {
		text = "checked " + humanize.Duration(d.Truncate(time.Minute)) + " ago"
		if d < time.Hour {
			text = fmt.Sprintf("checked %d min ago", int(d.Minutes()))
		}
	}
	if n := len(s.hidden); n > 0 {
		text += fmt.Sprintf(" · %d hidden", n)
	}
	return text
}
