package agent

import "testing"

func TestClaudeEdit(t *testing.T) {
	cases := []struct {
		in   string
		want EditTarget
		ok   bool
	}{
		{`{"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{"file_path":"/r/a.go","old_string":"x","new_string":"\n\n  func A() {\n}"}}`,
			EditTarget{File: "/r/a.go", Needle: "  func A() {"}, true},
		{`{"hook_event_name":"PostToolUse","tool_name":"MultiEdit","tool_input":{"file_path":"/r/b.go","edits":[{"new_string":"one"},{"new_string":"two"}]}}`,
			EditTarget{File: "/r/b.go", Needle: "one"}, true},
		{`{"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/r/c.md","content":"# c\nbody"}}`,
			EditTarget{File: "/r/c.md", Needle: "# c"}, true},
		{`{"hook_event_name":"PostToolUse","tool_name":"NotebookEdit","tool_input":{"notebook_path":"/r/n.ipynb","new_source":"x = 1"}}`,
			EditTarget{File: "/r/n.ipynb", Needle: "x = 1"}, true},
		{`{"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{"file_path":"/r/d.go","new_string":""}}`,
			EditTarget{File: "/r/d.go"}, true},
		{`{"hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":{"file_path":"/r/a.go"}}`, EditTarget{}, false},
		{`{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}`, EditTarget{}, false},
		{`{"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{}}`, EditTarget{}, false},
		{`not json`, EditTarget{}, false},
	}
	for _, c := range cases {
		got, ok := Claude.Edit([]byte(c.in))
		if got != c.want || ok != c.ok {
			t.Errorf("%s\n got %+v %v, want %+v %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
