# Usage and limits

`ytta install --claude` also sets Claude Code's `statusLine` to `ytta statusline`, unless you have a status line of your own. To keep yours and still feed ytta, add `--wrap-statusline`: Claude then runs ytta, which records the numbers and prints whatever your command prints. `ytta uninstall` puts your command back exactly.

```mermaid
flowchart LR
  C[each Claude session] -->|documented statusLine JSON,<br/>on every status update| D[ytta statusline]
  D --> U[(per session: context, tokens, cost<br/>per agent: limit windows, resets)]
  D --> L[Claude's line: model · ctx · 5h · 7d]
  O[another agent or script] -->|ytta usage| U
  U --> V[popup columns and limits,<br/>sidebar bars, ytta list]
```

Every session of an account reports the same limits, but an idle one redraws with the numbers of its last response. ytta keeps the newest: within a window the highest percentage, a window that resets later over one that resets sooner, and a window one report leaves out until it resets.

ytta reads no transcript files (their format is internal to Claude Code) and calls no API. The cost is Claude Code's own estimate; on a subscription, the 5-hour and 7-day percentages are the numbers that matter.

Any other agent, or a script of yours, reports through `ytta usage`, one JSON object on stdin: a session's numbers, its plan's limits, or both.

```sh
echo '{"agent":"kimi","limits":[{"label":"7d","used_percentage":11,"resets_at":"2026-12-09T15:27:07Z"}]}' | ytta usage
echo '{"session_id":"s1","model":"k2","cost_usd":0.4,"input_tokens":12000,"output_tokens":900}' | ytta usage
```

Limits are kept per agent and shown only for agents in the list. With one agent the views look as above; with several, each agent's windows start with its icon (its name when it has none), and with none the sidebar gives the room to the list.
