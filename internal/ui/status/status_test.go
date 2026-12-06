package status

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

// msgOf decodes the message a sequence carries.
func msgOf(t *testing.T, seq string) string {
	t.Helper()
	_, enc, ok := strings.Cut(strings.TrimSuffix(seq, "\x07"), ":msg=")
	if !ok {
		t.Fatalf("no msg in %q", seq)
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("msg of %q is not base64: %v", seq, err)
	}
	return string(raw)
}

func TestReportIsOneSequence(t *testing.T) {
	for name, tc := range map[string]struct {
		r    Report
		want string
	}{
		"nothing to tell clears": {Report{}, "\x1b]7501;state=clear\x07"},
		"working, no number":     {Report{State: Working}, "\x1b]7501;state=working:app=space\x07"},
		"working with progress": {Report{State: Working, Progress: true, Percent: 40},
			"\x1b]7501;state=working:app=space:progress=40\x07"},
		"progress at zero is said": {Report{State: Working, Progress: true},
			"\x1b]7501;state=working:app=space:progress=0\x07"},
		"progress stays in range": {Report{State: Working, Progress: true, Percent: 140},
			"\x1b]7501;state=working:app=space:progress=100\x07"},
		"waiting for a password": {Report{State: Blocked, Auth: true},
			"\x1b]7501;state=blocked:app=space:kind=auth\x07"},
		"done has no progress": {Report{State: Done, Progress: true, Percent: 100},
			"\x1b]7501;state=done:app=space\x07"},
		"failed": {Report{State: Error}, "\x1b]7501;state=error:app=space\x07"},
	} {
		if got := tc.r.String(); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestMessageIsOneCleanLine(t *testing.T) {
	seq := Report{State: Done, Msg: "Reclaimed 12.4 GB\n\tand\x1b[31m more\x00"}.String()
	if got, want := msgOf(t, seq), "Reclaimed 12.4 GB and [31m more"; got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
	// Nothing outside the protocol's value characters may reach the terminal.
	body := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b]7501;"), "\x07")
	if strings.ContainsAny(body, "\x1b\x07\n; ") {
		t.Fatalf("the sequence carries raw text: %q", seq)
	}
}

func TestLongMessageIsCutBetweenCharacters(t *testing.T) {
	got := msgOf(t, Report{State: Error, Msg: strings.Repeat("ж", 400)}.String())
	if len(got) > maxMsg || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut to %d bytes, valid=%v: %q", len(got), utf8.ValidString(got), got)
	}
}
