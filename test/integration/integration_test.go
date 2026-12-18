package integration

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLifecycleAndFormats(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")

	steps := []struct {
		event, extra, state, icon string
	}{
		{"SessionStart", `,"source":"startup"`, "idle", "○"},
		{"UserPromptSubmit", "", "running", "●"},
		{"PreToolUse", "", "running", "●"},
		{"PermissionRequest", "", "waiting", "◆"},
		{"Notification", `,"notification_type":"permission_prompt"`, "waiting", "◆"},
		{"PostToolUse", "", "running", "●"},
		{"Stop", `,"background_tasks":[]`, "done", "✔"},
	}
	for _, s := range steps {
		h.hook(a, s.event, s.extra)
		if got := h.opt(a, "@ytta_state"); got != s.state {
			t.Fatalf("after %s: state %q, want %q", s.event, got, s.state)
		}
		if icon := h.opt(a, "E:@ytta_pane_icon"); !strings.Contains(icon, s.icon) {
			t.Errorf("after %s: pane icon %q lacks %s", s.event, icon, s.icon)
		}
		bg := "colour173"
		if s.state == "waiting" {
			bg = "red"
		}
		if header := h.opt(a, "E:@ytta_pane_header"); !strings.Contains(header, s.icon) || !strings.Contains(header, "✻ claude") || !strings.Contains(header, "fill="+bg) {
			t.Errorf("after %s: pane header %q, want %s, ✻ claude and fill=%s", s.event, header, s.icon, bg)
		}
	}
	if icon := h.opt(a, "E:@ytta_window_icon"); !strings.Contains(icon, "✔") {
		// Everything the icon is computed from, and what moved the state.
		t.Errorf("window icon %q lacks ✔\npanes: %s\nicon again: %q\nevents:\n%s", icon,
			h.opt(a, "P:[#{pane_id} cmd=#{pane_current_command} remembered=#{@ytta_cmd} alive=#{E:@ytta_alive} state=#{@ytta_state}] "),
			h.opt(a, "E:@ytta_window_icon"), h.ytta("", "events"))
	}

	// Selecting the pane runs the tmux hook, which runs `ytta focus`.
	h.tmux("select-pane", "-t", a)
	h.eventually(func() bool { return h.opt(a, "@ytta_state") == "idle" }, "focus to clear done")

	h.hook(a, "SessionEnd", `,"reason":"prompt_input_exit"`)
	if got := h.opt(a, "@ytta_state"); got != "" {
		t.Errorf("state after SessionEnd = %q", got)
	}
	if header := h.opt(a, "E:@ytta_pane_header"); header != "" {
		t.Errorf("pane header after SessionEnd = %q", header)
	}
}

func TestReasonAndEventLog(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "SessionStart", `,"source":"startup"`)
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash","tool_input":{"command":"kubectl delete ns prod"}`)
	if got := h.opt(a, "@ytta_reason"); got != "permission Bash" {
		t.Fatalf("reason = %q, want permission Bash", got)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "waiting (permission Bash)") {
		t.Errorf("list does not say why:\n%s", out)
	}
	h.hook(a, "PostToolUse", "")
	if got := h.opt(a, "@ytta_reason"); got != "" {
		t.Errorf("reason = %q after the approval, want none", got)
	}
	h.hook(a, "PermissionRequest", `,"tool_name":"AskUserQuestion"`)
	if got := h.opt(a, "@ytta_reason"); got != "question" {
		t.Errorf("reason = %q, want question", got)
	}
	h.hook(a, "SessionEnd", "")

	out := h.ytta("", "events", "--pane", a)
	for _, want := range []string{
		"idle -> idle", "idle -> running", "running -> waiting", "permission Bash",
		"waiting -> running", "question", "End",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("events lack %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "kubectl") {
		t.Errorf("a tool argument reached the event log:\n%s", out)
	}
	if lines := strings.Count(strings.TrimSpace(h.ytta("", "events", "--pane", a, "--json")), "\n") + 1; lines != 6 {
		t.Errorf("%d JSON events, want 6", lines)
	}
}

