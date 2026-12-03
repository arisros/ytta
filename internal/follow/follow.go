// Package follow opens the files agents edit in one editor pane per tmux window.
package follow

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/arisros/ytta/internal/agent"
	"github.com/arisros/ytta/internal/git"
	"github.com/arisros/ytta/internal/tmux"
	"github.com/arisros/ytta/internal/ui"
)

// Request is what the hook hands to `ytta follow run` on stdin.
type Request struct {
	Pane   string `json:"pane"`
	File   string `json:"file,omitempty"`
	Needle string `json:"needle,omitempty"`
	Line   int    `json:"line,omitempty"`
	Close  bool   `json:"close,omitempty"`
}

func dir(root string) string { return filepath.Join(root, "follow") }

// Wanted reports whether edits in pane are followed: the pane's own switch, else the global one.
func Wanted(root, pane string) bool {
	if b, err := os.ReadFile(filepath.Join(dir(root), paneFile(pane))); err == nil {
		return strings.TrimSpace(string(b)) == "on"
	}
	_, err := os.Stat(filepath.Join(dir(root), "all"))
	return err == nil
}

func wantedHere(root, pane string) bool {
	b, err := os.ReadFile(filepath.Join(dir(root), paneFile(pane)))
	return err == nil && strings.TrimSpace(string(b)) == "on"
}

func paneFile(pane string) string { return "pane-" + strings.TrimPrefix(pane, "%") }

// SetAll turns follow on or off for every pane without a switch of its own.
func SetAll(root string, on bool) error {
	p := filepath.Join(dir(root), "all")
	if !on {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(dir(root), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, nil, 0o600)
}

// SetPane gives pane its own switch.
func SetPane(root, pane string, on bool) error {
	if err := os.MkdirAll(dir(root), 0o700); err != nil {
		return err
	}
	v := "off"
	if on {
		v = "on"
	}
	return os.WriteFile(filepath.Join(dir(root), paneFile(pane)), []byte(v), 0o600)
}

// ClearPanes drops the switches of panes not in live, since pane ids are reused after a server restart.
func ClearPanes(root string, live []tmux.Pane) error {
	keep := map[string]bool{}
	for _, p := range live {
		keep[paneFile(p.ID)] = true
	}
	files, _ := filepath.Glob(filepath.Join(dir(root), "pane-*"))
	for _, f := range files {
		if keep[filepath.Base(f)] {
			continue
		}
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	return nil
}

// Start runs `bin follow run` detached, with req on its stdin, and returns at once.
func Start(bin string, req Request) error {
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, "follow", "run")
	cmd.Stdin = r
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	r.Close()
	if err == nil {
		_, err = w.Write(b)
		_ = cmd.Process.Release()
	}
	w.Close()
	return err
}

// Line is the first line of file that contains needle, else 1.
func Line(file, needle string) int {
	if needle == "" {
		return 1
	}
	f, err := os.Open(file)
	if err != nil {
		return 1
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for n := 1; s.Scan(); n++ {
		if strings.Contains(s.Text(), needle) {
			return n
		}
	}
	return 1
}

// Label names the agent in pane the way the sidebar does: mark, name, agent, session, branch.
func Label(r ui.Row) string {
	parts := []string{r.Heading(true)}
	if a, ok := agent.For(r.Agent); ok && a.Icon != "" {
		parts = append(parts, r.AgentName())
	}
	parts = append(parts, r.Session)
	if b := git.Branch(r.Path); b != "" {
		parts = append(parts, b)
	}
	return strings.Join(parts, " · ")
}

// Short names the agent in a few cells: its icon and the name the user gave it, else its kind.
func Short(r ui.Row) string {
	name := r.Label
	if name == "" {
		name = r.AgentName()
	}
	if a, ok := agent.For(r.Agent); ok && a.Icon != "" {
		return a.Icon + " " + name
	}
	return name
}

type editorPane struct {
	id, kind, sock, followed string
	own                      bool
}

func findEditor(c tmux.Client, window string) (editorPane, bool) {
	out, err := c.Run("list-panes", "-t", window, "-F",
		"#{pane_id}\t#{@ytta_editor}\t#{@ytta_editor_sock}\t#{@ytta_followed}\t#{@ytta_editor_own}\t#{pane_current_command}\t#{@ytta_porter_nvim}\t#{pane_pid}")
	if err != nil {
		return editorPane{}, false
	}
	var ed, adopt editorPane
	found, pid := false, ""
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 8 {
			continue
		}
		ed.followed = f[3]
		if f[1] != "" {
			ed.id, ed.kind, ed.sock, ed.own, found = f[0], f[1], f[2], f[4] == "1", true
		} else if f[5] == "nvim" && adopt.id == "" {
			adopt.id, adopt.sock, pid = f[0], f[6], f[7]
		}
	}
	if found || adopt.id == "" {
		return ed, found
	}
	if !isSocket(adopt.sock) {
		adopt.sock = nvimSocket(pid)
	}
	if !isSocket(adopt.sock) {
		return ed, false
	}
	ed.id, ed.kind, ed.sock = adopt.id, "nvim", adopt.sock
	_ = c.Batch([][]string{
		{"set-option", "-p", "-t", ed.id, "@ytta_editor", "nvim"},
		{"set-option", "-p", "-t", ed.id, "@ytta_editor_sock", ed.sock},
	})
	return ed, true
}

func isSocket(p string) bool {
	fi, err := os.Stat(p)
	return p != "" && err == nil && fi.Mode()&os.ModeSocket != 0
}

func nvimSocket(shellPID string) string {
	out, err := exec.Command("pgrep", "-P", shellPID, "nvim").Output()
	if err != nil {
		return ""
	}
	pids := strings.Fields(string(out))
	for _, tui := range pids {
		if server, err := exec.Command("pgrep", "-P", tui, "nvim").Output(); err == nil {
			pids = append(pids, strings.Fields(string(server))...)
		}
	}
	for _, pid := range pids {
		for _, pattern := range []string{
			filepath.Join(os.TempDir(), "nvim."+os.Getenv("USER"), "*", "nvim."+pid+".0"),
			filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "nvim."+pid+".0"),
		} {
			if m, _ := filepath.Glob(pattern); len(m) > 0 && isSocket(m[0]) {
				return m[0]
			}
		}
	}
	return ""
}

