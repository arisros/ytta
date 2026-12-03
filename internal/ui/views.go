package ui

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strings"
	"time"

	"github.com/arisros/ytta/internal/machine"
	"github.com/arisros/ytta/internal/usage"
)

const (
	dim     = "\x1b[90m"
	bold    = "\x1b[1m"
	reverse = "\x1b[7m"
	// here marks the pane the user is in: a bar and a quiet background.
	hereBar = "\x1b[1;36m▌\x1b[0m"
	hereBg  = "\x1b[48;5;236m"
)

// marker is the left gutter of a row: a bar for the pane the user is in.
func (l *List) marker(r Row) string {
	if l.Current != "" && r.ID == l.Current {
		return hereBar
	}
	return " "
}

// List is a cursor over rows with an optional text filter.
type List struct {
	All       []Row
	Cursor    int
	Filter    string
	Filtering bool
	// Confirming is set after "x" or "i": the next key decides whether the
	// agent under the cursor is killed or interrupted.
	Confirming bool
	pending    Outcome
	// Composing is set after "p": keys go to Draft until enter sends it to
	// the agent under the cursor, or esc drops it.
	Composing bool
	Draft     string
	// Renaming is set after "r": keys go to Draft until enter names the
	// agent under the cursor, an empty name giving it back its own title.
	Renaming bool
	// Reply is what a Send, Answer or Rename outcome asks the caller to deliver.
	Reply string
	// Note is a one-line result of the last action, shown until the next key.
	Note string
	// Timeline is the recent state changes of the previewed agent.
	Timeline []string
	// Attention, toggled with "a", keeps only the agents that need the
	// user: waiting or done.
	Attention bool
	// PreviewOf is the pane whose screen Preview holds; the popup shows it
	// under the list while that pane is the one under the cursor.
	PreviewOf string
	Preview   []string
	// Current is the pane the user is in, marked apart from the cursor.
	Current string
	// Top is the first row the sidebar shows; it only moves to keep the
	// cursor (or, unfocused, the current pane) in view, so redraws never jump.
	Top int
	// scrolled is set by the wheel, which usually reaches an unfocused
	// sidebar: the view then stays where the user put it until keys or a
	// pane switch take over again.
	scrolled    bool
	lastCurrent string
	// hit maps a screen line of the last frame to the visible row drawn on
	// it, which is what a click lands on.
	hit map[int]int
	// Limits are the plan limits the agents have reported, one per agent.
	Limits []usage.Limits
	// Now is the clock the views render ages and resets against.
	Now time.Time
	// Editors are the choices of an open editor picker; Picking is the one under the cursor.
	Editors []string
	Picking int
}

// PickEditor opens the editor picker on choices, with the cursor on current.
func (l *List) PickEditor(choices []string, current string) {
	l.Editors, l.Picking = choices, 0
	for i, c := range choices {
		if c == current {
			l.Picking = i
		}
	}
}

func (l *List) picking() bool { return len(l.Editors) > 0 && l.Picking >= 0 }

// Visible is All narrowed by the filter and the attention toggle.
func (l *List) Visible() []Row { return Filter(l.All, l.Filter, l.Attention) }

// Selected is the row under the cursor.
func (l *List) Selected() (Row, bool) {
	v := l.Visible()
	if len(v) == 0 {
		return Row{}, false
	}
	return v[l.clamp(len(v))], true
}

func (l *List) clamp(n int) int {
	if l.Cursor >= n {
		l.Cursor = n - 1
	}
	if l.Cursor < 0 {
		l.Cursor = 0
	}
	return l.Cursor
}

// Keep moves the cursor back onto pane after a refresh reorders rows.
func (l *List) Keep(pane string) {
	for i, r := range l.Visible() {
		if r.ID == pane {
			l.Cursor = i
			return
		}
	}
}

// Outcome of a keypress.
type Outcome int

