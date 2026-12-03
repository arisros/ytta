package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func editPayload(file, newString string) string {
	return `,"tool_name":"Edit","tool_input":{"file_path":"` + file + `","new_string":"` + newString + `"}`
}

func TestFollowOpensTheEditedFileOncePerWindow(t *testing.T) {
	h := newHarness(t)
	dir, err := os.MkdirTemp("", "ytta-follow-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	file := filepath.Join(dir, "a.go")
	if err := os.WriteFile(file, []byte("package a\n\nfunc B() {\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "opened")
	editor := filepath.Join(dir, "fakeedit")
	script := "#!/bin/sh\necho \"$@\" >> " + out + "\nexec sleep 100000\n"
	if err := os.WriteFile(editor, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	h.tmux("set-option", "-g", "@ytta-editor", editor)

	a := h.agent("alpha")
	h.hook(a, "SessionStart", `,"source":"startup"`)
	h.hook(a, "PostToolUse", editPayload(file, "func B() {"))
	if h.opt(a, "window_panes") != "2" {
		t.Fatal("follow is off by default, yet an editor opened")
	}

	h.ytta("", "follow", "on")
	h.hook(a, "PostToolUse", editPayload(file, "func B() {"))
	h.eventually(func() bool {
		b, _ := os.ReadFile(out)
		return strings.TrimSpace(string(b)) == "+3 "+file
	}, "the editor opened at the edited line")
	h.eventually(func() bool { return h.opt(a, "window_panes") == "3" }, "one editor pane")

	b := h.agent("alpha")
	h.hook(b, "SessionStart", `,"source":"startup"`)
	h.hook(b, "PostToolUse", editPayload(file, "package a"))
	h.hook(a, "PostToolUse", editPayload(file, "package a"))
	h.eventually(func() bool { return h.opt(a, "window_panes") == "4" }, "the second agent's pane")
	if n := strings.Count(h.tmux("list-panes", "-t", a, "-F", "#{@ytta_editor}"), "plain"); n != 1 {
		t.Fatalf("%d editor panes in one window, want 1", n)
	}

	h.ytta("", "follow", "off", "--pane", a)
	h.tmux("kill-pane", "-t", h.tmux("list-panes", "-t", a, "-f", "#{@ytta_editor}", "-F", "#{pane_id}"))
	h.hook(a, "PostToolUse", editPayload(file, "func B() {"))
	h.hook(b, "PostToolUse", editPayload(file, "func B() {"))
	h.eventually(func() bool { return h.opt(a, "window_panes") == "4" }, "an editor for the pane still followed")
}

func TestFollowMovesAnOpenNvim(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("nvim not installed")
	}
	h := newHarness(t)
	dir, err := os.MkdirTemp("", "ytta-follow-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	one, two := filepath.Join(dir, "one.go"), filepath.Join(dir, "two.go")
	for _, f := range []string{one, two} {
		if err := os.WriteFile(f, []byte("package a\n\n\nfunc C() {\n}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.tmux("set-option", "-g", "@ytta-editor", "nvim -u NONE -i NONE -n")
	h.ytta("", "follow", "on")
	a := h.agent("alpha")
	h.hook(a, "SessionStart", `,"source":"startup"`)
	h.hook(a, "PostToolUse", editPayload(one, "package a"))
	var sock string
	h.eventually(func() bool {
		sock = h.tmux("list-panes", "-t", a, "-f", "#{@ytta_editor}", "-F", "#{@ytta_editor_sock}")
		_, err := os.Stat(sock)
		return sock != "" && err == nil
	}, "nvim listening")

	nv := func(expr string) string {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		got, _ := exec.CommandContext(ctx, "nvim", "--server", sock, "--remote-expr", expr).Output()
		return strings.TrimSpace(string(got))
	}
	at := `expand('%:t') .. ':' .. line('.')`
	ed := h.tmux("list-panes", "-t", a, "-f", "#{@ytta_editor}", "-F", "#{pane_id}")
	if header := h.opt(ed, "E:@ytta_pane_header"); !strings.Contains(header, "✎ nvim · following ✻") {
		t.Errorf("editor pane header: %q", header)
	}
	h.eventually(func() bool { return strings.Contains(nv("&l:winbar"), "one.go:1") }, "the label in the winbar of a fresh nvim")

	h.hook(a, "PostToolUse", editPayload(two, "func C() {"))
	h.eventually(func() bool { return nv(at) == "two.go:4" }, "nvim moved to two.go:4")
	h.eventually(func() bool { return strings.Contains(nv("&l:winbar"), "two.go:4") }, "the winbar follows the jump")

	nv(`setline(1, 'package b')`)
	h.hook(a, "PostToolUse", editPayload(two, "func C() {"))
	h.eventually(func() bool { return strings.Contains(nv("&l:winbar"), "⚠") }, "a warning when the agent changed a file with unsaved edits")
	nv(`execute('edit!')`)

	b := h.agent("alpha")
	h.hook(b, "SessionStart", `,"source":"startup"`)
	h.hook(b, "PostToolUse", editPayload(one, "func C() {"))
	h.eventually(func() bool { return nv(`len(getqflist())`) == "4" }, "the second agent's edit in the quickfix list")
	if got := nv(at); got != "two.go:4" {
		t.Fatalf("an agent not followed moved the cursor to %s", got)
	}

	h.tmux("select-pane", "-t", b)
	h.hook(b, "PostToolUse", editPayload(one, "func C() {"))
	h.eventually(func() bool { return nv(at) == "one.go:4" }, "the focused agent moves the cursor")

	h.hook(a, "SessionEnd", `,"reason":"other"`)
	h.hook(b, "SessionEnd", `,"reason":"other"`)
	h.eventually(func() bool { return h.opt(a, "window_panes") == "3" }, "the editor closed with its last agent")
}
