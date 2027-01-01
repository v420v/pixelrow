package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

type cellEditor int

const (
	// editText is a text input in the cell, with a calendar beside it for a date.
	editText cellEditor = iota
	// editList is the list of the values the column takes, under the cell.
	editList
	// editDoc is the value panel, whose editor holds JSON over several lines.
	editDoc
)

func (e *edits) editor(col int) cellEditor {
	switch {
	case col < len(e.values) && e.values[col] != nil:
		return editList
	case col < len(e.kinds) && e.kinds[col] == driver.KindJSON:
		return editDoc
	}
	return editText
}

// listValue is a value of a list, and with set false what a cell has that is none of them: NULL, or the default a new cell is left to.
// An empty label is then a choice as any other.
type listValue struct {
	text string
	set  bool
}

// String is what assistive technology reads as the value of the list.
func (v listValue) String() string { return v.text }

type listEdit struct {
	// open is set while the list shows. The toolkit clears it as a value is chosen, and for Escape or a press outside the list.
	open bool
	// from is what the cell had, and value what the list has chosen since, which is from until a value is chosen.
	from, value listValue
	// typed are the letters typed to go to a value, which start anew after typePause, and seek is set until the list has gone there.
	typed   string
	typedAt time.Time
	seek    bool
}

// typePause is how long after a letter typed in a list the next one starts a new word, as in the toolkit's own lists.
const typePause = time.Second

// It reports false once the list has closed, which ends the edit.
func (p *QueryPane) listCell(c *ui.Context, r *result) bool {
	t := c.Theme()
	e := r.edits
	l := &e.list
	if !l.open {
		r.endEdit(true)
		r.table.Focus(c)
		return false
	}
	values := e.values[e.at.col]
	sel := ui.SelectBaseOpen(c, &l.value, &l.open)
	sel.Trigger.Label(e.columns[e.at.col]).AutoFocus().Grow(1).MinWidth(0).Height(rowHeight).Gap(t.Space(1)).AlignItems(ui.Center)
	sel.Trigger.Children(func() {
		ui.Text(c, l.value.text).Font(monospace).FontSize(smallText).SingleLine().Grow(1).MinWidth(0)
		ui.Icon(c, iconChevron).Size(12, 12).Shrink(0).TextColor(t.TextMuted)
	})
	// The trigger keeps the keyboard while the list shows, so the letters typed come to it.
	sel.Trigger.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputText || ev.Text == "" || ev.Text == " " && l.typed == "" {
			return false
		}
		if ev.Time.Sub(l.typedAt) >= typePause {
			l.typed = ""
		}
		l.typed += ev.Text
		l.typedAt, l.seek = ev.Time, true
		return true
	})
	if l.seek {
		l.seek = false
		if v, ok := startingWith(values, l.typed); ok {
			sel.Highlight(listValue{text: v, set: true})
		}
	}
	sel.Popup(func(panel ui.Element) {
		panel.Margin(t.Space(1), 0, 0, 0).Padding(t.Space(1)).Radius(t.Radius+2).Background(t.Background).Border(1, t.Border)
		panel.Shadow(0, 6, 20, 0, listShadow)
		ui.Scroll(c).MaxHeight(listHeight).Children(func() {
			for _, v := range values {
				value := listValue{text: v, set: true}
				item := sel.Item(value).Padding(t.Space(1), t.Space(2.5)).Radius(t.Radius)
				color := t.Text
				switch {
				case item.Highlighted():
					item.Background(t.Accent)
					color = t.AccentText
				case value == l.value:
					item.Background(t.Surface)
				}
				item.Children(func() {
					ui.Text(c, v).Font(monospace).FontSize(smallText).TextColor(color).SingleLine()
				})
			}
		})
	})
	return true
}

// listHeight is how tall the list of a column's values grows, in DIPs, before it scrolls.
const listHeight = 240

// startingWith returns the first of values that starts with typed, whatever the case of its letters.
// The last letter alone is tried when the whole finds none, as a letter typed after a word that led nowhere starts another.
func startingWith(values []string, typed string) (string, bool) {
	for _, prefix := range []string{typed, lastRune(typed)} {
		if prefix == "" {
			continue
		}
		for _, v := range values {
			if len(v) >= len(prefix) && strings.EqualFold(v[:len(prefix)], prefix) {
				return v, true
			}
		}
	}
	return "", false
}

