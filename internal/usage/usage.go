// Package usage keeps what coding agents report through their statusLine
// command or `ytta usage`: per-session context and cost, and the plan's rate
// limits and model quota buckets.
//
// The statusLine input is documented, unlike transcript files, whose format is
// internal. Agents run the command on every status update, so the numbers stay
// fresh without ytta polling anything.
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

// Input is the part of Claude Code's or Antigravity CLI's statusLine JSON ytta reads.
type Input struct {
	SessionID      string `json:"session_id"`
	ConversationID string `json:"conversation_id"`
	Model          struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Cost struct {
		TotalCostUSD float64 `json:"total_cost_usd"`
		TotalUSD     float64 `json:"total_usd"`
	} `json:"cost"`
	ContextWindow struct {
		TotalInputTokens  int64    `json:"total_input_tokens"`
		TotalOutputTokens int64    `json:"total_output_tokens"`
		UsedPercentage    *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits RateLimits            `json:"rate_limits"`
	Quota      map[string]QuotaInput `json:"quota"`
}

// RateLimits holds fixed rolling rate-limit windows such as Claude Code's 5h and 7d.
type RateLimits struct {
	FiveHour *Window `json:"five_hour,omitempty"`
	SevenDay *Window `json:"seven_day,omitempty"`
}

// QuotaInput is one named quota bucket as reported by Antigravity CLI's
// statusLine (remaining_fraction, reset_time, reset_in_seconds) or by a custom
// `ytta usage` report (used_percentage, resets_at).
type QuotaInput struct {
	RemainingFraction *float64  `json:"remaining_fraction,omitempty"`
	UsedPercentage    *float64  `json:"used_percentage,omitempty"`
	ResetTime         ResetTime `json:"reset_time,omitempty"`
	ResetsAt          ResetTime `json:"resets_at,omitempty"`
	ResetInSeconds    *int64    `json:"reset_in_seconds,omitempty"`
	Disabled          bool      `json:"disabled,omitempty"`
}

// Window is one rate-limit or quota window of the plan.
type Window struct {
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

// Limits is the plan's usage, shared by every session of the account.
// FiveHour and SevenDay hold Claude Code's rate limits; Quotas holds named
// model/group quota buckets such as Antigravity CLI's quota map.
type Limits struct {
	FiveHour      *Window           `json:"five_hour,omitempty"`
	SevenDay      *Window           `json:"seven_day,omitempty"`
	Quotas        map[string]Window `json:"quotas,omitempty"`
	UpdatedAtUnix int64             `json:"updated_at"`
	QuotasAtUnix  int64             `json:"quotas_updated_at,omitempty"`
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

// Record saves the session's usage and, when present, the plan's limits and
// quota buckets. Updating rate_limits preserves existing quotas and vice versa.
func Record(dir string, in Input, pane string, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sid := in.SessionID
	if sid == "" {
		sid = in.ConversationID
	}
	if validID.MatchString(sid) {
		cost := in.Cost.TotalCostUSD
		if cost == 0 {
			cost = in.Cost.TotalUSD
		}
		s := Session{
			Pane:          pane,
			Model:         in.Model.DisplayName,
			CostUSD:       cost,
			InputTokens:   in.ContextWindow.TotalInputTokens,
			OutputTokens:  in.ContextWindow.TotalOutputTokens,
			ContextUsed:   in.ContextWindow.UsedPercentage,
			UpdatedAtUnix: now.Unix(),
		}
		if s.Model == "" {
			s.Model = in.Model.ID
		}
		if err := writeJSON(filepath.Join(dir, sid+".json"), s); err != nil {
			return err
		}
	}
	return recordLimits(dir, in.RateLimits, in.Quota, now)
}

func normalizeQuotas(raw map[string]QuotaInput, now time.Time) map[string]Window {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]Window, len(raw))
	for name, q := range raw {
		name = strings.TrimSpace(name)
		if name == "" || q.Disabled {
			continue
		}
		var used float64
		switch {
		case q.UsedPercentage != nil:
			used = *q.UsedPercentage
		case q.RemainingFraction != nil:
			used = (1 - *q.RemainingFraction) * 100
		default:
			continue
		}
		if used < 0 {
			used = 0
		}
		if used > 100 {
			used = 100
		}
		resets := q.ResetTime
		if resets.IsZero() {
			resets = q.ResetsAt
		}
		if resets.IsZero() && q.ResetInSeconds != nil && *q.ResetInSeconds > 0 {
			resets = ResetTime{Time: now.Add(time.Duration(*q.ResetInSeconds) * time.Second)}
		}
		out[name] = Window{UsedPercentage: used, ResetsAt: resets}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func recordLimits(dir string, rl RateLimits, rawQuotas map[string]QuotaInput, now time.Time) error {
	hasRL := rl.FiveHour != nil || rl.SevenDay != nil
	quotas := normalizeQuotas(rawQuotas, now)
	if !hasRL && len(quotas) == 0 {
		return nil
	}
	path := filepath.Join(dir, "limits.json")
	var l Limits
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	if hasRL {
		l.FiveHour = rl.FiveHour
		l.SevenDay = rl.SevenDay
		l.UpdatedAtUnix = now.Unix()
	}
	if len(quotas) > 0 {
		l.Quotas = quotas
		l.QuotasAtUnix = now.Unix()
	}
	return writeJSON(path, l)
}

// Report is what an agent other than Claude Code tells ytta about a
// session's usage and optional plan limits or quota buckets.
type Report struct {
	SessionID string `json:"session_id"`
	Session
	RateLimits RateLimits            `json:"rate_limits,omitempty"`
	Quota      map[string]QuotaInput `json:"quota,omitempty"`
}

// RecordReport saves a report from the agent running in pane. A report with no
// session_id is accepted when it carries rate_limits or quota buckets.
func RecordReport(dir string, r Report, pane string, now time.Time) error {
	hasLimits := r.RateLimits.FiveHour != nil || r.RateLimits.SevenDay != nil || len(r.Quota) > 0
	if r.SessionID != "" && !validID.MatchString(r.SessionID) {
		return fmt.Errorf("invalid session id %q", r.SessionID)
	}
	if r.SessionID == "" && !hasLimits {
		return fmt.Errorf("invalid session id %q", r.SessionID)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if r.SessionID != "" {
		r.Pane, r.UpdatedAtUnix = pane, now.Unix()
		if err := writeJSON(filepath.Join(dir, r.SessionID+".json"), r.Session); err != nil {
			return err
		}
	}
	return recordLimits(dir, r.RateLimits, r.Quota, now)
}

// Load reads every session's usage and the latest limits.
func Load(dir string) (map[string]Session, *Limits) {
	sessions := map[string]Session{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var limits *Limits
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		if name == "limits" {
			var l Limits
			if json.Unmarshal(b, &l) == nil {
				limits = &l
			}
			continue
		}
		var s Session
		if json.Unmarshal(b, &s) == nil {
			sessions[name] = s
		}
	}
	return sessions, limits
}

// Prune deletes session usage untouched for longer than maxAge.
func Prune(dir string, maxAge time.Duration) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	cutoff := time.Now().Add(-maxAge)
	for _, f := range files {
		if filepath.Base(f) == "limits.json" {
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

// Line is the status line shown under the agent's prompt.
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
	if quotas := normalizeQuotas(in.Quota, time.Now()); len(quotas) > 0 {
		names := make([]string, 0, len(quotas))
		for k := range quotas {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", k, quotas[k].UsedPercentage))
		}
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
