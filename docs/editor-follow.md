# Editor follow and ytta-porter

Status: steps 1, 2 and 4 built for Claude Code, Antigravity CLI and opencode 2; 3 and the remaining agents proposed.

## Problem

Reviewing what an agent changes means finding the file and the line by hand. porter.nvim already opens each file Claude edits in an nvim pane beside it, but only for Claude, only for nvim, and through hooks of its own that duplicate the ones ytta installs for every agent.

## Decisions

| # | Decision |
|---|---|
| 1 | One editor per tmux window, shared by every agent in it. Each jump is labelled with the agent, its name and its session |
| 2 | The editor is detected once, saved, and changed with a key and a picker |
| 3 | porter.nvim becomes ytta-porter.nvim, the nvim client of ytta. ytta owns the hooks and the follow; the plugin adds what only nvim can do |
| 4 | Built in small steps, Claude and nvim first, each step with the same look and keys as the popup and sidebar |

Priority: performance first, then UI and DX. Where the two conflict, the faster design wins; a design that breaks the hook budget is only taken when no design keeps it, and the cost is measured and stated in the PR.

## How it fits ytta's rules

| Rule | How follow keeps it |
|---|---|
| Nothing private is kept | the edited path and line are read from the payload and handed straight to the editor (exec argv or nvim RPC). Never written to the store, `events.jsonl`, `views.log`, a pane option or a `run-shell` string. The review list lives in nvim's memory, not on disk |
| No daemon | the work runs in a short lived `ytta follow` process started by the hook, which exits once the editor has the file |
| Hook budget | `ytta hook` checks the tool name first. Only an edit tool, with follow on, starts `ytta follow` detached, and hands it the path and line (not the payload) on a pipe. The state change path and its one tmux call are unchanged. `make perf` must still pass |
| No extra tmux call | whether follow is on is a file in the state directory, so the hook checks it with one `stat`. `tmux-init` writes it from `@ytta-editor-follow`, and the toggle key rewrites it |
| Only a live agent is typed into | follow never types into an agent pane |

`internal/hook/hook.go` says tool arguments are never decoded. That doc comment changes to: the edit target (path and line) is decoded for follow, used once, and never kept.

## Flow

```mermaid
flowchart TB
  A["agent edits a file"] -->|"PostToolUse, hook ytta installed"| H["ytta hook: state as today"]
  H -->|"edit tool and follow on: stdin"| F["ytta follow: path, line, label"]
  F --> W{"editor in this window?"}
  W -->|"ytta-porter nvim"| P["RPC: ytta_porter.on_edit(edit)"]
  W -->|"none, or another editor"| S["open or replace the editor pane at file:line"]
```

## 1. Several agents in one window

