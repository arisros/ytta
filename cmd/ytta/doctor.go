package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/arisros/ytta/internal/follow"
	"github.com/arisros/ytta/internal/install"
	"github.com/arisros/ytta/internal/store"
	"github.com/arisros/ytta/internal/tmux"
	"github.com/arisros/ytta/internal/ui"
)

func runDoctor(_ []string) error {
	ok := true
	check := func(pass bool, what, detail string) {
		mark := "✔"
		if !pass {
			mark, ok = "✘", false
		}
		fmt.Printf("%s %s", mark, what)
		if detail != "" {
			fmt.Printf(": %s", detail)
		}
		fmt.Println()
	}

	bin, _ := os.Executable()
	fmt.Printf("ytta %s at %s\n\n", buildVersion(), bin)
	if rev, err := os.ReadFile(filepath.Join(filepath.Dir(bin), ".rev")); err == nil {
		want := strings.TrimSpace(string(rev))
		check(want == buildVersion() || want == "", "binary matches its build stamp", "bin/.rev says "+want)
	}

	c := tmux.FromEnv()
	// The server's version, not the tmux on PATH: they can differ.
	out, err := c.Run("display-message", "-p", "#{version}")
	v := "tmux " + strings.TrimSpace(out)
	check(err == nil && tmuxAtLeast(v, 3, 2), "tmux 3.2 or newer (server)", v)
	fe, _ := c.Run("show-options", "-gv", "focus-events")
	check(strings.TrimSpace(fe) == "on", "focus-events on", "needed to repair Esc and denied prompts when you leave a pane")
	icon, _ := c.Run("show-options", "-gqv", "@ytta_pane_icon")
	check(strings.TrimSpace(icon) != "", "tmux-init has run", "icons, keys and tmux hooks")
	hooks, _ := c.Run("show-hooks", "-g")
	check(strings.Contains(hooks, " focus "), "focus hooks set", "")
	keys, _ := c.Run("list-keys", "-T", "prefix")
	check(strings.Contains(keys, " popup") && strings.Contains(keys, "sidebar toggle"), "keys bound",
		"the popup and sidebar keys; another plugin or a later bind-key may have taken them")
	if k, _ := c.Run("show-options", "-gqv", "@ytta-follow-key"); strings.TrimSpace(k) != "" {
		check(strings.Contains(keys, " follow toggle"), "editor follow key bound",
			"prefix "+strings.TrimSpace(k)+"; another plugin or a later bind-key may have taken it")
	}
	if panes, err := c.ListPanes(); err == nil {
		ed := follow.Editor(c, store.Root(), panes)
		f := strings.Fields(ed)
		found := len(f) > 0
		if found {
			_, err := exec.LookPath(f[0])
			found = err == nil
		}
		state := "off"
		if follow.Wanted(store.Root(), "") {
			state = "on for every pane"
		}
		check(found || state == "off", "editor follow "+state, "editor "+ed+"; change it with e in the popup or ytta follow editor")
	}
	if sound, _ := c.Run("show-options", "-gqv", "@ytta-sound"); strings.TrimSpace(sound) != "off" {
		player, _ := c.Run("show-options", "-gqv", "@ytta-sound-command")
		if f := strings.Fields(player); len(f) > 0 {
			_, err := exec.LookPath(f[0])
			check(err == nil, "sound player", f[0]+"; set @ytta-sound off or @ytta-sound-command if it is missing")
		}
	}

	settings, err := os.ReadFile(defaultSettingsPath())
	if err != nil {
		check(false, "Claude settings readable", err.Error())
	} else {
		events, _ := install.Owned(settings)
		recording := strings.Contains(string(settings), "hook --record")
		missing := []string{}
		for _, e := range liveEvents {
			if !contains(events, e) {
				missing = append(missing, e)
			}
		}
		gone := goneBinaries(settings)
		switch {
		case recording:
			check(false, "Claude hooks", "recorder installed; run ytta install --claude --apply for the live hooks")
		case len(missing) > 0:
			check(false, "Claude hooks", "missing "+strings.Join(missing, ", ")+"; run ytta install --claude --apply")
		case len(gone) > 0:
			check(false, "Claude hooks", "they call "+strings.Join(gone, ", ")+", which is gone; run ytta install --claude --apply")
		default:
			check(true, "Claude hooks", strconv.Itoa(len(events))+" events")
		}
		var parsed struct {
			StatusLine *struct {
				Command string `json:"command"`
			} `json:"statusLine"`
		}
		_ = json.Unmarshal(settings, &parsed)
		switch {
		case parsed.StatusLine != nil && strings.Contains(parsed.StatusLine.Command, install.LegacyMarker):
			check(false, "statusLine", "it calls "+install.LegacyMarker+", which is gone, so token usage and plan limits are not shown; run ytta install --claude --apply")
		case parsed.StatusLine != nil && strings.Contains(parsed.StatusLine.Command, install.WrapFlag):
			check(true, "statusLine", "yours is shown, and ytta records token usage and plan limits from it")
		case parsed.StatusLine != nil && strings.Contains(parsed.StatusLine.Command, install.Marker):
			check(true, "statusLine", "ytta records token usage and plan limits")
		case parsed.StatusLine != nil:
			check(true, "statusLine", "yours is kept, so token usage and plan limits are not shown; ytta install --claude --wrap-statusline --apply keeps yours and records them")
		default:
			check(false, "statusLine", "not set; ytta install --claude --apply adds it for usage and plan limits")
		}
		if install.HasLegacy(settings) {
			check(false, "no "+install.LegacyMarker+" entries", "hooks or a statusLine from before the rename to ytta do nothing; run ytta install --claude --apply")
		}
		if strings.Contains(string(settings), "window-status-style") {
			check(false, "no old tab coloring hooks", "a hook still sets window-status-style and will fight ytta's icons")
		}
	}

	// Other agents are only reported once ytta is installed for them.
	for _, t := range targets[1:] {
		file, err := os.ReadFile(t.path())
		if err != nil {
			continue
		}
		if t.plugin != nil {
			if strings.Contains(string(file), install.Marker) {
				_, statErr := os.Stat(t.binary(string(file)))
				check(statErr == nil, t.title+" plugin", "installed; run ytta install --"+t.name+" --apply again if ytta has moved")
			}
			continue
		}
		if t.block != nil {
			if install.HasBlock(file) {
				check(true, t.title+" hooks", "installed")
			}
			continue
		}
		if t.named {
			if events, _ := install.NamedOwned(file, install.Marker); len(events) > 0 {
				cmds, _ := install.NamedCommands(file, install.Marker)
				gone := goneCommandBinaries(cmds)
				switch {
				case slices.ContainsFunc(cmds, func(c string) bool { return strings.Contains(c, "hook --record") }):
					check(false, t.title+" hooks", "recorder installed; run ytta install --"+t.name+" --apply for the live hooks")
				case len(gone) > 0:
					check(false, t.title+" hooks", "they call "+strings.Join(gone, ", ")+", which is gone; run ytta install --"+t.name+" --apply")
				default:
					check(true, t.title+" hooks", strconv.Itoa(len(events))+" events")
				}
				if t.statusLine != nil {
					settings, _ := os.ReadFile(t.statusLine())
					pass, detail := statusLineHealth(settings, t.name)
					check(pass, t.title+" statusLine", detail)
				}
			}
			continue
		}
		if events, _ := install.Owned(file); len(events) > 0 {
			detail := strconv.Itoa(len(events)) + " events"
			if t.doctorNote != "" {
				detail += "; " + t.doctorNote
			}
			check(true, t.title+" hooks", detail)
		}
	}

	dir := store.DefaultDir()
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	check(true, "state directory", fmt.Sprintf("%s (%d sessions)", dir, len(files)))

	if panes, err := c.ListPanes(); err == nil {
		rows := ui.Agents(panes, time.Now())
		check(true, "agents visible", fmt.Sprintf("%d (%s)", len(rows), ui.Summary(ui.Counts(rows), false)))
		stale, here := 0, map[string]bool{}
		for _, p := range panes {
			here[p.SID] = p.SID != ""
			if p.State != "" && p.Sidebar == "" && !p.Alive() {
				stale++
			}
		}
		detail := ""
		if stale > 0 {
			detail = fmt.Sprintf("%d panes keep a state after their agent exited; opening a view clears them", stale)
		}
		check(stale == 0, "no stale agents", detail)
		orphans := 0
		for _, f := range files {
			if !here[strings.TrimSuffix(filepath.Base(f), ".json")] {
				orphans++
			}
		}
		if orphans > 0 {
			check(true, "session records", fmt.Sprintf("%d without a pane on this server; they are pruned after 72 hours", orphans))
		}
	}
	if !ok {
		return fmt.Errorf("some checks failed")
	}
	return nil
}

