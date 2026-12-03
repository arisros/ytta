package follow

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/arisros/ytta/internal/tmux"
)

func TestSwitches(t *testing.T) {
	root := t.TempDir()
	if Wanted(root, "%1") {
		t.Fatal("follow is on before anything turned it on")
	}
	must(t, SetAll(root, true))
	if !Wanted(root, "%1") {
		t.Fatal("global on did not reach a pane")
	}
	must(t, SetPane(root, "%1", false))
	if Wanted(root, "%1") || !Wanted(root, "%2") {
		t.Fatal("a pane switch must override only its own pane")
	}
	must(t, SetAll(root, false))
	must(t, SetPane(root, "%3", true))
	if !Wanted(root, "%3") || Wanted(root, "%2") {
		t.Fatal("a pane turned on must follow while the rest stay off")
	}
	must(t, ClearPanes(root))
	if Wanted(root, "%3") {
		t.Fatal("pane switches survived ClearPanes")
	}
	must(t, SetAll(root, false))
}

func TestLine(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.go")
	must(t, os.WriteFile(f, []byte("package a\n\nfunc A() {\n}\n"), 0o600))
	for needle, want := range map[string]int{"func A() {": 3, "": 1, "missing": 1, "package": 1} {
		if got := Line(f, needle); got != want {
			t.Errorf("Line(%q) = %d, want %d", needle, got, want)
		}
	}
	if Line(filepath.Join(t.TempDir(), "gone"), "x") != 1 {
		t.Error("a missing file must open at line 1")
	}
}

func TestOpen(t *testing.T) {
	cases := []struct {
		cmd  string
		kind string
		want []string
	}{
		{"nvim", "nvim", []string{"+7", "/r/a.go"}},
		{"/opt/bin/nvim -u NONE", "nvim", []string{"+7", "/r/a.go"}},
		{"hx", "hx", []string{"/r/a.go:7"}},
		{"helix", "hx", []string{"/r/a.go:7"}},
		{"emacs", "emacs", []string{"-nw", "+7", "/r/a.go"}},
		{"micro", "plain", []string{"+7", "/r/a.go"}},
	}
	for _, c := range cases {
		k := Kind(c.cmd)
		if k != c.kind {
			t.Errorf("Kind(%q) = %q, want %q", c.cmd, k, c.kind)
		}
		if got := Open(k, "/r/a.go", 7); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Open(%q) = %v, want %v", k, got, c.want)
		}
	}
}

func TestDetect(t *testing.T) {
	none := func(string) string { return "" }
	missing := func(string) (string, error) { return "", errors.New("no") }
	panes := []tmux.Pane{{Command: "zsh"}, {Command: "hx"}, {Command: "nvim"}, {Command: "nvim"}, {Command: "2.1.0"}}
	if got := Detect(panes, none, missing); got != "nvim" {
		t.Errorf("most used editor: got %q", got)
	}
	env := func(k string) string { return map[string]string{"VISUAL": "code --wait", "EDITOR": "hx"}[k] }
	if got := Detect(nil, env, missing); got != "hx" {
		t.Errorf("a GUI $VISUAL must be skipped for a terminal $EDITOR: got %q", got)
	}
	only := func(n string) (string, error) {
		if n == "micro" {
			return "/bin/micro", nil
		}
		return "", errors.New("no")
	}
	if got := Detect(nil, none, only); got != "micro" {
		t.Errorf("installed fallback: got %q", got)
	}
	if got := Detect(nil, none, missing); got != "" {
		t.Errorf("nothing found: got %q", got)
	}
}

func TestRevealQuotes(t *testing.T) {
	got := reveal("/r/it's.go", 3, "✻ bob's fix · claude")
	for _, want := range []string{"'/r/it''s.go'", "'✻ bob''s fix · claude'", ", 3, "} {
		if !strings.Contains(got, want) {
			t.Errorf("reveal() = %s\nmissing %s", got, want)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
