package agent

import (
	"regexp"
	"strings"

	"github.com/arisros/ytta/internal/hook"
	"github.com/arisros/ytta/internal/machine"
)

// Agy is Google's Antigravity CLI (agy). Its hooks live under a named entry in
// ~/.gemini/config/hooks.json and send camelCase payloads with conversationId,
// toolCall.name and terminationReason.
//
// Recorded on agy v1.5.18: a turn, ask_question (waiting from PreToolUse until
// PostToolUse) and Esc mid-turn, which fires no Stop. Permission dialogs have
// no hook and are read from the screen, as is a turn whose Stop never came.
// There is no SessionEnd hook; ytta forgets the pane when agy leaves it.
var Agy = Agent{
	Name:     "agy",
	Icon:     "▲",
	Color:    "75",
	Map:      mapAgy,
	Classify: classifyAgy,
	Evidence: agyLastLine,
	Detect:   isAgy,
	Edit:     agyEdit,
}

// AgyFlatEvents are the Antigravity hook events configured as flat handler lists.
var AgyFlatEvents = []string{"SessionStart", "PreInvocation", "Stop"}

// AgyToolEvents are the Antigravity hook events configured with a tool matcher.
var AgyToolEvents = []string{"PreToolUse", "PostToolUse"}

func isAgy(command string) bool { return command == "agy" }

func mapAgy(p hook.Payload, now int64) (hook.Action, machine.Event) {
	switch p.Event {
	case "SessionStart":
		return hook.Begin, nil
	case "PreInvocation":
		return hook.Send, machine.Prompt{At: now}
	case "PreToolUse":
		if p.ToolName == "ask_question" {
			return hook.Send, machine.Permission{At: now, Reason: machine.ReasonQuestion}
		}
		return hook.Send, machine.ToolStart{At: now}
	case "PostToolUse":
		return hook.Send, machine.ToolEnd{At: now}
	case "Stop":
		// Unrecorded: Esc in 1.5.18 sends no Stop at all.
		if p.TerminationReason == "USER_CANCELED" {
			return hook.Send, machine.Interrupt{At: now}
		}
		return hook.Send, machine.Stop{At: now}
	}
	return hook.Ignore, nil
}

var agyQuestion = regexp.MustCompile(`Question \d+/\d+:`)

// classifyAgy reads agy's own markers: a dialog heading anywhere near the
// bottom, otherwise only the footer line, which reads "esc to cancel" while a
// turn runs and "? for shortcuts" once it has ended. The slash command menu
// also shows "esc to cancel", so it proves nothing.
func classifyAgy(screen string) string {
	lines := strings.Split(strings.TrimRight(screen, "\n "), "\n")
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 30; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			tail = append(tail, lines[i])
		}
	}
	if len(tail) == 0 {
		return ""
	}
	has := func(words ...string) bool {
		for _, l := range tail {
			for _, w := range words {
				if strings.Contains(l, w) {
					return true
				}
			}
		}
		return false
	}
	footer := strings.TrimSpace(tail[0])
	switch {
	case has("Requesting permission for:", "Run this command?", "Do you trust the contents of this project?") ||
		agyQuestion.MatchString(strings.Join(tail, "\n")):
		return machine.ScreenDialog
	case has("tab Complete"):
		return ""
	case strings.HasPrefix(footer, "esc to cancel"):
		return machine.ScreenWorking
	case strings.HasPrefix(footer, "? for shortcuts"):
		return machine.ScreenIdle
	}
	return ""
}

// agyLastLine returns the first transcript line above agy's "> " input box,
// skipping horizontal rule separators.
func agyLastLine(screen string) string {
	lines := strings.Split(strings.TrimRight(screen, "\n "), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, ">") && i > 0 {
			return lastTranscriptLine(reverse(lines[:i]))
		}
	}
	return ""
}
