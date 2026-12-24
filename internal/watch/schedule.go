//go:build darwin

// Package watch is the weekly check behind "space watch". macOS starts space
// on a schedule; space measures the caches it can vouch for, says so in a
// notification when there is enough to clear, and exits. It never removes
// anything, and it does not exist until the user turns it on.
package watch

import (
	"fmt"

	"github.com/romus/space/internal/config"
)

// Schedule is when macOS runs the check.
type Schedule struct {
	ID    string
	Label string
	at    [][2]any // the keys of StartCalendarInterval
}

// Schedules are the choices, the default first.
var Schedules = []Schedule{
	{"weekly", "weekly · Mon 10:00", [][2]any{{"Weekday", 1}, {"Hour", 10}, {"Minute", 0}}},
	{"monthly", "monthly · 1st, 10:00", [][2]any{{"Day", 1}, {"Hour", 10}, {"Minute", 0}}},
	{"daily", "daily · 10:00", [][2]any{{"Hour", 10}, {"Minute", 0}}},
}

// Limits are how many GB must be safe to clear before space speaks up.
var Limits = []int{1, 2, 5, 10, 20, 50}

const defaultLimit = 5

// Settings are the user's choice, kept in state.json.
type Settings struct {
	Schedule Schedule
	GB       int
}

// Load reads the choice. Anything missing or unknown is the default.
func Load(s *config.State) Settings {
	out := Settings{Schedule: Schedules[0], GB: defaultLimit}
	for _, c := range Schedules {
		if c.ID == s.Watch.Every {
			out.Schedule = c
		}
	}
	if s.Watch.GB > 0 {
		out.GB = s.Watch.GB
	}
	return out
}

// Save remembers the choice.
func (s Settings) Save(st *config.State) error {
	st.Watch = config.Watch{Every: s.Schedule.ID, GB: s.GB}
	return st.Save()
}

// Limit is the threshold in words.
func (s Settings) Limit() string { return fmt.Sprintf("≥ %d GB is safe to clear", s.GB) }

func (s Settings) bytes() int64 { return int64(s.GB) * 1_000_000_000 }
