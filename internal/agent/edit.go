package agent

import (
	"encoding/json"
	"strings"
)

// EditTarget is the file a tool call changed and the first line of its new text; never stored.
type EditTarget struct {
	File, Needle string
}

func claudeEdit(raw []byte) (EditTarget, bool) {
	var p struct {
		Event string `json:"hook_event_name"`
		Tool  string `json:"tool_name"`
		Input struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
			NewString    string `json:"new_string"`
			Content      string `json:"content"`
			NewSource    string `json:"new_source"`
			Edits        []struct {
				NewString string `json:"new_string"`
			} `json:"edits"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Event != "PostToolUse" {
		return EditTarget{}, false
	}
	in := p.Input
	var t EditTarget
	switch p.Tool {
	case "Edit", "Write", "MultiEdit":
		t.File = in.FilePath
		t.Needle = in.NewString
		if t.Needle == "" && len(in.Edits) > 0 {
			t.Needle = in.Edits[0].NewString
		}
		if t.Needle == "" {
			t.Needle = in.Content
		}
	case "NotebookEdit":
		t.File, t.Needle = in.NotebookPath, in.NewSource
	default:
		return EditTarget{}, false
	}
	t.Needle = firstLine(t.Needle)
	return t, t.File != ""
}

func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}
