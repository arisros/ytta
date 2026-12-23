# Changelog

## [0.11.1](https://github.com/arisros/ytta/compare/v0.11.0...v0.11.1) (2026-12-23)


### Fixed

* **install:** label agy's 5-hour quota and check its statusLine in doctor ([#70](https://github.com/arisros/ytta/issues/70)) ([1d911b7](https://github.com/arisros/ytta/commit/1d911b77a62e7dd10a73a54a355880062762fea5))
* **sidebar:** keep a zoomed window zoomed when the sidebar is squeezed ([#67](https://github.com/arisros/ytta/issues/67)) ([4109466](https://github.com/arisros/ytta/commit/41094668d0f490ccd51d04b239edf6c56137a465))
* **ui:** an idle Claude session no longer rolls the plan limits back ([#69](https://github.com/arisros/ytta/issues/69)) ([5ada1dd](https://github.com/arisros/ytta/commit/5ada1dd664e6879f8ce7dd45c3b150de9f666d60))

## [0.11.0](https://github.com/arisros/ytta/compare/v0.10.0...v0.11.0) (2026-12-04)


### Added

* **tpm:** release archives carry a build provenance attestation ([#62](https://github.com/arisros/ytta/issues/62)) ([1646f45](https://github.com/arisros/ytta/commit/1646f45c759cf848b08503c2c8172d4e74b41ce2))

## [0.10.0](https://github.com/arisros/ytta/compare/v0.9.0...v0.10.0) (2026-12-03)


### Added

* **follow:** open the files Claude Code, Antigravity and opencode edit in one editor per window ([#56](https://github.com/arisros/ytta/issues/56)) ([eb0eb21](https://github.com/arisros/ytta/commit/eb0eb214485c00c88ec558451133bba268d88e14))

## [0.9.0](https://github.com/arisros/ytta/compare/v0.8.0...v0.9.0) (2026-12-03)


### Added

* **popup:** layered panels and key chips for the popup and footers ([#55](https://github.com/arisros/ytta/issues/55)) ([8b04863](https://github.com/arisros/ytta/commit/8b04863b4494cdfd145ec9bbf2d673ddda5f4dcd))
* **sidebar:** layered grey panels for the header and usage ([#53](https://github.com/arisros/ytta/issues/53)) ([dc965cb](https://github.com/arisros/ytta/commit/dc965cb15c28fc0bd540d724ea19231102437929))

## [0.8.0](https://github.com/arisros/ytta/compare/v0.7.0...v0.8.0) (2026-12-03)


### Added

* **ui:** a solid pane header per agent and ytta's mark in the sidebar ([#49](https://github.com/arisros/ytta/issues/49)) ([bcb3de8](https://github.com/arisros/ytta/commit/bcb3de8166c9ba198c83a76d348d911f0da5dfcc))


### Fixed

* **sidebar:** keep pane widths when the sidebar is toggled ([#50](https://github.com/arisros/ytta/issues/50)) ([5fbd426](https://github.com/arisros/ytta/commit/5fbd4260d4187eeea0771d188b7aaf0e0cb6a750))

## [0.7.0](https://github.com/arisros/ytta/compare/v0.6.0...v0.7.0) (2026-12-02)


### Added

* **install:** show agy's context and quota from its statusLine ([#48](https://github.com/arisros/ytta/issues/48)) ([4b18002](https://github.com/arisros/ytta/commit/4b180023f5a67b3ea2a608187cb727dca06db9ae))
* track Antigravity CLI (agy) ([#43](https://github.com/arisros/ytta/issues/43)) ([28e4ffd](https://github.com/arisros/ytta/commit/28e4ffd62172b2deb40fc56c868dee67b9122163))
* **ui:** show usage limits and an icon for every agent, not only Claude ([#45](https://github.com/arisros/ytta/issues/45)) ([841d48e](https://github.com/arisros/ytta/commit/841d48e47141a1f8e1f2d105339254d9bbd37ae8))


### Fixed

* **install:** track opencode 2 from each terminal it runs in ([#46](https://github.com/arisros/ytta/issues/46)) ([00c7cff](https://github.com/arisros/ytta/commit/00c7cff416a84645679b23999e724f377852434e))

## [0.6.0](https://github.com/arisros/ytta/compare/v0.5.3...v0.6.0) (2026-11-07)


### Added

* **ui:** order each state group by the latest change first ([#38](https://github.com/arisros/ytta/issues/38)) ([5176d1f](https://github.com/arisros/ytta/commit/5176d1f53d0a753a201e40587c536be3cea7c713))

## [0.5.3](https://github.com/arisros/ytta/compare/v0.5.2...v0.5.3) (2026-10-13)


### Fixed

* **sidebar:** follow a window switch in one redraw ([#30](https://github.com/arisros/ytta/issues/30)) ([c073635](https://github.com/arisros/ytta/commit/c073635ebedece0623e22bd99d36a251afb0f33c))

## [0.5.2](https://github.com/arisros/ytta/compare/v0.5.1...v0.5.2) (2026-10-13)


### Fixed

* **sidebar:** restore pane layout on tmux 3.8 ([#31](https://github.com/arisros/ytta/issues/31)) ([20b6f34](https://github.com/arisros/ytta/commit/20b6f344fe0290e62e520f9defb802f23a2d207e))

## [0.5.1](https://github.com/arisros/ytta/compare/v0.5.0...v0.5.1) (2026-10-09)


### Fixed

* **install:** remove the entries tmux-agent-deck left behind ([#28](https://github.com/arisros/ytta/issues/28)) ([83f3720](https://github.com/arisros/ytta/commit/83f37209fae1c1fb4a7c50b9c41add7effe623b1))

## [0.5.0](https://github.com/arisros/ytta/compare/v0.4.0...v0.5.0) (2026-10-09)


### Added

* **ui:** jump to an agent by clicking its row ([#25](https://github.com/arisros/ytta/issues/25)) ([04384cc](https://github.com/arisros/ytta/commit/04384ccd012e82ba608d832bcffa1c30d8a63e3a))

## [0.4.0](https://github.com/arisros/ytta/compare/v0.3.1...v0.4.0) (2026-10-04)


### Added

* **agent:** track Copilot CLI, Droid, Qwen Code, Kilo Code, Pi, Kimi Code and Hermes Agent ([#20](https://github.com/arisros/ytta/issues/20)) ([5787e24](https://github.com/arisros/ytta/commit/5787e24b44691d1683859be8f3f6898392846496))

## [0.3.1](https://github.com/arisros/ytta/compare/v0.3.0...v0.3.1) (2026-10-03)


### Fixed

* **install:** keep symlinked settings and survive a moved plugin ([#15](https://github.com/arisros/ytta/issues/15)) ([6facdba](https://github.com/arisros/ytta/commit/6facdba73ce50f6062956b47938185a35414eca5))
* **screen:** follow agents without a session and see narrow dialogs ([#16](https://github.com/arisros/ytta/issues/16)) ([11b4f13](https://github.com/arisros/ytta/commit/11b4f13eed26b1a9447dd7fbb4f12ed25e602267))

## [0.3.0](https://github.com/arisros/ytta/compare/v0.2.0...v0.3.0) (2026-10-02)


### ⚠ BREAKING CHANGES

* the binary is `ytta` and the plugin is `arisros/ytta`. Options and formats are `@ytta-*` and `@ytta_*`, environment variables are `YTTA_*`, state lives in `~/.local/state/ytta`, hook entries carry the marker `# ytta`, the opencode plugin is `ytta.js`, and release archives are `ytta_<version>_<os>_<arch>.tar.gz`. Uninstall with the old `deck` binary before switching; the README has the steps.

### Changed

* rename tmux-agent-deck to ytta ([#12](https://github.com/arisros/ytta/issues/12)) ([48e218a](https://github.com/arisros/ytta/commit/48e218a02c3c1c2f2b1d10efe50ce6be9747af79))

## [0.2.0](https://github.com/arisros/tmux-agent-deck/compare/v0.1.3...v0.2.0) (2026-10-01)


### ⚠ BREAKING CHANGES

* deck list --json keys are now all snake_case (pane, target, state, name, path) and gain reason, agent, branch, session_id and usage.

### Added

* say why agents wait, answer them, and track codex, gemini, opencode ([#10](https://github.com/arisros/tmux-agent-deck/issues/10)) ([5ea3d64](https://github.com/arisros/tmux-agent-deck/commit/5ea3d64089ec12869dedd08c8f97022b56ff5e96))

## [0.1.3](https://github.com/arisros/tmux-agent-deck/compare/v0.1.2...v0.1.3) (2026-10-01)


### Fixed

* **sidebar:** defer a pin that comes too soon instead of dropping it ([a53c637](https://github.com/arisros/tmux-agent-deck/commit/a53c6374862fefa7c5313734115c7f98614c5bb3))

## [0.1.2](https://github.com/arisros/tmux-agent-deck/compare/v0.1.1...v0.1.2) (2026-10-01)


### Fixed

* **sidebar:** restore window layouts when the sidebar follows ([#6](https://github.com/arisros/tmux-agent-deck/issues/6)) ([eedc014](https://github.com/arisros/tmux-agent-deck/commit/eedc014aa49a70760eb968e1baf2024bccf26467))

## [0.1.1](https://github.com/arisros/tmux-agent-deck/compare/v0.1.0...v0.1.1) (2026-09-30)


### Fixed

* **tpm:** find a new enough go and parse tpm's clone url ([#4](https://github.com/arisros/tmux-agent-deck/issues/4)) ([027bb44](https://github.com/arisros/tmux-agent-deck/commit/027bb4468cf961de09ef9238b101677c6aab3aa2))

## 0.1.0 (2026-09-30)

First release.

### Added

* **Agent states** for every Claude Code session in tmux: waiting, done, running and idle, driven by Claude Code hooks through a [fate](https://github.com/arisros/fate) state machine. Tool calls inside a turn cost no tmux call.
* **Popup** (`prefix a`): agents of every session, most urgent first; jump, filter, and kill with confirmation.
* **Sidebar** (`prefix e`): one per session. It follows you across windows, returns to the left column after swaps and layout changes, scrolls with keys and the wheel, and restores its width when squeezed.
* **Tab and border icons** rendered by tmux formats, with an optional pulse for running agents (`@deck-tab-pulse`).
* **Sounds** when an agent starts waiting or finishes, only for panes you are not watching.
* **Repairs for silent endings**: Esc and denied permissions fire no hook, so the state is corrected from Claude's own screen markers when you leave the pane. Agents already running when the plugin loads are discovered the same way.
* **Usage and plan limits** from Claude's statusLine: context used, tokens and cost per agent, and the 5-hour and 7-day windows.
* **`deck install --claude`** previews, then applies, the hooks and statusLine with a backup; **`deck doctor`** checks the setup.
* **Release binaries** for macOS and Linux (amd64, arm64). The tpm entrypoint builds with Go when it can, otherwise downloads a binary and verifies its checksum.
