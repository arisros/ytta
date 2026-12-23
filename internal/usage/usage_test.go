package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Shaped like the documented statusLine input.
const input = `{
  "session_id": "abc-123",
  "transcript_path": "/Users/someone/.claude/projects/x/abc-123.jsonl",
  "cwd": "/Users/someone/work",
  "model": {"id": "claude-opus-5-5", "display_name": "Opus 5.5"},
  "cost": {"total_cost_usd": 1.2345, "total_duration_ms": 1000},
  "context_window": {"total_input_tokens": 120000, "total_output_tokens": 8500, "used_percentage": 42.4},
  "rate_limits": {
    "five_hour": {"used_percentage": 31, "resets_at": 1790712000},
    "seven_day": {"used_percentage": 12.5, "resets_at": "2026-10-03T08:00:00Z"}
  }
}`

var now = time.Unix(1790700000, 0)

// Recorded from agy 1.5.22's statusLine, private fields replaced.
const agyInput = `{
  "cwd": "/Users/someone/work",
  "session_id": "0db457f2-7048-4408-90ef-000000000000",
  "conversation_id": "0db457f2-7048-4408-90ef-000000000000",
  "transcript_path": "/Users/someone/.gemini/antigravity-cli/brain/x/transcript.jsonl",
  "model": {"id": "Gemini 4 Hydrogen (High)", "display_name": "Gemini 4 Hydrogen (High)", "effort": "high"},
  "workspace": {"current_dir": "/Users/someone/work", "project_dir": "/Users/someone/work"},
  "version": "1.5.22",
  "context_window": {"total_input_tokens": 15096, "total_output_tokens": 53, "context_window_size": 1048576,
    "used_percentage": 1.439666748046875, "remaining_percentage": 98.56033325195312,
    "current_usage": {"input_tokens": 10533, "output_tokens": 53, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0}},
  "product": "antigravity",
  "quota": {"gemini-weekly": {"remaining_fraction": 0.9047216, "reset_time": "2026-12-09T15:27:07Z", "reset_in_seconds": 594699}},
  "agent_state": "idle",
  "vcs": {"type": "git"},
  "cycle_mode": "auto",
  "plan_tier": "Antigravity Starter Quota",
  "email": "someone@example.com",
  "terminal_width": 104
}`

func TestAgyStatusLine(t *testing.T) {
	dir := t.TempDir()
	in, err := Parse(strings.NewReader(agyInput))
	if err != nil {
		t.Fatal(err)
	}
	if err := Record(dir, in, "agy", "%8", now); err != nil {
		t.Fatal(err)
	}
	sessions, limits := Load(dir)
	s, ok := sessions["0db457f2-7048-4408-90ef-000000000000"]
	if !ok || s.Pane != "%8" || s.Model != "Gemini 4 Hydrogen (High)" || s.InputTokens != 15096 || s.ContextUsed == nil || *s.ContextUsed < 1.4 {
		t.Fatalf("session = %+v", s)
	}
	if len(limits) != 1 || limits[0].Agent != "agy" || len(limits[0].Windows) != 1 {
		t.Fatalf("limits = %+v", limits)
	}
	w := limits[0].Windows[0]
	if w.Label != "7d" || w.UsedPercentage < 9.5 || w.UsedPercentage > 9.6 || w.ResetsAt.UTC().Format(time.RFC3339) != "2026-12-09T15:27:07Z" {
		t.Errorf("window = %+v", w)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, leak := range []string{"someone", "/Users", "transcript", "Starter"} {
			if strings.Contains(string(b), leak) {
				t.Errorf("%s keeps %q: %s", filepath.Base(f), leak, b)
			}
		}
	}
}

func TestQuotaLabels(t *testing.T) {
	half := 0.5
	got := quotaWindows(map[string]Bucket{
		"gemini-weekly": {RemainingFraction: &half},
		"3p-weekly":     {RemainingFraction: &half},
		"gemini-5h":     {RemainingFraction: &half},
		"3p-5h":         {RemainingFraction: &half},
		"off":           {},
	})
	var labels []string
	for _, w := range got {
		labels = append(labels, w.Label)
	}
	if strings.Join(labels, ",") != "3p 5h,3p 7d,gemini 5h,gemini 7d" {
		t.Errorf("labels = %v", labels)
	}
}

