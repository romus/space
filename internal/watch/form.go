//go:build darwin

package watch

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/romus/space/internal/ui/theme"
)

// Choice is how the form was left.
type Choice int

const (
	Cancelled Choice = iota
	TurnOn
	TurnOff
)

// Form asks when to check and from how much to speak up. It is drawn in
// place, under the command, and leaves its last state on the screen.
type Form struct {
	Settings Settings
	Choice   Choice

	on    bool   // the check is on already
	where string // the plist, shortened
	mode  theme.Mode
	th    *theme.Theme
	row   int
	done  bool
}

// NewForm starts from the current settings.
func NewForm(s Settings, on bool, where string, mode theme.Mode) *Form {
	return &Form{Settings: s, on: on, where: where, mode: mode, th: theme.For(mode, theme.GuessDark())}
}

func (f *Form) Init() tea.Cmd {
	if f.mode == theme.System {
		return tea.RequestBackgroundColor
	}
	return nil
}

func (f *Form) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		if f.mode == theme.System {
			noColor := f.th.NoColor
			f.th = theme.For(f.mode, msg.IsDark())
			f.th.NoColor = noColor
		}
	case tea.ColorProfileMsg:
		f.th.NoColor = msg.Profile <= colorprofile.ASCII
	case tea.KeyPressMsg:
		return f, f.key(msg.String())
	}
	return f, nil
}

func (f *Form) key(k string) tea.Cmd {
	switch k {
	case "up", "k", "down", "j", "tab", "shift+tab":
		f.row = 1 - f.row
	case "left", "h":
		f.change(-1)
	case "right", "l", "space":
		f.change(1)
	case "enter":
		return f.leave(TurnOn)
	case "o":
		if f.on {
			return f.leave(TurnOff)
		}
	case "esc", "q", "ctrl+c":
		return f.leave(Cancelled)
	}
	return nil
}

func (f *Form) leave(c Choice) tea.Cmd {
	f.Choice, f.done = c, true
	return tea.Quit
}

// change moves the value of the current row round its choices.
func (f *Form) change(d int) {
	turn := func(i, n int) int { return (max(i, 0) + d + n) % n }
	if f.row == 0 {
		i := slices.IndexFunc(Schedules, func(s Schedule) bool { return s.ID == f.Settings.Schedule.ID })
		f.Settings.Schedule = Schedules[turn(i, len(Schedules))]
		return
	}
	f.Settings.GB = Limits[turn(slices.Index(Limits, f.Settings.GB), len(Limits))]
}

func (f *Form) View() tea.View { return tea.NewView(f.text()) }

func (f *Form) text() string {
	t := f.th
	muted, faint, text := t.Inline(t.Muted), t.Inline(t.Faint), t.Inline(t.Text)
	strong := t.Inline(t.Strong).Bold(true)

	value := func(row int, label, v string) string {
		arrows := faint
		if row == f.row && !f.done {
			arrows = strong
		}
		return muted.Render(fmt.Sprintf("%-11s", label)) + arrows.Render("◂ ") + strong.Render(v) + arrows.Render(" ▸")
	}
	lines := []string{
		value(0, "check", f.Settings.Schedule.Label),
		value(1, "tell me if", f.Settings.Limit()),
		muted.Render(fmt.Sprintf("%-11s  nothing — it only looks, then notifies", "touches")),
		"",
		muted.Render("launchd · " + f.where),
	}
	if !f.done {
		hint := func(key, label string) string { return text.Render(key) + muted.Render(" "+label) }
		action := "turn on"
		hints := []string{hint("↑↓", "line"), hint("←→", "change")}
		if f.on {
			action = "save"
			hints = append(hints, hint("o", "turn off"))
		}
		hints = append(hints, hint("esc", "leave as it is"), text.Render("⏎")+strong.Render(" "+action))
		lines = append(lines, strings.Join(hints, "  "))
	}
	return strings.Join(lines, "\n") + "\n"
}