// Outcomes.
const (
	Stay Outcome = iota
	Jump
	Quit
	Kill
	// Seen marks a done agent as looked at, without jumping to it.
	Seen
	// Interrupt stops the agent's turn, as Esc in its pane would.
	Interrupt
	// Send delivers List.Reply to the agent as a prompt.
	Send
	// Answer presses the one key in List.Reply in the agent's dialog.
	Answer
	// Copy puts the agent's recent output in the tmux paste buffer.
	Copy
	// Rename labels the agent List.Reply; empty removes the label.
	Rename
	// Editors asks the caller for the editor choices, to open the picker with PickEditor.
	Editors
	// Editor saves List.Reply as the editor for editor follow.
	Editor
)

// SetPreview stores pane's screen for the popup to show, without the blank
// lines a screen usually ends in.
func (l *List) SetPreview(pane, screen string) {
	l.PreviewOf = pane
	l.Preview = strings.Split(strings.TrimRight(screen, "\n \t"), "\n")
}

// previewing reports whether the row under the cursor is the one on show: a
// dialog is only answered while the user can read it.
func (l *List) previewing() bool {
	r, ok := l.Selected()
	return ok && l.PreviewOf != "" && r.ID == l.PreviewOf
}

// Handle applies a key: vim motions and arrows, "/" to filter, enter or a
// click to jump, and the actions on the agent under the cursor.
func (l *List) Handle(k Key) Outcome {
	switch k.Name {
	case "wheelup", "wheeldown":
		d := 1
		if k.Name == "wheelup" {
			d = -1
		}
		l.Cursor += d
		l.Top += d
		l.scrolled = true
		l.clamp(len(l.Visible()))
		return Stay
	case "click":
		i, ok := l.hit[k.Y]
		if !ok || l.Confirming || l.Composing || l.Renaming || l.Filtering || l.picking() {
			return Stay
		}
		l.Cursor, l.scrolled, l.Note = i, false, ""
		return Jump
	}
	l.scrolled = false
	l.Note = ""
	if l.Confirming {
		l.Confirming = false
		if k.Rune == 'y' || k.Rune == 'Y' {
			return l.pending
		}
		return Stay
	}
	if l.picking() {
		switch {
		case k.Name == "left" || k.Rune == 'h' || k.Name == "shift-tab":
			l.Picking = (l.Picking + len(l.Editors) - 1) % len(l.Editors)
		case k.Name == "right" || k.Rune == 'l' || k.Name == "tab":
			l.Picking = (l.Picking + 1) % len(l.Editors)
		case k.Name == "enter":
			l.Reply, l.Editors = l.Editors[l.Picking], nil
			return Editor
		case k.Name == "esc" || k.Rune == 'q':
			l.Editors = nil
		case k.Name == "ctrl-c":
			return Quit
		}
		return Stay
	}
	if l.Composing || l.Renaming {
		switch {
		case k.Name == "enter":
			renaming := l.Renaming
			l.Composing, l.Renaming = false, false
			l.Reply, l.Draft = l.Draft, ""
			if renaming {
				return Rename
			}
			if l.Reply != "" {
				return Send
			}
		case k.Name == "esc":
			l.Composing, l.Renaming, l.Draft = false, false, ""
		case k.Name == "backspace":
			if r := []rune(l.Draft); len(r) > 0 {
				l.Draft = string(r[:len(r)-1])
			}
		case k.Name == "ctrl-c":
			return Quit
		case k.Rune != 0:
			l.Draft += string(k.Rune)
		}
		return Stay
	}
	if l.Filtering {
		switch {
		case k.Name == "enter" || k.Name == "down" || k.Name == "up":
			l.Filtering = false
			if k.Name == "enter" {
				return Jump
			}
		case k.Name == "esc":
			l.Filtering, l.Filter = false, ""
		case k.Name == "backspace":
			if r := []rune(l.Filter); len(r) > 0 {
				l.Filter = string(r[:len(r)-1])
			}
		case k.Name == "ctrl-c":
			return Quit
		case k.Rune != 0:
			l.Filter += string(k.Rune)
			l.Cursor = 0
		}
		return Stay
	}
	switch {
	case k.Name == "down" || k.Rune == 'j':
		l.Cursor++
	case k.Name == "up" || k.Rune == 'k':
		l.Cursor--
	case k.Rune == 'g':
		l.Cursor = 0
	case k.Rune == 'G':
		l.Cursor = len(l.Visible()) - 1
	case k.Name == "enter" || k.Name == "right" || k.Rune == 'l':
		return Jump
	case k.Rune == '/':
		l.Filtering = true
	case k.Rune == 'a':
		l.Attention = !l.Attention
		l.Cursor = 0
	case k.Rune == 'x':
		if _, ok := l.Selected(); ok {
			l.Confirming, l.pending = true, Kill
		}
	case k.Rune == 'i':
		if r, ok := l.Selected(); ok && (r.State == machine.Running || r.State == machine.Waiting) {
			l.Confirming, l.pending = true, Interrupt
		}
	case k.Rune == 's':
		if r, ok := l.Selected(); ok && r.State == machine.Done {
			return Seen
		}
	case k.Rune == 'p':
		if _, ok := l.Selected(); ok {
			l.Composing = true
		}
	case k.Rune == 'r':
		if r, ok := l.Selected(); ok {
			l.Renaming, l.Draft = true, r.Label
		}
	case k.Rune == 'y':
		if _, ok := l.Selected(); ok {
			return Copy
		}
	case k.Rune == 'e' || k.Rune == 'E':
		return Editors
	case k.Rune >= '1' && k.Rune <= '9':
		if r, ok := l.Selected(); ok && r.State == machine.Waiting && l.previewing() {
			l.Reply = string(k.Rune)
			return Answer
		}
	case k.Name == "esc" || k.Rune == 'q' || k.Name == "ctrl-c":
		return Quit
	}
	l.clamp(len(l.Visible()))
	return Stay
}

