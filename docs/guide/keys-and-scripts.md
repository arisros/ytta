# Keys and scripts

`prefix a` opens the popup, `prefix e` the sidebar and `prefix F` editor follow in the current pane. All three can be changed: see [Options](options.md).

| Key | Popup | Sidebar (focus it first) |
|---|---|---|
| `j` `k`, arrows, wheel | move | move; the wheel scrolls even when unfocused |
| `g` `G` | top, bottom | top, bottom |
| `/` | filter | filter |
| `a` | only the agents that need you (waiting, done) | the same |
| Enter, `l`, →, click on an agent | jump to the agent, across sessions | jump to the agent; a click works even when unfocused |
| `p`, text, Enter | send a prompt to the agent | the same |
| `1` to `9` | press that key in a waiting agent's dialog, while its screen is shown | |
| `i` then `y` | interrupt the agent's turn (Esc) | the same |
| `s` | mark a done agent as seen | the same |
| `y` | copy the agent's last 2000 lines to the tmux paste buffer and the clipboard | the same |
| `r`, name, Enter | label the agent; an empty name gives it back its own title | the same |
| `x` then `y` | kill the agent's pane | kill the agent's pane |
| `e`, ← →, Enter | pick the editor for [editor follow](editor-follow.md) | |
| `q`, Esc | close | close the sidebar |

The sidebar keeps its place as the full-height left column: it follows you to other windows, comes back after `swap-pane`, `rotate-window` or a layout change, restores its width when squeezed, and leaves a window once it is the only pane left.

## Filtering

A filter is words that must all match somewhere in the row, or `field:word` for one field: `state:waiting`, `reason:permission`, `agent:codex`, `session:work`, `branch:feat`, `path:`, `name:`, `window:`, `pane:`. Within a state the agent that changed last comes first. The branch is read from the repository's own files, so no `git` process runs.

## Scripts

`ytta list --json --filter 'state:waiting'` prints the same rows for scripts: `pane`, `target`, `state`, `reason`, `agent`, `name`, `path`, `branch`, `session_id`, `started_at`, `age_seconds` and `usage`.

A script can drive an agent with the same pieces, and none of them polls: they sleep inside tmux until a hook fires.

```sh
pane=%12
ytta send "$pane" "run the migration tests and fix what fails"
case "$(ytta wait --timeout 30m "$pane")" in
waiting) ytta list --json --filter "pane:$pane" | jq -r '.[0].reason' ;;  # it needs an answer
done|idle) echo finished ;;
esac
ytta events --follow --json | jq -r 'select(.to == "waiting") | .pane'   # every agent that starts waiting
```

ytta only types into a pane whose agent is still running: tmux checks that in the same call that sends, so a pane that fell back to a shell never receives a prompt as a command. The same actions work from a script with `ytta send <pane> <text>`, `ytta interrupt <pane>` and `ytta rename <pane> <name>`. `ytta --help` lists every command.