func TestRecordAndLoad(t *testing.T) {
	dir := t.TempDir()
	in, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if err := Record(dir, in, "claude", "%7", now); err != nil {
		t.Fatal(err)
	}
	sessions, limits := Load(dir)
	s, ok := sessions["abc-123"]
	if !ok || s.Pane != "%7" || s.Model != "Opus 5.5" || s.CostUSD != 1.2345 || s.InputTokens != 120000 || *s.ContextUsed != 42.4 {
		t.Fatalf("session = %+v", s)
	}
	if len(limits) != 1 || limits[0].Agent != "claude" || len(limits[0].Windows) != 2 {
		t.Fatalf("limits = %+v", limits)
	}
	five, seven := limits[0].Windows[0], limits[0].Windows[1]
	if five.Label != "5h" || five.UsedPercentage != 31 || five.ResetsAt.Unix() != 1790712000 || seven.Label != "7d" {
		t.Fatalf("windows = %+v", limits[0].Windows)
	}
	if got := seven.ResetsAt.UTC().Format(time.RFC3339); got != "2026-10-03T08:00:00Z" {
		t.Errorf("seven-day reset = %s", got)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "abc-123.json"))
	for _, leak := range []string{"transcript", "/Users", "someone"} {
		if strings.Contains(string(b), leak) {
			t.Errorf("usage file keeps %q: %s", leak, b)
		}
	}
}

func TestResetTimeInMilliseconds(t *testing.T) {
	in, err := Parse(strings.NewReader(`{"rate_limits":{"five_hour":{"used_percentage":1,"resets_at":1790712000000}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := in.RateLimits.FiveHour.ResetsAt.Unix(); got != 1790712000 {
		t.Errorf("reset = %d", got)
	}
}

func TestInputWithoutLimitsKeepsTheLastKnown(t *testing.T) {
	dir := t.TempDir()
	full, _ := Parse(strings.NewReader(input))
	_ = Record(dir, full, "claude", "%7", now)
	bare, _ := Parse(strings.NewReader(`{"session_id":"other","model":{"display_name":"Sonnet 5.5"}}`))
	_ = Record(dir, bare, "claude", "", now.Add(time.Minute))
	sessions, limits := Load(dir)
	if len(sessions) != 2 || len(limits) != 1 || limits[0].Windows[0].UsedPercentage != 31 {
		t.Errorf("sessions %d, limits %+v", len(sessions), limits)
	}
}

func TestAnIdleSessionNeverRollsLimitsBack(t *testing.T) {
	dir := t.TempDir()
	five, seven := now.Add(time.Hour).Unix(), now.Add(72*time.Hour).Unix()
	limits := func(json string) []Window {
		t.Helper()
		in, err := Parse(strings.NewReader(json))
		if err != nil {
			t.Fatal(err)
		}
		if err := Record(dir, in, "claude", "", now); err != nil {
			t.Fatal(err)
		}
		_, l := Load(dir)
		return l[0].Windows
	}
	both := func(sid string, p5, p7 float64) string {
		return fmt.Sprintf(`{"session_id":%q,"rate_limits":{"five_hour":{"used_percentage":%v,"resets_at":%d},"seven_day":{"used_percentage":%v,"resets_at":%d}}}`,
			sid, p5, five, p7, seven)
	}
	limits(both("active", 60, 75))

	if w := limits(both("idle", 20, 50)); w[0].UsedPercentage != 60 || w[1].UsedPercentage != 75 {
		t.Errorf("an idle session's older numbers won: %+v", w)
	}
	w := limits(fmt.Sprintf(`{"session_id":"idle","rate_limits":{"seven_day":{"used_percentage":50,"resets_at":%d}}}`, seven))
	if len(w) != 2 || w[0].Label != "5h" || w[0].UsedPercentage != 60 {
		t.Errorf("a window missing from one session's report was dropped: %+v", w)
	}

	next := now.Add(6 * time.Hour).Unix()
	w = limits(fmt.Sprintf(`{"session_id":"active","rate_limits":{"five_hour":{"used_percentage":3,"resets_at":%d},"seven_day":{"used_percentage":76,"resets_at":%d}}}`, next, seven))
	if w[0].UsedPercentage != 3 || w[0].ResetsAt.Unix() != next || w[1].UsedPercentage != 76 {
		t.Errorf("a new window did not replace the old one: %+v", w)
	}
	if w := limits(both("idle", 20, 50)); w[0].UsedPercentage != 3 || w[0].ResetsAt.Unix() != next {
		t.Errorf("an idle session brought back a window that has reset: %+v", w)
	}
}

func TestExpiredWindowsAreDropped(t *testing.T) {
	dir := t.TempDir()
	in, _ := Parse(strings.NewReader(fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":90,"resets_at":%d}}}`, now.Add(time.Hour).Unix())))
	_ = Record(dir, in, "claude", "", now)
	in, _ = Parse(strings.NewReader(fmt.Sprintf(`{"rate_limits":{"seven_day":{"used_percentage":40,"resets_at":%d}}}`, now.Add(72*time.Hour).Unix())))
	_ = Record(dir, in, "claude", "", now.Add(2*time.Hour))
	if _, l := Load(dir); len(l[0].Windows) != 1 || l[0].Windows[0].Label != "7d" {
		t.Errorf("windows = %+v", l[0].Windows)
	}
}

