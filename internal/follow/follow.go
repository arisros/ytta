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

// ClearPanes drops every pane switch, since pane ids are reused after a server restart.
func ClearPanes(root string) error {
	files, _ := filepath.Glob(filepath.Join(dir(root), "pane-*"))
	for _, f := range files {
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

type editorPane struct{ id, kind, sock, followed string }

func findEditor(c tmux.Client, window string) (editorPane, bool) {
	out, err := c.Run("list-panes", "-t", window, "-F", "#{pane_id}\t#{@ytta_editor}\t#{@ytta_editor_sock}\t#{@ytta_followed}")
	if err != nil {
		return editorPane{}, false
	}
	var ed editorPane
	found := false
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			continue
		}
		ed.followed = f[3]
		if f[1] != "" {
			ed.id, ed.kind, ed.sock, found = f[0], f[1], f[2], true
		}
	}
	return ed, found
}

// Followed is the agent whose edits move the cursor: the one focused last in the window while it is alive, else me.
func Followed(rows []ui.Row, window, focused, me string) string {
	for _, r := range rows {
		if r.ID == focused && r.WindowID == window {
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
		return closeEditor(c, panes, rows, req.Pane)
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
	line := Line(req.File, req.Needle)
	label := Label(*me)
	followed := Followed(rows, me.WindowID, ed.followed, me.ID)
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
		_, err := c.Run("display-message", "-d", "3000", "-t", ed.id, "ytta: "+label+" edited "+filepath.Base(req.File)+":"+strconv.Itoa(line))
		return err
	}
	cmd := Editor(c, root, panes)
	if cmd == "" {
		return errors.New("no terminal editor found; set @ytta-editor")
	}
	return spawn(c, root, *me, cmd, req.File, line, label)
}

func heading(rows []ui.Row, pane string) string {
	for _, r := range rows {
		if r.ID == pane {
			return r.Heading(true)
		}
	}
	return ""
}

func closeEditor(c tmux.Client, panes []tmux.Pane, rows []ui.Row, pane string) error {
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
	if !found || ed.kind != "nvim" {
		return nil
	}
	return remote(ed.sock, "--remote-send", `<C-\><C-n>:qa<CR>`)
}

func spawn(c tmux.Client, root string, me ui.Row, cmd, file string, line int, label string) error {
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
			"-c", "lua "+revealLua+"({"+luaStr(file)+", "+strconv.Itoa(line)+", "+luaStr(label)+", 1})")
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
		{"set-option", "-p", "-t", id, "@ytta_editor_for", me.Heading(true)},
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

const revealLua = `(function(A) local f, l, lb, move = A[1], A[2], A[3], A[4] == 1; ` +
	`local ok, p = pcall(require, "porter"); if ok and p.on_edit then return p.on_edit(f, l, lb, move) end; ` +
	`local item = {{filename = f, lnum = l, text = lb}}; local id = vim.g.ytta_qf_id; ` +
	`if id and vim.fn.getqflist({id = id}).id == id then vim.fn.setqflist({}, "a", {id = id, items = item}) ` +
	`else vim.fn.setqflist({}, " ", {title = "ytta edits", items = item}); vim.g.ytta_qf_id = vim.fn.getqflist({id = 0}).id end; ` +
	`vim.api.nvim_set_hl(0, "YttaFollow", {default = true, link = "WinBar"}); ` +
	`vim.api.nvim_set_hl(0, "YttaConflict", {default = true, ctermfg = 15, ctermbg = 1, fg = "#ffffff", bg = "#cc3333", bold = true}); ` +
	`vim.cmd("silent! checktime"); ` +
	`local b = vim.fn.bufnr(f); local clash = b > 0 and vim.bo[b].modified; ` +
	`local typing = vim.api.nvim_get_mode().mode:match("^[iRc]") ~= nil; ` +
	`if move and not typing then vim.cmd("silent! drop " .. vim.fn.fnameescape(f)); ` +
	`pcall(vim.api.nvim_win_set_cursor, 0, {l, 0}); vim.cmd("normal! zz") end; ` +
	`local where = vim.fn.fnamemodify(f, ":~:.") .. ":" .. l; local text, hl = " " .. lb .. "  " .. where, "YttaFollow"; ` +
	`if clash then text, hl = " ⚠ " .. lb .. " changed " .. where .. " on disk and your edits are unsaved: :e! takes theirs, :w! keeps yours", "YttaConflict" ` +
	`elseif not move then text = text .. "  · queued, :copen" ` +
	`elseif typing then text = text .. "  · not moved while you type, :copen" end; ` +
	`vim.wo[vim.api.nvim_get_current_win()].winbar = "%#" .. hl .. "#" .. (text:gsub("%%", "%%%%")); ` +
	`return 0 end)`

func reveal(file string, line int, label string, move bool) string {
	m := "0"
	if move {
		m = "1"
	}
	return "luaeval(" + vimStr(revealLua+"(_A)") + ", [" + vimStr(file) + ", " + strconv.Itoa(line) + ", " + vimStr(label) + ", " + m + "])"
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
