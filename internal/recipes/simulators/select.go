//go:build darwin

package simulators

import "github.com/romus/space/pkg/recipe"

// Key names an item in a selection: a device and an image never share one.
func Key(it recipe.Item) string { return it.Meta[MetaKind] + "\x00" + it.ID }

// Expand completes a selection: a runtime never goes without every image
// that carries its identifier and every device made for it. A device left
// behind could not start any more and would keep its data in the home
// folder. The result is in the order of all; what all does not know stays
// at the end, as it was given.
func Expand(sel, all []recipe.Item) []recipe.Item {
	picked, whole := map[string]bool{}, map[string]bool{}
	for _, it := range sel {
		picked[Key(it)] = true
		if it.Meta[MetaKind] == KindRuntime {
			whole[it.Group] = true
		}
	}
	var out []recipe.Item
	known := map[string]bool{}
	for _, it := range all {
		known[Key(it)] = true
		if picked[Key(it)] || whole[it.Group] {
			out = append(out, it)
		}
	}
	for _, it := range sel {
		if !known[Key(it)] {
			out = append(out, it)
		}
	}
	return out
}
