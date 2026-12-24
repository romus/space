//go:build darwin

package watch

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Label is the name of the job for launchd.
const Label = "dev.space.watch"

// plist describes the job: run "space watch --check" on the schedule, and
// not when it is loaded. A Mac that slept through the time runs it on waking.
func plist(exe string, s Schedule, env map[string]string) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	fmt.Fprintf(&b, "\t<key>Label</key>\n\t<string>%s</string>\n", Label)
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, a := range []string{exe, "watch", "--check"} {
		fmt.Fprintf(&b, "\t\t<string>%s</string>\n", escape(a))
	}
	b.WriteString("\t</array>\n")
	if len(env) > 0 {
		b.WriteString("\t<key>EnvironmentVariables</key>\n\t<dict>\n")
		for _, k := range envKeys {
			if v := env[k]; v != "" {
				fmt.Fprintf(&b, "\t\t<key>%s</key>\n\t\t<string>%s</string>\n", k, escape(v))
			}
		}
		b.WriteString("\t</dict>\n")
	}
	b.WriteString("\t<key>StartCalendarInterval</key>\n\t<dict>\n")
	for _, kv := range s.at {
		fmt.Fprintf(&b, "\t\t<key>%s</key>\n\t\t<integer>%d</integer>\n", kv[0], kv[1])
	}
	b.WriteString("\t</dict>\n\t<key>ProcessType</key>\n\t<string>Background</string>\n</dict>\n</plist>\n")
	return b.String()
}

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// launchd does not read the shell's settings, so what moves state.json has
// to be written into the job, or the check would look for it elsewhere.
var envKeys = []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME"}

func environment() map[string]string {
	env := map[string]string{}
	for _, k := range envKeys {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	return env
}

// lasting is a path to space that survives an update. Homebrew keeps each
// version in a folder of its own, …/Cellar/space/1.2.3/bin/space, and
// removes the old one; the link in …/bin stays.
func lasting(exe string) string {
	prefix, _, ok := strings.Cut(exe, "/Cellar/")
	if !ok {
		return exe
	}
	link := filepath.Join(prefix, "bin", filepath.Base(exe))
	if _, err := os.Stat(link); err != nil {
		return exe
	}
	return link
}