func lastRune(s string) string {
	_, size := utf8.DecodeLastRuneInString(s)
	return s[len(s)-size:]
}

type calendarEdit struct {
	open bool
	day  time.Time
	// filled is the date the calendar put in an empty field as it opened, which goes again when the calendar closes with no day chosen.
	// It is "" for a field that had a date, and once a day was chosen.
	filled string
	// entered is set by Enter or Space in the calendar, until the next build reads what it chose.
	entered bool
	// looked is set once that date went again, so that the cell, which the edit has not touched, is left as it was.
	looked bool
	// back is set as the calendar closes, for the next build to give the keyboard back to the input.
	back bool
}

// dateLayout is how a date starts the text of a value of every database the app reads, and dateLen how long it is.
const (
	dateLayout = "2006-01-02"
	dateLen    = len(dateLayout)
)

// dayOf returns the day text starts with, and false for a text that starts with none a calendar has, as a time alone, infinity or 0000-00-00.
func dayOf(text string) (time.Time, bool) {
	if len(text) < dateLen || len(text) > dateLen && text[dateLen] >= '0' && text[dateLen] <= '9' {
		return time.Time{}, false
	}
	day, err := time.Parse(dateLayout, text[:dateLen])
	return day, err == nil
}

// withDay returns text with day in place of the date it starts with, and what follows as it was: the time and the zone.
// A text that starts with no date becomes the day alone.
func withDay(text string, day time.Time) string {
	if _, ok := dayOf(text); !ok {
		return day.Format(dateLayout)
	}
	return day.Format(dateLayout) + text[dateLen:]
}

func (p *QueryPane) textCell(c *ui.Context, r *result) {
	e := r.edits
	var in ui.Element
	input := func() {
		in = ui.TextInput(c, &e.draft).Label(e.columns[e.at.col]).AutoFocus().Grow(1).MinWidth(0)
	}
	if col := e.at.col; col >= len(e.kinds) || e.kinds[col] != driver.KindTime {
		input()
	} else {
		// The row is there for every text, so that the input stays the same one as the button comes and goes with what is typed.
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
			input()
			p.calendarButton(c, e)
		})
	}
	if e.calendar.back {
		e.calendar.back = false
		in.Focus()
	}
	switch {
	case in.Submitted():
		r.endEdit(true)
		r.table.Focus(c)
	case in.Shortcut(0, ui.KeyEscape):
		r.endEdit(false)
		r.table.Focus(c)
	case in.Focused():
		e.focused = true
	// The calendar takes the focus while it shows, and gives it back.
	case e.focused && !e.calendar.open:
		r.endEdit(true)
	}
}

// It builds nothing for a text that starts with no date, which no day can be put into, but for an empty one.
func (p *QueryPane) calendarButton(c *ui.Context, e *edits) {
	cal := &e.calendar
	day, dated := dayOf(e.draft)
	today := c.Now()
	if !dated && (e.draft != "" || e.timeOnly[e.at.col]) {
		cal.open = false
		return
	}
	shut := func() {
		e.unfill()
		// The keyboard comes back to the input in a later frame, which must not be taken for the input losing it.
		cal.open, cal.back, e.focused = false, true, false
	}
	// The input keeps the focus as the button is pressed, which would end the edit otherwise.
	b := iconButton(c, iconCalendar, locales.EditCalendar()).KeepFocus().OnClick(func() {
		if cal.open {
			shut()
			return
		}
		cal.open, cal.day, cal.filled, cal.entered = true, day, "", false
		// The calendar reports no choice of the day it shows, so an empty text takes today as it opens.
		if !dated {
			cal.day = today
			e.draft = withDay("", today)
			cal.filled = e.draft
		}
	})
	pop := ui.Popover(c, b, &cal.open, func() {
		grid := ui.Calendar(c, &cal.day).Browse().AutoFocus()
		grid.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
				cal.entered = true
			}
		})
		// The keys are on the days only while the days have the keyboard, and not a button of the months.
		entered := cal.entered && grid.Focused()
		cal.entered = false
		// The calendar takes Space and Enter for the day its keys are on before a button of its months gets them, so the keys stay on its days.
		// Page Up and Page Down show another month.
		if !grid.Focused() {
			grid.Focus()
		}
		switch {
		case grid.Changed():
			e.draft = withDay(e.draft, cal.day)
			cal.filled = ""
			shut()
		// Enter or Space that chose no other day was on the day shown, which is then the one chosen.
		case entered:
			cal.filled = ""
			shut()
		}
	})
	if pop.Dismissed() {
		shut()
	}
}

