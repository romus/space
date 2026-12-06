// Package status tells the terminal what space is doing, with the Program
// Status Protocol (OSC 7501): working and how far, waiting for a password,
// done, failed. A terminal that knows the protocol shows it where the user
// looks while space is out of sight, such as on the tab; any other terminal
// ignores the sequence.
package status

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// app is how the terminal knows the program, whatever its window title says.
const app = "space"

// maxMsg keeps a message well inside what the protocol lets a terminal store.
const maxMsg = 200

// State is what the program is doing.
type State string

const (
	None    State = "" // nothing to tell: the terminal forgets what it was told
	Working State = "working"
	Blocked State = "blocked" // cannot go on until the user does something
	Done    State = "done"
	Error   State = "error"
)

// Report is everything the terminal is told at one moment. Reports are
// compared with ==, so a screen may build a new one on every call.
type Report struct {
	State    State
	Auth     bool   // with Blocked: the user is asked for a password
	Percent  int    // with Working: 0 to 100
	Progress bool   // Percent is known
	Msg      string // one line: the step in flight, or how the run ended
}

// String is the escape sequence for the report. A report replaces what the
// terminal held before, so every one names the program again.
func (r Report) String() string {
	if r.State == None {
		return osc("state=clear")
	}
	var b strings.Builder
	b.WriteString("state=" + string(r.State) + ":app=" + app)
	if r.State == Blocked && r.Auth {
		b.WriteString(":kind=auth")
	}
	if r.State == Working && r.Progress {
		b.WriteString(":progress=" + strconv.Itoa(min(max(r.Percent, 0), 100)))
	}
	if msg := clean(r.Msg); msg != "" {
		b.WriteString(":msg=" + base64.StdEncoding.EncodeToString([]byte(msg)))
	}
	return osc(b.String())
}

func osc(body string) string { return "\x1b]7501;" + body + "\x07" }

// clean makes a message fit for the protocol: one line, no control
// characters (a terminal drops the whole report over one), and short.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxMsg {
		return s
	}
	cut := maxMsg - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}