// Popup renders the all-sessions list.
func Popup(l *List, w, h int) []string {
	rows := l.Visible()
	const faint = "\x1b[38;5;245m"
	lines := []string{panel(headBg, " "+chip+"  "+faint+"agents"+reset+"   "+Summary(Counts(l.All), true), w)}
	if plan := Plan(LimitsFor(l.All, l.Limits), l.now(), true); plan != "" {
		lines = append(lines, panel(limitsBg, "        "+faint+"limits"+reset+"   "+plan, w))
	}
	lines = append(lines, shade("▀", w))
	// " ◆ " + state + age + target + name + ctx + tokens + cost + folder,
	// one space between columns.
	// The last column is the folder, and grows to hold a branch once any
	// agent works in a repository.
	whereW := 14
	for _, r := range rows {
		if r.Branch != "" {
			whereW = 26
			break
		}
	}
	nameW := w - 3 - (labelW + 1) - (4 + 1) - (20 + 1) - 1 - (10 + 1) - (7 + 1) - (7 + 1) - whereW
	if nameW < 8 {
		nameW = 8
	}
	// The list keeps the lines its rows need, and at least half; the screen
	// of the agent under the cursor gets the rest.
	body, shown := h-len(lines)-1, 0
	if l.PreviewOf != "" && body >= 12 {
		need := len(rows)
		if need < 1 {
			need = 1
		}
		if shown = body - need; shown < body/2 {
			shown = body / 2
		}
		body -= shown
	}
	start := 0
	if cur := l.clamp(len(rows)); cur >= body {
		start = cur - body + 1
	}
	l.hit = map[int]int{}
	for i := start; i < len(rows) && i < start+body; i++ {
		l.hit[len(lines)] = i
		r := rows[i]
		st := StyleOf(r.State)
		name := r.Heading(i == l.Cursor)
		if tags := r.Tags(); tags != "" {
			name = dim + tags + reset + name
		}
		line := fmt.Sprintf("%s%s%s%s %s %s %s %s %s %s",
			l.marker(r), st.Color, st.Glyph, reset,
			stateLabel(r), Fit(Age(r.Age), 4), Fit(r.Target(), 20), Fit(name, nameW),
			UsageCols(r),
			dim+Fit(r.Where(), whereW)+reset)
		switch {
		case i == l.Cursor:
			line = reverse + stripReset(line)
		case r.ID == l.Current:
			line = hereBar + hereBg + strings.ReplaceAll(strings.TrimPrefix(line, hereBar), reset, reset+hereBg)
		}
		lines = append(lines, Fit(line, w))
	}
	if len(rows) == 0 {
		lines = append(lines, dim+" no agents"+reset)
	}
	for len(lines) < h-1-shown {
		lines = append(lines, "")
	}
	if shown > 0 {
		lines = append(lines, previewLines(l, w, shown)...)
	}
	lines = append(lines, panel(footerBg, footer(l, w, "enter jump · / filter · a attention · p send · 1-9 answer · i interrupt · s seen · y copy · r rename · x kill · e editor · q close"), w))
	return lines
}

