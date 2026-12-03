//go:build darwin

package simulators

import (
	"sort"
	"strconv"
	"strings"

	"github.com/romus/space/pkg/recipe"
)

// tail is the last part of a runtime identifier:
// "com.apple.CoreSimulator.SimRuntime.iOS-26-5" → "iOS-26-5".
func tail(group string) string {
	return group[strings.LastIndex(group, ".")+1:]
}

// platform reads "iOS" from "…SimRuntime.iOS-26-5". Apple's own name for
// visionOS in identifiers is xrOS.
func platform(group string) string {
	name, _, _ := strings.Cut(tail(group), "-")
	if name == "xrOS" {
		return "visionOS"
	}
	return name
}

// nameOf reads "iOS 26.5" from an identifier. It is the name of a runtime
// that is not installed: an installed one says its exact version itself.
func nameOf(group string) string {
	_, version, ok := strings.Cut(tail(group), "-")
	if !ok {
		return platform(group)
	}
	return platform(group) + " " + strings.ReplaceAll(version, "-", ".")
}

// older reports whether version a comes before b: "26.5" before "26.10".
func older(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, _ := strconv.Atoi(as[i])
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x < y
		}
	}
	return len(as) < len(bs)
}

// version reads "26.5" from a name such as "iOS 26.5".
func version(name string) string {
	_, v, _ := strings.Cut(name, " ")
	return v
}

// order sorts items the way they are shown: one platform after another, the
// newest version first, a runtime before its devices, the largest first.
func order(items []recipe.Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Group != b.Group {
			if pa, pb := platform(a.Group), platform(b.Group); pa != pb {
				return pa < pb
			}
			va, vb := version(a.Meta[MetaName]), version(b.Meta[MetaName])
			if va != vb {
				return older(vb, va)
			}
			return a.Group < b.Group
		}
		if ka, kb := a.Meta[MetaKind], b.Meta[MetaKind]; ka != kb {
			return ka == KindRuntime
		}
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		return a.ID < b.ID
	})
}
