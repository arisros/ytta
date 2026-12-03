package follow

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/arisros/ytta/internal/tmux"
)

// Known lists the terminal editors ytta can open a file in, in fallback order.
var Known = []string{"nvim", "hx", "vim", "micro", "kak", "nano", "emacs"}

func known(cmd string) bool {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return false
	}
	b := filepath.Base(f[0])
	for _, k := range Known {
		if b == k || (k == "hx" && b == "helix") {
			return true
		}
	}
	return false
}

// Editor is @ytta-editor when set, else the saved choice, else a detected editor, which is then saved.
func Editor(c tmux.Client, root string, panes []tmux.Pane) string {
	if out, _ := c.Run("show-options", "-gqv", "@ytta-editor"); strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	saved := filepath.Join(dir(root), "editor")
	if b, err := os.ReadFile(saved); err == nil && strings.TrimSpace(string(b)) != "" {
		return strings.TrimSpace(string(b))
	}
	ed := Detect(panes, os.Getenv, exec.LookPath)
	if ed != "" {
		_ = os.MkdirAll(dir(root), 0o700)
		_ = os.WriteFile(saved, []byte(ed+"\n"), 0o600)
	}
	return ed
}

// Detect picks the editor running in the most panes, else $VISUAL or $EDITOR, else the first installed.
func Detect(panes []tmux.Pane, getenv func(string) string, look func(string) (string, error)) string {
	count := map[string]int{}
	best := ""
	for _, p := range panes {
		if known(p.Command) {
			count[p.Command]++
			if best == "" || count[p.Command] > count[best] {
				best = p.Command
			}
		}
	}
	if best != "" {
		return best
	}
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if e := getenv(v); known(e) {
			return e
		}
	}
	for _, k := range Known {
		if _, err := look(k); err == nil {
			return k
		}
	}
	return ""
}

// Choices lists the installed editors, with current first when it is not one of them.
func Choices(current string, look func(string) (string, error)) []string {
	var out []string
	if current != "" && !slices.Contains(Known, current) {
		out = append(out, current)
	}
	for _, k := range Known {
		if _, err := look(k); err == nil {
			out = append(out, k)
		}
	}
	return out
}

// Choose saves cmd as the editor to use from now on.
func Choose(root, cmd string) error {
	if err := os.MkdirAll(dir(root), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir(root), "editor"), []byte(cmd+"\n"), 0o600)
}
