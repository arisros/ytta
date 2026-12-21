# Agents

| Agent | Install | Reported by hooks | Read from the screen | Usage and plan bars |
|---|---|---|---|---|
| Claude Code | `ytta install --claude --apply` | everything but Esc and a denied permission | those two endings, and dialogs | yes, from its statusLine |
| Codex CLI 0.124+ | `ytta install --codex --apply`, then `/hooks` in Codex to trust them | prompts, tools, permission requests, the end of a turn; a closed session from 0.145, Esc from 0.150 | dialogs and work in progress | no: Codex only writes them to its transcript, which ytta does not read |
| Gemini CLI | `ytta install --gemini --apply`, then restart it | prompts, tools, permission prompts, the end of a turn | nothing | no |
| opencode | `ytta install --opencode --apply`, then restart it | prompts, tools, permission requests and their answers, questions, Esc and an aborted turn, the end of a turn | nothing | tokens and cost; no context or plan bars |
| Copilot CLI | `ytta install --copilot --apply`, then restart it | prompts, tools, permission prompts, elicitations, the end of a turn, a closed session | nothing | no |
| Droid | `ytta install --droid --apply`, then restart it | prompts, tools, permission prompts, elicitations, a cancelled turn, the end of a turn, a closed session | nothing | no |
| Qwen Code | `ytta install --qwen --apply`, then restart it | prompts, tools, permission requests, the end of a turn and one an error ended, a closed session | nothing | no |
| Kilo Code CLI | `ytta install --kilo --apply`, then restart it | what opencode reports: it carries opencode's plugin interface | nothing | tokens and cost, as for opencode |
| Pi | `ytta install --pi --apply`, then `/reload` in it | prompts, tools, the end of a turn, a closed or switched session | nothing | no |
| Kimi Code CLI | `ytta install --kimi --apply`, then restart it | prompts, tools, permission requests and their answers, Esc, the end of a turn and one an error ended, a closed session | nothing | no |
| Hermes Agent | `ytta install --hermes --apply`, then restart it and accept the hooks | turns, tools, approval requests and their answers, the end of a turn (interrupted or not), a closed session | nothing | no |
| Antigravity CLI (`agy`) | `ytta install --agy --apply`, then start or restart `agy` | turns, tools, `ask_question` prompts, the end of a turn | approval and trust dialogs, Esc, and the end of a turn whose hook never came | context, tokens and quota, from its statusLine |

Every install command previews the change first; add `--apply` to write it, with a backup. `ytta uninstall --<agent> --apply` removes exactly what was added.

Claude Code's transitions, and Antigravity CLI's turn, `ask_question` and Esc, are replayed from recorded sessions. The others are built from each project's published hook or plugin interface and tested against that, so treat them as experimental until recordings exist:

- **Codex**: a denied approval may show as running until your next prompt.
- **Gemini CLI**: its hooks may not see `TMUX_PANE` when its environment redaction is on; allow that variable in its settings if no agent shows up.
- **Copilot CLI**: ytta writes its own `ytta.json` into `~/.copilot/hooks/`, beside any hooks files of yours. Nothing reports a denied permission or Esc, so either may show as waiting or running until the turn ends.
- **Droid**: its hooks do not tell a sub-droid's tool calls from the main one's, and nothing reports a denied permission until the turn ends.
- **Qwen Code**: nothing reports Esc or a denied permission, so either may show as running or waiting until your next prompt.
- **Kilo Code CLI**: the opencode plugin, written to `~/.config/kilo/plugin/`. What is said of opencode below holds for it.
- **Pi**: ytta writes an extension file into `~/.pi/agent/extensions/`. Pi asks no permissions, so it never shows as waiting; a prompt an extension of yours puts up is not reported.
- **Kimi Code CLI**: ytta appends its `[[hooks]]` tables to `~/.kimi-code/config.toml` between two comment lines, and removes exactly those. A config that defines `hooks` as an inline array is refused.
- **Hermes Agent**: ytta appends a `hooks:` key to `~/.hermes/config.yaml` between two comment lines. A config that already has one is refused, with the line to add by hand. Hermes asks for consent once per hook.
- **Antigravity CLI (`agy`)**: ytta writes its own `"ytta"` named entry into `~/.gemini/config/hooks.json`, beside any other hooks of yours, and a statusLine into `~/.gemini/antigravity-cli/settings.json` that runs beside agy's own bar and prints nothing; a statusLine of yours there is kept, and then agy shows no context or quota; `ytta doctor` says which of these is the case. `ask_question` shows as waiting from its hook. Approval prompts have no hook in `agy` yet, so they are read from the screen, as is Esc, which sends no hook. A turn that ends with background work still running shows as done. Closing `agy` sends no event; the agent is forgotten when its pane changes.
- **Continue CLI**: `cn` reads Claude Code's settings, so the hooks `ytta install --claude` wrote already report it, shown as Claude. It has no install target of its own, which would fire every event twice.
- **opencode**: ytta picks the plugin by `opencode --version` (set `YTTA_OPENCODE_VERSION` when opencode is not on PATH). For opencode 2 it writes `~/.config/opencode/plugins/ytta/tui.js`, which runs in each opencode terminal and reports the session that terminal shows, so several terminals sharing one background server each keep their own pane; a session no terminal shows is not reported. It removes the 1.x plugin, which opencode 2 refuses to load. For opencode 1 it writes `~/.config/opencode/plugins/ytta.js`, which reports an opencode started in a tmux pane, not one reached with `opencode attach`. Closing opencode sends no event; the agent is forgotten when its pane changes.

Each hook remembers the pane's foreground command, so an agent started through a wrapper (Codex from npm runs as `node`) is tracked and forgotten like any other.

Editor follow reads the edited file from Claude Code, Antigravity CLI and opencode 2 so far; see [Editor follow](editor-follow.md).