func TestNotifyCommand(t *testing.T) {
	h := newHarness(t)
	out := filepath.Join(t.TempDir(), "notified")
	script := filepath.Join(t.TempDir(), "notify.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" >> "+out+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.tmux("set-option", "-g", "@ytta-notify-command", script)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash"`)
	h.hook(a, "PostToolUse", "")
	h.hook(a, "Stop", "")
	// Both run detached, so their order in the file is not fixed.
	h.eventually(func() bool {
		b, _ := os.ReadFile(out)
		return strings.Contains(string(b), "waiting "+a+" permission Bash\n") && strings.Contains(string(b), "done "+a+"\n")
	}, "the notify command to run for waiting and for done")
}

func TestWindowIconPrefersMostUrgent(t *testing.T) {
	h := newHarness(t)
	a, b := h.agent("alpha"), h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(b, "UserPromptSubmit", "")
	h.hook(b, "PermissionRequest", "")
	if icon := h.opt(a, "E:@ytta_window_icon"); !strings.Contains(icon, "◆") || strings.Contains(icon, "●") {
		t.Errorf("window icon %q, want only the waiting glyph", icon)
	}
}

func TestDeadAgentHidden(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	h.tmux("respawn-pane", "-k", "-t", a, "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "claude replaced")
	if icon := h.opt(a, "E:@ytta_pane_icon"); icon != "" {
		t.Errorf("dead agent still shows %q", icon)
	}
	if out := h.ytta("", "list"); strings.Contains(out, "running") {
		t.Errorf("dead agent listed:\n%s", out)
	}
	// Listing swept it: nothing of the agent is left on the pane.
	for _, o := range []string{"@ytta_state", "@ytta_sid", "@ytta_cmd"} {
		if got := h.opt(a, o); got != "" {
			t.Errorf("%s = %q after the agent exited", o, got)
		}
	}
	if out := h.ytta("", "events", "--pane", a); !strings.Contains(out, "Exit") {
		t.Errorf("the exit is not in the event log:\n%s", out)
	}
}

// An agent started through a wrapper has a process name ytta cannot
// know. It is tracked by the command its pane ran when its hooks fired.
// A pane ytta never heard from has no remembered command; that must not
// read as "unchanged" just because both sides are empty.
func TestPaneWithoutARememberedCommandIsNotAlive(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "plain pane running")
	if got := h.opt(a, "E:@ytta_alive"); got != "0" {
		t.Errorf("alive = %q for a pane with no agent", got)
	}
	h.tmux("set-option", "-p", "-t", a, "@ytta_cmd", "sleep")
	if got := h.opt(a, "E:@ytta_alive"); got != "1" {
		t.Errorf("alive = %q once the command is remembered", got)
	}
}

func TestAgentBehindAWrapperIsTracked(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "wrapper running")
	h.hook(a, "UserPromptSubmit", "")
	if got := h.opt(a, "@ytta_cmd"); got != "sleep" {
		t.Fatalf("@ytta_cmd = %q, want the pane's command", got)
	}
	if icon := h.opt(a, "E:@ytta_pane_icon"); !strings.Contains(icon, "●") {
		t.Errorf("pane icon %q lacks the running dot", icon)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "running") {
		t.Errorf("wrapped agent not listed:\n%s", out)
	}
	h.tmux("respawn-pane", "-k", "-t", a, "cat")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "cat" }, "wrapper replaced")
	if icon := h.opt(a, "E:@ytta_pane_icon"); icon != "" {
		t.Errorf("exited agent still shows %q", icon)
	}
	if out := h.ytta("", "list"); strings.Contains(out, "running") {
		t.Errorf("exited agent listed:\n%s", out)
	}
}

func TestReconcileFromScreen(t *testing.T) {
	h := newHarness(t)
	// An agent whose screen ends in Claude's "Interrupted" marker, as after Esc.
	idle := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}",
		`printf '  ⎿  Interrupted · What should Claude do instead?\n──────────────────\n❯ \n──────────────────\n  ⏸ manual mode on · ? for shortcuts\n'; exec `+h.fake)
	h.eventually(func() bool { return h.opt(idle, "pane_current_command") == "2.1.999" }, "fake claude")
	h.hook(idle, "UserPromptSubmit", "")
	h.hook(idle, "PermissionRequest", "")
	h.ytta("", "reconcile", idle)
	if got := h.opt(idle, "@ytta_state"); got != "idle" {
		t.Errorf("state = %q, want idle after the screen shows the prompt", got)
	}

	// A blank screen is not evidence of anything: leave the state alone.
	blank := h.agent("alpha")
	h.hook(blank, "UserPromptSubmit", "")
	h.ytta("", "reconcile", blank)
	if got := h.opt(blank, "@ytta_state"); got != "running" {
		t.Errorf("state = %q, want running kept", got)
	}
}

func TestSidebarFollowsWindows(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	sess := h.opt("alpha", "session_id")
	w1 := h.opt("alpha", "window_id")

	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	if sb == "" {
		t.Fatal("no sidebar pane recorded")
	}
	h.eventually(func() bool {
		return strings.Contains(h.tmux("capture-pane", "-p", "-t", sb), " ytta  alpha")
	}, "sidebar to draw")

	w2 := h.tmux("new-window", "-d", "-t", "alpha", "-P", "-F", "#{window_id}", "sleep 100000")
	h.tmux("select-window", "-t", w2)
	h.eventually(func() bool { return h.opt(sb, "window_id") == w2 }, "sidebar to follow to the new window")
	if got := h.opt(sb, "pane_at_left"); got != "1" {
		t.Errorf("sidebar not leftmost after follow")
	}
	// And back again: the follow must record where the sidebar went.
	h.tmux("select-window", "-t", w1)
	h.eventually(func() bool { return h.opt(sb, "window_id") == w1 }, "sidebar to follow back to the first window")
	h.tmux("select-window", "-t", w2)
	h.eventually(func() bool { return h.opt(sb, "window_id") == w2 }, "sidebar to follow a second time")

	h.ytta("", "sidebar", "toggle", "--session", sess)
	h.eventually(func() bool { return h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane") == "" }, "sidebar closed")
}

func TestPopupListsAndJumps(t *testing.T) {
	h := newHarness(t)
	first := h.opt("alpha", "pane_id")
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", "")
	h.tmux("select-pane", "-t", first)

	h.tmux("set-environment", "-g", "YTTA_TMUX_SOCKET", h.socket)
	popup := h.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", h.bin+" popup")
	var screen string
	for i := 0; i < 100; i++ {
		screen = h.tmux("capture-pane", "-p", "-t", popup)
		if strings.Contains(screen, "waiting") && strings.Contains(screen, "alpha:0") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(screen, "waiting") {
		t.Fatalf("popup does not list the waiting agent:\n%s", screen)
	}

	h.tmux("send-keys", "-t", popup, "Enter")
	h.eventually(func() bool { return h.opt("alpha", "pane_id") == a }, "jump to the agent")
}

// A click arrives as an SGR mouse report, the form tmux forwards once the
// view has asked for mouse events.
func TestPopupClickJumps(t *testing.T) {
	h := newHarness(t)
	first := h.opt("alpha", "pane_id")
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", "")
	h.tmux("select-pane", "-t", first)

	h.tmux("set-environment", "-g", "YTTA_TMUX_SOCKET", h.socket)
	popup := h.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", h.bin+" popup")
	row := -1
	h.eventually(func() bool {
		for i, line := range strings.Split(h.tmux("capture-pane", "-p", "-t", popup), "\n") {
			if strings.Contains(line, "alpha:0.") {
				row = i
			}
		}
		return row >= 0
	}, "popup lists the waiting agent")

	h.tmux("send-keys", "-t", popup, "-l", "\x1b[<0;10;1M\x1b[<0;10;1m")
	time.Sleep(200 * time.Millisecond)
	if got := h.opt("alpha", "pane_id"); got != first {
		t.Fatalf("a click on the header moved to %s", got)
	}
	h.tmux("send-keys", "-t", popup, "-l", fmt.Sprintf("\x1b[<0;10;%dM\x1b[<0;10;%dm", row+1, row+1))
	h.eventually(func() bool { return h.opt("alpha", "pane_id") == a }, "click jumps to the agent")
}

// A sticky pane (dotfiles' sticky-pane.sh) and the sidebar both join the left
// edge when the window changes. The sticky hook sits in slot 0 and runs
// first; the sidebar's follow runs after it and must end up leftmost, with the
// sticky pane still in the window.
func TestSidebarCoexistsWithStickyPane(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	sticky := h.tmux("split-window", "-d", "-t", w1, "-P", "-F", "#{pane_id}", "sleep 100000")
	h.tmux("set-hook", "-g", "session-window-changed[0]",
		`run-shell "tmux -L `+h.socket+` join-pane -d -f -h -b -l 20 -s `+sticky+` -t #{window_id}"`)

	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	w2 := h.tmux("new-window", "-d", "-t", "alpha", "-P", "-F", "#{window_id}", "sleep 100000")
	h.tmux("select-window", "-t", w2)

	h.eventually(func() bool {
		return h.opt(sb, "window_id") == w2 && h.opt(sticky, "window_id") == w2
	}, "sidebar and sticky pane to follow")
	h.eventually(func() bool { return h.opt(sb, "pane_at_left") == "1" }, "sidebar leftmost")
	if h.opt(sticky, "pane_at_left") == "1" {
		t.Error("sticky pane took the left edge from the sidebar")
	}
}

// Following the sidebar back and forth must not shift width between the
// other panes: each round trip used to move columns from the rightmost pane
// to the leftmost one until the right ones were a few columns wide.
// Without a restore, each close and open of the sidebar moved columns between panes.
func TestSidebarToggleKeepsPaneWidths(t *testing.T) {
	h := newHarness(t)
	h.agent("alpha")
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	// A middle and a right column, each split in two, of unequal widths.
	left := h.tmux("display-message", "-p", "-t", w1, "#{pane_id}")
	right := h.tmux("split-window", "-d", "-h", "-l", "35%", "-t", left, "-P", "-F", "#{pane_id}", "sleep 100000")
	h.tmux("split-window", "-d", "-v", "-t", left, "sleep 100000")
	h.tmux("split-window", "-d", "-v", "-l", "30%", "-t", right, "sleep 100000")
	widths := func() string { return h.tmux("list-panes", "-t", w1, "-F", "#{?#{@ytta_sidebar},sb,#{pane_width}}") }
	closed := widths()
	toggle := func() { h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1) }

	toggle()
	open := widths()
	for i := range 4 {
		toggle()
		if got := widths(); got != closed {
			t.Fatalf("close %d: widths %q, want %q", i, got, closed)
		}
		toggle()
		if got := widths(); got != open {
			t.Fatalf("open %d: widths %q, want %q", i, got, open)
		}
	}
}

func TestSidebarFollowKeepsPaneWidths(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	w2 := h.tmux("new-window", "-d", "-t", "alpha", "-P", "-F", "#{window_id}", "sleep 100000")
	h.tmux("split-window", "-d", "-h", "-t", w2, "sleep 100000")

	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	widths := func(w string) string {
		return h.tmux("list-panes", "-t", w, "-F", "#{?#{==:#{pane_id},"+sb+"},sb,#{pane_width}}")
	}
	follow := func(w string) {
		h.tmux("select-window", "-t", w)
		h.eventually(func() bool {
			return h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_window") == w
		}, "sidebar to follow to "+w)
	}

	follow(w2)
	want2 := widths(w2)
	follow(w1)
	want1 := widths(w1)
	// The sidebar's own resize handler can still move panes for a moment
	// after the follow lands, so wait for the layout to settle: real drift
	// never settles back to the widths it had.
	settled := func(w, want string) {
		t.Helper()
		got := ""
		h.eventually(func() bool { got = widths(w); return got == want }, w+" widths to settle")
		if got != want {
			t.Fatalf("%s widths drifted:\n got %q\nwant %q", w, got, want)
		}
	}
	for range 4 {
		follow(w2)
		settled(w2, want2)
		follow(w1)
		settled(w1, want1)
	}
}

// The follow must land in the turn of tmux's event loop that switched
// windows: the client is redrawn between turns, so a later follow shows the
// window without the sidebar first, and then again with its layout restored.
// run-shell -C runs its commands at the start of the next turn, which makes it
// the probe: by then the sidebar is in place and the layout is final.
func TestSidebarFollowLandsWithTheSwitch(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	w2 := h.tmux("new-window", "-d", "-t", "alpha", "-P", "-F", "#{window_id}", "sleep 100000")
	h.tmux("split-window", "-d", "-h", "-t", w2, "sleep 100000")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")

	state := "#{window_id} #{pane_at_left} #{window_layout}"
	for _, w := range []string{w2, w1, w2, w1} {
		h.tmux("select-window", "-t", w, ";",
			"run-shell", "-C", `set-option -g -F -t `+sb+` @probe "`+strings.ReplaceAll(state, "#", "##")+`"`)
		got := h.tmux("show-options", "-gqv", "@probe")
		if !strings.HasPrefix(got, w+" 1 ") {
			t.Fatalf("switching to %s left the sidebar at %q", w, got)
		}
		time.Sleep(100 * time.Millisecond)
		if settled := h.tmux("display-message", "-p", "-t", sb, state); settled != got {
			t.Fatalf("the layout of %s changed after the switch:\n got %q\nthen %q", w, got, settled)
		}
	}
}