// unfill empties a field that holds nothing but the date its calendar opened on.
// A day that was chosen, or a text typed since, stays.
func (e *edits) unfill() {
	if cal := &e.calendar; cal.filled != "" {
		if e.draft == cal.filled {
			e.draft, cal.looked = "", true
		}
		cal.filled = ""
	}
}

type docEdit struct {
	text *editor.State
	// version is that of the text as the cell gave it, which a text that was typed in has left.
	version uint64
	// err says where the text stops being JSON, once it was refused, and is "" before.
	err string
	// focus is set as a text is refused, for the next build to put the keyboard in the editor, wherever the refusal came from.
	focus bool
}

// newDocEdit lays v out as the panel shows it, which is what the user edits and what is written back.
func newDocEdit(v driver.Value) *docEdit {
	text, _ := layout(v, driver.KindJSON)
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageNamed("JSON"))
	return &docEdit{
		text: &editor.State{
			Buffer: buf, Label: locales.ResultValue(), SoftWrap: true, LineNumbers: editor.LineNumbersOff, NoFolding: true, NoScrollPastEnd: true,
			// Cmd+Enter applies the text instead of opening a line below.
			Bindings: []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyEnter, Command: editor.NoCommand}},
		},
		version: buf.Version(),
	}
}

func (d *docEdit) typed() bool { return d.text.Buffer.Version() != d.version }

// check reports whether the text can end the edit: it was not typed in, or it is JSON.
// A text that cannot gets the caret where it stops being JSON, and err says where.
func (d *docEdit) check() bool {
	text := d.text.Buffer.String()
	at, bad := notJSON(text)
	if !bad || !d.typed() {
		return true
	}
	line, column := position(text, at)
	d.err = locales.ValueNotJSON(line, column)
	d.text.Select(at, at)
	d.focus = true
	return false
}

// notJSON returns the byte at which text stops being JSON, and false for a text that is JSON.
// A text that ends too soon stops at its length.
func notJSON(text string) (at int, ok bool) {
	// The space tells a text that ends too soon, whose error is past the space, from one whose last byte is wrong.
	var raw json.RawMessage
	err := json.Unmarshal([]byte(text+" "), &raw)
	if err == nil {
		return 0, false
	}
	if se, is := errors.AsType[*json.SyntaxError](err); is {
		return min(max(int(se.Offset)-1, 0), len(text)), true
	}
	return 0, true
}

// position returns the line and the column of the byte at of text, both from 1, the column counting characters.
func position(text string, at int) (line, column int) {
	before := text[:at]
	start := strings.LastIndexByte(before, '\n') + 1
	return strings.Count(before, "\n") + 1, utf8.RuneCountInString(before[start:]) + 1
}

func (p *QueryPane) beginEdit(r *result, at cell) {
	r.beginEdit(at)
	if d := r.edits.doc; d != nil {
		p.inspector.open = true
		if d.text.OnInput == nil {
			p.docKeys(r, d)
		}
	}
}

// applyDoc makes the text of the value panel the pending edit of the cell it edits, and reports whether the edit ended.
func (p *QueryPane) applyDoc(r *result) bool {
	return r.closeEdit()
}

func (p *QueryPane) cancelDoc(r *result) {
	r.edits.back = true
	r.endEdit(false)
}

// The text of an edit the panel holds is dropped.
func (p *QueryPane) closeValue(r *result) {
	p.inspector.open = false
	if r.edits != nil && r.edits.doc != nil {
		p.cancelDoc(r)
	}
}

// enter is Cmd+Enter in the tab of a table: it applies the text of the value panel while that edits a cell, and reads the rows again otherwise.
func (p *QueryPane) enter() {
	if r := p.result; r != nil && r.edits != nil && r.edits.doc != nil {
		p.applyDoc(r)
		return
	}
	p.Reload()
}

// Escape drops the text only once it has nothing of the editor's left to close, as its find bar.
func (p *QueryPane) docKeys(r *result, d *docEdit) {
	d.text.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputKeyDown || r.edits.doc != d {
			return false
		}
		switch {
		case ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd:
			p.applyDoc(r)
			return true
		case ev.Key == ui.KeyEscape && ev.Mods == 0:
			if !d.text.Run(editor.Cancel) {
				p.cancelDoc(r)
			}
			return true
		}
		return false
	}
}