func TestReportCarriesAnAgentsLimits(t *testing.T) {
	dir := t.TempDir()
	r := Report{Agent: "agy", Limits: []Window{{Label: "7d", UsedPercentage: 11, ResetsAt: ResetTime{Time: now.Add(time.Hour)}}}}
	if err := RecordReport(dir, r, "%3", now); err != nil {
		t.Fatal(err)
	}
	full, _ := Parse(strings.NewReader(input))
	_ = Record(dir, full, "claude", "%7", now)
	sessions, limits := Load(dir)
	if len(sessions) != 1 || len(limits) != 2 || limits[0].Agent != "agy" || limits[1].Agent != "claude" {
		t.Fatalf("sessions %v, limits %+v", sessions, limits)
	}
	if w := limits[0].Windows; len(w) != 1 || w[0].Label != "7d" || w[0].UsedPercentage != 11 {
		t.Errorf("agy windows = %+v", w)
	}
	if err := RecordReport(dir, Report{Agent: "../evil", Limits: r.Limits}, "", now); err == nil {
		t.Error("accepted an unsafe agent name")
	}
	if err := RecordReport(dir, Report{}, "", now); err == nil {
		t.Error("accepted an empty report")
	}
}

func TestLegacyLimitsAreClaudes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "limits.json"), []byte(`{"five_hour":{"used_percentage":40},"updated_at":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, limits := Load(dir)
	if len(limits) != 1 || limits[0].Agent != "claude" || limits[0].Windows[0].Label != "5h" || limits[0].Windows[0].UsedPercentage != 40 {
		t.Fatalf("limits = %+v", limits)
	}
	full, _ := Parse(strings.NewReader(input))
	_ = Record(dir, full, "claude", "%7", now)
	if _, err := os.Stat(filepath.Join(dir, "limits.json")); !os.IsNotExist(err) {
		t.Error("the legacy file outlived a new report")
	}
}

func TestRejectsUnsafeSessionID(t *testing.T) {
	dir := t.TempDir()
	in, _ := Parse(strings.NewReader(`{"session_id":"../../evil","model":{"display_name":"x"}}`))
	_ = Record(dir, in, "claude", "%7", now)
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 0 {
		t.Errorf("wrote %v", files)
	}
}

func TestLine(t *testing.T) {
	in, _ := Parse(strings.NewReader(input))
	if got := Line(in); got != "Opus 5.5 · ctx 42% · 5h 31% · 7d 12%" && got != "Opus 5.5 · ctx 42% · 5h 31% · 7d 13%" {
		t.Errorf("line = %q", got)
	}
}

func TestTokens(t *testing.T) {
	for n, want := range map[int64]string{950: "950", 12_345: "12.3k", 1_250_000: "1.2M"} {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %s, want %s", n, got, want)
		}
	}
}
