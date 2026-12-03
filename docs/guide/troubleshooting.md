# Troubleshooting

| Symptom | Look at |
|---|---|
| anything | `ytta doctor` checks tmux, focus events, keys, hooks, statusLine, editor follow, the sound player, stale agents and the binary |
| a state looks wrong | `ytta events` lists every state change with what caused it (a hook, the screen, your focus); `--pane %12` narrows it, `--json` prints lines. It logs the stored state, so a turn you watched end reads `done` where the pane shows idle. `~/.local/state/ytta/views.log` adds the screen line a check relied on, and why a view closed |
| no agent shows up | the agent's hooks are not installed or not loaded: run its `ytta install --<agent> --apply` again and restart the agent; see [Agents](agents.md) |
| an edited file does not open | the agent's border shows no `✎`: press `prefix F` in its pane; `ytta doctor` shows the editor it will use |
| the plugin did not load | `bin/install.log` and `bin/init.log` in the plugin directory |
| old hook scripts color tabs or play sounds | remove them from `~/.claude/settings.json`; `ytta doctor` flags tab coloring |
| remove everything | `ytta uninstall --claude --apply` (and `--<agent>` for each other agent), then the `@plugin` line |

If the plugin is removed without uninstalling, its hooks become no-ops rather than errors.

When you report a wrong state, attach `ytta doctor`, `ytta events --pane %N`, the agent and its version, and the tmux version. Never screen dumps or transcripts with private content.