// previewLines is the bottom of the selected agent's screen under a rule
// that names it, exactly n lines.
func previewLines(l *List, w, n int) []string {
	title := ""
	var screen []string
	if r, ok := l.Selected(); ok && l.previewing() {
		title, screen = " "+r.Name+" ", l.Preview
		if r.State == machine.Waiting && r.Reason != "" {
			title += "· " + r.Reason + " "
		}
		if r.Started > 0 {
			title += "· session " + Age(l.now().Sub(time.Unix(r.Started, 0))) + " "
		}
	}
	out := []string{panel(headBg, bold+title+reset, w)}
	// The last few state changes sit above the screen, when there is room
	// for both.
	if l.previewing() && n >= 12 {
		recent := l.Timeline
		if len(recent) > 4 {
			recent = recent[len(recent)-4:]
		}
		for _, line := range recent {
			out = append(out, dim+Fit(" "+line, w)+reset)
		}
		if len(recent) > 0 {
			out = append(out, dim+" "+strings.Repeat("┄", w-1)+reset)
		}
	}
	if room := n - len(out); len(screen) > room {
		screen = screen[len(screen)-room:]
	}
	for _, line := range screen {
		out = append(out, Fit(" \x1b[38;5;239m▎"+reset+" "+strings.ReplaceAll(line, "\t", " ")+reset, w)+reset)
	}
	for len(out) < n {
		out = append(out, "")
	}
	return out
}

// logoMinHeight and logoMinWidth fit the full mark; below them one glyph stands for it.
const (
	logoMinHeight = 18
	logoMinWidth  = 24
)

// logo is ytta's mark (docs/img/logo-dark.svg) beside the session and its state counts.
func logo(session string, rows []Row, w, h int) []string {
	const ink, faint = "\x1b[38;5;252m", "\x1b[38;5;245m"
	// Foreground only: the list's waiting style paints a red background.
	glyph := map[string]string{machine.Waiting: "203", machine.Running: "120", machine.Done: "75", machine.Idle: "245"}
	in := func(state string) string { return "\x1b[38;5;" + glyph[state] + "m" + StyleOf(state).Glyph + ink }
	c := Counts(rows)
	var counts []string
	for _, s := range []string{machine.Waiting, machine.Done, machine.Running, machine.Idle} {
		if c[s] > 0 {
			counts = append(counts, fmt.Sprintf("%s %d", in(s), c[s]))
		}
	}
	status := faint + "no agents" + ink
	if len(counts) > 0 {
		status = strings.Join(counts, "  ")
	}
	top := func(s string) string { return panel(headBg, ink+" "+s, w) }
	sub := func(s string) string { return panel(limitsBg, ink+" "+s, w) }
	name := chip + headBg + faint + " " + session + ink
	if w >= logoMinWidth && h >= logoMinHeight {
		return []string{
			top(in(machine.Waiting) + " " + in(machine.Running) + "  " + name),
			sub(in(machine.Done) + " " + in(machine.Idle) + "   " + status),
		}
	}
	// One of the four, the same for a session on every redraw.
	states := []string{machine.Waiting, machine.Running, machine.Done, machine.Idle}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(session))
	mark := in(states[hash.Sum32()%4])
	if h < logoMinHeight {
		return []string{top(mark + "  " + name)}
	}
	return []string{top(mark + "  " + name), sub("    " + status)}
}

