//go:build darwin

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/romus/space/internal/config"
	"github.com/romus/space/internal/humanize"
	"github.com/romus/space/internal/watch"
)

func (a *app) watchCmd() *cobra.Command {
	var off, check bool
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Check once a week whether there is something safe to clear, and say so",
		Long: "Asks when to look and from how much to speak up, then hands the check to launchd.\n" +
			"The check measures the caches space can vouch for (npm, pip, Homebrew, Xcode build output and others),\n" +
			"shows a notification when there is enough to clear, and exits. It never removes anything.\n\n" +
			"Nothing is scheduled until you turn it on here. To turn it off: space watch --off",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.load(); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			job, err := watch.NewJob(a.paths)
			if err != nil {
				return err
			}
			switch {
			case check:
				return a.checkNow(out)
			case off:
				return a.stopWatching(out, job)
			}
			if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
				return errors.New("space watch asks when to check, so it needs a terminal. Without one: --off or --check")
			}
			return a.askToWatch(cmd.Context(), out, job)
		},
	}
	cmd.Flags().BoolVar(&off, "off", false, "stop checking")
	cmd.Flags().BoolVar(&check, "check", false, "check now, once: this is what launchd runs")
	cmd.MarkFlagsMutuallyExclusive("off", "check")
	return cmd
}

// askToWatch shows the form and does what it was left with.
func (a *app) askToWatch(ctx context.Context, out io.Writer, job watch.Job) error {
	mode, err := a.themeMode("")
	if err != nil {
		return err
	}
	form := watch.NewForm(watch.Load(a.state), job.On(), humanize.Tilde(job.Path, a.paths.Home), mode)
	if _, err := tea.NewProgram(form, tea.WithContext(ctx)).Run(); err != nil {
		return err
	}
	switch form.Choice {
	case watch.TurnOn:
		return a.startWatching(out, job, form.Settings)
	case watch.TurnOff:
		return a.stopWatching(out, job)
	}
	fmt.Fprintln(out, "Nothing was changed.")
	return nil
}

func (a *app) startWatching(out io.Writer, job watch.Job, s watch.Settings) error {
	if err := s.Save(a.state); err != nil {
		return err
	}
	if err := job.Start(s.Schedule); err != nil {
		return err
	}
	fmt.Fprintf(out, "On: %s, when %s.\n", s.Schedule.Label, s.Limit())
	if config.Sandboxed() {
		fmt.Fprintln(out, "SPACE_HOME is set: launchd was not told, so nothing will run.")
	}
	fmt.Fprintln(out, "Try it now: space watch --check. Turn it off: space watch --off")
	return nil
}

func (a *app) stopWatching(out io.Writer, job watch.Job) error {
	if !job.On() {
		fmt.Fprintln(out, "It is off already.")
		return nil
	}
	if err := job.Stop(); err != nil {
		return err
	}
	fmt.Fprintln(out, "Off: space no longer checks on its own.")
	return nil
}

// checkNow is the scheduled check. The notification is left out in a
// sandbox: its numbers are not about this Mac.
func (a *app) checkNow(out io.Writer) error {
	s := watch.Load(a.state)
	r := watch.Check(a.paths.Home, a.state, s)
	if !r.Enough {
		fmt.Fprintf(out, "%s, under the %d GB you asked for: no notification.\n", r.Headline(), s.GB)
		return nil
	}
	fmt.Fprintf(out, "%s: %s\n", r.Headline(), r.Details())
	if config.Sandboxed() {
		return nil
	}
	return watch.Notify(r)
}
