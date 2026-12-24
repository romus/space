//go:build darwin

package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/romus/space/internal/config"
	"github.com/romus/space/internal/ui/theme"
)

// newSuggestHarness opens the sandbox home with a limit its small files pass.
func newSuggestHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, Options{Mode: theme.Dark, SuggestMin: 1 << 20}, func(home string) string { return home })
}

func gone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

// From the scan to the disk: what is found, what is marked, what goes.
func TestSuggestionsFromScanToDisk(t *testing.T) {
	h := newSuggestHarness(t)
	home := h.app.c.Paths.Home
	// npm, the installer, the old session's recipe and the film.
	h.want("Suggestions 4", "4 suggestions · ")
	h.key("4")
	h.want("SAFE TO CLEAR", "[✓] ● npm cache", "[ ]   installer.dmg", "not opened in 400 days",
		"◆ Old Claude Code sessions", " ○    recording.mov", "1 marked · 5 MB")
	// Only the session past the keep window counts: 4 MB, not 6.
	h.want("4 MB   opens the recipe")
	t.Log("\n" + h.screen())

	h.key("j", "space", "enter")
	h.want("Suggestions › Plan", "Clear 1 cache", "Delete 1 installer", "Type delete to allow it")
	h.key("enter")
	if gone(t, filepath.Join(home, ".npm/_cacache")) || gone(t, filepath.Join(home, "Downloads/installer.dmg")) {
		t.Fatal("nothing may go before the word is typed")
	}
	h.key("d", "e", "l", "e", "t", "e")
	if h.app.c.Mode != theme.Dark {
		t.Fatal("the t of delete changed the theme")
	}
	h.key("enter")
	h.want("back to overview")
	for _, rel := range []string{".npm/_cacache", "Downloads/installer.dmg", ".Trash/installer.dmg"} {
		if !gone(t, filepath.Join(home, rel)) {
			t.Fatalf("%s is still there", rel)
		}
	}
	for _, rel := range []string{".npm", "Movies/recording.mov", "Downloads/small.txt", ".claude/projects/-work-api/old-session.jsonl"} {
		if gone(t, filepath.Join(home, rel)) {
			t.Fatalf("%s was not on the plan", rel)
		}
	}

	// Back home the disk is read again, and what went is not suggested.
	h.key("enter")
	h.settle()
	h.want("Suggestions 2")
}

func TestInstallersCanGoToTheTrash(t *testing.T) {
	h := newSuggestHarness(t)
	home := h.app.c.Paths.Home
	h.key("4", "u", "j", "space", "enter")
	h.want("1 step", "Delete 1 installer")
	h.key("1")
	h.want("Move 1 installer to the Trash", "REVERSIBLE")
	h.key("enter")
	h.want("Moved", "to the Trash")
	if gone(t, filepath.Join(home, ".Trash/installer.dmg")) || gone(t, filepath.Join(home, ".npm/_cacache")) {
		t.Fatal("the installer belongs in the Trash, and the cache was not marked")
	}
}

func TestHiddenSuggestionsStayHidden(t *testing.T) {
	h := newSuggestHarness(t)
	h.key("4", "x")
	h.want("Suggestions 3", "1 hidden")
	h.wantNot("npm cache")
	if config.LoadState(h.app.c.Paths).IsSuggested("npm") {
		t.Fatal("not written to state.json")
	}
}

func TestSuggestionsAboveHomeOnlyLook(t *testing.T) {
	h := newHarnessWith(t, Options{Mode: theme.Dark, SuggestMin: 1 << 20}, filepath.Dir)
	h.key("4", "enter")
	h.want("Here space only looks")
	if len(h.app.stack) != 1 {
		t.Fatal("the plan screen must not open")
	}
}
