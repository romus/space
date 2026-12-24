//go:build darwin

package screens

import (
	"path/filepath"
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/romus/space/internal/classify"
	"github.com/romus/space/internal/scan"
	"github.com/romus/space/pkg/recipe"
)

// frow is one row of the Folders tab: a directory from the tree, or a file
// of the current directory.
type frow struct {
	name  string
	path  string
	size  int64
	files int64
	dir   *scan.Dir // nil for a file
	atime time.Time
	class classify.Class
}

func (r frow) openable() bool {
	return r.dir != nil && !r.dir.Bundle && !r.dir.Unreadable && !r.dir.Dataless
}

func (o *Overview) rebuildFolders() {
	if o.restore != "" {
		// Not there yet: show nothing rather than the top folder.
		o.rows = nil
		return
	}
	keep := ""
	if o.cur < len(o.rows) {
		keep = o.rows[o.cur].path
	}
	base := o.cwd.Path()
	var rows []frow
	for _, d := range o.sc.Children(o.cwd) {
		if !o.match(d.Name) {
			continue
		}
		path := filepath.Join(base, d.Name)
		rows = append(rows, frow{
			name: d.Name, path: path, size: d.Size(), files: d.Files(), dir: d,
			atime: d.ModTime, class: o.cls.Path(path),
		})
	}
	entries, ok := o.listing[base]
	if !ok {
		entries, _ = scan.List(base)
		o.listing[base] = entries
	}
	for _, e := range entries {
		if !o.match(e.Name) {
			continue
		}
		path := filepath.Join(base, e.Name)
		rows = append(rows, frow{
			name: e.Name, path: path, size: e.Size, files: 1, atime: e.Atime, class: o.cls.Path(path),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].size != rows[j].size {
			return rows[i].size > rows[j].size
		}
		return rows[i].name < rows[j].name
	})
	o.rows = rows
	if keep != "" {
		for i, r := range rows {
			if r.path == keep {
				o.cur = i
				break
			}
		}
	}
	o.cur = min(max(o.cur, 0), max(0, len(rows)-1))
}

func (o *Overview) foldersKey(k string) (Screen, tea.Cmd) {
	if move(&o.cur, k, len(o.rows), max(1, o.c.H-10)) {
		return o, nil
	}
	var row *frow
	if o.cur < len(o.rows) {
		row = &o.rows[o.cur]
	}
	switch k {
	case "right", "l":
		o.open(row)
	case "enter":
		if len(o.marks) > 0 {
			return o, o.plan(false)
		}
		o.open(row)
	case "left", "h", "backspace":
		if o.cwd != nil && o.cwd.Parent != nil {
			from := o.cwd.Path()
			o.cwd = o.cwd.Parent
			o.cur, o.off, o.search = 0, 0, ""
			o.rebuildFolders()
			for i, r := range o.rows {
				if r.path == from {
					o.cur = i
				}
			}
		}
	case "space":
		if row != nil {
			o.mark(recipe.Item{Path: row.path, Title: row.name, Bytes: row.size, Kind: row.class.Kind}, row.class)
			o.cur = min(o.cur+1, len(o.rows)-1)
		}
	case "d", "D":
		if row != nil && len(o.marks) == 0 {
			if !o.mark(recipe.Item{Path: row.path, Title: row.name, Bytes: row.size, Kind: row.class.Kind}, row.class) {
				return o, nil
			}
		}
		return o, o.plan(k == "D")
	case "r":
		if row != nil && row.class.RecipeID != "" {
			return o, o.openRecipe(row.class.RecipeID)
		}
		o.toast.set("No recipe for this row. Recipes are marked ◆")
	case "o":
		if row != nil {
			return o, reveal(row.path)
		}
	}
	return o, nil
}

func (o *Overview) open(row *frow) {
	if row == nil {
		return
	}
	if !row.openable() {
		if row.dir != nil && row.dir.Unreadable {
			o.toast.set("Not readable. Give your terminal Full Disk Access in System Settings › Privacy & Security")
		}
		return
	}
	o.cwd = row.dir
	o.cur, o.off, o.search = 0, 0, ""
	o.rebuildFolders()
}