// An agent that was idle when ytta was installed has fired no hook, yet
// must be listed.
func TestAgentsWithoutHooksAreDiscovered(t *testing.T) {
	h := newHarness(t)
	quiet := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}",
		`printf '❯ \n  ⏸ manual mode on · ? for shortcuts\n'; exec `+h.fake)
	h.eventually(func() bool { return h.opt(quiet, "pane_current_command") == "2.1.999" }, "fake claude")
	if out := h.ytta("", "list"); !strings.Contains(out, "idle") {
		t.Fatalf("quiet agent not listed:\n%s", out)
	}
	if got := h.opt(quiet, "@ytta_state"); got != "idle" {
		t.Errorf("state = %q, want idle published for the tab and border", got)
	}
}

// When every other pane in its window closes, the sidebar must not keep the
// window open: it moves to the session's other window, or closes with the
// session's last window.
func TestSidebarLeavesAnEmptyWindow(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	w2 := h.tmux("new-window", "-d", "-t", "alpha", "-P", "-F", "#{window_id}", "sleep 100000")
	h.tmux("select-window", "-t", w2)
	work := h.opt(w2, "pane_id")

	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w2)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	h.eventually(func() bool { return strings.Contains(h.tmux("capture-pane", "-p", "-t", sb), " ytta  alpha") }, "sidebar to draw")

	h.tmux("kill-pane", "-t", work)
	h.eventually(func() bool { return h.opt(sb, "window_id") == w1 }, "sidebar to move to the remaining window")
	h.eventually(func() bool { return !strings.Contains(h.tmux("list-windows", "-t", "alpha", "-F", "#{window_id}"), w2) }, "empty window to close")

	// Now the session's last window: closing its work pane closes everything.
	last := h.opt(w1, "pane_id")
	if last == sb {
		t.Fatal("expected the work pane to be active")
	}
	h.tmux("new-session", "-d", "-s", "keepalive", "sleep 100000") // keep the server up
	for _, p := range strings.Split(h.tmux("list-panes", "-t", w1, "-F", "#{pane_id}"), "\n") {
		if p != sb {
			h.tmux("kill-pane", "-t", p)
		}
	}
	h.eventually(func() bool {
		return !strings.Contains(h.tmux("list-sessions", "-F", "#{session_name}"), "alpha")
	}, "the sidebar to close with the session's last window")
}

// Claude runs ytta's statusLine; its usage and plan limits reach the views.
func TestStatusLineFeedsTheViews(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")
	sid := "sess-" + strings.TrimPrefix(a, "%")
	line := h.ytta(`{"session_id":"`+sid+`","model":{"display_name":"Opus 5.5"},
		"cost":{"total_cost_usd":1.25},
		"context_window":{"total_input_tokens":120000,"total_output_tokens":8000,"used_percentage":42},
		"rate_limits":{"five_hour":{"used_percentage":31,"resets_at":4102444800},"seven_day":{"used_percentage":12,"resets_at":4102444800}}}`,
		"statusline")
	if strings.TrimSpace(line) != "Opus 5.5 · ctx 42% · 5h 31% · 7d 12%" {
		t.Errorf("status line = %q", line)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "limits 5h 31%   7d 12%") {
		t.Errorf("list lacks the plan:\n%s", out)
	}
	h.tmux("set-environment", "-g", "YTTA_TMUX_SOCKET", h.socket)
	popup := h.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", h.bin+" popup")
	var screen string
	for i := 0; i < 100; i++ {
		screen = h.tmux("capture-pane", "-p", "-t", popup)
		if strings.Contains(screen, "$1.25") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, want := range []string{"limits", "31%", "42%", "128.0k", "$1.25"} {
		if !strings.Contains(screen, want) {
			t.Errorf("popup lacks %q:\n%s", want, screen)
		}
	}
	// Wrapping a status line of the user's own: theirs is printed, from the
	// same input, and the numbers are still recorded.
	mine := base64.StdEncoding.EncodeToString([]byte(`printf 'mine: '; grep -o '"used_percentage":77'`))
	wrappedLine := h.ytta(`{"session_id":"`+sid+`","context_window":{"used_percentage":77}}`, "statusline", "--wrap64", mine)
	if strings.TrimSpace(wrappedLine) != `mine: "used_percentage":77` {
		t.Errorf("wrapped status line = %q", wrappedLine)
	}
	if out := h.ytta("", "list", "--json"); !strings.Contains(out, a) {
		t.Errorf("agent missing after the wrapped line:\n%s", out)
	}
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(h.state), "usage", sid+".json")); err != nil || !strings.Contains(string(b), `"context_used":77`) {
		t.Errorf("wrapped line did not record usage: %v %s", err, b)
	}
	if out := h.ytta("not json", "statusline"); strings.TrimSpace(out) != "" {
		t.Errorf("garbage input printed %q", out)
	}
}

// A sidebar squeezed by layout changes restores its width.
func TestSidebarRestoresASqueezedWidth(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	h.eventually(func() bool { return h.opt(sb, "pane_width") == "34" }, "sidebar at 34 columns")
	h.tmux("resize-pane", "-t", sb, "-x", "8")
	h.eventually(func() bool { return h.opt(sb, "pane_width") == "34" }, "sidebar to restore its width")
	h.tmux("resize-pane", "-t", sb, "-x", "40")
	// A negative check: give the sidebar several redraws to (wrongly) react.
	time.Sleep(1200 * time.Millisecond)
	if got := h.opt(sb, "pane_width"); got != "40" {
		t.Errorf("a deliberate resize to 40 was undone: %s", got)
	}
}

// Resizing a pane ends the zoom, so a sidebar hidden behind a zoomed pane
// must stay squeezed: a remote viewer zooms a pane and shrinks the window.
func TestSidebarLeavesAZoomedWindowAlone(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	work := h.opt(w1, "pane_id")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	h.eventually(func() bool { return h.opt(sb, "pane_width") == "34" }, "sidebar at 34 columns")
	h.tmux("resize-pane", "-Z", "-t", work)
	h.tmux("resize-window", "-t", w1, "-x", "16")
	h.eventually(func() bool {
		width, err := strconv.Atoi(h.opt(sb, "pane_width"))
		return err == nil && width < 20
	}, "the hidden sidebar to be squeezed")
	time.Sleep(1200 * time.Millisecond)
	if zoomed := h.opt(w1, "window_zoomed_flag"); zoomed != "1" {
		t.Errorf("the sidebar ended the zoom of %s", work)
	}
}

// Opening a sidebar must not take focus from the pane the user works in:
// losing focus runs the screen check on that pane.
func TestSidebarDoesNotStealFocus(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	before := h.opt(w1, "pane_id")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	h.eventually(func() bool { return h.opt(sb, "pane_title") == "agents" }, "sidebar to title itself")
	if got := h.opt(w1, "pane_id"); got != before {
		t.Errorf("active pane moved from %s to %s", before, got)
	}
}

// pinWait outlasts the pin interval, so a second pin would have happened.
const pinWait = 2500 * time.Millisecond

// Swapping, rotating or re-laying out panes moves the sidebar like any pane;
// it must come back as the full-height left column.
func TestSidebarSurvivesSwapsAndLayouts(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	h.tmux("split-window", "-d", "-t", w1, "sleep 100000")
	h.tmux("split-window", "-d", "-v", "-t", w1, "sleep 100000")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	pinned := func() bool {
		return h.opt(sb, "window_id") == w1 && h.opt(sb, "pane_at_left") == "1" &&
			h.opt(sb, "pane_at_top") == "1" && h.opt(sb, "pane_at_bottom") == "1"
	}
	h.eventually(pinned, "sidebar pinned at start")
	other := ""
	for _, p := range strings.Split(h.tmux("list-panes", "-t", w1, "-F", "#{pane_id}"), "\n") {
		if p != sb {
			other = p
		}
	}
	steps := [][]string{
		{"swap-pane", "-s", sb, "-t", other},
		{"rotate-window", "-t", w1},
		{"select-layout", "-t", w1, "tiled"},
		{"select-layout", "-t", w1, "even-vertical"},
	}
	for _, step := range steps {
		before := h.pins()
		h.tmux(step...)
		h.eventually(pinned, "sidebar pinned after "+step[0])
		// It must settle: one pin per change at most, never a loop.
		time.Sleep(pinWait)
		if n := h.pins() - before; n > 1 {
			b, _ := os.ReadFile(filepath.Join(filepath.Dir(h.state), "views.log"))
			t.Fatalf("%s caused %d pins; the sidebar is fighting the layout\n%s", step[0], n, b)
		}
	}
	if got := len(strings.Split(h.tmux("list-panes", "-t", w1, "-F", "#{pane_id}"), "\n")); got != 4 {
		t.Errorf("window has %d panes, want the 3 work panes and the sidebar", got)
	}
}

func TestTmuxInitTurnsOnFocusEvents(t *testing.T) {
	h := newHarness(t)
	if got := h.tmux("show-options", "-gv", "focus-events"); got != "on" {
		t.Errorf("focus-events = %q, want on (the harness starts with it off)", got)
	}
}

