//go:build darwin

package suggest

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/romus/space/internal/scan"
)

const (
	nodeModules  = "node_modules"
	projectStale = 180 * 24 * time.Hour
)

// Without a lock file an install may bring back other versions, or nothing.
var lockFiles = []string{
	"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb",
}

// project is a folder whose node_modules one install brings back.
type project struct {
	dir     *scan.Dir
	touched time.Time // the newest change anywhere in it, .git included
	modules []*scan.Dir
}

func (p *project) saw(t time.Time) {
	if p != nil && t.After(p.touched) {
		p.touched = t
	}
}

// modules finds node_modules in projects nobody has touched for half a year.
func (in Input) modules() []Finding {
	f := Finding{ID: nodeModules, Group: Look, Kind: Modules}
	var newest time.Time
	n, last := 0, ""
	for _, p := range in.projects() {
		if in.Now.Sub(p.touched) < projectStale {
			continue
		}
		n, last = n+1, p.dir.Name
		if p.dir.Parent == nil {
			last = filepath.Base(p.dir.Name)
		}
		if p.touched.After(newest) {
			newest = p.touched
		}
		for _, m := range p.modules {
			name := last
			if rel, err := filepath.Rel(p.dir.Path(), m.Parent.Path()); err == nil && rel != "." {
				name = filepath.Join(last, rel)
			}
			f.Entries = append(f.Entries, Entry{Name: name, Path: m.Path(), Bytes: m.Size(), When: p.touched})
		}
	}
	if f = made(f); n == 0 || f.Bytes < in.Min {
		return nil
	}
	since := newest.Format("January 2006")
	if n == 1 {
		f.Title = "node_modules in " + last
		f.Why = "project not touched for " + idle(newest, in.Now)
		f.About = "Nothing in it changed since " + since + ". An install with its lock file brings them back."
	} else {
		f.Title = fmt.Sprintf("node_modules in %d projects", n)
		f.Why = "projects not touched for " + idle(newest, in.Now)
		f.About = "Nothing in them changed since " + since + ". An install with their lock files brings them back."
	}
	return []Finding{f}
}

// projects walks the tree once. Hidden folders and ~/Library are left out:
// an editor's extensions and globally installed tools have node_modules too,
// and no install in a project brings those back.
func (in Input) projects() []*project {
	var out []*project
	var visit func(d *scan.Dir, path string, enclosing *project)
	visit = func(d *scan.Dir, path string, enclosing *project) {
		p := enclosing
		modules := in.Scan.Child(d, nodeModules)
		if modules != nil && exists(path, "package.json") {
			if locked(path) {
				p = &project{dir: d}
				out = append(out, p)
			}
			// Without its own lock file it is a package of the workspace
			// around it, whose lock file covers it.
			if p != nil {
				p.modules = append(p.modules, modules)
				p.saw(modules.ModTime)
			}
		}
		if p != nil {
			p.saw(d.Touched())
		}
		for _, c := range in.Scan.Children(d) {
			sub := filepath.Join(path, c.Name)
			switch {
			case c.Name == nodeModules:
			case p != nil && c.Name == ".git":
				p.saw(c.Touched()) // a commit or a checkout is work too
			case !in.private(sub):
				visit(c, sub, p)
			}
		}
	}
	root := in.Scan.Root
	if !in.private(root.Name) {
		visit(root, root.Name, nil)
	}
	return out
}

func exists(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return err == nil
}

func locked(dir string) bool {
	for _, name := range lockFiles {
		if exists(dir, name) {
			return true
		}
	}
	return false
}
