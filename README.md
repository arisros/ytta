<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/arisros/ytta/main/docs/img/logo-lockup-dark.svg">
    <img alt="ytta" src="https://raw.githubusercontent.com/arisros/ytta/main/docs/img/logo-lockup-light.svg" width="188">
  </picture>
</h1>

<p align="center"><b>your tmux terminal agent 😉</b>. See which coding agents need you and why, answer them from where you are, and watch the files they edit open beside them. Claude Code, Codex, Gemini CLI, opencode, Copilot CLI, Droid, Qwen Code, Kilo Code, Pi, Kimi Code, Hermes Agent and Antigravity CLI, across every tmux session.</p>

<p align="center">
  <a href="https://github.com/arisros/ytta/actions/workflows/ci.yml"><img src="https://github.com/arisros/ytta/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/arisros/ytta/releases"><img src="https://img.shields.io/github/v/release/arisros/ytta?sort=semver" alt="Release"></a>
  <img src="https://img.shields.io/badge/tmux-3.2%2B-1bb91f" alt="tmux 3.2+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT"></a>
</p>

![Claude Code, Antigravity and opencode in one window: the sidebar shows each one's state, and nvim follows the agent being watched while the others' edits queue](https://raw.githubusercontent.com/arisros/ytta/main/docs/img/demo.gif)
<sub>Claude Code, Antigravity and opencode working in one window. The sidebar on the left shows their states; nvim follows the Claude edits, the others queue.</sub>

## Try it

You need tmux 3.2 or newer and at least one agent. Go is optional: without it, the plugin downloads a release binary and checks its checksum.

**1. Add the plugin** to `~/.tmux.conf` (or `~/.config/tmux/tmux.conf`) and press `prefix I`:

```tmux
set -g @plugin 'arisros/ytta'
```

**2. Install the hooks** for each agent you use, then restart it:

```sh
ytta=~/.config/tmux/plugins/ytta/bin/ytta   # or ~/.tmux/plugins/ytta/bin/ytta
$ytta install --claude            # preview the change
$ytta install --claude --apply    # write it, with a backup
$ytta doctor                      # every line should be ✔
```

Other agents take `--codex`, `--gemini`, `--opencode`, `--copilot`, `--droid`, `--qwen`, `--kilo`, `--pi`, `--kimi`, `--hermes` or `--agy`; some need a step of their own, listed in [Agents](docs/guide/agents.md).

**3. Use it:**

| Press | To |
|---|---|
| `prefix a` | open the popup: every agent in every session, most urgent first, with the screen of the one under the cursor. Enter jumps to it, `p` sends it a prompt, `1`-`9` answers its dialog |
| `prefix e` | toggle the sidebar: this session's agents, following you across windows |
| `prefix F` | in an agent's pane: open each file it edits in an editor beside it, at the changed line |

## What you see

| State | Glyph | Means | Clears when |
|---|---|---|---|
| waiting | ◆ white on red | the agent needs you, and ytta says for what: `permission Bash`, `question`, `dialog` | you answer it |
| done | ✔ blue | the turn finished while you were looking elsewhere | you look at the pane |
| running | ● green | working, including background tasks the agent will resume from | the turn ends |
| idle | ○ grey | at the prompt, and you have seen it | you send a prompt |

You also hear Ping when an agent starts waiting and Funk when it finishes, only for panes you are not looking at. To show the glyphs in your tabs and pane borders, add the formats in [Options](docs/guide/options.md#tabs-and-borders).

## Review edits as they happen

`prefix F` in an agent's pane opens what it edits in nvim (or hx, vim, micro, kak, nano, emacs) beside it. One editor per window, shared by its agents: the one you focused last moves the cursor, the others' edits queue in a quickfix list, and the cursor never moves while you type. An nvim you already have open is used instead of a new one. Works with Claude Code, Antigravity CLI and opencode 2 so far. More in [Editor follow](docs/guide/editor-follow.md).

### In nvim: ytta-porter

[ytta-porter.nvim](https://github.com/arisros/ytta-porter.nvim) is ytta's nvim client: a review list of the edits per agent, and the code under your cursor sent to any agent in the window. With lazy.nvim:

```lua
{
  "arisros/ytta-porter.nvim",
  version = "*",
  opts = {},
  keys = {
    { "<leader>aq", "<Cmd>YttaPorter ask<CR>", mode = { "n", "x" }, desc = "Ask the agent about this" },
    { "<leader>ae", "<Cmd>YttaPorter edits<CR>", desc = "Review the agents' edits" },
  },
}
```

Then `<leader>aq` on a function asks the agent in the window about it, and `<leader>ae` lists what the agents edited. Every command is in [its guide](https://github.com/arisros/ytta-porter.nvim/blob/main/docs/guide.md).

## How it works

Each agent's own hooks call ytta. A state machine decides the state, and one tmux call publishes it, so nothing runs between events and nothing polls your panes.

```mermaid
flowchart LR
  A[agent hook] -->|stdin JSON| H[ytta hook]
  H -->|state machine| H
  H -->|one tmux call| T[(pane options)]
  H -->|edit, follow on| F[ytta follow]
  F --> N[editor beside the agent]
  T --> B[tabs and borders<br/>tmux formats, no process]
  T -->|wait-for signal| S[sidebar]
  T --> P[popup]
```

One turn, from ytta's point of view:

```mermaid
sequenceDiagram
  participant You
  participant Agent as agent
  participant Ytta as ytta (hooks)
  participant Tmux as tmux
  You->>Agent: prompt
  Agent->>Ytta: prompt submitted
  Ytta->>Tmux: running ●
  Agent->>Ytta: asks permission
  Ytta->>Tmux: waiting ◆ and Ping, unless you are watching
  You->>Agent: approve
  Agent->>Ytta: tool finished
  Ytta->>Tmux: running ●
  Agent->>Ytta: turn ended, no background tasks
  Ytta->>Tmux: done ✔ and Funk, or idle ○ if you are watching
  You->>Tmux: focus the pane
  Tmux->>Ytta: focus hook
  Ytta->>Tmux: idle ○
```

What the hooks miss and how ytta repairs it, and what each hook costs: [How it works](docs/guide/how-it-works.md).

## Learn more

| | |
|---|---|
| [Agents](docs/guide/agents.md) | setup and what ytta can see, per agent |
| [Keys and scripts](docs/guide/keys-and-scripts.md) | every key, filters, `ytta send`, `ytta wait`, `ytta events --follow` |
| [Usage and limits](docs/guide/usage-and-limits.md) | tokens, cost and plan limits in the popup and sidebar |
| [Options](docs/guide/options.md) | keys, sounds, tab and border formats, notifications |
| [Troubleshooting](docs/guide/troubleshooting.md) | `ytta doctor`, `ytta events`, removing ytta |
| [How it works](docs/guide/how-it-works.md) | the state machine, what the hooks miss, the cost per hook |
| [Development](docs/guide/development.md) | build, test and contribute; [roadmap](docs/roadmap.md) |

To remove ytta: `ytta uninstall --claude --apply` (and `--<agent>` for each other agent), then the `@plugin` line.

MIT. See [LICENSE](LICENSE).