func TestTickNeverShowsIdlesGlyph(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 3; i++ {
		switch got := h.ytta("", "tick"); got {
		case "●", "◉", "◎":
		default:
			t.Fatalf("tick printed %q", got)
		}
	}
}

// Install and uninstall against a real file: the round trip restores it, and
// every command carries the marker uninstall looks for.
func TestInstallRoundTrip(t *testing.T) {
	h := newHarness(t)
	settings := filepath.Join(t.TempDir(), "settings.json")
	original := "{\n  \"model\": \"opus\"\n}\n"
	if err := os.WriteFile(settings, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := h.ytta("", "install", "--claude", "--settings", settings); !strings.Contains(out, "Preview only") {
		t.Fatalf("install without --apply did not preview:\n%s", out)
	}
	if b, _ := os.ReadFile(settings); string(b) != original {
		t.Fatal("preview changed the file")
	}
	h.ytta("", "install", "--claude", "--apply", "--settings", settings)
	b, _ := os.ReadFile(settings)
	for _, want := range []string{`"statusLine"`, `"PreToolUse"`, "# ytta", " statusline;"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("installed file lacks %q", want)
		}
	}
	h.ytta("", "uninstall", "--claude", "--apply", "--settings", settings)
	if b, _ := os.ReadFile(settings); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

// A Codex installed from npm shows as "node" in tmux; sleep stands in for
// it. The hook command names the agent, and the pane's command is all the
// ytta needs to know it is still there.
func TestCodexAgent(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "codex stand-in running")
	steps := []struct{ event, extra, state string }{
		{"SessionStart", `,"source":"startup"`, "idle"},
		{"UserPromptSubmit", "", "running"},
		{"PermissionRequest", `,"tool_name":"apply_patch"`, "waiting"},
		{"PostToolUse", "", "running"},
		{"Interrupt", "", "idle"},
		{"UserPromptSubmit", "", "running"},
	}
	for _, s := range steps {
		h.hookAs("codex", a, s.event, s.extra)
		if got := h.opt(a, "@ytta_state"); got != s.state {
			t.Fatalf("after %s: state %q, want %q", s.event, got, s.state)
		}
	}
	if got := h.opt(a, "@ytta_agent"); got != "codex" {
		t.Errorf("@ytta_agent = %q", got)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "codex · ") || !strings.Contains(out, "running") {
		t.Errorf("list does not show the codex agent:\n%s", out)
	}
	if out := h.ytta("", "list", "--json"); !strings.Contains(out, `"agent": "codex"`) {
		t.Errorf("JSON lacks the agent:\n%s", out)
	}
	h.hookAs("codex", a, "SessionEnd", "")
	if got := h.opt(a, "@ytta_state") + h.opt(a, "@ytta_agent"); got != "" {
		t.Errorf("after SessionEnd the pane keeps %q", got)
	}
}

func TestCodexInstallMergesAndRestores(t *testing.T) {
	h := newHarness(t)
	file := filepath.Join(t.TempDir(), "hooks.json")
	original := "{\n  \"hooks\": {\n    \"SessionStart\": [\n      {\n        \"hooks\": [\n          {\n            \"type\": \"command\",\n            \"command\": \"other-tool hook\"\n          }\n        ]\n      }\n    ]\n  }\n}\n"
	if err := os.WriteFile(file, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(version string, args ...string) string {
		t.Helper()
		cmd := exec.Command(h.bin, args...)
		cmd.Env = append(h.env(""), "YTTA_CODEX_VERSION="+version)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ytta %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	out := run("codex-cli 0.132.0", "install", "--codex", "--apply", "--settings", file)
	b, _ := os.ReadFile(file)
	for _, want := range []string{"other-tool hook", `"PermissionRequest"`, "hook --agent codex", "# ytta"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("hooks file lacks %q:\n%s", want, b)
		}
	}
	// 0.132 knows neither event: naming one could invalidate the file.
	if strings.Contains(string(b), "Interrupt") || strings.Contains(string(b), "SessionEnd") {
		t.Errorf("installed an event this Codex does not know:\n%s", b)
	}
	if !strings.Contains(out, "/hooks") || !strings.Contains(out, "no SessionEnd or Interrupt") {
		t.Errorf("install does not say what the user must do and what is missing:\n%s", out)
	}
	run("codex-cli 0.159.3", "install", "--codex", "--apply", "--settings", file)
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), `"Interrupt"`) || !strings.Contains(string(b), `"SessionEnd"`) ||
		strings.Count(string(b), "hook --agent codex") != 8 {
		t.Errorf("a newer Codex should get all eight events, once each:\n%s", b)
	}
	run("", "uninstall", "--codex", "--apply", "--settings", file)
	if b, _ := os.ReadFile(file); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

// cat stands in for an agent's input box: what ytta types shows up on
// its screen, and nothing runs it.
func TestSendAndInterruptReachOnlyALiveAgent(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "cat")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "cat" }, "stand-in running")
	h.hook(a, "UserPromptSubmit", "")

	// Text that would be a second tmux command, or a shell command, if any
	// layer parsed it.
	text := `use Postgres; kill-server ; $(touch /tmp/ytta-should-not-exist) 'q' "q" #{pane_id}`
	h.ytta("", "send", a, text)
	h.eventually(func() bool { return strings.Contains(h.tmux("capture-pane", "-p", "-J", "-t", a), text) }, "the text to reach the agent verbatim")
	// cat echoes a submitted line back: the text appears twice once Enter landed.
	h.eventually(func() bool {
		return strings.Count(h.tmux("capture-pane", "-p", "-J", "-t", a), "use Postgres") == 2
	}, "the prompt to be submitted")
	h.ytta("from stdin\n", "send", "--no-enter", a)
	h.eventually(func() bool { return strings.Count(h.tmux("capture-pane", "-p", "-J", "-t", a), "from stdin") == 1 }, "unsubmitted text from stdin")
	if buffers := h.tmux("list-buffers"); strings.Contains(buffers, "ytta-send") {
		t.Errorf("a send buffer was left behind: %s", buffers)
	}

	// The agent exits and the pane becomes something else: nothing is typed.
	h.tmux("respawn-pane", "-k", "-t", a, "sh -c 'cat > /dev/null'")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") != "cat" }, "agent replaced")
	for _, args := range [][]string{{"send", a, "rm -rf /"}, {"interrupt", a}} {
		cmd := exec.Command(h.bin, args...)
		cmd.Env = h.env("")
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "runs no agent") {
			t.Errorf("ytta %v on a dead agent: %v %s", args, err, out)
		}
	}
	if screen := h.tmux("capture-pane", "-p", "-t", a); strings.Contains(screen, "rm -rf") {
		t.Errorf("text reached a pane whose agent exited:\n%s", screen)
	}
	if buffers := h.tmux("list-buffers"); strings.Contains(buffers, "ytta-send") {
		t.Errorf("a refused send left its buffer behind: %s", buffers)
	}

	// Interrupt presses Esc in a live agent: cat -v shows it as ^[.
	b := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "cat -v")
	h.eventually(func() bool { return h.opt(b, "pane_current_command") == "cat" }, "second stand-in running")
	h.hook(b, "UserPromptSubmit", "")
	h.ytta("", "interrupt", b)
	h.eventually(func() bool { return strings.Contains(h.tmux("capture-pane", "-p", "-t", b), "^[") }, "Esc to reach the agent")
}

func TestPopupPreviewsTheSelectedAgent(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}",
		`printf 'Do you want to proceed?\n  1. Yes\n  2. No\n'; exec `+h.fake)
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "2.1.999" }, "fake claude")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash"`)
	h.tmux("set-environment", "-g", "YTTA_TMUX_SOCKET", h.socket)
	popup := h.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", h.bin+" popup")
	h.eventually(func() bool {
		screen := h.tmux("capture-pane", "-p", "-t", popup)
		return strings.Contains(screen, "· permission Bash ·") && strings.Contains(screen, "Do you want to proceed?")
	}, "the popup to show the waiting agent's dialog")
}

func TestListFiltersAndReportsBranch(t *testing.T) {
	h := newHarness(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/feat/oauth\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := h.tmux("split-window", "-d", "-t", "alpha", "-c", repo, "-P", "-F", "#{pane_id}", h.fake)
	b := h.agent("alpha")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "2.1.999" }, "fake claude in the repository")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash"`)
	h.hook(b, "UserPromptSubmit", "")

	var items []map[string]any
	if err := json.Unmarshal([]byte(h.ytta("", "list", "--json", "--filter", "state:waiting branch:oauth")), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("filter kept %d agents, want the one waiting in the repository: %v", len(items), items)
	}
	want := map[string]any{"pane": a, "state": "waiting", "reason": "permission Bash", "agent": "claude",
		"branch": "feat/oauth", "session_id": "sess-" + strings.TrimPrefix(a, "%")}
	for k, v := range want {
		if items[0][k] != v {
			t.Errorf("%s = %v, want %v", k, items[0][k], v)
		}
	}
	for _, k := range []string{"target", "name", "path", "age_seconds"} {
		if _, ok := items[0][k]; !ok {
			t.Errorf("JSON lacks %q: %v", k, items[0])
		}
	}
	if out := h.ytta("", "list", "--filter", "state:running"); !strings.Contains(out, "running") || strings.Contains(out, "waiting") {
		t.Errorf("text list with a filter:\n%s", out)
	}
}

