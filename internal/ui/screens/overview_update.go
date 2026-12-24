//go:build darwin

package screens

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

func (o *Overview) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case TickMsg:
		if o.sc == nil {
			return o, nil
		}
		o.ticks++
		o.prog = o.sc.Progress()
		if o.restore != "" {
			if d := o.sc.Lookup(o.restore); d != nil {
				o.cwd, o.restore = d, ""
				o.rebuild()
			} else if o.prog.Done {
				// The scan never entered it: stay at the top.
				o.restore = ""
				o.rebuild()
			}
		}
		switch {
		case o.prog.Done && !o.wasDone:
			o.wasDone = true
			o.vol, _ = scan.VolumeOf(o.c.Root)
			o.rebuild()
			return o, o.analyze()
		case !o.prog.Done && o.ticks%3 == 0:
			o.rebuild()
		case len(o.rows) == 0 && o.tab == TabFolders && o.ticks%5 == 0:
			o.rebuild()
		}
	case recipeLoadedMsg:
		if errors.Is(msg.err, recipe.ErrNothingHere) {
			o.forget(msg.id) // it applies to this Mac, but not to this folder
			o.rebuildSuggest()
			break
		}
		if rs := o.state(msg.id); rs != nil {
			rs.Items, rs.Err, rs.Loaded = msg.items, msg.err, true
			o.rebuildSuggest()
		}
	case suggestMsg:
		o.suggested(msg)
	case ToastMsg:
		o.toast.set(msg.Text)
	case tea.KeyPressMsg:
		return o.key(keyOf(msg), msg)
	}
	return o, nil
}

// setTab opens a tab. One that has nothing to show yet stays closed.
func (o *Overview) setTab(tab int) {
	if tab == TabSuggest && !o.sug.open() {
		return
	}
	o.tab = tab
	o.search, o.searching, o.ffocus, o.info = "", false, -1, false
	o.rebuild()
}

// stepTab goes to the next tab, or the one before, past those that are closed.
func (o *Overview) stepTab(d int) {
	next := (o.tab + d + tabs) % tabs
	if next == TabSuggest && !o.sug.open() {
		next = (next + d + tabs) % tabs
	}
	o.setTab(next)
}

func (o *Overview) key(k string, msg tea.KeyPressMsg) (Screen, tea.Cmd) {
	if o.help {
		o.help = false
		return o, nil
	}
	if o.searching {
		switch k {
		case "enter":
			o.searching = false
		case "esc":
			o.searching, o.search = false, ""
		case "backspace":
			if r := []rune(o.search); len(r) > 0 {
				o.search = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				o.search += msg.Text
			}
		}
		o.rebuild()
		return o, nil
	}
	if o.ffocus >= 0 && o.tab == TabFiles {
		if o.filterKey(k) {
			return o, nil
		}
	}

	switch k {
	case "q":
		o.Close()
		return o, tea.Quit
	case "?":
		o.help = true
	case "tab":
		o.stepTab(1)
	case "shift+tab":
		o.stepTab(-1)
	case "1", "2", "3", "4":
		o.setTab(int(k[0] - '1'))
	case "/":
		if o.tab == TabFolders || o.tab == TabFiles {
			o.searching = true
		}
	case "esc":
		switch {
		case o.search != "":
			o.search = ""
			o.rebuild()
		case o.info:
			o.info = false
		case o.clearMarks():
			o.toast.set("Marks cleared")
		}
	case "u":
		o.clearMarks()
	default:
		switch o.tab {
		case TabFolders:
			return o.foldersKey(k)
		case TabFiles:
			return o.filesKey(k)
		case TabRecipes:
			return o.recipesKey(k)
		case TabSuggest:
			return o.suggestKey(k)
		}
	}
	return o, nil
}

func move(cur *int, k string, total, page int) bool {
	switch k {
	case "up", "k":
		*cur--
	case "down", "j":
		*cur++
	case "pgup":
		*cur -= page
	case "pgdown":
		*cur += page
	case "home", "g":
		*cur = 0
	case "end", "G":
		*cur = total - 1
	default:
		return false
	}
	*cur = min(max(*cur, 0), max(0, total-1))
	return true
}
