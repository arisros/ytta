# Options

Set them in your tmux.conf before tpm loads the plugin.

| Option | Default | |
|---|---|---|
| `@ytta-popup-key` | `a` | popup key (prefix table) |
| `@ytta-sidebar-key` | `e` | sidebar toggle |
| `@ytta-sidebar-width` | `34` | sidebar width in columns |
| `@ytta-follow-key` | `F` | editor follow toggle for the current pane; `""` leaves it unbound |
| `@ytta-editor-follow` | `off` | `on` follows edits in every pane when tmux starts |
| `@ytta-editor` | detected | the editor command for editor follow |
| `@ytta-editor-size` | `50%` | the editor pane's width |
| `@ytta-popup-attention` | `off` | open the popup on the agents that need you (waiting, done); `a` shows the rest |
| `@ytta-sidebar-pin` | `on` | put the sidebar back after swaps and layout changes |
| `@ytta-tab-pulse` | `off` | pulse running agents in tabs and borders on any terminal: one `ytta tick` per second while an agent runs, and `status-interval 1` (restored when turned off). Terminals that render blinking text pulse without it. |
| `@ytta-sound` | `on` | sounds for panes you are not watching |
| `@ytta-sound-command` | `afplay` (macOS), `paplay` (Linux) | player |
| `@ytta-sound-waiting` | Ping.aiff, bell.oga | |
| `@ytta-sound-done` | Funk.aiff, complete.oga | |
| `@ytta-notify-command` | unset | a command run when an agent starts waiting or finishes, for panes you are not watching. It gets the state, the pane id and the reason: `waiting %12 permission Bash`, `done %12` |

## Tabs and borders

Show state in your tabs and pane borders by adding the formats where you like:

```tmux
set -g window-status-format         ' #I:#W#{E:@ytta_window_icon} '
set -g window-status-current-format ' #I:#W#{E:@ytta_window_icon} '
set -g pane-border-format           ' #{pane_title}#{E:@ytta_pane_icon} '
```

Or give each agent pane a solid header across its border, in the agent's color and red while it waits, none on the sidebar, which draws ytta's logo itself, and keep yours for other panes:

```tmux
set -g pane-border-format '#{?#{@ytta_sidebar},,#{?#{E:@ytta_pane_header},#{E:@ytta_pane_header}, #{pane_title} }}'
```

## Notifications

The notify command runs inside tmux, next to the sound, so it costs no extra process until it fires. Only the state, the pane id and the reason are passed; ask tmux for anything else.

```sh
#!/bin/sh
# ~/.config/tmux/ytta-notify.sh: $1 state, $2 pane, $3 and $4 the reason
where=$(tmux display-message -p -t "$2" '#{session_name}:#{window_index} #{pane_title}')
case "$(uname)" in
Darwin) osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv)' -e 'end run' "agent $1 $3 $4" "$where" ;;
*) notify-send "agent $1 $3 $4" "$where" ;;
esac
```

```tmux
set -g @ytta-notify-command '~/.config/tmux/ytta-notify.sh'
```

Anything that takes arguments works the same way: a webhook with `curl`, a chat message, a log line.