func TestGeminiAgent(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "gemini stand-in running")
	steps := []struct{ event, extra, state string }{
		{"SessionStart", `,"source":"startup"`, "idle"},
		{"BeforeAgent", "", "running"},
		{"BeforeModel", "", "running"},
		{"BeforeTool", `,"tool_name":"run_shell_command"`, "running"},
		{"Notification", `,"notification_type":"ToolPermission"`, "waiting"},
		// Denied: no tool runs, and the next model call is all Gemini says.
		{"BeforeModel", "", "running"},
		{"AfterAgent", "", "done"},
	}
	for _, s := range steps {
		h.hookAs("gemini", a, s.event, s.extra)
		if got := h.opt(a, "@ytta_state"); got != s.state {
			t.Fatalf("after %s: state %q, want %q", s.event, got, s.state)
		}
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "gemini · ") {
		t.Errorf("list does not show the gemini agent:\n%s", out)
	}

	settings := filepath.Join(t.TempDir(), "settings.json")
	original := "{\n  \"theme\": \"dark\"\n}\n"
	if err := os.WriteFile(settings, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ytta("", "install", "--gemini", "--apply", "--settings", settings)
	b, _ := os.ReadFile(settings)
	for _, want := range []string{`"BeforeAgent"`, `"AfterAgent"`, "hook --agent gemini", `"timeout": 5000`, `"theme": "dark"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("settings lack %q:\n%s", want, b)
		}
	}
	if strings.Contains(string(b), "statusLine") || strings.Contains(string(b), "UserPromptSubmit") {
		t.Errorf("Claude's settings leaked into Gemini's:\n%s", b)
	}
	h.ytta("", "uninstall", "--gemini", "--apply", "--settings", settings)
	if b, _ := os.ReadFile(settings); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

func TestHermesInstallOwnsOnlyItsBlock(t *testing.T) {
	h := newHarness(t)
	config := filepath.Join(t.TempDir(), "config.yaml")
	original := "model: big\nplugins:\n  enabled: []\n"
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ytta("", "install", "--hermes", "--apply", "--settings", config)
	b, _ := os.ReadFile(config)
	if got := string(b); !strings.HasPrefix(got, original+"# ytta begin\nhooks:\n  on_session_start:\n    - command: \"") ||
		strings.Count(got, "hook --agent hermes\"") != 8 || strings.Contains(got, "test -x") {
		t.Fatalf("install wrote:\n%s", got)
	}
	h.ytta("", "uninstall", "--hermes", "--apply", "--settings", config)
	if b, _ := os.ReadFile(config); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

func TestKimiInstallOwnsOnlyItsBlock(t *testing.T) {
	h := newHarness(t)
	config := filepath.Join(t.TempDir(), "config.toml")
	original := "model = \"k2\"\n\n[[hooks]]\nevent = \"Stop\"\ncommand = \"say done\"\n"
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ytta("", "install", "--kimi", "--apply", "--settings", config)
	b, _ := os.ReadFile(config)
	if got := string(b); !strings.HasPrefix(got, original) || strings.Count(got, "hook --agent kimi") != 9 ||
		!strings.Contains(got, "event = \"Interrupt\"") {
		t.Fatalf("install wrote:\n%s", got)
	}
	h.ytta("", "uninstall", "--kimi", "--apply", "--settings", config)
	if b, _ := os.ReadFile(config); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

// The Pi extension runs under node here, fed the events Pi would emit.
func TestPiExtension(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available to run the Pi extension")
	}
	h := newHarness(t)
	dir := t.TempDir()
	ext := filepath.Join(dir, "extensions", "ytta.js")
	h.ytta("", "install", "--pi", "--apply", "--settings", ext)
	src, err := os.ReadFile(ext)
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(dir, "ext.mjs")
	if err := os.WriteFile(module, src, 0o600); err != nil {
		t.Fatal(err)
	}
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "Pi stand-in running")
	run := func(body string) {
		t.Helper()
		driver := filepath.Join(dir, "driver.mjs")
		script := `const m = await import(process.argv[2])
const on = {}
m.default({ on: (name, fn) => { on[name] = fn } })
const tui = { mode: "tui", hasUI: true, sessionManager: { getSessionFile: () => "/home/someone/.pi/sessions/secret-project.jsonl" } }
const print = { ...tui, mode: "print", hasUI: false }
` + body
		if err := os.WriteFile(driver, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, driver, module)
		cmd.Env = h.env(a)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("extension failed: %v\n%s", err, out)
		}
	}
	state := func() string { return h.opt(a, "@ytta_state") }

	run(`await on.session_start({ reason: "startup" }, tui)
await on.agent_start({}, tui)
await on.tool_execution_start({ toolName: "bash" }, tui)
// A print mode run sharing the pane must not end the turn.
await on.agent_end({}, print)
`)
	h.eventually(func() bool { return state() == "running" }, "Pi running a tool")
	if got := h.opt(a, "@ytta_agent"); got != "pi" {
		t.Errorf("@ytta_agent = %q", got)
	}
	run(`await on.tool_execution_end({ toolName: "bash" }, tui)
await on.agent_end({}, tui)
`)
	h.eventually(func() bool { return state() == "done" || state() == "idle" }, "Pi finished its turn")
	if out := h.ytta("", "events", "--json"); strings.Contains(out, "secret-project") {
		t.Errorf("the session file's path reached the event log:\n%s", out)
	}
	run(`await on.session_shutdown({ reason: "quit" }, tui)
`)
	h.eventually(func() bool { return state() == "" }, "Pi's session ended")
}

// Kilo loads the opencode plugin through a default export.
func TestKiloPlugin(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available to run the Kilo plugin")
	}
	h := newHarness(t)
	dir := t.TempDir()
	plugin := filepath.Join(dir, "plugin", "ytta.js")
	h.ytta("", "install", "--kilo", "--apply", "--settings", plugin)
	src, err := os.ReadFile(plugin)
	if err != nil {
		t.Fatal(err)
	}
	module := filepath.Join(dir, "plugin.mjs")
	driver := filepath.Join(dir, "driver.mjs")
	script := `const m = await import(process.argv[2])
const hooks = await m.default.server({})
await hooks.event({ event: { type: "session.created", properties: { sessionID: "ses_main", info: { id: "ses_main" } } } })
await hooks["chat.message"]({ sessionID: "ses_main" })
await hooks.event({ event: { type: "permission.asked", properties: { sessionID: "ses_main", permission: "bash" } } })
`
	if err := errors.Join(os.WriteFile(module, src, 0o600), os.WriteFile(driver, []byte(script), 0o600)); err != nil {
		t.Fatal(err)
	}
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "Kilo stand-in running")
	cmd := exec.Command(node, driver, module)
	cmd.Env = h.env(a)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("plugin failed: %v\n%s", err, out)
	}
	h.eventually(func() bool { return h.opt(a, "@ytta_state") == "waiting" }, "Kilo waiting for a permission")
	if got := h.opt(a, "@ytta_agent"); got != "kilo" {
		t.Errorf("@ytta_agent = %q", got)
	}
	h.ytta("", "uninstall", "--kilo", "--apply", "--settings", plugin)
	if _, err := os.Stat(plugin); !os.IsNotExist(err) {
		t.Errorf("uninstall left the plugin: %v", err)
	}
}

// The opencode plugin runs under node here, fed the events opencode would
// publish, and reports through the real ytta binary to the real tmux server.
func TestOpenCodePlugin(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available to run the opencode plugin")
	}
	t.Setenv("YTTA_OPENCODE_VERSION", "1.3.13")
	h := newHarness(t)
	dir := t.TempDir()
	plugin := filepath.Join(dir, "plugins", "ytta.js")
	if out := h.ytta("", "install", "--opencode", "--settings", plugin); !strings.Contains(out, "Preview only") {
		t.Fatalf("install without --apply did not preview:\n%s", out)
	}
	out := h.ytta("", "install", "--opencode", "--apply", "--settings", plugin)
	src, err := os.ReadFile(plugin)
	// ytta stores its own path with symlinks resolved.
	bin, _ := filepath.EvalSymlinks(h.bin)
	if err != nil || !strings.Contains(string(src), `const YTTA = "`+bin+`"`) || !strings.Contains(out, "Restart opencode") {
		t.Fatalf("plugin not written with ytta's path: %v\n%s", err, out)
	}
	// node only loads ES modules from .mjs outside a package.
	module := filepath.Join(dir, "plugin.mjs")
	if err := os.WriteFile(module, src, 0o600); err != nil {
		t.Fatal(err)
	}
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "opencode stand-in running")

	run := func(body string) {
		t.Helper()
		driver := filepath.Join(dir, "driver.mjs")
		script := `const m = await import(process.argv[2])
const hooks = await m.Ytta({})
const ev = (type, properties) => hooks.event({ event: { type, properties } })
const main = "ses_main"
` + body
		if err := os.WriteFile(driver, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(node, driver, module)
		cmd.Env = h.env(a)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("plugin failed: %v\n%s", err, out)
		}
	}
	state := func() string { return h.opt(a, "@ytta_state") }

	run(`await ev("session.created", { sessionID: main, info: { id: main } })
await hooks["chat.message"]({ sessionID: main })
await hooks["tool.execute.before"]({ tool: "bash", sessionID: main })
await ev("permission.asked", { sessionID: main, permission: "bash" })
// The task tool's child session: its end is not the end of the turn.
await ev("session.created", { sessionID: "ses_child", info: { id: "ses_child", parentID: main } })
await hooks["tool.execute.before"]({ tool: "bash", sessionID: "ses_child" })
await ev("session.idle", { sessionID: "ses_child" })
`)
	if got, why := state(), h.opt(a, "@ytta_reason"); got != "waiting" || why != "permission bash" {
		t.Fatalf("after permission.asked: %q %q, want waiting for bash", got, why)
	}
	if got := h.opt(a, "@ytta_agent"); got != "opencode" {
		t.Errorf("@ytta_agent = %q", got)
	}
	run(`await ev("permission.replied", { sessionID: main, reply: "reject" })
`)
	if got := state(); got != "running" {
		t.Fatalf("after a rejected permission: %q, want running", got)
	}
	run(`await ev("question.asked", { sessionID: main })
`)
	if got, why := state(), h.opt(a, "@ytta_reason"); got != "waiting" || why != "question" {
		t.Fatalf("after question.asked: %q %q", got, why)
	}
	// Two assistant messages, the second updated while it streamed, and a
	// child session's message that must not be billed to this agent.
	run(`await ev("question.replied", { sessionID: main })
await hooks["tool.execute.after"]({ tool: "bash", sessionID: main })
const msg = (id, sessionID, cost, input, output) => ev("message.updated", { info: {
  id, sessionID, role: "assistant", modelID: "big-model", cost,
  tokens: { input, output, reasoning: 10, cache: { read: 100, write: 0 } } } })
await ev("session.created", { sessionID: "ses_child", info: { id: "ses_child", parentID: main } })
await msg("m1", main, 0.25, 1000, 200)
await msg("m2", main, 0.01, 5, 1)
await msg("m2", main, 0.5, 2000, 300)
await msg("m9", "ses_child", 9, 9000, 9000)
await ev("message.updated", { info: { id: "u1", sessionID: main, role: "user" } })
await ev("session.idle", { sessionID: main })
`)
	if got := state(); got != "done" {
		t.Fatalf("after session.idle: %q, want done", got)
	}
	var listed []struct {
		Usage struct {
			Model        string  `json:"model"`
			CostUSD      float64 `json:"cost_usd"`
			InputTokens  int64   `json:"input_tokens"`
			OutputTokens int64   `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(h.ytta("", "list", "--json", "--filter", "pane:"+a)), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("list: %v %v", err, listed)
	}
	if u := listed[0].Usage; u.Model != "big-model" || u.CostUSD != 0.75 || u.InputTokens != 3200 || u.OutputTokens != 520 {
		t.Errorf("usage = %+v, want big-model, $0.75, 3200 in, 520 out", u)
	}
	run(`await hooks["chat.message"]({ sessionID: main })
await ev("session.error", { sessionID: main, error: { name: "MessageAbortedError" } })
await ev("session.idle", { sessionID: main })
`)
	if got := state(); got != "idle" {
		t.Fatalf("after an aborted turn: %q, want idle", got)
	}
	// Events arrive in the order they happened even though nothing waits.
	trace := h.ytta("", "events", "--pane", a)
	order := []string{"idle -> running", "running -> waiting", "waiting -> running", "running -> waiting", "waiting -> running", "running -> done", "done -> running", "running -> idle"}
	at := 0
	for _, want := range order {
		i := strings.Index(trace[at:], want)
		if i < 0 {
			t.Fatalf("events out of order, %q missing after offset %d:\n%s", want, at, trace)
		}
		at += i + len(want)
	}
	run(`await ev("session.deleted", { sessionID: main, info: { id: main } })
`)
	if got := state(); got != "" {
		t.Errorf("after session.deleted: %q", got)
	}

	// A plugin somebody else wrote at that path is never overwritten.
	foreign := filepath.Join(dir, "foreign.js")
	if err := os.WriteFile(foreign, []byte("export const Mine = async () => ({})\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.bin, "install", "--opencode", "--apply", "--settings", foreign)
	cmd.Env = h.env("")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "not ytta's plugin") {
		t.Errorf("overwrote a foreign plugin: %v %s", err, out)
	}
	h.ytta("", "uninstall", "--opencode", "--apply", "--settings", plugin)
	if _, err := os.Stat(plugin); !os.IsNotExist(err) {
		t.Errorf("uninstall left the plugin: %v", err)
	}
}

// opencode 2's terminal plugin runs under node here with a stand-in for the
// context opencode passes it: the session on screen and the event stream.
// The events are the ones opencode 2.4.3 sent in a session checked by hand.
func TestOpenCodeTUIPlugin(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available to run the opencode plugin")
	}
	t.Setenv("YTTA_OPENCODE_VERSION", "opencode v2.4.3")
	h := newHarness(t)
	dir := t.TempDir()
	plugin := filepath.Join(dir, "plugins", "ytta", "tui.js")
	h.ytta("", "install", "--opencode", "--apply", "--settings", plugin)
	src, err := os.ReadFile(plugin)
	if err != nil || !strings.Contains(string(src), "ctx.ui.router.current()") {
		t.Fatalf("terminal plugin not written: %v\n%s", err, src)
	}
	edited, opened := filepath.Join(dir, "a.go"), filepath.Join(dir, "opened")
	if err := os.WriteFile(edited, []byte("package a\n\nfunc B() {\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	editor := filepath.Join(dir, "fakeedit")
	if err := os.WriteFile(editor, []byte("#!/bin/sh\necho \"$@\" >> "+opened+"\nexec sleep 100000\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	h.tmux("set-option", "-g", "@ytta-editor", editor)
	h.ytta("", "follow", "on")
	module := filepath.Join(dir, "tui.mjs")
	if err := os.WriteFile(module, src, 0o600); err != nil {
		t.Fatal(err)
	}
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "opencode stand-in running")

	// One plugin instance, as in an opencode terminal. The driver runs each
	// step's events when a line arrives on stdin, waits for the plugin's
	// queue to drain, and prints a line back.
	steps := []string{
		``,
		`ev("session.execution.started", { sessionID: main })
ev("session.tool.called", { sessionID: main, id: "toolu_1", input: { path: ` + strconv.Quote(edited) + `, oldString: "x", newString: "\nfunc B() {" } })
ev("permission.asked", { id: "per_1", sessionID: main, action: "edit" })`,
		`ev("permission.replied", { sessionID: main })
ev("session.tool.success", { sessionID: main, id: "toolu_1", metadata: { files: [{ file: "a.go", status: "modified" }] } })
ev("session.execution.started", { sessionID: "ses_other" })
ev("session.usage.updated", { sessionID: main, cost: 0.03, tokens: { input: 1000, output: 200, reasoning: 10, cache: { read: 100, write: 0 } } })
ev("session.execution.succeeded", { sessionID: main })`,
		`ev("session.execution.started", { sessionID: main })
ev("session.execution.interrupted", { sessionID: main, reason: "user" })`,
		`route = { type: "home" }
ev("session.execution.started", { sessionID: main })`,
	}
	var body strings.Builder
	for i, s := range steps {
		fmt.Fprintf(&body, "await next()\n%s\nawait drain()\nconsole.log(\"step %d\")\n", s, i)
	}
	script := `import { createInterface } from "node:readline"
const m = await import(process.argv[2])
const handlers = {}
let route = { type: "session", sessionID: "ses_main" }
const ctx = {
  ui: { router: { current: () => route } },
  data: { on: (type, fn) => { (handlers[type] ??= []).push(fn) } },
}
const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]()
const next = () => lines.next()
const drain = () => new Promise((r) => setTimeout(r, 300))
const ev = (type, data) => (handlers[type] ?? []).forEach((fn) => fn({ type, data }))
const main = "ses_main"
m.default.setup(ctx)
` + body.String() + "process.exit(0)\n"
	driver := filepath.Join(dir, "driver.mjs")
	if err := os.WriteFile(driver, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, driver, module)
	cmd.Env = h.env(a)
	in, _ := cmd.StdinPipe()
	outPipe, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Wait() }()
	out := bufio.NewScanner(outPipe)
	step := func() {
		t.Helper()
		if _, err := io.WriteString(in, "\n"); err != nil || !out.Scan() {
			t.Fatalf("driver stopped: %v", err)
		}
	}
	state := func() string { return h.opt(a, "@ytta_state") }

	step()
	if got := state(); got != "idle" {
		t.Fatalf("a session on screen: %q, want idle", got)
	}
	step()
	if got, why := state(), h.opt(a, "@ytta_reason"); got != "waiting" || why != "permission edit" {
		t.Fatalf("after permission.asked: %q %q, want waiting for edit", got, why)
	}
	step()
	if got := state(); got != "done" {
		t.Fatalf("after session.execution.succeeded: %q, want done (another session's events must not count)", got)
	}
	h.eventually(func() bool {
		b, _ := os.ReadFile(opened)
		return strings.TrimSpace(string(b)) == "+3 "+edited
	}, "the file opencode edited open at the changed line")
	var listed []struct {
		Usage struct {
			CostUSD      float64 `json:"cost_usd"`
			InputTokens  int64   `json:"input_tokens"`
			OutputTokens int64   `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(h.ytta("", "list", "--json", "--filter", "pane:"+a)), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("list: %v %v", err, listed)
	}
	if u := listed[0].Usage; u.CostUSD != 0.03 || u.InputTokens != 1100 || u.OutputTokens != 210 {
		t.Errorf("usage = %+v, want $0.03, 1100 in, 210 out", u)
	}
	step()
	if got := state(); got != "idle" {
		t.Fatalf("after Esc: %q, want idle", got)
	}
	step()
	if got := state(); got != "idle" {
		t.Errorf("a session not on screen moved the pane: %q", got)
	}

	h.ytta("", "uninstall", "--opencode", "--apply", "--settings", plugin)
	if _, err := os.Stat(filepath.Dir(plugin)); !os.IsNotExist(err) {
		t.Errorf("uninstall left ytta's plugin folder: %v", err)
	}

	// At the usual place, the 1.x plugin opencode 2 fails to load goes, and a
	// plugin of someone else's beside it stays.
	config := t.TempDir()
	plugins := filepath.Join(config, "opencode", "plugins")
	if err := os.MkdirAll(plugins, 0o755); err != nil {
		t.Fatal(err)
	}
	old, mine := filepath.Join(plugins, "ytta.js"), filepath.Join(plugins, "mine.js")
	_ = os.WriteFile(old, []byte("// ytta: the 1.x plugin\n"), 0o600)
	_ = os.WriteFile(mine, []byte("export default {}\n"), 0o600)
	install := exec.Command(h.bin, "install", "--opencode", "--apply")
	install.Env = append(h.env(""), "XDG_CONFIG_HOME="+config)
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the 1.x plugin is still there: %v", err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Errorf("another plugin was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(plugins, "ytta", "tui.js")); err != nil {
		t.Errorf("the terminal plugin is missing: %v", err)
	}
}

func TestEventsFollowAndWait(t *testing.T) {
	h := newHarness(t)
	a := h.agent("alpha")
	h.hook(a, "UserPromptSubmit", "")

	follow := exec.Command(h.bin, "events", "--follow", "--json", "--pane", a)
	follow.Env = h.env("")
	stdout, err := follow.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := follow.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = follow.Process.Kill(); _ = follow.Wait() }()
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	next := func(want string) {
		t.Helper()
		select {
		case line := <-lines:
			if !strings.Contains(line, want) {
				t.Fatalf("followed event %q lacks %q", line, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no event containing %q arrived", want)
		}
	}
	next(`"to":"running"`) // the history comes first

	// A script waits for the agent to need it, while the agent works.
	wait := exec.Command(h.bin, "wait", "--timeout", "10s", a)
	wait.Env = h.env("")
	var waited bytes.Buffer
	wait.Stdout, wait.Stderr = &waited, &waited
	if err := wait.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if wait.ProcessState != nil {
		t.Fatalf("wait returned while the agent was running: %s", waited.String())
	}
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash"`)
	next(`"to":"waiting"`)
	if err := wait.Wait(); err != nil || strings.TrimSpace(waited.String()) != "waiting" {
		t.Fatalf("wait = %v %q, want it to print waiting", err, waited.String())
	}
	h.hook(a, "PostToolUse", "")
	next(`"to":"running"`)

	// Already in a wanted state: returns at once.
	if out := h.ytta("", "wait", "--state", "running", a); strings.TrimSpace(out) != "running" {
		t.Errorf("wait --state running = %q", out)
	}
	for _, args := range [][]string{
		{"wait", "--state", "done", "--timeout", "300ms", a}, // never gets there
		{"wait", "--state", "sleeping", a},
		{"wait", "%999"},
	} {
		cmd := exec.Command(h.bin, args...)
		cmd.Env = h.env("")
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("ytta %v succeeded: %s", args, out)
		}
	}
}

func TestRenameCopyTimelineAndAttention(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}",
		`printf 'unique-output-line\nDo you want to proceed?\n  1. Yes\n'; exec `+h.fake)
	quiet := h.agent("alpha")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "2.1.999" }, "fake claude")
	h.hook(a, "SessionStart", `,"source":"startup"`)
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", `,"tool_name":"Bash"`)
	h.hook(quiet, "SessionStart", `,"source":"startup"`)

	if got := h.opt(a, "@ytta_started"); got == "" {
		t.Error("the session's start was not recorded")
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(h.ytta("", "list", "--json", "--filter", "pane:"+a)), &items); err != nil || len(items) != 1 {
		t.Fatalf("list: %v %v", err, items)
	}
	if at, _ := items[0]["started_at"].(float64); at < 1 {
		t.Errorf("started_at = %v", items[0]["started_at"])
	}

	// A label with what would end a tmux command, or split the pane listing.
	h.ytta("", "rename", a, "billing\tfix ; kill-server;")
	if got := h.opt(a, "@ytta_name"); got != "billing fix ; kill-server" {
		t.Errorf("@ytta_name = %q", got)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "billing fix ; kill-server") || !strings.Contains(out, "idle") {
		t.Errorf("list after rename:\n%s", out)
	}
	h.ytta("", "rename", a, "billing")

	// The popup opens on the agents that need you when the option says so,
	// with the selected one's last state changes above its screen.
	h.tmux("set-option", "-g", "@ytta-popup-attention", "on")
	h.tmux("set-environment", "-g", "YTTA_TMUX_SOCKET", h.socket)
	popup := h.tmux("new-window", "-d", "-P", "-F", "#{pane_id}", h.bin+" popup")
	var screen string
	h.eventually(func() bool {
		screen = h.tmux("capture-pane", "-p", "-t", popup)
		return strings.Contains(screen, " billing · permission Bash ·") && strings.Contains(screen, "running -> waiting") &&
			strings.Contains(screen, "Do you want to proceed?")
	}, "the popup to show the label, the timeline and the screen")
	if strings.Contains(screen, "alpha:0."+h.opt(quiet, "pane_index")+" ") || !strings.Contains(screen, "needing you only") {
		t.Errorf("the popup did not open on the agents that need you:\n%s", screen)
	}

	h.tmux("send-keys", "-t", popup, "y")
	h.eventually(func() bool {
		// show-buffer fails until there is a buffer.
		out, _ := exec.Command("tmux", "-L", h.socket, "show-buffer").Output()
		return strings.Contains(string(out), "unique-output-line")
	}, "the agent's output in the paste buffer")
	h.eventually(func() bool { return strings.Contains(h.tmux("capture-pane", "-p", "-t", popup), "copied ") }, "the popup to say it copied")

	h.tmux("send-keys", "-t", popup, "r")
	h.tmux("send-keys", "-t", popup, "-l", " v2")
	h.tmux("send-keys", "-t", popup, "Enter")
	h.eventually(func() bool { return h.opt(a, "@ytta_name") == "billing v2" }, "the rename from the popup")
	h.ytta("", "rename", a)
	if got := h.opt(a, "@ytta_name"); got != "" {
		t.Errorf("label not removed: %q", got)
	}
}

