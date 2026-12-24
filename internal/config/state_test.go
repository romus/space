package config

import (
	"os"
	"strings"
	"testing"
)

func TestStateRemembersSuggestions(t *testing.T) {
	p := Paths{StateDir: t.TempDir()}
	s := LoadState(p)
	s.SetSuggested("npm", false)
	s.SetSuggested("npm", false)
	s.SetSuggested("pip", false)
	s.SetSuggested("pip", true)
	s.SetHidden("podman", true)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := LoadState(p)
	if got.IsSuggested("npm") || !got.IsSuggested("pip") || len(got.NotSuggested) != 1 {
		t.Fatalf("not suggested: %v", got.NotSuggested)
	}
	if !got.IsHidden("podman") || got.IsSuggested("podman") != true {
		t.Fatal("recipes and suggestions are hidden apart")
	}
	data, _ := os.ReadFile(p.StateDir + "/state.json")
	if strings.Contains(string(data), "watch") {
		t.Fatalf("the check is not set up, so it has no place in the file:\n%s", data)
	}
}
