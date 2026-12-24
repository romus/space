//go:build darwin

package suggest

// What a recipe would remove on its own, in words. A recipe that is not
// here is called by its name.
var recipeTitles = map[string]string{
	"podman": "Unused Podman images",
	"docker": "Unused Docker images and build cache",
	"git":    "Git branches you no longer need",
	"claude": "Old Claude Code sessions",
	"codex":  "Old Codex sessions",
}

// FromRecipe is the finding of a recipe: bytes is its default selection, the
// number the Recipes tab shows. A recipe runs its own commands in its own
// order, so the finding opens it and is never part of a plan made here.
func FromRecipe(id, name, found string, bytes int64) Finding {
	title := recipeTitles[id]
	if title == "" {
		title = name
	}
	return Finding{
		ID: "recipe:" + id, Group: Look, Kind: Recipe, Title: title, Bytes: bytes, RecipeID: id,
		Why:   "opens the recipe · " + found,
		About: name + " has a recipe: it knows what can go and what has to stay, and shows its own plan first.",
	}
}