// Sidebar renders one session's agents in a narrow column, plus a summary of
// the other sessions.
func Sidebar(l *List, others []Row, session string, focused bool, w, h int) []string {
	lines := append(logo(session, l.All, w, h), shade("▀", w))
	rows := l.Visible()
	cur := l.clamp(len(rows))
	plan := PlanLines(LimitsFor(l.All, l.Limits), l.now(), w-1)
	body := h - len(lines) - 3 - len(plan) // header above; plan, other sessions and help below
	first, last := l.window(rows, cur, focused, body)
	if first > 0 {
		lines = append(lines, dim+Fit(fmt.Sprintf("  ↑ %d more", first), w)+reset)
	}
	l.hit = map[int]int{}
	for i := first; i < last; i++ {
		l.hit[len(lines)], l.hit[len(lines)+1] = i, i
		r := rows[i]
		st := StyleOf(r.State)
		label := r.Heading(false)
		head := l.marker(r) + st.Color + st.Glyph + reset + " " + Fit(label, w-3)
		where := filepath.Base(r.Path)
		if r.Branch != "" {
			where = r.Branch
		}
		detail := r.Window + "." + r.Index + " · " + Age(r.Age) + " · " + where
		if r.Usage != nil && r.Usage.ContextUsed != nil {
			detail = r.Window + "." + r.Index + " · " + Bar(*r.Usage.ContextUsed, 5) + dim +
				fmt.Sprintf(" %.0f%%", *r.Usage.ContextUsed) + " · " + Age(r.Age)
		}
		if r.State == machine.Waiting && r.Reason != "" {
			detail = r.Window + "." + r.Index + " · " + r.Reason + " · " + Age(r.Age)
		}
		sub := l.marker(r) + dim + "  " + Fit(detail, w-3) + reset
		switch {
		case focused && i == cur:
			head = reverse + " " + st.Glyph + " " + Fit(r.Heading(true), w-3)
		case r.ID == l.Current:
			head = hereBar + hereBg + st.Color + st.Glyph + reset + hereBg + " " + bold + Fit(label, w-3) + reset
			sub = hereBar + hereBg + dim + "  " + strings.ReplaceAll(Fit(detail, w-3), reset, reset+hereBg+dim) + reset
		}
		lines = append(lines, head, sub)
	}
	if last < len(rows) {
		lines = append(lines, dim+Fit(fmt.Sprintf("  ↓ %d more", len(rows)-last), w)+reset)
	}
	if len(rows) == 0 {
		lines = append(lines, dim+" no agents here"+reset)
	}
	for len(lines) < h-3-len(plan) {
		lines = append(lines, "")
	}
	lines = append(lines, shade("▄", w))
	for _, p := range plan {
		lines = append(lines, panel(limitsBg, " "+Fit(p, w-1), w))
	}
	// Agents in the other tmux sessions, which this per-session list omits.
	other := "other sessions: " + Summary(Counts(others), true)
	if len(others) == 0 {
		other = "other sessions: none"
	}
	lines = append(lines, panel(othersBg, " "+Fit(other, w-1), w))
	help := "enter · p send · i · s · y · r · x · q"
	if !focused {
		help = "C-h to pick"
	}
	lines = append(lines, panel(footerBg, footer(l, w, help), w))
	return lines
}

// The header's and usage panel's layers, darker toward the sidebar's edges.
const (
	limitsBg = "\x1b[48;5;237m"
	othersBg = "\x1b[48;5;236m"
	headBg   = othersBg
	footerBg = "\x1b[48;5;235m"
	panelDim = "\x1b[38;5;245m"
	chip     = "\x1b[1;38;5;232;48;5;253m ytta " + reset
)

// shade is a half row of dark grey against a panel, its shadow toward the list.
func shade(block string, w int) string {
	return "\x1b[38;5;234m" + strings.Repeat(block, w) + reset
}

// panel paints a full width line on bg, with dim text lifted so it reads on grey.
func panel(bg, s string, w int) string {
	s = strings.ReplaceAll(Fit(s, w), dim, panelDim)
	return bg + strings.ReplaceAll(s, reset, reset+bg) + reset
}