// goneBinaries lists the ytta binaries the hooks and statusLine in settings
// call but that do not exist. Their guard turns a missing binary into a
// silent no-op, so nothing else would notice a moved or renamed plugin.
func goneBinaries(settings []byte) []string {
	commands, _ := install.Commands(settings)
	var parsed struct {
		StatusLine *struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if json.Unmarshal(settings, &parsed) == nil && parsed.StatusLine != nil &&
		strings.Contains(parsed.StatusLine.Command, install.Marker) {
		commands = append(commands, parsed.StatusLine.Command)
	}
	return goneCommandBinaries(commands)
}

func goneCommandBinaries(commands []string) []string {
	var gone []string
	for _, c := range commands {
		bin := guardedBinary(c)
		if bin == "" || contains(gone, bin) {
			continue
		}
		if _, err := os.Stat(bin); err != nil {
			gone = append(gone, bin)
		}
	}
	return gone
}

// statusLineHealth judges the statusLine an agent other than Claude Code
// reports its context and quota through. Unlike Claude's, a statusLine of the
// user's own fails: ytta's runs beside the agent's bar, so it never needs one.
func statusLineHealth(settings []byte, name string) (bool, string) {
	var parsed struct {
		StatusLine *struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	_ = json.Unmarshal(settings, &parsed)
	fix := "; run ytta install --" + name + " --apply"
	switch {
	case parsed.StatusLine == nil:
		return false, "not set, so context and quota are not shown" + fix
	case !strings.Contains(parsed.StatusLine.Command, install.Marker):
		return false, "yours is kept, so context and quota are not shown; remove it, then run ytta install --" + name + " --apply"
	}
	if gone := goneCommandBinaries([]string{parsed.StatusLine.Command}); len(gone) > 0 {
		return false, "it calls " + strings.Join(gone, ", ") + ", which is gone" + fix
	}
	return true, "ytta records context and quota"
}

// tmuxVersion finds "3.5" in "tmux 3.5a", "tmux next-3.6" or "3.3".
var tmuxVersion = regexp.MustCompile(`(\d+)\.(\d+)`)

func tmuxAtLeast(v string, major, minor int) bool {
	m := tmuxVersion.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	maj, _ := strconv.Atoi(m[1])
	mnr, _ := strconv.Atoi(m[2])
	return maj > major || (maj == major && mnr >= minor)
}

// between is the text after the first start and before the next end.
func between(s, start, end string) string {
	_, rest, ok := strings.Cut(s, start)
	if !ok {
		return ""
	}
	out, _, _ := strings.Cut(rest, end)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