// Followed is the agent whose edits move the cursor: the one focused last in the window while it is alive and followed, else me.
func Followed(rows []ui.Row, window, focused, me string, wanted func(pane string) bool) string {
	for _, r := range rows {
		if r.ID == focused && r.WindowID == window && wanted(focused) {
			return focused
		}
	}
	return me
}

// Run opens req's file in the editor of the agent's window, or closes that editor when the window's last agent ends.
func Run(c tmux.Client, root string, req Request) error {
	panes, err := c.ListPanes()
	if err != nil {
		return err
	}
	rows := ui.Agents(panes, time.Now())
	if req.Close {
		return closeEditor(c, root, panes, rows, req.Pane)
	}
	var me *ui.Row
	for i := range rows {
		if rows[i].ID == req.Pane {
			me = &rows[i]
		}
	}
	if me == nil {
		return nil
	}
	ed, found := findEditor(c, me.WindowID)
	if req.File == "" {
		return nil
	}
	line := req.Line
	if line <= 0 {
		line = Line(req.File, req.Needle)
	}
	label := labels{Short(*me), Label(*me)}
	followed := Followed(rows, me.WindowID, ed.followed, me.ID, func(p string) bool { return Wanted(root, p) })
	var sets [][]string
	if followed != ed.followed {
		sets = append(sets, []string{"set-option", "-w", "-t", me.ID, "@ytta_followed", followed})
	}
	if found {
		sets = append(sets, []string{"set-option", "-p", "-t", ed.id, "@ytta_editor_for", heading(rows, followed)})
	}
	if len(sets) > 0 {
		_ = c.Batch(sets)
	}
	if found {
		if ed.kind == "nvim" {
			return remote(ed.sock, "--remote-expr", reveal(req.File, line, label, followed == me.ID))
		}
		_, err := c.Run("display-message", "-d", "3000", "-t", ed.id, "ytta: "+label.short+" edited "+filepath.Base(req.File)+":"+strconv.Itoa(line))
		return err
	}
	cmd := Editor(c, root, panes)
	if cmd == "" {
		return errors.New("no terminal editor found; set @ytta-editor")
	}
	return spawn(c, root, *me, cmd, req.File, line, label)
}

type labels struct{ short, full string }

func heading(rows []ui.Row, pane string) string {
	for _, r := range rows {
		if r.ID == pane {
			return Short(r)
		}
	}
	return ""
}

func closeEditor(c tmux.Client, root string, panes []tmux.Pane, rows []ui.Row, pane string) error {
	window := ""
	for _, p := range panes {
		if p.ID == pane {
			window = p.WindowID
		}
	}
	if window == "" {
		return nil
	}
	for _, r := range rows {
		if r.WindowID == window && r.ID != pane {
			return nil
		}
	}
	ed, found := findEditor(c, window)
	if !found || ed.kind != "nvim" || !ed.own {
		return nil
	}
	for _, p := range panes {
		if p.WindowID == window && p.ID != pane && p.ID != ed.id && p.Sidebar == "" && wantedHere(root, p.ID) {
			return nil
		}
	}
	return remote(ed.sock, "--remote-send", `<C-\><C-n>:qa<CR>`)
}

