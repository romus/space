//go:build darwin

package scan

import "time"

// Visit calls fn for every directory below d, parents first. When fn
// returns false, what is below that directory is skipped. d itself is not
// visited. Bundles have nothing below them: they are measured, not read.
func (s *Scanner) Visit(d *Dir, fn func(*Dir) bool) {
	for _, c := range s.below(d) {
		if fn(c) {
			s.Visit(c, fn)
		}
	}
}

// below is the subdirectories of d in the order they were read.
func (s *Scanner) below(d *Dir) []*Dir {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return d.dirs
}

// Child is the subdirectory of d with a name, or nil.
func (s *Scanner) Child(d *Dir, name string) *Dir {
	for _, c := range s.below(d) {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Touched is when something directly inside d last changed: a file was
// edited, or an entry was added, renamed or removed.
func (d *Dir) Touched() time.Time {
	if edited := time.Unix(d.Edited, 0); d.Edited > 0 && edited.After(d.ModTime) {
		return edited
	}
	return d.ModTime
}
