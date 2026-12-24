//go:build darwin

package screens

import (
	"fmt"
	"strings"

	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/ui/kit"
)

// A plan that carries PlanSpec.Word runs a step that cannot be undone only
// after the word has been typed. The field takes the keys over from the
// moment its first letter is pressed; until then every key keeps its own
// meaning, so c still copies and t still changes the theme.

// asksWord reports whether the plan waits for the word to be typed.
func (p *Plan) asksWord() bool { return p.spec.Word != "" && p.irreversible() }

// allowed reports whether the plan may run as far as the word goes.
func (p *Plan) allowed() bool { return !p.asksWord() || p.word == p.spec.Word }

// wordKey handles a key for the field. It reports whether it took the key.
func (p *Plan) wordKey(k string) bool {
	if !p.asksWord() {
		return false
	}
	switch {
	case k == "enter" && !p.allowed():
		p.toast.set("Type " + p.spec.Word + " first: this plan has a step that cannot be undone")
	case p.word == "" && k == p.spec.Word[:1]:
		p.word = k
	case p.word == "":
		return false
	case k == "esc":
		p.word = ""
	case k == "backspace":
		p.word = p.word[:len(p.word)-1]
	case len(k) == 1 && k[0] >= 'a' && k[0] <= 'z':
		if len(p.word) < len(p.spec.Word) {
			p.word += k
		}
	default:
		return false
	}
	return true
}

// wordBox asks for the word, right above the keys.
func (p *Plan) wordBox() []string {
	t := p.c.Theme
	w := p.c.W
	muted, faint := t.S(t.Muted), t.S(t.Faint)

	var steps []string
	var bytes int64
	for i, s := range p.spec.Plan.Steps {
		if s.Irreversible() {
			steps = append(steps, fmt.Sprint(i+1))
			if s.Remove != nil {
				bytes += s.Remove.Bytes
			}
		}
	}
	what := "Step " + steps[0] + " can’t be undone"
	if len(steps) > 1 {
		what = "Steps " + strings.Join(steps, ", ") + " can’t be undone"
	}
	if bytes > 0 {
		what += ": " + humanize.Bytes(bytes) + " will not go to the Trash"
	}

	field := kit.Fit(p.word+"▍", len(p.spec.Word)+4)
	ask := []kit.Span{
		kit.Sp(muted, "Type "), kit.Sp(t.S(t.Danger).Bold(true), p.spec.Word), kit.Sp(muted, " to allow it  "),
		kit.Sp(t.S(t.KeyBorder), "▏"), kit.Sp(t.S(t.Strong), field), kit.Sp(t.S(t.KeyBorder), "▕"),
	}
	if len(p.spec.Plan.Toggles) > 0 && p.spec.Rebuild != nil {
		ask = append(ask, kit.Sp(faint, "  or "), kit.Sp(t.S(t.Text), "1"), kit.Sp(faint, " — "+p.spec.Plan.Toggles[0].Label+" instead"))
	}
	return kit.BoxIn(t, t.RiskBorder, w, []string{
		kit.Row(w-4, t.Base(), []kit.Span{kit.Sp(t.S(t.Text), what+".")}, nil),
		kit.Row(w-4, t.Base(), ask, nil),
	})
}