func TestDoctorReportsAHealthySetup(t *testing.T) {
	h := newHarness(t)
	claude := t.TempDir()
	settings := filepath.Join(claude, "settings.json")
	h.ytta("", "install", "--claude", "--apply", "--settings", settings)
	cmd := exec.Command(h.bin, "doctor")
	cmd.Env = append(h.env(""), "CLAUDE_CONFIG_DIR="+claude)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, out)
	}
	for _, want := range []string{"✔ tmux 3.2 or newer", "✔ focus-events on", "✔ Claude hooks", "✔ statusLine"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("doctor output lacks %q:\n%s", want, out)
		}
	}
}

// tmux ends a killed pane with SIGHUP; the sidebar must still clean up, or
// the follow hook keeps trying to move a pane that no longer exists.
func TestKilledSidebarCleansUp(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	h.eventually(func() bool { return strings.Contains(h.tmux("capture-pane", "-p", "-t", sb), " ytta  alpha") }, "sidebar to draw")
	h.tmux("kill-pane", "-t", sb)
	h.eventually(func() bool {
		return h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane") == "" &&
			h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_window") == ""
	}, "the killed sidebar to clear its session options")
}

// Leaving a pane whose turn ended silently repairs it through the tmux hook,
// not only through a direct `ytta reconcile`.
func TestFocusOutRepairsThroughTheHook(t *testing.T) {
	h := newHarness(t)
	first := h.opt("alpha", "pane_id")
	a := h.tmux("split-window", "-t", "alpha", "-P", "-F", "#{pane_id}",
		`printf '  ⎿  Interrupted · What should Claude do instead?\n──────────────────\n❯ \n──────────────────\n  ⏸ manual mode on · ? for shortcuts\n'; exec `+h.fake)
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "2.1.999" }, "fake claude")
	h.hook(a, "UserPromptSubmit", "")
	h.hook(a, "PermissionRequest", "")
	h.attach("alpha")
	h.tmux("select-pane", "-t", a)
	h.tmux("select-pane", "-t", first) // a loses focus
	h.eventually(func() bool { return h.opt(a, "@ytta_state") == "idle" }, "the focus-out hook to repair the silent ending")
}

