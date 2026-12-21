// Package usage keeps what agents report about their usage: per-session
// context and cost, and each agent's plan limits. Claude Code reports through
// its statusLine command, other agents through `ytta usage`.
//
// The statusLine input is documented, unlike the transcript files, whose
// format Claude Code calls internal. Claude runs the command on every status
// update, so the numbers stay fresh without ytta polling anything.
package usage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Input is what ytta reads from Claude Code's or Antigravity CLI's statusLine JSON.
type Input struct {
	SessionID string `json:"session_id"`
	Model     struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Cost struct {
		TotalCostUSD float64 `json:"total_cost_usd"`
	} `json:"cost"`
	ContextWindow struct {
		TotalInputTokens  int64    `json:"total_input_tokens"`
		TotalOutputTokens int64    `json:"total_output_tokens"`
		UsedPercentage    *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits struct {
		FiveHour *Window `json:"five_hour"`
		SevenDay *Window `json:"seven_day"`
	} `json:"rate_limits"`
	Quota map[string]Bucket `json:"quota"`
}

// Bucket is one of Antigravity CLI's quota buckets.
type Bucket struct {
	RemainingFraction *float64  `json:"remaining_fraction"`
	ResetTime         ResetTime `json:"reset_time"`
}

var period = map[string]string{"hourly": "1h", "daily": "1d", "weekly": "7d", "monthly": "30d"}

// quotaWindows labels gemini-weekly as 7d, keeping the prefix only when two buckets share a period.
func quotaWindows(quota map[string]Bucket) []Window {
	names := make([]string, 0, len(quota))
	for name, b := range quota {
		if b.RemainingFraction != nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	split := func(name string) (prefix, label string) {
		i := strings.LastIndexAny(name, "-_")
		if i < 0 {
			return "", name
		}
		if p, ok := period[name[i+1:]]; ok {
			return name[:i], p
		}
		return "", name
	}
	seen := map[string]int{}
	for _, n := range names {
		_, l := split(n)
		seen[l]++
	}
	out := make([]Window, 0, len(names))
	for _, n := range names {
		prefix, label := split(n)
		if seen[label] > 1 && prefix != "" {
			label = prefix + " " + label
		}
		used := (1 - *quota[n].RemainingFraction) * 100
		used = min(max(used, 0), 100)
		out = append(out, Window{Label: label, UsedPercentage: used, ResetsAt: quota[n].ResetTime})
	}
	return out
}

// Window is one rate-limit window of an agent's plan. Label is what the views
// call it, such as 5h or 7d.
type Window struct {
	Label          string    `json:"label,omitempty"`
	UsedPercentage float64   `json:"used_percentage"`
	ResetsAt       ResetTime `json:"resets_at"`
}

// ResetTime accepts unix seconds, unix milliseconds, or an RFC 3339 string:
// the field's encoding is not spelled out, so ytta reads all of them.
type ResetTime struct{ time.Time }

// UnmarshalJSON implements json.Unmarshaler.
func (r *ResetTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n > 1e12 {
			n /= 1000
		}
		r.Time = time.Unix(int64(n), 0)
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return fmt.Errorf("resets_at: %w", err)
	}
	r.Time = t
	return nil
}

// MarshalJSON implements json.Marshaler.
func (r ResetTime) MarshalJSON() ([]byte, error) {
	if r.IsZero() {
		return []byte("null"), nil
	}
	return []byte(strconv.FormatInt(r.Unix(), 10)), nil
}

// Session is what ytta keeps per Claude session.
type Session struct {
	// Pane is the tmux pane Claude runs in, for sessions ytta has no
	// hook record for yet (agents discovered from their screen).
	Pane          string   `json:"pane,omitempty"`
	Model         string   `json:"model"`
	CostUSD       float64  `json:"cost_usd"`
	InputTokens   int64    `json:"input_tokens"`
	OutputTokens  int64    `json:"output_tokens"`
	ContextUsed   *float64 `json:"context_used,omitempty"`
	UpdatedAtUnix int64    `json:"updated_at"`
}

// Limits is one agent's plan usage, shared by every session of its account.
type Limits struct {
	Agent         string   `json:"agent"`
	Windows       []Window `json:"windows"`
	UpdatedAtUnix int64    `json:"updated_at"`
}

// legacyLimits is the single limits.json Claude's statusLine wrote before
// every agent had its own file.
type legacyLimits struct {
	FiveHour      *Window `json:"five_hour"`
	SevenDay      *Window `json:"seven_day"`
	UpdatedAtUnix int64   `json:"updated_at"`
}

func (l legacyLimits) limits() Limits {
	out := Limits{Agent: "claude", UpdatedAtUnix: l.UpdatedAtUnix}
	for _, w := range []struct {
		label string
		w     *Window
	}{{"5h", l.FiveHour}, {"7d", l.SevenDay}} {
		if w.w != nil {
			win := *w.w
			win.Label = w.label
			out.Windows = append(out.Windows, win)
		}
	}
	return out
}

const limitsPrefix = "limits-"

func writeLimits(dir string, l Limits) error {
	if !validID.MatchString(l.Agent) {
		return fmt.Errorf("invalid agent %q", l.Agent)
	}
	return writeJSON(filepath.Join(dir, limitsPrefix+l.Agent+".json"), l)
}

// Parse reads one statusLine input.
func Parse(r io.Reader) (Input, error) {
	var in Input
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return Input{}, fmt.Errorf("decode statusLine input: %w", err)
	}
	return in, nil
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Record saves the session's usage and agent's plan limits.
func Record(dir string, in Input, agent, pane string, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if validID.MatchString(in.SessionID) {
		s := Session{
			Pane:          pane,
			Model:         in.Model.DisplayName,
			CostUSD:       in.Cost.TotalCostUSD,
			InputTokens:   in.ContextWindow.TotalInputTokens,
			OutputTokens:  in.ContextWindow.TotalOutputTokens,
			ContextUsed:   in.ContextWindow.UsedPercentage,
			UpdatedAtUnix: now.Unix(),
		}
		if s.Model == "" {
			s.Model = in.Model.ID
		}
		if err := writeJSON(filepath.Join(dir, in.SessionID+".json"), s); err != nil {
			return err
		}
	}
	l := legacyLimits{FiveHour: in.RateLimits.FiveHour, SevenDay: in.RateLimits.SevenDay, UpdatedAtUnix: now.Unix()}.limits()
	l.Agent = agent
	l.Windows = append(l.Windows, quotaWindows(in.Quota)...)
	if len(l.Windows) == 0 {
		return nil
	}
	if b, err := os.ReadFile(filepath.Join(dir, limitsPrefix+agent+".json")); err == nil {
		var prev Limits
		if json.Unmarshal(b, &prev) == nil {
			l.Windows = merge(prev.Windows, l.Windows, now)
		}
	}
	if err := writeLimits(dir, l); err != nil {
		return err
	}
	if agent == "claude" {
		_ = os.Remove(filepath.Join(dir, "limits.json"))
	}
	return nil
}

// sameWindow absorbs the rounding of reset times between two reports of one window.
const sameWindow = 5 * time.Minute

// merge combines the stored windows with a report from one of the account's
// sessions. Every session redraws its status line with the numbers of its
// own last response, so an idle one reports an older, lower view of the same
// window: within a window the higher percentage wins, a window that resets
// later replaces one that resets sooner, and a window the report leaves out
// is kept until it resets.
func merge(prev, next []Window, now time.Time) []Window {
	out := make([]Window, 0, len(prev)+len(next))
	seen := map[string]bool{}
	for _, n := range next {
		seen[n.Label] = true
		for _, p := range prev {
			if p.Label != n.Label || p.ResetsAt.IsZero() || n.ResetsAt.IsZero() || !p.ResetsAt.After(now) {
				continue
			}
			switch gap := n.ResetsAt.Sub(p.ResetsAt.Time); {
			case gap < -sameWindow:
				n = p
			case gap <= sameWindow:
				n.UsedPercentage = max(n.UsedPercentage, p.UsedPercentage)
			}
		}
		out = append(out, n)
	}
	for i, p := range prev {
		if seen[p.Label] || p.ResetsAt.IsZero() || !p.ResetsAt.After(now) {
			continue
		}
		at := min(i, len(out))
		out = append(out[:at], append([]Window{p}, out[at:]...)...)
	}
	return out
}

// Report is what an agent other than Claude Code tells ytta: a session's
// usage, its plan's limits, or both, without Claude's statusLine around them.
// Limits need Agent, the name the agent's hooks pass to `ytta hook --agent`.
type Report struct {
	SessionID string   `json:"session_id"`
	Agent     string   `json:"agent,omitempty"`
	Limits    []Window `json:"limits,omitempty"`
	Session
}

// RecordReport saves a report from the agent running in pane.
func RecordReport(dir string, r Report, pane string, now time.Time) error {
	if r.SessionID == "" && len(r.Limits) == 0 {
		return fmt.Errorf("a report needs a session_id or limits")
	}
	if r.SessionID != "" && !validID.MatchString(r.SessionID) {
		return fmt.Errorf("invalid session id %q", r.SessionID)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if len(r.Limits) > 0 {
		if err := writeLimits(dir, Limits{Agent: r.Agent, Windows: r.Limits, UpdatedAtUnix: now.Unix()}); err != nil {
			return err
		}
	}
	if r.SessionID == "" {
		return nil
	}
	r.Pane, r.UpdatedAtUnix = pane, now.Unix()
	return writeJSON(filepath.Join(dir, r.SessionID+".json"), r.Session)
}

// Load reads every session's usage and each agent's latest limits, sorted by
// agent.
func Load(dir string) (map[string]Session, []Limits) {
	sessions := map[string]Session{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	byAgent := map[string]Limits{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		switch {
		case name == "limits":
			var l legacyLimits
			if json.Unmarshal(b, &l) == nil {
				if _, ok := byAgent["claude"]; !ok {
					byAgent["claude"] = l.limits()
				}
			}
		case strings.HasPrefix(name, limitsPrefix):
			var l Limits
			if json.Unmarshal(b, &l) == nil && l.Agent == strings.TrimPrefix(name, limitsPrefix) && len(l.Windows) > 0 {
				byAgent[l.Agent] = l
			}
		default:
			var s Session
			if json.Unmarshal(b, &s) == nil {
				sessions[name] = s
			}
		}
	}
	limits := make([]Limits, 0, len(byAgent))
	for _, l := range byAgent {
		limits = append(limits, l)
	}
	sort.Slice(limits, func(i, j int) bool { return limits[i].Agent < limits[j].Agent })
	return sessions, limits
}

// Prune deletes session usage untouched for longer than maxAge. Limits stay:
// they belong to the account, not to a session.
func Prune(dir string, maxAge time.Duration) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	cutoff := time.Now().Add(-maxAge)
	for _, f := range files {
		if name := filepath.Base(f); name == "limits.json" || strings.HasPrefix(name, limitsPrefix) {
			continue
		}
		if fi, err := os.Stat(f); err == nil && fi.ModTime().Before(cutoff) {
			_ = os.Remove(f)
		}
	}
}

// DefaultDir sits next to the session records.
func DefaultDir(stateDir string) string { return filepath.Join(filepath.Dir(stateDir), "usage") }

// writeJSON replaces a file atomically: views read these while Claude writes.
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".usage-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Line is the status line Claude shows under its prompt.
func Line(in Input) string {
	parts := []string{}
	if m := in.Model.DisplayName; m != "" {
		parts = append(parts, m)
	}
	if p := in.ContextWindow.UsedPercentage; p != nil {
		parts = append(parts, fmt.Sprintf("ctx %.0f%%", *p))
	}
	if w := in.RateLimits.FiveHour; w != nil {
		parts = append(parts, fmt.Sprintf("5h %.0f%%", w.UsedPercentage))
	}
	if w := in.RateLimits.SevenDay; w != nil {
		parts = append(parts, fmt.Sprintf("7d %.0f%%", w.UsedPercentage))
	}
	return strings.Join(parts, " · ")
}

// Tokens formats a token count compactly: 950, 12.3k, 1.2M.
func Tokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return strconv.FormatInt(n, 10)
}
