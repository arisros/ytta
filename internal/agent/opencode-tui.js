// ytta: reports the session this opencode terminal shows to ytta, the tmux
// plugin that shows which agents need you. Written by `ytta install
// --opencode` for opencode 2 and removed by `ytta uninstall --opencode`;
// edits are lost.
//
// opencode 2 runs its server plugins in a shared background server, which
// cannot tell one tmux pane from another. This runs in each terminal UI
// instead, which knows its own pane and the session it shows.
import { spawn } from "node:child_process"

const YTTA = "__YTTA__"

// One ytta call at a time, in the order the events happened: ytta's state
// machine needs them in order, and opencode never waits for it.
let queue = Promise.resolve()

function run(args, payload) {
  queue = queue.then(
    () =>
      new Promise((done) => {
        try {
          const p = spawn(YTTA, args, { stdio: ["pipe", "ignore", "ignore"] })
          p.on("error", done)
          p.on("close", done)
          p.stdin.on("error", () => {})
          p.stdin.end(JSON.stringify(payload))
        } catch {
          done()
        }
      }),
  )
}

function changedLine(patch) {
  const lines = patch.split("\n")
  const at = lines.findIndex((l) => l.startsWith("@@"))
  const start = at < 0 ? NaN : Number(/\+(\d+)/.exec(lines[at])?.[1])
  if (!(start > 0)) return 0
  let n = start
  for (const l of lines.slice(at + 1)) {
    if (l.startsWith("+") || l.startsWith("-")) return n
    n++
  }
  return start
}

export default {
  id: "ytta",
  setup(ctx) {
    if (!process.env.TMUX_PANE) return

    const current = () => {
      try {
        const r = ctx.ui.router.current()
        return r?.type === "session" ? String(r.sessionID ?? "") : ""
      } catch {
        return ""
      }
    }
    const report = (event, sessionID, extra) => {
      if (sessionID) run(["hook", "--agent", "opencode"], { hook_event_name: event, session_id: sessionID, ...extra })
    }

    // The session on screen. Switching to another one starts tracking it in
    // this pane.
    let shown = ""
    const follow = () => {
      const s = current()
      if (s && s !== shown) {
        shown = s
        report("SessionStart", s, { source: "startup" })
      }
    }

    // anySession: the event may lack a session id, and then belongs to the
    // session on screen.
    const on = (type, fn, anySession) => {
      try {
        ctx.data.on(type, (ev) => {
          follow()
          const d = ev?.data ?? ev?.properties ?? ev ?? {}
          const sid = d.sessionID ?? (anySession ? current() : "")
          if (sid && sid === current()) fn(d, sid)
        })
      } catch {}
    }

    follow()
    on("tui.session.select", () => {}, true)
    on("session.viewed", () => {})
    on("session.execution.started", (d, s) => report("UserPromptSubmit", s))
    // Only the path and first changed line of a file edit, held until the call ends, for editor follow.
    const edits = new Map()
    on("session.tool.called", (d, s) => {
      const i = d.input ?? {}
      if (d.id && typeof i.path === "string") {
        const text = String(i.newString ?? i.content ?? "")
        edits.set(d.id, { path: i.path, needle: text.split("\n").find((l) => l.trim()) ?? "" })
      }
      report("PreToolUse", s)
    })
    on("session.tool.success", (d, s) => {
      const e = edits.get(d.id)
      edits.delete(d.id)
      const files = Array.isArray(d.metadata?.files) ? d.metadata.files : []
      if (e && files.length > 0) e.line = changedLine(String(files[0].patch ?? ""))
      report("PostToolUse", s, e && files.length > 0 ? { tool_name: "edit", tool_input: e } : undefined)
    })
    on("session.tool.failed", (d, s) => {
      edits.delete(d.id)
      report("PostToolUse", s)
    })
    on("permission.asked", (d, s) => report("PermissionRequest", s, { tool_name: String(d.action ?? "") }), true)
    on("permission.replied", (d, s) => report("PermissionReplied", s), true)
    on("form.created", (d, s) => report("PermissionRequest", s, { tool_name: "AskUserQuestion" }), true)
    on("form.replied", (d, s) => report("PermissionReplied", s), true)
    on("form.cancelled", (d, s) => report("PermissionReplied", s), true)
    on("session.execution.succeeded", (d, s) => report("Stop", s))
    on("session.execution.failed", (d, s) => report("Interrupt", s))
    on("session.execution.interrupted", (d, s) => report("Interrupt", s))
    // Tokens and cost only, never the text.
    on("session.usage.updated", (d, s) => {
      const t = d.tokens ?? {}
      run(["usage"], {
        session_id: s,
        cost_usd: Number(d.cost) || 0,
        input_tokens: (Number(t.input) || 0) + (Number(t.cache?.read) || 0) + (Number(t.cache?.write) || 0),
        output_tokens: (Number(t.output) || 0) + (Number(t.reasoning) || 0),
      })
    })

    return () => {
      if (shown) report("SessionEnd", shown)
    }
  },
}
