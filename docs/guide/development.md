# Development

```sh
make test    # unit, fixture replay, and integration tests on private tmux servers
make perf    # the 120-pane test and the state machine benchmark, run alone
make lint
make build   # bin/ytta, stamped with git describe
```

```mermaid
flowchart LR
  cmd[cmd/ytta] --> ytta[internal/ytta<br/>adapter]
  cmd --> ui[internal/ui<br/>popup, sidebar]
  cmd --> install[internal/install<br/>settings.json]
  cmd --> follow[internal/follow<br/>editor follow]
  ytta --> events[internal/events<br/>state change log]
  ytta --> machine[internal/machine<br/>fate statechart]
  ytta --> agent[internal/agent<br/>one value per agent]
  agent --> hook[internal/hook<br/>payload to event]
  ytta --> store[internal/store<br/>flock records]
  ytta --> tmux[internal/tmux]
  ui --> usage[internal/usage<br/>statusLine data]
```

Integration tests start their own `tmux -L ytta-test-*` servers and never touch the server you work in. Fixtures are recorded with `ytta install --claude --record`, cut with `scripts/fixture-from-record.sh`, and checked by a leak scanner that also reads private words from `YTTA_LEAK_WORDS`. See [CONTRIBUTING.md](../../CONTRIBUTING.md) for the rules every change keeps, and [the roadmap](../roadmap.md) for what is left.
