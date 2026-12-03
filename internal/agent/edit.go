package agent

import (
	"encoding/json"
	"strings"
)

// EditTarget is the file a tool call changed, and the changed line or the first line of its new text; never stored.
type EditTarget struct {
	File, Needle string
	Line         int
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

func agyEdit(raw []byte) (EditTarget, bool) {
	var p struct {
		Event    string `json:"hookEventName"`
		Error    string `json:"error"`
		ToolCall struct {
			Name string `json:"name"`
			Args struct {
				Path        string `json:"Path"`
				Replacement string `json:"Replacement"`
				Content     string `json:"Content"`
			} `json:"args"`
		} `json:"toolCall"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Event != "PostToolUse" || p.Error != "" {
		return EditTarget{}, false
	}
	a := p.ToolCall.Args
	switch p.ToolCall.Name {
	case "edit_file":
		return EditTarget{File: a.Path, Needle: firstLine(a.Replacement)}, a.Path != ""
	case "write_file":
		return EditTarget{File: a.Path, Needle: firstLine(a.Content)}, a.Path != ""
	}
	return EditTarget{}, false
}

func opencodeEdit(raw []byte) (EditTarget, bool) {
	var p struct {
		Event string `json:"hook_event_name"`
		Tool  string `json:"tool_name"`
		Input struct {
			Path   string `json:"path"`
			Needle string `json:"needle"`
			Line   int    `json:"line"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Event != "PostToolUse" || p.Tool != "edit" || p.Input.Path == "" {
		return EditTarget{}, false
	}
	return EditTarget{File: p.Input.Path, Needle: p.Input.Needle, Line: p.Input.Line}, true
}

func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}