// Two layout changes within the pin interval: the second pin is deferred,
// not dropped, so the sidebar still ends up as the left column.
func TestPinTooSoonIsDeferredNotDropped(t *testing.T) {
	h := newHarness(t)
	sess, w1 := h.opt("alpha", "session_id"), h.opt("alpha", "window_id")
	h.tmux("split-window", "-d", "-t", w1, "sleep 100000")
	h.ytta("", "sidebar", "toggle", "--session", sess, "--window", w1)
	sb := h.tmux("show-options", "-qv", "-t", "alpha", "@ytta_sidebar_pane")
	pinned := func() bool {
		return h.opt(sb, "pane_at_left") == "1" && h.opt(sb, "pane_at_top") == "1" && h.opt(sb, "pane_at_bottom") == "1"
	}
	h.eventually(pinned, "sidebar pinned at start")
	// A pin just happened, as far as the rate limit knows.
	h.tmux("set-option", "-p", "-t", sb, "@ytta_pinned_at", fmt.Sprint(time.Now().UnixMilli()))
	h.tmux("select-layout", "-t", w1, "even-vertical")
	if pinned() {
		t.Fatal("even-vertical left the sidebar in place; the test proves nothing")
	}
	h.eventually(pinned, "the deferred pin to put the sidebar back")
}

