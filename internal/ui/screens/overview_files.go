//go:build darwin

package screens

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

var (
	sizeFilters = []int64{500e6, 1e9, 100e6, 10e6, 1e6}
	ageFilters  = []int{0, 30, 90, 365}
)

func (o *Overview) rebuildFiles() {
	keep := ""
	if o.fcur < len(o.files) {
		keep = o.files[o.fcur].Path()
	}
	now := o.c.Now()
	minSize := sizeFilters[o.fsize]
	minAge := ageFilters[o.fage]
	var out []scan.File
	for _, f := range o.sc.TopFiles() {
		if f.Size < minSize || !o.match(f.Name) {
			continue
		}
		if minAge > 0 && humanize.Days(f.Atime, now) < minAge {
			continue
		}
		if o.ftype != 0 && classify.TypeOf(f.Name) != classify.FileType(o.ftype) {
			continue
		}
		out = append(out, f)
	}
	switch o.fsrt {
	case 1: // least recently opened first
		sort.SliceStable(out, func(i, j int) bool { return out[i].Atime.Before(out[j].Atime) })
	case 2:
		sort.SliceStable(out, func(i, j int) bool {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
	}
	o.files = out
	if keep != "" {
		for i, f := range out {
			if f.Path() == keep {
				o.fcur = i
				break
			}
		}
	}
	o.fcur = min(max(o.fcur, 0), max(0, len(out)-1))
}

func (o *Overview) filterKey(k string) bool {
	cycle := func(v *int, n, d int) { *v = ((*v+d)%n + n) % n }
	switch k {
	case "left", "h":
		cycle(&o.ffocus, 3, -1)
	case "right", "l":
		cycle(&o.ffocus, 3, 1)
	case "up", "k", "down", "j", "space":
		d := 1
		if k == "up" || k == "k" {
			d = -1
		}
		switch o.ffocus {
		case 0:
			cycle(&o.fsize, len(sizeFilters), d)
		case 1:
			cycle(&o.fage, len(ageFilters), d)
		case 2:
			cycle(&o.ftype, 4, d)
		}
		o.rebuildFiles()
	case "f", "enter", "esc":
		o.ffocus = -1
	default:
		return false
	}
	return true
}

func (o *Overview) filesKey(k string) (Screen, tea.Cmd) {
	if move(&o.fcur, k, len(o.files), max(1, (o.c.H-10)/2)) {
		return o, nil
	}
	var f *scan.File
	if o.fcur < len(o.files) {
		f = &o.files[o.fcur]
	}
	item := func() (recipe.Item, classify.Class) {
		cl := o.cls.Path(f.Path())
		return recipe.Item{Path: f.Path(), Title: f.Name, Bytes: f.Size, Kind: cl.Kind}, cl
	}
	switch k {
	case "space":
		if f != nil {
			it, cl := item()
			o.mark(it, cl)
			o.fcur = min(o.fcur+1, len(o.files)-1)
		}
	case "enter":
		return o, o.plan(false)
	case "d", "D":
		if f != nil && len(o.marks) == 0 {
			it, cl := item()
			if !o.mark(it, cl) {
				return o, nil
			}
		}
		return o, o.plan(k == "D")
	case "o":
		if f != nil {
			return o, reveal(f.Path())
		}
	case "f":
		o.ffocus = 0
	case "s":
		o.fsrt = (o.fsrt + 1) % 3
		o.rebuildFiles()
	case "r":
		if f != nil {
			if cl := o.cls.Path(f.Path()); cl.RecipeID != "" {
				return o, o.openRecipe(cl.RecipeID)
			}
		}
	}
	return o, nil
}
