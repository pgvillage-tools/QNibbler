package main

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/querylib"
	"QNibbler/internal/status"
)

// The Report part of the query edit dialog: the status rule (the query's
// traffic light), the advice, from which PostgreSQL version the query works,
// and a broader query to look further. Queries are chosen by name; their
// internal numbers are never shown. The edit dialog shows a "Report
// settings…" button with a summary; the fields themselves are in a popup.

// The kinds of status rule the dialog offers.
const (
	modeNone    = "No status"
	modeAbove   = "A value is above"
	modeBelow   = "A value is below"
	modeEquals  = "A value is"
	modeRows    = "There are rows"
	modeMore    = "More rows than"
	modeCustom  = "Custom rule (kept as in the file)"
	anyVersion  = "Any version"
	noSeeChoice = "(none)"
)

var statusModes = []string{modeNone, modeAbove, modeBelow, modeEquals, modeRows, modeMore}

// ruleMode reads a rule into the dialog's terms: the kind, the column, and
// the warn and critical values as text. ok is false for a rule the dialog
// cannot show (it is then kept as it is).
func ruleMode(r *status.Rule) (mode, column, warn, crit string, ok bool) {
	if r.IsEmpty() {
		return modeNone, "", "", "", true
	}
	column = r.Column
	if column == "" && r.HasValueRule() {
		return modeCustom, "", "", "", false // an old rule by position: kept as it is
	}
	f := func(p *float64) string {
		if p == nil {
			return ""
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	s := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	count := 0
	for _, b := range []bool{r.WarnAbove != nil || r.CritAbove != nil, r.WarnBelow != nil || r.CritBelow != nil,
		r.WarnEquals != nil || r.CritEquals != nil, r.WarnIfRows || r.CritIfRows, r.WarnAboveRows != nil} {
		if b {
			count++
		}
	}
	switch {
	case count != 1:
		return modeCustom, column, "", "", false
	case r.WarnAbove != nil || r.CritAbove != nil:
		return modeAbove, column, f(r.WarnAbove), f(r.CritAbove), true
	case r.WarnBelow != nil || r.CritBelow != nil:
		return modeBelow, column, f(r.WarnBelow), f(r.CritBelow), true
	case r.WarnEquals != nil || r.CritEquals != nil:
		return modeEquals, column, s(r.WarnEquals), s(r.CritEquals), true
	case r.WarnIfRows && r.CritIfRows:
		return modeCustom, column, "", "", false
	case r.WarnIfRows:
		return modeRows, "", "warn", "", true
	case r.CritIfRows:
		return modeRows, "", "", "critical", true
	default:
		return modeMore, "", strconv.Itoa(*r.WarnAboveRows), "", true
	}
}

// buildRule makes a rule from the dialog's terms (nil for "No status").
// For "There are rows", warn or crit says which level a row gives.
func buildRule(mode, column, warn, crit, message string) (*status.Rule, error) {
	column, warn, crit, message = strings.TrimSpace(column), strings.TrimSpace(warn), strings.TrimSpace(crit), strings.TrimSpace(message)
	r := &status.Rule{Column: column, Message: message}
	number := func(what, v string) (*float64, error) {
		if v == "" {
			return nil, nil
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		if err != nil {
			return nil, fmt.Errorf("the %s value %q is not a number", what, v)
		}
		return &x, nil
	}
	text := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	var err error
	switch mode {
	case "", modeNone:
		return nil, nil
	case modeAbove, modeBelow, modeEquals:
		if column == "" {
			return nil, fmt.Errorf("pick the column the status looks at")
		}
		if warn == "" && crit == "" {
			return nil, fmt.Errorf("give a warning value, a critical value, or both")
		}
		switch mode {
		case modeAbove:
			if r.WarnAbove, err = number("warning", warn); err == nil {
				r.CritAbove, err = number("critical", crit)
			}
		case modeBelow:
			if r.WarnBelow, err = number("warning", warn); err == nil {
				r.CritBelow, err = number("critical", crit)
			}
		default:
			r.WarnEquals, r.CritEquals = text(warn), text(crit)
		}
	case modeRows:
		r.Column = ""
		if crit != "" {
			r.CritIfRows = true
		} else {
			r.WarnIfRows = true
		}
	case modeMore:
		r.Column = ""
		n, e := strconv.Atoi(warn)
		if e != nil || n < 0 {
			return nil, fmt.Errorf("give the number of rows above which it warns")
		}
		r.WarnAboveRows = &n
	default:
		return nil, fmt.Errorf("unknown kind of status %q", mode)
	}
	if err != nil {
		return nil, err
	}
	// both levels: the warning must come before the critical
	switch {
	case r.WarnAbove != nil && r.CritAbove != nil && *r.WarnAbove >= *r.CritAbove:
		return nil, fmt.Errorf("the warning (%s) must be lower than the critical value (%s) for %q", warn, crit, modeAbove)
	case r.WarnBelow != nil && r.CritBelow != nil && *r.WarnBelow <= *r.CritBelow:
		return nil, fmt.Errorf("the warning (%s) must be higher than the critical value (%s) for %q", warn, crit, modeBelow)
	}
	return r, nil
}

// versionChoices: "Any version", "PostgreSQL 12" … "PostgreSQL 18".
func versionChoices() []string {
	out := []string{anyVersion}
	for v := 12; v <= 18; v++ {
		out = append(out, "PostgreSQL "+strconv.Itoa(v))
	}
	return out
}

func versionChoice(num int) string {
	if num <= 0 {
		return anyVersion
	}
	return fmt.Sprintf("PostgreSQL %d", num/10000)
}

func versionNum(choice string) int {
	v, err := strconv.Atoi(strings.TrimPrefix(choice, "PostgreSQL "))
	if err != nil {
		return 0
	}
	return v * 10000
}

// statusFields are the Report rows of the edit dialog.
type statusFields struct {
	mode       *widget.Select
	column     *widget.SelectEntry
	warn, crit *widget.Entry
	rowsLevel  *widget.RadioGroup // for "There are rows": Warning or Critical
	message    *widget.Entry
	version    *widget.Select
	see        *widget.Select
	seeIDs     map[string]int
	custom     *status.Rule // a rule the dialog cannot show, kept unless changed
}

// newStatusFields fills the Report rows from a query; names are the SQL's
// columns (nil when not known yet). self is the query being edited (never its
// own "look further").
func (u *appUI) newStatusFields(init querylib.Node, names []string, self *querylib.Node) *statusFields {
	s := &statusFields{seeIDs: map[string]int{}}
	s.column = widget.NewSelectEntry(names)
	s.column.SetPlaceHolder("column")
	s.warn = widget.NewEntry()
	s.crit = widget.NewEntry()
	s.rowsLevel = widget.NewRadioGroup([]string{"Warning", "Critical"}, nil)
	s.rowsLevel.Horizontal = true
	s.message = widget.NewMultiLineEntry() // a short paragraph; line breaks are kept
	s.message.Wrapping = fyne.TextWrapWord
	s.message.SetMinRowsVisible(3)
	s.message.SetPlaceHolder("advice shown with a warning, e.g. Run VACUUM ANALYZE on these tables")
	s.message.SetText(rule(init).Message)
	s.version = widget.NewSelect(versionChoices(), nil)
	s.version.SetSelected(versionChoice(init.MinVersion))
	if init.MinVersion > 0 && s.version.Selected != versionChoice(init.MinVersion) {
		s.version.SetSelected(anyVersion)
	}

	// look further: the queries of our library and the built-in one, by name
	opts := []string{noSeeChoice}
	add := func(prefix string, l *querylib.Library) {
		if l == nil {
			return
		}
		var names []string
		var walk func(ids []string)
		walk = func(ids []string) {
			for _, id := range ids {
				n := l.Get(id)
				if n.IsFolder() {
					walk(l.ChildIDs(id))
					continue
				}
				if n == self || n.QueryID == 0 {
					continue
				}
				label := prefix + l.Path(n)
				if _, dup := s.seeIDs[label]; dup {
					continue
				}
				s.seeIDs[label] = n.QueryID
				names = append(names, label)
			}
		}
		walk(l.ChildIDs(""))
		opts = append(opts, names...)
	}
	add("", u.lib)
	if u.showBuiltin() {
		add("Built-in / ", u.builtin)
	}
	s.see = widget.NewSelect(opts, nil)
	s.see.SetSelected(noSeeChoice)
	for label, id := range s.seeIDs {
		if id == init.See {
			s.see.SetSelected(label)
		}
	}

	mode, column, warn, crit, ok := ruleMode(init.Status)
	options := append([]string{}, statusModes...)
	if !ok {
		options = append(options, modeCustom)
		s.custom = init.Status
	}
	s.mode = widget.NewSelect(options, func(string) { s.show() })
	s.column.SetText(column)
	s.warn.SetText(warn)
	s.crit.SetText(crit)
	if mode == modeRows {
		s.rowsLevel.SetSelected("Warning")
		if crit != "" {
			s.rowsLevel.SetSelected("Critical")
		}
	}
	s.mode.SetSelected(mode)
	return s
}

// show enables what the chosen kind of status needs.
func (s *statusFields) show() {
	value := s.mode.Selected == modeAbove || s.mode.Selected == modeBelow || s.mode.Selected == modeEquals
	enable := func(w fyne.Disableable, on bool) {
		if on {
			w.Enable()
		} else {
			w.Disable()
		}
	}
	enable(s.column, value)
	enable(s.warn, value || s.mode.Selected == modeMore)
	enable(s.crit, value)
	if s.mode.Selected == modeRows {
		s.rowsLevel.Show()
		if s.rowsLevel.Selected == "" {
			s.rowsLevel.SetSelected("Warning")
		}
	} else {
		s.rowsLevel.Hide()
	}
	switch s.mode.Selected {
	case modeMore:
		s.warn.SetPlaceHolder("rows")
		s.crit.SetPlaceHolder("")
	case modeEquals:
		s.warn.SetPlaceHolder("warning when, e.g. off")
		s.crit.SetPlaceHolder("critical when")
	default:
		s.warn.SetPlaceHolder("warning at")
		s.crit.SetPlaceHolder("critical at")
	}
}

// setColumns offers the SQL's columns (keeping what was typed).
func (s *statusFields) setColumns(names []string) { s.column.SetOptions(names) }

// items are the form rows of the Report part.
func (s *statusFields) items() []*widget.FormItem {
	return append(s.ruleItems(),
		widget.NewFormItem("From version", s.version),
		widget.NewFormItem("Look further", s.see))
}

// ruleItems are the rows of the rule itself: the status and the advice.
func (s *statusFields) ruleItems() []*widget.FormItem {
	// an HBox gives each box only its minimum width: fixed widths, so a column
	// name and a value fit
	h := s.warn.MinSize().Height
	fixed := func(w float32, o fyne.CanvasObject) fyne.CanvasObject {
		return container.NewGridWrap(fyne.NewSize(w, h), o)
	}
	statusRow := container.NewHBox(fixed(200, s.mode), fixed(220, s.column), widget.NewLabel("warning"), fixed(150, s.warn),
		widget.NewLabel("critical"), fixed(150, s.crit), s.rowsLevel)
	st := widget.NewFormItem("Status", statusRow)
	st.HintText = "The traffic light in reports, the Advisor and the status bar"
	return []*widget.FormItem{st, widget.NewFormItem("Advice", s.message)}
}

// disable switches the rule rows off (or on again).
func (s *statusFields) disable(off bool) {
	for _, w := range []fyne.Disableable{s.mode, s.column, s.warn, s.crit, s.rowsLevel, s.message} {
		if off {
			w.Disable()
		} else {
			w.Enable()
		}
	}
	if !off {
		s.show()
	}
}

// describeRule says a rule in words: "warning above 75, critical above 90 (pct_used)".
func describeRule(r *status.Rule) string {
	if r == nil || r.IsEmpty() {
		return "no status"
	}
	mode, column, warn, crit, ok := ruleMode(r)
	if !ok {
		return "a custom rule"
	}
	var parts []string
	switch mode {
	case modeRows:
		if crit != "" {
			return "critical when there are rows"
		}
		return "warning when there are rows"
	case modeMore:
		return "warning with more than " + warn + " rows"
	case modeEquals:
		if warn != "" {
			parts = append(parts, "warning when "+warn)
		}
		if crit != "" {
			parts = append(parts, "critical when "+crit)
		}
	default:
		word := "above"
		if mode == modeBelow {
			word = "below"
		}
		if warn != "" {
			parts = append(parts, "warning "+word+" "+warn)
		}
		if crit != "" {
			parts = append(parts, "critical "+word+" "+crit)
		}
	}
	return strings.Join(parts, ", ") + " (" + column + ")"
}

// apply puts the Report fields in the query.
func (s *statusFields) apply(with *querylib.Node) error {
	if s.mode.Selected == modeCustom {
		with.Status = s.custom
		if with.Status != nil {
			with.Status.Message = strings.TrimSpace(s.message.Text)
		}
	} else {
		warn, crit := s.warn.Text, s.crit.Text
		if s.mode.Selected == modeRows {
			warn, crit = "", ""
			if s.rowsLevel.Selected == "Critical" {
				crit = "critical"
			} else {
				warn = "warn"
			}
		}
		r, err := buildRule(s.mode.Selected, s.column.Text, warn, crit, s.message.Text)
		if err != nil {
			return err
		}
		with.Status = r
	}
	with.MinVersion = versionNum(s.version.Selected)
	with.See = s.seeIDs[s.see.Selected]
	return nil
}

// rule is a query's rule, or an empty one to read from.
func rule(n querylib.Node) *status.Rule {
	if n.Status == nil {
		return &status.Rule{}
	}
	return n.Status
}

// statusState is what the Report fields hold, to put back after Cancel.
type statusState struct {
	mode, column, warn, crit, level, message, version, see string
}

func (s *statusFields) state() statusState {
	return statusState{s.mode.Selected, s.column.Text, s.warn.Text, s.crit.Text,
		s.rowsLevel.Selected, s.message.Text, s.version.Selected, s.see.Selected}
}

func (s *statusFields) restore(st statusState) {
	s.column.SetText(st.column)
	s.warn.SetText(st.warn)
	s.crit.SetText(st.crit)
	s.rowsLevel.SetSelected(st.level)
	s.message.SetText(st.message)
	s.version.SetSelected(st.version)
	s.see.SetSelected(st.see)
	s.mode.SetSelected(st.mode)
	s.show()
}

// summary says in one line what the Report fields hold, for next to the
// button: "Warning above 75, critical above 90 (pct_used) · look further: …".
func (s *statusFields) summary() string {
	var tmp querylib.Node
	if err := s.apply(&tmp); err != nil {
		return "Status not complete: " + err.Error()
	}
	see := ""
	if s.see.Selected != noSeeChoice {
		see = s.see.Selected
	}
	return reportSummary(tmp.Status, tmp.MinVersion, see)
}

// reportSummary: the rule in words, the version and the query to look further.
func reportSummary(r *status.Rule, minVersion int, see string) string {
	text := describeRule(r)
	parts := []string{strings.ToUpper(text[:1]) + text[1:]}
	if minVersion > 0 {
		parts = append(parts, "from "+versionChoice(minVersion))
	}
	if see != "" {
		parts = append(parts, "look further: "+see)
	}
	return strings.Join(parts, " · ")
}

// button is the row of the edit dialog: "Report settings…" and the summary.
// The popup shows the fields; OK keeps what was changed (saved with the
// query), Cancel puts back what was there. A rule that is not complete is
// said at once, and the popup opens again.
func (s *statusFields) button(title func() string, w fyne.Window) fyne.CanvasObject {
	sum := widget.NewLabel(s.summary())
	sum.Wrapping = fyne.TextWrapWord
	s.message.SetMinRowsVisible(5) // the popup has room for a longer advice
	var openFrom func(before statusState)
	openFrom = func(before statusState) {
		d := dialog.NewForm("Report settings – "+title(), "OK", "Cancel", s.items(), func(ok bool) {
			if !ok {
				s.restore(before)
				return
			}
			var tmp querylib.Node
			if err := s.apply(&tmp); err != nil {
				e := dialog.NewError(err, w)
				e.SetOnClosed(func() { openFrom(before) }) // Cancel still goes back to before
				e.Show()
				return
			}
			sum.SetText(s.summary())
		}, w)
		// as high as the fields need, plus the title and the buttons
		d.Resize(fyne.NewSize(860, widget.NewForm(s.items()...).MinSize().Height+140))
		d.Show()
	}
	open := func() { openFrom(s.state()) }
	b := widget.NewButton("Report settings…", open)
	return container.NewBorder(nil, nil, b, nil, sum)
}