func TestAgyAgent(t *testing.T) {
	h := newHarness(t)
	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "agy stand-in running")
	send := func(payload string) {
		t.Helper()
		cmd := exec.Command(h.bin, "hook", "--agent", "agy")
		cmd.Env = h.env(a)
		cmd.Stdin = strings.NewReader(payload)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ytta hook --agent agy failed: %v\n%s", err, out)
		}
	}
	steps := []struct{ payload, state string }{
		{`{"hookEventName":"SessionStart","conversationId":"agy-1","lastUserInput":"secret prompt"}`, "idle"},
		{`{"hookEventName":"PreInvocation","conversationId":"agy-1","invocationNum":0}`, "running"},
		{`{"hookEventName":"PreToolUse","conversationId":"agy-1","toolCall":{"name":"run_command","args":{"CommandLine":"secret-cmd"}}}`, "running"},
		{`{"hookEventName":"PostToolUse","conversationId":"agy-1","toolCall":{"name":"run_command"}}`, "running"},
		{`{"hookEventName":"PreToolUse","conversationId":"agy-1","toolCall":{"name":"ask_question"}}`, "waiting"},
		{`{"hookEventName":"PostToolUse","conversationId":"agy-1","toolCall":{"name":"ask_question"}}`, "running"},
		{`{"hookEventName":"Stop","conversationId":"agy-1","terminationReason":"NO_TOOL_CALL","fullyIdle":false}`, "done"},
		{`{"hookEventName":"Stop","conversationId":"agy-1","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`, "done"},
		{`{"hookEventName":"PreInvocation","conversationId":"agy-1","invocationNum":0}`, "running"},
		{`{"hookEventName":"Stop","conversationId":"agy-1","terminationReason":"USER_CANCELED","fullyIdle":true}`, "idle"},
	}
	for _, s := range steps {
		send(s.payload)
		if got := h.opt(a, "@ytta_state"); got != s.state {
			t.Fatalf("after %s: state %q, want %q", s.payload, got, s.state)
		}
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "▲ ") {
		t.Errorf("list does not show the agy agent:\n%s", out)
	}
	if out := h.ytta("", "events", "--json"); strings.Contains(out, "secret prompt") || strings.Contains(out, "secret-cmd") {
		t.Errorf("private payload fields leaked into event log:\n%s", out)
	}
}

func TestAgyInstallOwnsOnlyItsEntry(t *testing.T) {
	h := newHarness(t)
	hooksFile := filepath.Join(t.TempDir(), "hooks.json")
	original := "{\n  \"lint-checker\": {\n    \"PostToolUse\": [\n      {\n        \"matcher\": \"run_command\",\n        \"hooks\": [\n          {\n            \"type\": \"command\",\n            \"command\": \"echo a && echo b\"\n          }\n        ]\n      }\n    ]\n  }\n}\n"
	if err := os.WriteFile(hooksFile, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ytta("", "install", "--agy", "--apply", "--settings", hooksFile)
	b, _ := os.ReadFile(hooksFile)
	for _, want := range []string{`"lint-checker"`, `"ytta"`, `"SessionStart"`, `"PreInvocation"`, `"PreToolUse"`, `"PostToolUse"`, `"Stop"`, `"matcher": "*"`, "hook --agent agy", "echo a && echo b"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("hooks.json lacks %q:\n%s", want, b)
		}
	}
	if strings.Contains(string(b), `\u0026`) {
		t.Errorf("&& was escaped:\n%s", b)
	}
	h.ytta("", "uninstall", "--agy", "--apply", "--settings", hooksFile)
	if b, _ := os.ReadFile(hooksFile); string(b) != original {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

func TestAgyStatusLineFeedsTheViews(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	settings := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"trustedWorkspaces":["/w"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command(h.bin, args...)
		cmd.Env = append(h.env(""), "HOME="+home)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ytta %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("", "install", "--agy", "--apply")
	b, _ := os.ReadFile(settings)
	if !strings.Contains(string(b), "statusline --agent agy") || !strings.Contains(string(b), `"stack_with_default": true`) {
		t.Fatalf("statusLine not installed:\n%s", b)
	}

	a := h.tmux("split-window", "-d", "-t", "alpha", "-P", "-F", "#{pane_id}", "sleep 100000")
	h.eventually(func() bool { return h.opt(a, "pane_current_command") == "sleep" }, "agy stand-in running")
	hook := exec.Command(h.bin, "hook", "--agent", "agy")
	hook.Env = h.env(a)
	hook.Stdin = strings.NewReader(`{"hookEventName":"SessionStart","conversationId":"0db457f2-7048-4408-90ef-000000000000"}`)
	if out, err := hook.CombinedOutput(); err != nil {
		t.Fatalf("hook: %v\n%s", err, out)
	}
	line := exec.Command(h.bin, "statusline", "--agent", "agy")
	line.Env = h.env(a)
	line.Stdin = strings.NewReader(`{"session_id":"0db457f2-7048-4408-90ef-000000000000","cwd":"/Users/someone/w","email":"someone@example.com",
"model":{"display_name":"Gemini 4 Hydrogen (High)"},
"context_window":{"total_input_tokens":15096,"total_output_tokens":53,"used_percentage":1.44},
"quota":{"gemini-weekly":{"remaining_fraction":0.9047216,"reset_time":"2100-01-01T00:00:00Z","reset_in_seconds":594699}}}`)
	if out, err := line.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("statusline for agy must print nothing: %v %q", err, out)
	}
	if out := h.ytta("", "list"); !strings.Contains(out, "limits 7d 10%") {
		t.Errorf("list lacks agy's quota:\n%s", out)
	}
	var listed []struct {
		Usage struct {
			ContextUsed *float64 `json:"context_used"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(h.ytta("", "list", "--json", "--filter", "pane:"+a)), &listed); err != nil || len(listed) != 1 || listed[0].Usage.ContextUsed == nil {
		t.Errorf("agy row lacks its context: %v %+v", err, listed)
	}

	run("", "uninstall", "--agy", "--apply")
	if b, _ := os.ReadFile(settings); strings.Contains(string(b), "statusLine") || !strings.Contains(string(b), "trustedWorkspaces") {
		t.Errorf("uninstall left the statusLine or lost the user's settings:\n%s", b)
	}
}
