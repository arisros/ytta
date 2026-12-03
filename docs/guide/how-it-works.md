# How it works

## Why

| Problem | What ytta does |
|---|---|
| Tab colors set by hooks never clear, so yellow means "asked once", not "blocked now" | a state machine with an explicit way out of every state |
| Agent dashboards that replace tmux mean a second multiplexer and a new keymap | a tmux plugin: your panes, keys and layouts stay as they are |
| Status plugins that poll every pane stall a busy server | event-driven: nothing runs between events, and a hook makes at most one tmux call |
| Hooks alone miss Esc and denied permissions (no event fires) | the screen is checked for Claude's own end markers when you leave the pane |

Measured on a private tmux server with 11 sessions, 64 windows and 120 panes (`make perf`, Apple M4):

| Path | p50 | p95 |
|---|---|---|
| hook with no state change (every tool call) | 4.7 ms | 6.4 ms |
| hook for a file edit with editor follow on | 6.4 ms | 8.7 ms |
| hook that changes state (a few per turn) | 11.9 ms | 15.7 ms |
| view refresh | 14.7 ms | 15.9 ms |
| state machine restore, send, persist | 12 µs | |

## The pieces

```mermaid
flowchart LR
  CC[Claude Code hook] -->|stdin JSON| H[ytta hook]
  H -->|flock| S[(session record)]
  H -->|fate state machine| H
  H -->|one tmux call| T[(pane options)]
  H -->|one line per state change| E[(events.jsonl)]
  T --> F[tabs and borders<br/>tmux formats, no process]
  T -->|wait-for signal| SB[sidebar]
  T --> P[popup]
  SL[Claude statusLine] -->|ytta statusline| U[(usage and limits)]
  UR[other agents] -->|ytta usage| U
  U --> P
  U --> SB
```

One turn, from ytta's point of view:

```mermaid
sequenceDiagram
  participant You
  participant Claude
  participant Ytta as ytta (hooks)
  participant Tmux as tmux
  You->>Claude: prompt
  Claude->>Ytta: UserPromptSubmit
  Ytta->>Tmux: running ●
  Claude->>Ytta: PermissionRequest
  Ytta->>Tmux: waiting ◆ and Ping, unless you are watching
  You->>Claude: approve
  Claude->>Ytta: PostToolUse
  Ytta->>Tmux: running ●
  Claude->>Ytta: Stop, no background tasks
  Ytta->>Tmux: done ✔ and Funk, or idle ○ if you are watching
  You->>Tmux: focus the pane
  Tmux->>Ytta: focus hook
  Ytta->>Tmux: idle ○
```

## What the recordings showed

The full machine, generated from the code: [state-machine.md](../state-machine.md). Its transitions come from sequences recorded in real sessions ([test/fixtures](../../test/fixtures)), not only from the hook documentation. Some of what the recordings showed:

| Situation | Hooks | What ytta does |
|---|---|---|
| Esc during a turn, or a denied permission | none fire | when you leave the pane or open a view, reads the line above Claude's input box: `Interrupted` or `· done 4:12` means idle |
| a long command after you approved it | nothing until it ends | a waiting agent with no dialog on screen goes back to running |
| background tasks or subagents still running at `Stop` | `Stop` reports them | stays running; Claude resumes by itself when they finish |
| a turn Claude resumed after background work | no `Stop` at all | `idle_prompt` ends it |
| an agent already open when you installed the plugin | none until its next prompt or tool | followed on its screen at every view refresh, then hooks take over |
| a plan or permission prompt in a narrow pane | the question wraps, and the plan prompt has no `Esc to cancel` | the selected choice, `❯ 1. Yes`, marks the dialog |
| an agent that crashed or was killed | none | each hook remembers the pane's foreground command; once it changes, the agent is hidden at once and forgotten when a view opens |

The screen is only trusted for Claude's explicit markers (its dialogs, the spinner line, `esc to interrupt`, `Interrupted`, `· done`). A footer that merely looks quiet proves nothing: Claude hides `esc to interrupt` while a tool runs in auto mode.

## Prior art

- **[herdr](https://herdr.dev)** is a terminal workspace built for coding agents, with an agent panel and state detection. Use it if you want a multiplexer made around agents; ytta exists for people who want to stay in tmux.
- **[tmux-handlr](https://github.com/CRThaze/tmux-handlr)** brings herdr's detection rules to tmux as status dots, a menu, a dashboard and a sidebar, reading each pane's screen.
- **[tmux-agent-pulse](https://github.com/jerriclynsjohn/tmux-agent-pulse)** is hook-driven like ytta and supports Codex too, with a popup and a sidebar.

ytta started after trying both plugins on a large server. It differs in being event-driven end to end, keeping one sidebar per session, and repairing the endings no hook reports.