func spawn(c tmux.Client, root string, me ui.Row, cmd, file string, line int, label labels) error {
	args := strings.Fields(cmd)
	kind := Kind(cmd)
	sock := ""
	if kind == "nvim" {
		if err := os.MkdirAll(dir(root), 0o700); err != nil {
			return err
		}
		sock = filepath.Join(dir(root), "nvim-"+strings.TrimPrefix(me.WindowID, "@")+".sock")
		_ = os.Remove(sock)
		args = append(args, "--listen", sock, "--cmd", "set shortmess+=A", "-c", "set autoread",
			"-c", "lua "+revealLua+"({"+luaStr(file)+", "+strconv.Itoa(line)+", "+luaStr(label.short)+", 1, "+luaStr(label.full)+"})")
	}
	args = append(args, Open(kind, file, line)...)
	size, _ := c.Run("show-options", "-gqv", "@ytta-editor-size")
	if size = strings.TrimSpace(size); size == "" {
		size = "50%"
	}
	split := append([]string{"split-window", "-h", "-b", "-d", "-l", size, "-t", me.ID, "-c", me.Path, "-P", "-F", "#{pane_id}"}, args...)
	out, err := c.Run(split...)
	if err != nil {
		return err
	}
	id := strings.TrimSpace(out)
	return c.Batch([][]string{
		{"set-option", "-p", "-t", id, "@ytta_editor", kind},
		{"set-option", "-p", "-t", id, "@ytta_editor_sock", sock},
		{"set-option", "-p", "-t", id, "@ytta_editor_own", "1"},
		{"set-option", "-p", "-t", id, "@ytta_editor_for", label.short},
	})
}

// Kind is how ytta drives an editor command: nvim, hx, emacs, or plain for "+N file" editors.
func Kind(cmd string) string {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return ""
	}
	switch filepath.Base(f[0]) {
	case "nvim":
		return "nvim"
	case "hx", "helix":
		return "hx"
	case "emacs":
		return "emacs"
	}
	return "plain"
}

// Open is the arguments that open file at line for an editor of kind.
func Open(kind, file string, line int) []string {
	n := strconv.Itoa(line)
	switch kind {
	case "hx":
		return []string{file + ":" + n}
	case "emacs":
		return []string{"-nw", "+" + n, file}
	}
	return []string{"+" + n, file}
}

const revealLua = `(function(A) local f, l, lb, move, full = A[1], A[2], A[3], A[4] == 1, A[5]; ` +
	`local ok, p = pcall(require, "ytta_porter"); if ok and p.on_edit then return p.on_edit({file = f, line = l, agent = lb, label = full, move = move}) end; ` +
	`local item = {{filename = f, lnum = l, text = full}}; local id = vim.g.ytta_qf_id; ` +
	`if id and vim.fn.getqflist({id = id}).id == id then vim.fn.setqflist({}, "a", {id = id, items = item}) ` +
	`else vim.fn.setqflist({}, " ", {title = "ytta edits", items = item}); vim.g.ytta_qf_id = vim.fn.getqflist({id = 0}).id end; ` +
	`vim.api.nvim_set_hl(0, "YttaFollow", {default = true, link = "WinBar"}); ` +
	`vim.api.nvim_set_hl(0, "YttaConflict", {default = true, ctermfg = 15, ctermbg = 1, fg = "#ffffff", bg = "#cc3333", bold = true}); ` +
	`vim.cmd("silent! checktime"); ` +
	`local b = vim.fn.bufnr(f); local clash = b > 0 and vim.bo[b].modified; ` +
	`local typing = vim.api.nvim_get_mode().mode:match("^[iRc]") ~= nil; ` +
	`if move and not typing then vim.cmd("silent! drop " .. vim.fn.fnameescape(f)); ` +
	`pcall(vim.api.nvim_win_set_cursor, 0, {l, 0}); vim.cmd("normal! zz") end; ` +
	`local where = vim.fn.fnamemodify(f, ":t") .. ":" .. l; local text, hl = " " .. where .. "  " .. lb, "YttaFollow"; ` +
	`if clash then text, hl = " ⚠ " .. where .. " changed by " .. lb .. ", yours unsaved: :e! theirs, :w! yours", "YttaConflict" ` +
	`elseif not move then text = text .. " · queued" ` +
	`elseif typing then text = text .. " · you are typing" end; ` +
	`local win = vim.api.nvim_get_current_win(); text = vim.fn.strcharpart(text, 0, vim.api.nvim_win_get_width(win) - 1); ` +
	`vim.wo[win].winbar = "%#" .. hl .. "#" .. (text:gsub("%%", "%%%%")); ` +
	`return 0 end)`

func reveal(file string, line int, label labels, move bool) string {
	m := "0"
	if move {
		m = "1"
	}
	return "luaeval(" + vimStr(revealLua+"(_A)") + ", [" + vimStr(file) + ", " + strconv.Itoa(line) + ", " + vimStr(label.short) + ", " + m + ", " + vimStr(label.full) + "])"
}

func luaStr(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
}

func vimStr(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func remote(sock string, args ...string) error {
	if sock == "" {
		return errors.New("editor has no socket")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "nvim", append([]string{"--server", sock}, args...)...).Run()
}
