//go:build darwin

package watch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/romus/space/internal/config"
)

// Job is the scheduled check as launchd knows it: one file in LaunchAgents.
type Job struct {
	Path string // the plist
	Exe  string // the space to run
	// Launchctl talks to launchd. Nil under SPACE_HOME: a sandbox writes its
	// own plist and never starts anything on the Mac.
	Launchctl func(args ...string) error
}

// NewJob describes the job for a home directory.
func NewJob(paths config.Paths) (Job, error) {
	exe, err := os.Executable()
	if err != nil {
		return Job{}, err
	}
	j := Job{Path: filepath.Join(paths.Home, "Library", "LaunchAgents", Label+".plist"), Exe: lasting(exe)}
	if !config.Sandboxed() {
		j.Launchctl = launchctl
	}
	return j, nil
}

// On reports whether the check is turned on.
func (j Job) On() bool {
	_, err := os.Stat(j.Path)
	return err == nil
}

// Start writes the plist and hands it to launchd, in place of the one that
// may be there. A job launchd refuses is not left behind.
func (j Job) Start(s Schedule) error {
	if err := os.MkdirAll(filepath.Dir(j.Path), 0o755); err != nil {
		return err
	}
	tmp := j.Path + ".tmp"
	if err := os.WriteFile(tmp, []byte(plist(j.Exe, s, environment())), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, j.Path); err != nil {
		return err
	}
	if j.Launchctl == nil {
		return nil
	}
	_ = j.Launchctl("bootout", domain()+"/"+Label) // fails when it is not loaded
	var err error
	for range 5 {
		if err = j.Launchctl("bootstrap", domain(), j.Path); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond) // the old job may still be going away
	}
	_ = os.Remove(j.Path)
	return fmt.Errorf("launchd did not take the job: %w", err)
}

// Stop takes the job away from launchd and removes the plist.
func (j Job) Stop() error {
	if j.Launchctl != nil {
		_ = j.Launchctl("bootout", domain()+"/"+Label)
	}
	if err := os.Remove(j.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func launchctl(args ...string) error {
	out, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
	if msg := strings.TrimSpace(string(out)); err != nil && msg != "" {
		return errors.New(msg)
	}
	return err
}
