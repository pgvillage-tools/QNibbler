package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/optsql"
	"QNibbler/internal/querylib"
)

// Values for a query with {name} parameters, asked just before it runs: a
// required {name}, and optional parts [[ … ]] that are only used when their
// value is given (package optsql). runSQL calls askParams at one point, and
// formatSQL calls optsql.Layout; with those two lines, this file and package
// optsql, the feature is gone without a trace.
//
// The last values are remembered per query for this session (nothing is
// written to disk); automatic Refresh repeats the SQL as it ran, so it does
// not ask again.

// paramValues are the last values per query: "q<number>" for a query of the
// library, else the SQL itself.
var paramValues = map[string]map[string]string{}

func paramKey(sql string, node *querylib.Node) string {
	if node != nil && node.QueryID != 0 {
		return "q" + strconv.Itoa(node.QueryID)
	}
	return sql
}

// askParams shows the box when sql has parameters and runs the SQL made from
// the values; false when there are none, and the query runs as it is.
func (u *appUI) askParams(sql string, node *querylib.Node, explain bool) bool {
	required, optional := optsql.Names(sql)
	if len(required)+len(optional) == 0 {
		return false
	}
	key := paramKey(sql, node)
	last := paramValues[key]
	var d dialog.Dialog
	submit := func() {
		if f, ok := d.(interface{ Submit() }); ok {
			f.Submit()
		}
	}
	entries := map[string]*paramEntry{}
	var items []*widget.FormItem
	var first fyne.Focusable
	add := func(name string, need bool) {
		e := newParamEntry(func() { d.Hide() })
		e.SetText(last[name])
		e.OnSubmitted = func(string) { submit() }
		item := widget.NewFormItem(name, e)
		if need {
			e.Validator = func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("needs a value")
				}
				return nil
			}
			item.HintText = "required"
		} else {
			item.HintText = "optional: empty leaves its part [[ … ]] out"
		}
		entries[name] = e
		items = append(items, item)
		if first == nil {
			first = e
		}
	}
	for _, n := range required {
		add(n, true)
	}
	for _, n := range optional {
		add(n, false)
	}
	title := "Values for the query"
	if node != nil {
		title = "Values for " + node.Name
	}
	d = dialog.NewForm(title, "Run", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		values := map[string]string{}
		for n, e := range entries {
			values[n] = e.Text
		}
		paramValues[key] = values
		filled, err := optsql.Build(sql, values)
		if err != nil {
			dialog.ShowError(fmt.Errorf("the query was not run: %w", err), u.w)
			return
		}
		u.runSQL(filled, node, explain)
	}, u.w)
	// as wide as a SQL value needs, as high as the fields need (no empty band)
	height := float32(150 + 90*len(items))
	if m, ok := d.(interface{ MinSize() fyne.Size }); ok {
		height = m.MinSize().Height
	}
	d.Resize(fyne.NewSize(560, height))
	d.Show()
	u.w.Canvas().Focus(first)
	return true
}

// paramEntry is a field of the box: Enter runs (OnSubmitted), Esc cancels.
type paramEntry struct {
	widget.Entry
	cancel func()
}

func newParamEntry(cancel func()) *paramEntry {
	e := &paramEntry{cancel: cancel}
	e.ExtendBaseWidget(e)
	return e
}

func (e *paramEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape {
		e.cancel()
		return
	}
	e.Entry.TypedKey(k)
}
