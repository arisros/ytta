package agent

import "testing"

func TestAgyEdit(t *testing.T) {
	cases := []struct {
		in   string
		want EditTarget
		ok   bool
	}{
		{`{"hookEventName":"PostToolUse","error":"","toolCall":{"name":"edit_file","args":{"Path":"/r/a.go","Target":"x","Replacement":"\nfunc Mod() {\n}"}}}`,
			EditTarget{File: "/r/a.go", Needle: "func Mod() {"}, true},
		{`{"hookEventName":"PostToolUse","error":"","toolCall":{"name":"write_file","args":{"Path":"/r/u.go","Content":"package calc\n","Overwrite":false}}}`,
			EditTarget{File: "/r/u.go", Needle: "package calc"}, true},
		{`{"hookEventName":"PostToolUse","error":"denied","toolCall":{"name":"edit_file","args":{"Path":"/r/a.go"}}}`, EditTarget{}, false},
		{`{"hookEventName":"PostToolUse","error":"","toolCall":{"name":"read_file","args":{"Path":"/r/a.go"}}}`, EditTarget{}, false},
		{`{"hookEventName":"PreToolUse","toolCall":{"name":"edit_file","args":{"Path":"/r/a.go"}}}`, EditTarget{}, false},
	}
	for _, c := range cases {
		got, ok := Agy.Edit([]byte(c.in))
		if got != c.want || ok != c.ok {
			t.Errorf("%s\n got %+v %v, want %+v %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestOpenCodeEdit(t *testing.T) {
	cases := []struct {
		in   string
		want EditTarget
		ok   bool
	}{
		{`{"hook_event_name":"PostToolUse","tool_name":"edit","tool_input":{"path":"/r/a.go","needle":"func Pow() {"}}`,
			EditTarget{File: "/r/a.go", Needle: "func Pow() {"}, true},
		{`{"hook_event_name":"PostToolUse","tool_name":"edit","tool_input":{"path":"/r/a.go","needle":"","line":29}}`,
			EditTarget{File: "/r/a.go", Line: 29}, true},
		{`{"hook_event_name":"PostToolUse"}`, EditTarget{}, false},
		{`{"hook_event_name":"PreToolUse","tool_name":"edit","tool_input":{"path":"/r/a.go"}}`, EditTarget{}, false},
	}
	for _, c := range cases {
		got, ok := OpenCode.Edit([]byte(c.in))
		if got != c.want || ok != c.ok {
			t.Errorf("%s\n got %+v %v, want %+v %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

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
