# Editor follow

To review what an agent changes as it changes it, `prefix F` in the agent's pane (or `ytta follow on` for every pane) opens each file it edits in an editor beside it, at the changed line. The agent's border then reads `✎`. Claude Code, Antigravity CLI and opencode 2 are supported. A window gets one editor, shared by all its agents; an nvim already open in the window is used instead of a new one.

With several agents in a window, only the one you focused last moves the cursor: its border reads `✎ follow`, the others that follow read `✎ queue`, and the editor's reads `✎ nvim · follows ▲ agy`. Every edit goes to a quickfix list titled `ytta edits` (`:copen`) with the agent, session and branch that made it, so you can review what each agent touched.

The editor is `@ytta-editor` when set, else the one running in most of your panes, else `$VISUAL` or `$EDITOR`, else the first of `nvim`, `hx`, `vim`, `micro`, `kak`, `nano`, `emacs` that is installed. The choice is saved; `e` in the popup or `ytta follow editor hx` changes it.

nvim is moved in place and never while you type, and its winbar reads `calc.go:30  ▲ agy`; when an agent changes a file you have unsaved edits in, the winbar turns red and says how to resolve it. Other editors open once and later edits show as a message. An nvim ytta opened quits when the window's last followed agent ends, unless it has unsaved changes; one you opened is never closed. Antigravity sends no session end, so its editor stays open.

The edited file's path goes from the hook straight to the editor; ytta never stores it.

## In nvim: ytta-porter

[ytta-porter.nvim](https://github.com/arisros/ytta-porter.nvim) is ytta's nvim client. With it, the edits land in a review list you can filter by agent (`:YttaPorter edits agy`), and you can send the code under the cursor to any agent in the window (`:YttaPorter ask`, `:YttaPorter do`), or start the agent you picked when the window has none.

## Options

| Option | Default | |
|---|---|---|
| `@ytta-follow-key` | `F` | toggle for the current pane; `""` leaves it unbound |
| `@ytta-editor-follow` | `off` | `on` follows edits in every pane when tmux starts |
| `@ytta-editor` | detected | the editor command |
| `@ytta-editor-size` | `50%` | the editor pane's width |
