# space

See what takes up your Mac's disk, and clean it safely, from the terminal.

```
▇▅▂ space  ~/                                 Macintosh HD  ████████████████████░░░░  82 GB free of 494

 Folders  Files  Recipes 3  Suggestions 9                                    9 suggestions · 30.7 GB
─━━━━━━━─────────────────────────────────────────────────────────────────────────────────────────────
    Library/        ██████████████████████████████    148.2 GB    46%
  ◆ .local/         ███████▊                           38.4 GB    12%   podman machine
    Developer/      ██████▍                            31.7 GB    10%
    Projects/       █████▋                             27.9 GB     9%   node_modules × 41 · 9.1 GB
  ○ Pictures/       █▉                                  9.6 GB     3%
  ● .npm/           ▊                                   4.2 GB     1%   npm cache
```

## Install

```
brew tap romus/tap
brew trust romus/tap
brew install space
```

Homebrew asks you to trust a third-party tap before it loads anything from it,
hence `brew trust`. The formula installs one binary for Apple silicon and
Intel, with shell completions. Or [build it yourself](#building).

## How it works

1. **Size is the only hierarchy.** Everything is sorted by the space it takes
   on disk (`st_blocks × 512`), so a sparse 100 GB VM image that really uses
   38 GB shows as 38 GB.
2. **Every row knows how it is removed.**

   | Mark | Meaning | What happens |
   | --- | --- | --- |
   | `·` | plain files | moved to the Trash |
   | `●` | cache | moved to the Trash; safe to delete with `D`, it will be rebuilt |
   | `◆` | owned by a recipe | the recipe runs the right commands in the right order |
   | `○` | protected folder | cannot be removed whole: open it and pick inside |

3. **Nothing runs without a plan.** The plan is exactly the commands that will
   run. Copy it as a shell script with `c`, or `space plan --script > clean.sh`.
4. **Reversible by default.** `d` moves to the Trash, `D` deletes for good and
   asks twice.

`○` marks the folders nobody means to lose in one keystroke: `Documents`,
`Desktop`, `Pictures`, `Music`, `Movies`, `Downloads`, `Library` and a few
more. The folder itself stays; everything inside it can be removed.

When something cannot be removed, space removes the rest and lists what stayed
behind with the reason, such as macOS not allowing it without Full Disk Access.

space shows the folder it is started in and never goes above it. Started above
your home folder (in `/` or `/Users`), it only looks: nothing can be removed.

## Suggestions

When the scan is over, space looks through it for what could go, and says why.
The Suggestions tab opens once there is something to show; until then, and when
nothing of 500 MB or more is found, it stays grey.

```
 SAFE TO CLEAR  rebuilt when needed · preselected                                          8.0 GB
 [✓] ● npm cache                          4.2 GB   ~/.npm/_cacache · refilled on the next install
 [✓] ● Xcode build output                 2.9 GB   DerivedData · Xcode rebuilds it
 [✓] ● pip cache                          900 MB   ~/Library/Caches/pip · refilled on the next install

 WORTH A LOOK  you decide · not marked                                                    20.9 GB
 [ ]   Installers in Downloads × 3        9.4 GB   .dmg .iso .xip · none opened in 45 days
     ◆ Unused Podman images               6.4 GB   opens the recipe · 1 machine · 6 images
 [ ]   node_modules in 4 projects         5.1 GB   projects not touched for 8 months

 YOURS  only shown · open in Finder                                                       14.2 GB
  ○    screen-recording-march.mov        14.2 GB   not opened in 241 days · ~/Movies
```

- **Safe to clear** is a short list of caches space can vouch for: npm, pip,
  Homebrew, Yarn, Gradle, CocoaPods, the Go build cache, Xcode's DerivedData
  and Spotify. Only these are marked for you.
- **Worth a look** is for you to decide: installers in Downloads not opened for
  a month, `node_modules` of projects nobody touched for half a year (only with
  a lock file next to them), other large caches, and recipes with something to
  remove.
- **Yours** is only shown: large files not opened for half a year, iPhone
  backups that a newer one has replaced, and caches that hold more than a cache.

`→` says why and lists every path, `x` stops suggesting a row for good, `h`
shows what is hidden. Only the folder you opened is looked at.

Caches and `node_modules` are deleted right away, since in the Trash they would
go on taking the space. Installers do not come back, so before their step runs
the plan asks you to type `delete`, or `1` sends them to the Trash instead.

### A weekly check

```
space watch            choose when to check and from how much to speak up
space watch --off      stop
```

Nothing is scheduled until you turn it on here. macOS then starts space once a
week; it measures the caches from *Safe to clear*, shows a notification when
there is enough of them, and exits. It never removes anything. The notification
has no buttons and not the icon of space: macOS gives those to signed
applications only. Run `space watch --off` before you uninstall space.

> The path of the Spotify cache has not been checked on a Mac with Spotify, and
> the scheduled check has only been run by hand, not yet by launchd.

## Recipes

A recipe handles what you cannot simply delete.

| Recipe | Owns | What it does |
| --- | --- | --- |
| Docker | `~/Library/Containers/com.docker.docker` | removes the images, containers, volumes and build cache you pick from Docker Desktop on this Mac, which then gives the freed space of its disk file back to macOS. Only shown when Docker Desktop is installed; every command names its own context, so a remote engine is never touched |
| Podman | `~/.local/share/containers` | removes the images, containers and volumes you pick, runs `fstrim` inside the machine so macOS learns which blocks are free, then stops the machine and starts it again |
| Simulators | `~/Library/Developer/CoreSimulator/Devices` | removes the simulator runtimes and devices you pick, through `xcrun simctl`. A runtime is the system image of one iOS version, about 8 GB, kept outside your home folder; it goes together with its devices and Xcode can download it again. A device holds the apps and data of one simulator and can go on its own. Nothing is picked for you, and a runtime with a running simulator stays. Only shown when Xcode is installed |
| Claude Code | `~/.claude` | moves sessions you have not used for a while to the Trash, with their sub-agent logs and file checkpoints |
| Codex | `~/.codex` | moves old session rollouts to the Trash and deletes old logs |
| Git | the repositories under the folder you opened | deletes the branches that are merged, gone on origin or pushed, then forgets them in the reflog and compacts `.git`, the same steps in every repository, four repositories at a time. Branches that are not merged go to the Trash as a bundle first |

The agent recipes work from an allow-list. Settings, `CLAUDE.md`, memory,
skills, plugins, `config.toml`, `auth.json` and the sqlite databases are never
touched, and neither is a session that is open right now.

> The Podman recipe is tested against recorded command output only. It has
> not yet been run against a real Podman machine.
>
> The Docker recipe reads a real Docker Desktop (4.100 with Docker 29.9), but
> its removal steps have not been run against one yet, and how soon the disk
> file shrinks after a removal has not been measured.
>
> The Simulators recipe reads a real Xcode (27.2) and removes devices of a
> device set of its own with the real `simctl`. A runtime has not been
> deleted through it yet, so whether that asks for a password and how soon
> macOS gives the space back has not been measured.

## Usage

```
space                           open the folder you are in
space ~/Downloads               open another folder
space --path ~/Downloads        the same, as a flag (-p for short)
space --files                   start on the Files tab
space --theme system|light|dark

space recipe                    list the recipes found on this Mac
space recipe claude --dry-run   show a plan and change nothing
space recipe claude             show the plan, ask, then run it
space recipe git -p ~/work      the Git plan for the repositories under ~/work
space plan --script > clean.sh  every plan, as a shell script

space watch                     check every week, and say when there is enough to clear
```

### Keys

| Key | Does |
| --- | --- |
| `↑` `↓` `→` `←` | move, open a folder, go to the parent |
| `tab` | Folders · Files · Recipes · Suggestions |
| `space` | mark a row |
| `enter` | plan for the marked rows |
| `d` / `D` | plan: move to the Trash / delete forever |
| `r` | open the recipe of a `◆` row |
| `/` | search |
| `o` | reveal in Finder |
| `x` / `h` | on Suggestions: don’t suggest again / show what is hidden |
| `t` | theme: system → light → dark |
| `?` | every key |

## Themes

`system` follows the background of your terminal, asked through the terminal
itself; if the terminal does not answer, it follows the macOS appearance.
`light` and `dark` are fixed. space always paints its own background, so a
light theme stays readable in a dark terminal. To ask, it puts the terminal's
own background back for an instant, so the answer is the terminal's colour and
not the one space painted.

The theme is chosen by, in order: `--theme`, the `SPACE_THEME` variable,
`theme` in `~/.config/space/config.toml`, the last choice made with `t`.

```toml
# ~/.config/space/config.toml
theme = "system"
```

`NO_COLOR` is respected: the marks `· ● ◆ ○` carry the same meaning as colour.

## In the terminal's tab

While a plan runs, space tells the terminal how far it is, when `sudo` waits
for a password, and how the run ended, with the
[Program Status Protocol](https://www.superlogical.com/rex/docs/build/program-status)
(OSC 7501). A terminal that knows it, such as Rex, shows this on the tab, so
you can leave a long cleanup and see when it needs you. Other terminals ignore
it.

## Files space writes

| Path | What |
| --- | --- |
| `~/.config/space/config.toml` | your settings; space only reads it |
| `~/.local/state/space/state.json` | the theme picked with `t`, pinned projects, hidden recipes and suggestions, the Git rule, the choice made in `space watch` |
| `~/.local/state/space/git/` | where a bundle is written on its way to the Trash; empty between runs |
| `~/Library/LaunchAgents/dev.space.watch.plist` | the weekly check, only while it is turned on |
| `~/.local/state/space/YYYY-MM-DD.log` | every plan that ran, with the output of each step |

## Full Disk Access

Without it macOS hides some folders (Mail, Messages, Safari data). space counts
what it could not read and says so. To see everything, add your terminal in
System Settings › Privacy & Security › Full Disk Access.

## Building

Requires Go 1.27 or later and macOS.

```
make build     # ./space
make install   # ~/.local/bin/space; PREFIX=/usr/local for a system-wide one
make uninstall # removes the binary, keeps settings and logs
make uninstall-all  # removes the binary, settings, state and logs
make test
make lint
make run       # try it on a throwaway home in /tmp/space-home
make dist      # dist/space-<version>-macos-universal.tar.gz, what Homebrew installs
make icons     # assets/icon/*.png from the SVG masters, after they change
```

`make install` and Homebrew put the binary in different places
(`~/.local/bin` and Homebrew's `bin`). With both, your `PATH` decides which
one runs; `make uninstall` removes the first.

`SPACE_HOME=<dir>` makes space treat a folder as the home directory: it opens
it instead of the current folder, looks for `.claude` and `.codex` inside it,
and uses its own `.Trash`. The Simulators recipe then works on a device set
inside that folder and only asks `simctl` what it would delete of a runtime.
`hack/mkfixture.sh <dir>` fills such a folder with test data.

## Layout

```
cmd/space           entry point
pkg/recipe          the recipe contract
internal/scan       parallel disk scanner
internal/classify   which path is removed how
internal/suggest    what could go, and why
internal/watch      the weekly check: launchd job, form, notification
internal/engine     runs plans: the only code that changes the disk
internal/recipes    trash, docker, podman, simulators, git, agents (Claude Code, Codex)
internal/ui         theme, drawing kit, screens, status for the terminal
internal/cli        commands
assets/icon         the icon: SVG masters and the PNG sizes made from them
```

## License

MIT