func footer(l *List, w int, help string) string {
	if l.Confirming {
		if r, ok := l.Selected(); ok {
			verb := "kill "
			if l.pending == Interrupt {
				verb = "interrupt "
			}
			return "\x1b[1;31m" + " " + Fit(verb+r.Name+"? y/n", w-1) + reset
		}
	}
	if l.Composing {
		to := ""
		if r, ok := l.Selected(); ok {
			to = r.Name
		}
		return field("send", "to "+to, l.Draft+"▏", w)
	}
	if l.Renaming {
		return field("rename", "empty to reset", l.Draft+"▏", w)
	}
	if l.picking() {
		s := " " + key("editor") + " " + dim + "← → choose · enter save" + reset + "  "
		for i, e := range l.Editors {
			if i == l.Picking {
				s += "\x1b[1;38;5;232;48;5;253m " + e + " " + reset + " "
			} else {
				s += " " + e + "  "
			}
		}
		return Fit(s, w)
	}
	if l.Note != "" {
		return " " + Fit(l.Note, w-1)
	}
	if l.Filtering || l.Filter != "" {
		cursor := ""
		if l.Filtering {
			cursor = "▏"
		}
		return field("/", "", l.Filter+cursor, w)
	}
	lead := " "
	if l.Attention {
		lead = " \x1b[33mneeding you only\x1b[39m  "
		help = "a all · " + help
	}
	return Fit(lead+hints(help), w)
}

func key(k string) string {
	return "\x1b[1;30;41m " + k + " " + reset
}

func hints(help string) string {
	var out []string
	for item := range strings.SplitSeq(help, " · ") {
		k, what, _ := strings.Cut(item, " ")
		if what != "" {
			what = " " + dim + what + reset
		}
		out = append(out, key(k)+what)
	}
	return strings.Join(out, "  ")
}

func field(name, hint, text string, w int) string {
	s := " " + key(name) + " "
	if hint != "" {
		s += dim + hint + reset + " "
	}
	return Fit(s+"\x1b[48;5;239m"+Fit(" "+text, max(w-Width(s)-1, 1))+reset, w)
}

func stripReset(s string) string {
	s = strings.ReplaceAll(s, reset, "")
	for _, st := range Styles {
		s = strings.ReplaceAll(s, st.Color, "")
	}
	return strings.ReplaceAll(s, dim, "")
}

// labelW fits the longest reason a waiting agent shows, "permission".
const labelW = 10

// stateLabel is the state column; a waiting agent's label shouts, and names
// what it waits for when ytta knows.
func stateLabel(r Row) string {
	if r.State != machine.Waiting {
		return Fit(r.State, labelW)
	}
	label := r.State
	if cause, _ := r.Why(); cause != "" {
		label = cause
	}
	return "\x1b[1;31m" + Fit(label, labelW) + reset
}

// window picks the rows the sidebar shows (two lines each) in body lines,
// scrolling only as far as needed to keep the focus row in view.
func (l *List) window(rows []Row, cur int, focused bool, body int) (int, int) {
	if len(rows)*2 <= body {
		l.Top = 0
		return 0, len(rows)
	}
	fit := (body - 2) / 2 // leave room for the ↑ and ↓ lines
	if fit < 1 {
		fit = 1
	}
	if l.Current != l.lastCurrent {
		l.lastCurrent, l.scrolled = l.Current, false
	}
	focus := cur
	if l.scrolled {
		focus = -1
	}
	if !focused && !l.scrolled {
		focus = -1
		for i, r := range rows {
			if r.ID == l.Current {
				focus = i
			}
		}
	}
	if focus >= 0 {
		if focus < l.Top {
			l.Top = focus
		}
		if focus >= l.Top+fit {
			l.Top = focus - fit + 1
		}
	}
	if l.Top > len(rows)-fit {
		l.Top = len(rows) - fit
	}
	if l.Top < 0 {
		l.Top = 0
	}
	return l.Top, l.Top + fit
}

func (l *List) now() time.Time {
	if l.Now.IsZero() {
		return time.Now()
	}
	return l.Now
}