- One editor per window. The first edit opens it; later agents share it. When its owner ends, ownership passes to another live agent in the window (porter's `sharer_of` today), and the pane closes only when none is left and ytta opened it.
- **Who moves the cursor**: only the followed agent, which is the agent pane you focused last in that window (ytta already receives focus) or one you pinned. Edits from the others are labelled and queued, and never move the cursor.
- **Never while typing**: in insert mode, or within a short time after a keystroke, the jump becomes a notification instead.
- **Label**: the same pieces the sidebar row shows, so the two read alike: agent icon, name (the rename, else the pane title), agent kind, session, branch. Example: `● billing fix · claude · lora-sit · fix/limit`.
- Agents in different worktrees share the editor too. Paths are absolute and the label shows the branch.

## 2. Choosing the editor

Detected once, then saved in the state directory, so detection runs only on the first follow:

1. `@ytta-editor` when set in tmux.conf (wins, never overwritten)
2. an editor running in one of your panes now (`pane_current_command`): what you actually use
3. `$VISUAL`, then `$EDITOR`
4. the first installed of `nvim`, `hx`, `vim`, `micro`, `kak`, `nano`

`e` (or `E`) inside the popup opens a picker in the popup's style (the ytta chip, red key chips, the current choice highlighted) listing the editors found, and saves the choice. It is a popup key, not a prefix key, so it shadows no tmux default.

| Editor | Open at line | Reuse a running one |
|---|---|---|
| nvim with ytta-porter | RPC | yes, with labels and the review list |
| nvim without it | `+N file` | yes: one ytta opened, or one already open in the window, found by its server socket |
| vim | `+N file` | only with `+clientserver`; otherwise replace the pane's file |
| helix | `file:N` | no remote API; replace the pane |
| micro, kak, nano | `+N file` | replace the pane |

New options, documented in `docs/guide/options.md` and checked by `ytta doctor`:

| Option | Default | Does |
|---|---|---|
| `@ytta-editor-follow` | `off` | `on` opens edited files in every pane; `@ytta_follow` was taken by the sidebar |
| `@ytta-editor` | detected | the editor command |
| `@ytta-editor-size` | `50%` | the editor pane's width |
| `@ytta-follow-key` | `F` | toggle follow for this pane, named like `@ytta-popup-key`; `""` leaves it unbound |

## 3. ytta-porter.nvim

`arisros/porter.nvim` becomes `arisros/ytta-porter.nvim`, renamed throughout: module `ytta_porter`, command `:YttaPorter`, Claude plugin `ytta-porter@ytta-porter`, tmux options `@ytta-porter-*` and `@ytta_porter_*`. It had no users outside its author, so nothing keeps the old names.

| Concern | porter before | ytta-porter |
|---|---|---|
| Finding agents | `is_claude_cmd`, Claude only | `ytta list --json`: every agent and its state |
| Sending a prompt | `paste-buffer` + Enter | `ytta send`, live agents only |
| Starting an agent | `claude "prompt"` | the agent picked once and saved (`:YttaPorter agent`); the prompt as an argument where the agent takes one, else `ytta send` after ytta sees the session begin |
| Following edits | its own Claude hook | `ytta_porter.on_edit({file, line, agent, label, move})` called by `ytta follow`; ytta adopts the nvim announcing `@ytta_porter_nvim` |
| Review | none | `:YttaPorter edits [agent]`: every reported edit in quickfix, in memory |
| Coach mode | PreToolUse deny | stays in the plugin, Claude only. ytta's hook never changes what an agent does, so `guard` cannot move |

The Claude plugin keeps only the coach `guard` hook, so a file is never opened twice.

## 4. Steps

| Step | Repo | Delivers | Done when |
|---|---|---|---|
| 0 | ytta | fork cost measured; edit payloads read from live Antigravity 1.5.23 (`edit_file`, `write_file`: `toolCall.args.Path`) and opencode 2.4.3 (`session.tool.called` input `path`, `session.tool.success` `metadata.files` with a patch) sessions (done); Codex, Gemini and the rest still to record | an extractor test per agent from the recorded shape |
| 1 | ytta | done: `ytta follow` for Claude into nvim and the generic editors, one editor per window, labels, no jump while typing | `TestFollow*` on private servers; `make perf` has an edit case |
| 2 | ytta | done: detection, saved choice, `e` picker in the popup footer, `ytta doctor` line | picker uses the footer's key chip and the ytta chip highlight |
| 3 | ytta-porter | rename, `ytta list/send`, choosing the agent to start, `on_edit`, review list (arisros/ytta-porter.nvim#3); a statusline item later | porter's own follow hook removed |
| 4 | ytta | done: the last focused agent (`@ytta_followed`, set by a tmux-only focus hook) moves the cursor; every edit goes to a `ytta edits` quickfix list | `TestFollowMovesAnOpenNvim` with two agents in one window |
| 5 | ytta | the other agents, one per PR, each from a recording | `docs/guide/agents.md` says which agents editor follow reads |

## Open questions

- Line for agents whose edit is a patch (Codex `apply_patch`): the first hunk's new line, checked against the file.
- Measured on an M-series Mac at 120 panes: an edit with follow on costs p50 6.3 ms, p95 7.9 ms, against 5.0 and 6.9 for a hook with no state change (budget 8 and 15). Follow off adds one file read. Edits fired back to back with no pause pile up `ytta follow` processes on the tmux server and reach p50 14 ms; real agents edit seconds apart.
