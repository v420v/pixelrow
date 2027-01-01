package app

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// typesConn is a session on the table events, which has a column for each editor of a cell.
type typesConn struct {
	driver.Conn
	// written are the statements the session was given to run, in their order.
	written *[]statement
}

// The columns of events and its one row: a boolean and an enum that list their values, a text that holds JSON, a timestamp, a time alone,
// a timestamp with no day, a document, and a boolean of SQLite holding what its list has not.
const (
	colDone = iota + 1
	colMood
	colNote
	colAt
	colOpens
	colEnds
	colDoc
	colFlag
)

var (
	typesColumns = []driver.Column{
		{Name: "id", Kind: driver.KindNumber},
		{Name: "done", Kind: driver.KindBool},
		{Name: "mood"},
		{Name: "note"},
		{Name: "at", Kind: driver.KindTime},
		{Name: "opens", Kind: driver.KindTime},
		{Name: "ends", Kind: driver.KindTime},
		{Name: "doc", Kind: driver.KindJSON},
		{Name: "flag", Kind: driver.KindBool},
	}
	typesRow = []driver.Value{
		text("1"), text("true"), text("ok"), text(`["x"]`), text("2026-03-04 05:06:07+09"), text("13:45:10"), text("infinity"), text(`{"a":1}`), text("yes"),
	}
)

func (typesConn) Describe(context.Context, string, string) (*driver.TableInfo, error) {
	return &driver.TableInfo{Columns: []driver.ColumnInfo{
		{Name: "id", PrimaryKey: true},
		{Name: "done", Values: []string{"true", "false"}},
		{Name: "mood", Values: []string{"sad", "ok", "happy", "hopeful", ""}},
		{Name: "note"},
		{Name: "at", Type: "timestamp with time zone"},
		{Name: "opens", Type: "time without time zone", TimeOnly: true},
		{Name: "ends", Type: "timestamp with time zone"},
		{Name: "doc"},
		{Name: "flag", Values: []string{"1", "0"}},
	}}, nil
}

func (typesConn) Query(context.Context, string) (driver.Results, error) { return &typesRows{}, nil }
func (c typesConn) Exec(_ context.Context, sql string, args ...driver.Value) (int64, error) {
	*c.written = append(*c.written, statement{sql: sql, args: args})
	return 1, nil
}
func (typesConn) Close() error               { return nil }
func (typesConn) Ping(context.Context) error { return nil }

type typesRows struct {
	driver.Results
	set, row int
}

func (r *typesRows) NextResultSet() bool      { r.set++; return r.set == 1 }
func (r *typesRows) Columns() []driver.Column { return typesColumns }
func (r *typesRows) Next() bool               { r.row++; return r.row == 1 }
func (r *typesRows) Row() []driver.Value      { return typesRow }
func (r *typesRows) Command() string          { return "SELECT" }
func (r *typesRows) Close() error             { return nil }

// typesPane returns a pane that has read the row of events over typesConn.
// written are the statements it has given its database to run, and wait returns once it has shown what it last asked for.
func typesPane(t *testing.T) (p *QueryPane, written *[]statement, wait func()) {
	t.Helper()
	written = new([]statement)
	// What the pane hands back is run by the test, as the app runs it on the thread of its views.
	shows := make(chan func(), 8)
	p = NewQueryPane(testDriver{}, func(context.Context) (driver.Conn, error) { return typesConn{written: written}, nil }, func(fn func()) { shows <- fn })
	p.table = &tableRef{schema: "public", table: "events", drv: testDriver{}, paged: true}
	wait = func() {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the pane showed nothing")
		}
	}
	p.Reload()
	wait()
	if p.result == nil || p.result.err != nil || p.result.edits == nil {
		t.Fatalf("the pane read %+v", p.result)
	}
	return p, written, wait
}

// cells is a window on the row of events, which a case edits as a user would.
type cells struct {
	t      *testing.T
	p      *QueryPane
	tester *ui.Tester
	// written and wait are those of typesPane.
	written *[]statement
	wait    func()
}

func newCells(t *testing.T) *cells {
	t.Helper()
	p, written, wait := typesPane(t)
	w := &cells{t: t, p: p, tester: ui.NewTester(p.View, 2000, 500), written: written, wait: wait}
	w.tester.Frame()
	return w
}

// edit opens the editor of the cell that shows text, as Enter on it does.
func (w *cells) edit(text string) {
	w.t.Helper()
	if err := w.tester.Click(text); err != nil {
		w.t.Fatal(err)
	}
	w.tester.Key(0, ui.KeyEnter)
	if !w.p.result.edits.editing {
		w.t.Fatalf("Enter on %s opened no editor", text)
	}
}

func (w *cells) click(label string) {
	w.t.Helper()
	if err := w.tester.Click(label); err != nil {
		w.t.Fatal(err)
	}
}

// menu chooses item in the menu of the cell that shows text.
func (w *cells) menu(text, item string) {
	w.t.Helper()
	if err := w.tester.RightClick(text); err != nil {
		w.t.Fatal(err)
	}
	if err := w.tester.ChooseMenuItem(item); err != nil {
		w.t.Fatal(err)
	}
	w.tester.Frame()
}

// center returns the middle of what shows text, or is named it.
func center(t *testing.T, tester *ui.Tester, text string) [2]float32 {
	t.Helper()
	at, ok := tester.Find(text)
	if !ok {
		t.Fatalf("nothing shows %s", text)
	}
	return [2]float32{at.X + at.W/2, at.Y + at.H/2}
}

// rowsFocused reports whether the rows have the keyboard, with no cell of them being edited.
func (w *cells) rowsFocused() bool {
	for _, n := range w.tester.AccessAll() {
		if n.Focused && (n.Role == ui.RoleTable || n.Role == ui.RoleRow) {
			return true
		}
	}
	return false
}

// pending returns the edit of the column col of the row that waits for a commit, and false when it has none.
func (w *cells) pending(col int) (driver.Value, bool) {
	v, ok := w.p.result.edits.cells[cell{0, col}]
	return v, ok
}

// wantPending fails unless the one edit that waits is want in the column col.
func (w *cells) wantPending(col int, want string) {
	w.t.Helper()
	e := w.p.result.edits
	if got, ok := w.pending(col); !ok || got != text(want) || len(e.cells) != 1 || e.editing {
		w.t.Errorf("the edits are %v, still editing %v, want %q alone in column %d", e.cells, e.editing, want, col)
	}
}

// wantUnchanged fails unless the editor has closed and left no edit.
func (w *cells) wantUnchanged() {
	w.t.Helper()
	if e := w.p.result.edits; e.editing || e.count() != 0 {
		w.t.Errorf("the edits are %v, still editing %v, want none", e.cells, e.editing)
	}
}

// listed returns the values the open list offers, in its order.
func (w *cells) listed(values ...string) []string {
	texts := w.tester.Texts()
	// The values come last, after everything the window shows under the list.
	return texts[max(len(texts)-len(values), 0):]
}

func TestCellEditors(t *testing.T) {
	t.Run("are chosen by what the column takes", func(t *testing.T) {
		tests := []struct {
			name   string
			values []string
			kind   driver.ColumnKind
			want   cellEditor
		}{
			{name: "edits a boolean whose driver lists its two values in a list", values: []string{"true", "false"}, kind: driver.KindBool, want: editList},
			{name: "edits an enum in a list", values: []string{"a", "b"}, want: editList},
			{name: "edits a boolean whose driver lists no values as text", kind: driver.KindBool, want: editText},
			{name: "edits a number as text, as MySQL's tinyint(1) is one", kind: driver.KindNumber, want: editText},
			{name: "edits a text as text", want: editText},
			{name: "edits a date as text", kind: driver.KindTime, want: editText},
			{name: "edits JSON in the value panel", kind: driver.KindJSON, want: editDoc},
		}
		ref := &tableRef{schema: "public", table: "t", drv: testDriver{}}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				info := &driver.TableInfo{Columns: []driver.ColumnInfo{{Name: "id", PrimaryKey: true}, {Name: "v", Values: tt.values}}}
				e := newEdits(ref, info, []driver.Column{{Name: "id"}, {Name: "v", Kind: tt.kind}})
				if got := e.editor(1); got != tt.want {
					t.Errorf("got editor %d, want %d", got, tt.want)
				}
			})
		}
	})

	t.Run("of a column that lists its values", func(t *testing.T) {
		t.Run("offers the two values of a boolean, and records the one chosen", func(t *testing.T) {
			w := newCells(t)
			w.edit("true")
			if got, want := w.listed("true", "false"), []string{"true", "false"}; !slices.Equal(got, want) {
				t.Errorf("the list offers %v, want %v", got, want)
			}
			w.click("false")
			w.wantPending(colDone, "false")
		})
		t.Run("offers the labels of an enum in the order of its type", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			want := []string{"sad", "ok", "happy", "hopeful", ""}
			if got := w.listed(want...); !slices.Equal(got, want) {
				t.Errorf("the list offers %v, want %v", got, want)
			}
		})
		t.Run("starts on the value of the cell, moves with the arrows and takes a value with Enter", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			w.tester.Key(0, ui.KeyDown)
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colMood, "happy")
		})
		t.Run("goes to the value that starts with what is typed", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			w.tester.Type("ho")
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colMood, "hopeful")
		})
		t.Run("starts a new word with the letter typed after a pause, which goes to the value that starts with it", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			w.tester.Type("h")
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colMood, "happy")
			// Without the pause the two letters are the start of hopeful.
			w.edit("happy")
			w.tester.Type("h")
			w.tester.Advance(2 * typePause)
			w.tester.Type("o")
			w.tester.Key(0, ui.KeyEnter)
			if got := w.p.result.valueAt(cell{0, colMood}); got != text("ok") {
				t.Errorf("the cell is %+v, want ok", got)
			}
		})
		t.Run("leaves the cell as it was for Escape", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			w.tester.Key(0, ui.KeyDown)
			w.tester.Key(0, ui.KeyEscape)
			w.wantUnchanged()
		})
		t.Run("records no edit when the value of the cell is taken again", func(t *testing.T) {
			w := newCells(t)
			w.edit("ok")
			w.tester.Key(0, ui.KeyEnter)
			w.wantUnchanged()
		})
		t.Run("shows a value that is not in the list as it is, and replaces it by the one chosen", func(t *testing.T) {
			w := newCells(t)
			w.edit("yes")
			if !w.tester.HasText("yes") {
				t.Error("the cell no longer shows yes")
			}
			w.click("0")
			w.wantPending(colFlag, "0")
		})
		t.Run("gives a cell of NULL the empty label of an enum, which is a value as any other", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			// The click gives the rows a cell the keys are on, without which they take the first key themselves.
			w.click("ok")
			r.setCell(cell{0, colMood}, null)
			w.p.beginEdit(r, cell{0, colMood})
			w.tester.Frame()
			w.tester.Key(0, ui.KeyEnd)
			w.tester.Key(0, ui.KeyEnter)
			if got, _ := w.pending(colMood); got != text("") || r.edits.editing {
				t.Errorf("the cell is %+v, still editing %v, want the empty text", got, r.edits.editing)
			}
		})
		t.Run("leaves NULL as it is when its list is closed", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			r.setCell(cell{0, colMood}, null)
			w.p.beginEdit(r, cell{0, colMood})
			w.tester.Frame()
			w.tester.Key(0, ui.KeyEscape)
			if got, _ := w.pending(colMood); got != null || r.edits.editing {
				t.Errorf("the cell is %v, still editing %v, want NULL", got, r.edits.editing)
			}
		})
	})

	t.Run("of a column that takes any value", func(t *testing.T) {
		t.Run("is a text input, also where the text it holds is JSON", func(t *testing.T) {
			w := newCells(t)
			w.edit(`["x"]`)
			if w.p.result.edits.doc != nil || !w.tester.Focused("note") {
				t.Fatal("the cell is not a text input that has the keyboard")
			}
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("plain")
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colNote, "plain")
		})
		t.Run("leaves the cell as it was for Escape", func(t *testing.T) {
			w := newCells(t)
			w.edit(`["x"]`)
			w.tester.Type("more")
			w.tester.Key(0, ui.KeyEscape)
			w.wantUnchanged()
		})
	})

	t.Run("of a date", func(t *testing.T) {
		t.Run("puts the day chosen in the calendar in place of the date of 2026-03-04 05:06:07+09, and keeps the time and the zone", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.click("March 17, 2026")
			e := w.p.result.edits
			if !e.editing || e.draft != "2026-03-17 05:06:07+09" {
				t.Fatalf("the input holds %q, still editing %v, want the new day before the time", e.draft, e.editing)
			}
			// The input has the keyboard again, and Enter ends the edit as it does without a calendar.
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colAt, "2026-03-17 05:06:07+09")
		})
		t.Run("keeps the edit open while the calendar has the keyboard, whose arrows and Enter choose a day", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyRight)
			if e := w.p.result.edits; !e.editing || !e.calendar.open {
				t.Fatalf("editing %v with the calendar open %v, want both", e.editing, e.calendar.open)
			}
			w.tester.Key(0, ui.KeyEnter)
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colAt, "2026-03-05 05:06:07+09")
		})
		t.Run("leaves the calendar open for a press on the day the cell has, which stays", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.click("March 4, 2026")
			if e := w.p.result.edits; !e.calendar.open || e.draft != "2026-03-04 05:06:07+09" {
				t.Errorf("the calendar is open %v on %q", e.calendar.open, e.draft)
			}
		})
		t.Run("chooses no day for a press on one day that is let go on another", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			from, to := center(t, w.tester, "March 10, 2026"), center(t, w.tester, "March 17, 2026")
			w.tester.Press(from[0], from[1])
			w.tester.Release(to[0], to[1])
			if e := w.p.result.edits; !e.calendar.open || e.draft != "2026-03-04 05:06:07+09" {
				t.Errorf("the calendar is open %v on %q", e.calendar.open, e.draft)
			}
		})
		t.Run("shows another month for a press on Next month that is let go over the days, and chooses none", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			from, to := center(t, w.tester, "Next month"), center(t, w.tester, "March 17, 2026")
			w.tester.Press(from[0], from[1])
			w.tester.Release(to[0], to[1])
			if e := w.p.result.edits; !e.calendar.open || e.draft != "2026-03-04 05:06:07+09" {
				t.Errorf("the calendar is open %v on %q", e.calendar.open, e.draft)
			}
		})
		t.Run("shows another month for Page Down and Page Up, and chooses no day", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			for _, step := range []struct {
				key  ui.Key
				want string
			}{{ui.KeyPageDown, "April 2026"}, {ui.KeyPageUp, "March 2026"}} {
				w.tester.Key(0, step.key)
				if _, shows := w.tester.Find(step.want); !shows {
					t.Fatalf("the calendar shows %v, want %s", w.tester.Texts(), step.want)
				}
			}
			if e := w.p.result.edits; !e.calendar.open || e.draft != "2026-03-04 05:06:07+09" {
				t.Errorf("the calendar is open %v on %q", e.calendar.open, e.draft)
			}
		})
		t.Run("keeps the keys on its days, so that Space after Tab chooses the day they are on and no other", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			for range 3 {
				w.tester.Key(ui.Shift, ui.KeyTab)
				w.tester.Frame()
				for _, month := range []string{"Previous month", "Next month"} {
					if b, ok := w.tester.AccessByRole(ui.RoleButton, month); !ok || b.Focused {
						t.Fatalf("%s is there %v and has the keyboard %v, whose Space the days would take", month, ok, b.Focused)
					}
				}
			}
			w.tester.Key(0, ui.KeyRight)
			w.tester.Key(0, ui.KeySpace)
			if e := w.p.result.edits; e.calendar.open || e.draft != "2026-03-05 05:06:07+09" {
				t.Errorf("the calendar is open %v on %q, want it closed on the next day", e.calendar.open, e.draft)
			}
		})
		t.Run("shows another month without choosing a day", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.click("Next month")
			if e := w.p.result.edits; !e.calendar.open || e.draft != "2026-03-04 05:06:07+09" {
				t.Fatalf("the calendar is open %v on %q", e.calendar.open, e.draft)
			}
			w.click("April 9, 2026")
			if e := w.p.result.edits; e.draft != "2026-04-09 05:06:07+09" {
				t.Errorf("the input holds %q", e.draft)
			}
		})
		t.Run("closes the calendar alone for Escape, and leaves the cell as it was for the next", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEscape)
			if e := w.p.result.edits; !e.editing || e.calendar.open {
				t.Fatalf("editing %v with the calendar open %v, want the input alone", e.editing, e.calendar.open)
			}
			w.tester.Key(0, ui.KeyEscape)
			w.wantUnchanged()
		})
		t.Run("closes the calendar for a second press on its button, and for a press outside it, with the input still open", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			for _, outside := range []string{locales.EditCalendar(), "infinity"} {
				w.click(locales.EditCalendar())
				w.click(outside)
				w.tester.Frame()
				if e := w.p.result.edits; !e.editing || e.calendar.open || !w.tester.Focused("at") {
					t.Fatalf("after a press on %s: editing %v, the calendar open %v, the input has the keyboard %v", outside, e.editing, e.calendar.open, w.tester.Focused("at"))
				}
			}
		})
		t.Run("has no calendar for a time alone, which is edited as text", func(t *testing.T) {
			w := newCells(t)
			w.edit("13:45:10")
			if w.tester.HasText(locales.EditCalendar()) {
				t.Error("the cell has a button for a calendar")
			}
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("14:00:00")
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colOpens, "14:00:00")
		})
		t.Run("has no calendar for infinity, which is edited as text", func(t *testing.T) {
			w := newCells(t)
			w.edit("infinity")
			if w.tester.HasText(locales.EditCalendar()) {
				t.Error("the cell has a button for a calendar")
			}
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("-infinity")
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colEnds, "-infinity")
		})
		t.Run("gets the calendar as a date is typed in place of infinity", func(t *testing.T) {
			w := newCells(t)
			w.edit("infinity")
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("2026-03-04")
			if !w.tester.HasText(locales.EditCalendar()) || !w.tester.Focused("ends") {
				t.Error("the cell has no button for a calendar, or the input lost the keyboard")
			}
		})
		t.Run("gives a cell set to NULL today, alone, as its calendar opens, and another day once one is chosen", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			r.setCell(cell{0, colAt}, null)
			w.p.beginEdit(r, cell{0, colAt})
			w.tester.Frame()
			w.click(locales.EditCalendar())
			today := w.tester.Now()
			if want := today.Format("2006-01-02"); r.edits.draft != want || !r.edits.calendar.open {
				t.Fatalf("the input holds %q with the calendar open %v, want %q and the calendar", r.edits.draft, r.edits.calendar.open, want)
			}
			// A press on today chooses nothing new, so the calendar stays for another day.
			w.click(today.Format("January 2, 2006"))
			if !r.edits.calendar.open {
				t.Fatal("a press on today closed the calendar")
			}
			w.tester.Key(0, ui.KeyRight)
			w.tester.Key(0, ui.KeyEnter)
			if want := today.AddDate(0, 0, 1).Format("2006-01-02"); r.edits.draft != want || r.edits.calendar.open {
				t.Errorf("the input holds %q with the calendar open %v, want %q and no calendar", r.edits.draft, r.edits.calendar.open, want)
			}
		})
		t.Run("leaves a cell set to NULL as it was when its calendar is closed with no day chosen", func(t *testing.T) {
			tests := []struct {
				name string
				// shut closes the calendar.
				shut func(w *cells)
			}{
				{name: "by Escape", shut: func(w *cells) { w.tester.Key(0, ui.KeyEscape) }},
				{name: "by a second press on its button", shut: func(w *cells) { w.click(locales.EditCalendar()) }},
				{name: "by a press on another cell", shut: func(w *cells) { w.click("infinity") }},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w := newCells(t)
					r := w.p.result
					r.setCell(cell{0, colAt}, null)
					w.p.beginEdit(r, cell{0, colAt})
					w.tester.Frame()
					w.click(locales.EditCalendar())
					tt.shut(w)
					w.tester.Frame()
					w.tester.Frame()
					if r.edits.calendar.open || r.edits.editing && r.edits.draft != "" {
						t.Fatalf("the calendar is open %v and the input holds %q, want it closed on an empty input", r.edits.calendar.open, r.edits.draft)
					}
					// The input loses the keyboard, which ends the edit with what it holds.
					w.click("13:45:10")
					w.tester.Frame()
					if got, _ := w.pending(colAt); got != null || r.edits.editing || len(r.edits.cells) != 1 {
						t.Errorf("the edits are %v, still editing %v, want the cell left NULL", r.edits.cells, r.edits.editing)
					}
				})
			}
		})
		t.Run("keeps the date typed in place of the one its calendar opened on", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			r.setCell(cell{0, colAt}, null)
			w.p.beginEdit(r, cell{0, colAt})
			w.tester.Frame()
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEscape)
			w.tester.Type("2031-05-06")
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEscape)
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colAt, "2031-05-06")
		})
		t.Run("gives a cell set to NULL today for Enter on the day its calendar opens on", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			r.setCell(cell{0, colAt}, null)
			w.p.beginEdit(r, cell{0, colAt})
			w.tester.Frame()
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEnter)
			if r.edits.calendar.open {
				t.Fatal("Enter left the calendar open")
			}
			w.tester.Key(0, ui.KeyEnter)
			w.wantPending(colAt, w.tester.Now().Format("2006-01-02"))
		})
		t.Run("closes the calendar for Space on the day the cell has, which stays", func(t *testing.T) {
			w := newCells(t)
			w.edit("2026-03-04 05:06:07+09")
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeySpace)
			if e := w.p.result.edits; e.calendar.open || !e.editing || e.draft != "2026-03-04 05:06:07+09" {
				t.Errorf("the calendar is open %v, editing %v, on %q", e.calendar.open, e.editing, e.draft)
			}
		})
		t.Run("has no calendar for an empty cell of a time alone", func(t *testing.T) {
			w := newCells(t)
			r := w.p.result
			r.setCell(cell{0, colOpens}, null)
			w.p.beginEdit(r, cell{0, colOpens})
			w.tester.Frame()
			if w.tester.HasText(locales.EditCalendar()) {
				t.Error("the cell has a button for a calendar")
			}
		})

		day := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
		tests := []struct {
			name string
			text string
			// want is the text with that day put in it, and wantNone is set where the text starts with no date a calendar has.
			want     string
			wantNone bool
		}{
			{name: "keeps the time and the zone that follow the date", text: "2026-03-04 05:06:07+09", want: "2027-12-31 05:06:07+09"},
			{name: "keeps the T and the fraction of a second that follow the date", text: "2026-03-04T05:06:07.123456Z", want: "2027-12-31T05:06:07.123456Z"},
			{name: "replaces a date alone", text: "2026-03-04", want: "2027-12-31"},
			{name: "keeps BC after a date", text: "0044-03-15 BC", want: "2027-12-31 BC"},
			{name: "gives an empty text the date alone", text: "", want: "2027-12-31", wantNone: true},
			{name: "finds no date in a time alone", text: "13:45:10", want: "2027-12-31", wantNone: true},
			{name: "finds no date in infinity", text: "infinity", want: "2027-12-31", wantNone: true},
			{name: "finds no date in 0000-00-00, which no calendar has", text: "0000-00-00 00:00:00", want: "2027-12-31", wantNone: true},
			{name: "finds no date in a day its month has not", text: "2026-02-30", want: "2027-12-31", wantNone: true},
			{name: "finds no date in a year of five digits", text: "12026-03-04", want: "2027-12-31", wantNone: true},
			{name: "finds no date in a number that only starts as one", text: "2026-03-041", want: "2027-12-31", wantNone: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, ok := dayOf(tt.text); ok == tt.wantNone {
					t.Errorf("dayOf(%q) found a date: %v, want %v", tt.text, ok, !tt.wantNone)
				}
				if got := withDay(tt.text, day); got != tt.want {
					t.Errorf("withDay(%q) = %q, want %q", tt.text, got, tt.want)
				}
			})
		}
	})

	t.Run("of JSON", func(t *testing.T) {
		// open starts the edit of the cell of the document, in the value panel.
		open := func(t *testing.T) (*cells, *edits) {
			t.Helper()
			w := newCells(t)
			w.edit(`{"a":1}`)
			e := w.p.result.edits
			if e.doc == nil || !w.p.inspector.open {
				t.Fatalf("the value panel is open %v and edits the cell %v, want both", w.p.inspector.open, e.doc != nil)
			}
			return w, e
		}
		t.Run("opens the value panel on the value laid out over several lines, with the keyboard in it", func(t *testing.T) {
			_, e := open(t)
			if got, want := e.doc.text.Buffer.String(), "{\n  \"a\": 1\n}"; got != want || !e.doc.text.Focused() || e.doc.text.ReadOnly {
				t.Errorf("the panel holds %q, focused %v, read-only %v, want %q to type in", got, e.doc.text.Focused(), e.doc.text.ReadOnly, want)
			}
		})
		t.Run("makes the text the pending edit as it was typed, with Apply", func(t *testing.T) {
			w, _ := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("[1,  2]")
			w.click(locales.ValueApply())
			w.wantPending(colDoc, "[1,  2]")
			if !w.p.inspector.open {
				t.Error("the value panel closed")
			}
		})
		t.Run("makes the text the pending edit with Cmd+Enter, and reads no rows again", func(t *testing.T) {
			w, _ := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("null")
			w.tester.Key(ui.Cmd, ui.KeyEnter)
			w.wantPending(colDoc, "null")
			if w.p.running {
				t.Error("the rows are being read again")
			}
		})
		t.Run("applies no text that is not JSON, says where it stops being JSON and stays open", func(t *testing.T) {
			w, e := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("{\"a\": 1,\n \"b\": x}")
			w.click(locales.ValueApply())
			if e.doc == nil || e.count() != 0 {
				t.Fatalf("the panel edits the cell %v, with %d edits, want it open and none", e.doc != nil, e.count())
			}
			if want := locales.ValueNotJSON(2, 7); e.doc.err != want || !w.tester.HasText(want) {
				t.Errorf("the panel says %q, want %q", e.doc.err, want)
			}
		})
		t.Run("commits nothing while the panel holds a text that is not JSON", func(t *testing.T) {
			w, e := open(t)
			w.tester.Type("x")
			w.p.result.setCell(cell{0, colNote}, text("other"))
			w.p.commit()
			if w.p.running || len(*w.written) != 0 || e.doc == nil || e.doc.err == "" {
				t.Errorf("committing %v, wrote %+v, the panel edits the cell %v, want it open on what is wrong", w.p.running, *w.written, e.doc != nil)
			}
		})
		t.Run("leaves the cell as it was for Escape, and gives the keyboard back to the rows", func(t *testing.T) {
			w, _ := open(t)
			w.tester.Type("x")
			w.tester.Key(0, ui.KeyEscape)
			w.wantUnchanged()
			w.tester.Key(0, ui.KeyEnter)
			if w.p.result.edits.doc == nil {
				t.Error("Enter after it opened no editor, so the rows have no keyboard")
			}
		})
		t.Run("applies the text before a commit, which writes it with the other changes", func(t *testing.T) {
			w, e := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("[]")
			if e.count() != 0 {
				t.Fatalf("the text is an edit before it is applied: %v", e.cells)
			}
			w.p.commit()
			// The commit shows first, and then the rows it reads again.
			w.wait()
			w.wait()
			want := []statement{
				{sql: "BEGIN"},
				{sql: `UPDATE "public"."events" SET "doc" = $1 WHERE "id" = $2`, args: []driver.Value{text("[]"), text("1")}},
				{sql: "COMMIT"},
			}
			if !reflect.DeepEqual(*w.written, want) {
				t.Errorf("wrote %+v, want %+v", *w.written, want)
			}
		})
		t.Run("keeps the rows from being read again while it holds a text that was typed", func(t *testing.T) {
			w, _ := open(t)
			if w.p.unsaved() {
				t.Fatal("the rows cannot be read again though nothing was typed")
			}
			w.tester.Type("x")
			if !w.p.unsaved() {
				t.Error("the rows can be read again, which would lose the text")
			}
		})
		t.Run("keeps the text typed in it when another cell is set to NULL", func(t *testing.T) {
			w, e := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("[7]")
			w.menu("infinity", locales.EditSetNull())
			if got, _ := w.pending(colDoc); got != text("[7]") || e.doc != nil {
				t.Errorf("the document is %+v, the panel still edits %v, want [7]", got, e.doc != nil)
			}
			if got, _ := w.pending(colEnds); got != null {
				t.Errorf("the other cell is %+v, want NULL", got)
			}
		})
		t.Run("keeps a text that is not JSON, and says where it stops being JSON, in place of", func(t *testing.T) {
			tests := []struct {
				name string
				// do is what the user does while the panel holds the text.
				do func(w *cells)
			}{
				{name: "editing another cell", do: func(w *cells) { w.click("infinity"); w.tester.Key(0, ui.KeyEnter) }},
				{name: "setting another cell to NULL", do: func(w *cells) { w.menu("infinity", locales.EditSetNull()) }},
				{name: "adding a row", do: func(w *cells) { w.click(locales.EditAddRow()) }},
				{name: "duplicating a row", do: func(w *cells) { w.menu("infinity", locales.EditDuplicateRow()) }},
				{name: "deleting a row", do: func(w *cells) { w.menu("infinity", locales.EditDeleteRow()) }},
				{name: "sorting the rows by a header", do: func(w *cells) { w.click("note") }},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w, e := open(t)
					w.tester.Type("x")
					tt.do(w)
					w.tester.Frame()
					r := w.p.result
					if e.doc == nil || e.at != (cell{0, colDoc}) || e.doc.text.Buffer.String() != "x{\n  \"a\": 1\n}" {
						t.Fatalf("the panel edits the document %v at %v, want it to keep the text", e.doc != nil, e.at)
					}
					if want := locales.ValueNotJSON(1, 1); e.doc.err != want || !w.tester.HasText(want) {
						t.Errorf("the panel says %q, want %q", e.doc.err, want)
					}
					if e.count() != 0 || len(r.sort) != 0 || w.p.running {
						t.Errorf("the edits are %v with %d new rows, the order %v, reading %v, want nothing done", e.cells, len(e.inserted), r.sort, w.p.running)
					}
					if !e.doc.text.Focused() {
						t.Error("the editor of the panel does not have the keyboard")
					}
				})
			}
		})
		t.Run("applies its text before the rows are sorted by a header, which sorts those read and reads none again", func(t *testing.T) {
			w, e := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("[]")
			w.click("note")
			w.tester.Frame()
			w.wantPending(colDoc, "[]")
			if r := w.p.result; w.p.running || len(r.sort) != 1 || e.doc != nil {
				t.Errorf("reading %v, the order %v, the panel still edits %v, want the rows read sorted by note", w.p.running, r.sort, e.doc != nil)
			}
		})
		t.Run("ends as the rows are read again, which a text typed into it would not outlast", func(t *testing.T) {
			w, e := open(t)
			w.p.Reload()
			if e.doc != nil || e.editing {
				t.Error("the panel still edits the cell while the rows are being read")
			}
			w.wait()
		})
		t.Run("leaves the keyboard out of the rows as they are read again, for the field that asked for them to keep it", func(t *testing.T) {
			w, _ := open(t)
			w.p.Reload()
			w.tester.Frame()
			w.tester.Frame()
			if w.rowsFocused() {
				t.Error("the rows took the keyboard")
			}
			w.wait()
		})
		t.Run("gives the keyboard back to the rows once its text is applied by", func(t *testing.T) {
			tests := []struct {
				name string
				do   func(w *cells)
			}{
				{name: "Apply", do: func(w *cells) { w.click(locales.ValueApply()) }},
				{name: "setting another cell to NULL", do: func(w *cells) { w.menu("infinity", locales.EditSetNull()) }},
				{name: "adding a row", do: func(w *cells) { w.click(locales.EditAddRow()) }},
				{name: "duplicating a row", do: func(w *cells) { w.menu("infinity", locales.EditDuplicateRow()) }},
				{name: "deleting a row", do: func(w *cells) { w.menu("infinity", locales.EditDeleteRow()) }},
				{name: "sorting the rows by a header", do: func(w *cells) { w.click("note") }},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w, e := open(t)
					w.tester.Key(ui.Cmd, ui.KeyA)
					w.tester.Type("[7]")
					tt.do(w)
					w.tester.Frame()
					w.tester.Frame()
					if got, _ := w.pending(colDoc); e.doc != nil || e.count() == 0 {
						t.Fatalf("the document is %+v, the panel still edits %v, want the text applied", got, e.doc != nil)
					}
					if !w.rowsFocused() {
						t.Error("the rows do not have the keyboard")
					}
				})
			}
		})
		t.Run("has the keyboard again after Apply refuses its text, for the text to be put right or dropped with Escape", func(t *testing.T) {
			w, e := open(t)
			w.tester.Type("x")
			w.click(locales.ValueApply())
			w.tester.Frame()
			if e.doc == nil || !e.doc.text.Focused() {
				t.Fatalf("the panel edits the cell %v, want it to, with the keyboard", e.doc != nil)
			}
			w.tester.Type("y")
			if got := e.doc.text.Buffer.String(); !strings.HasPrefix(got, "yx{") {
				t.Errorf("typing gave %q, want the letter where the text stops being JSON", got)
			}
			w.tester.Key(0, ui.KeyEscape)
			w.wantUnchanged()
		})
		t.Run("closes with the panel for the button that shows and hides it, which drops the text", func(t *testing.T) {
			w, e := open(t)
			w.tester.Type("x")
			toggle, ok := w.tester.AccessByRole(ui.RoleButton, locales.ResultValue())
			if !ok {
				t.Fatal("the window has no button for the value panel")
			}
			w.tester.ClickAt(toggle.Bounds.X+toggle.Bounds.W/2, toggle.Bounds.Y+toggle.Bounds.H/2)
			w.tester.Frame()
			if w.p.inspector.open || e.doc != nil {
				t.Errorf("the panel is open %v and edits the cell %v, want neither", w.p.inspector.open, e.doc != nil)
			}
			w.wantUnchanged()
		})
		t.Run("keeps its message to two lines and its buttons whole in a narrow window", func(t *testing.T) {
			for _, width := range []int{380, 720, 900} {
				w, _ := open(t)
				w.tester.SetSize(width, 500)
				w.tester.Type("x")
				w.tester.Key(ui.Cmd, ui.KeyEnter)
				w.tester.Frame()
				said, ok := w.tester.Find(locales.ValueNotJSON(1, 1))
				apply, _ := w.tester.Find(locales.ValueApply())
				cancel, _ := w.tester.Find(locales.CommonCancel())
				if !ok || said.H > 40 || said.W < 60 {
					t.Errorf("at %d wide the message is %v, want it on a line or two", width, said)
				}
				if apply.W == 0 || apply.X+apply.W > float32(width) || cancel.W == 0 || cancel.X+cancel.W > apply.X && cancel.Y+cancel.H > apply.Y {
					t.Errorf("at %d wide Cancel is %v and Apply %v, want both whole, one beside or above the other", width, cancel, apply)
				}
				// The editor has what is above the message, which is most of the panel.
				if said.Y < 300 || apply.Y < said.Y+said.H {
					t.Errorf("at %d wide the message is %v and Apply %v, want them at the foot of the panel, the message first", width, said, apply)
				}
			}
		})
		t.Run("leaves the cell as it was for Cancel", func(t *testing.T) {
			w, _ := open(t)
			w.tester.Type("[]")
			w.click(locales.CommonCancel())
			w.wantUnchanged()
		})
		t.Run("records no edit when nothing was typed, though the panel lays the value out", func(t *testing.T) {
			w, _ := open(t)
			w.click(locales.ValueApply())
			w.wantUnchanged()
		})
		t.Run("stays on the cell it edits while the keys go to another cell", func(t *testing.T) {
			w, _ := open(t)
			w.tester.Key(ui.Cmd, ui.KeyA)
			w.tester.Type("{}")
			w.click("infinity")
			w.click(locales.ValueApply())
			w.wantPending(colDoc, "{}")
		})

		tests := []struct {
			name string
			text string
			// wantLine and wantColumn are where the text stops being JSON, and 0 for a text that is JSON.
			wantLine, wantColumn int
		}{
			{name: "takes an object", text: `{"a": [1, null]}`},
			{name: "takes a number alone", text: `12`},
			{name: "takes a number past what a float holds", text: `123456789012345678901234567890`},
			{name: "takes space around the value", text: " {}\n"},
			{name: "stops at a name without quotes", text: `{a: 1}`, wantLine: 1, wantColumn: 2},
			{name: "stops at the end of a text that ends too soon", text: `{"a": 1`, wantLine: 1, wantColumn: 8},
			{name: "stops at the start of an empty text", text: ``, wantLine: 1, wantColumn: 1},
			{name: "stops at a comma before the end", text: `[1,]`, wantLine: 1, wantColumn: 4},
			{name: "stops at what follows the value", text: `{} {}`, wantLine: 1, wantColumn: 4},
			{name: "counts the lines before it", text: "{\n  \"a\": 1,\n  b\n}", wantLine: 3, wantColumn: 3},
			{name: "counts characters, not bytes", text: `["日本語", x]`, wantLine: 1, wantColumn: 9},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				at, bad := notJSON(tt.text)
				line, column := 0, 0
				if bad {
					line, column = position(tt.text, at)
				}
				if line != tt.wantLine || column != tt.wantColumn {
					t.Errorf("stops at line %d, column %d, want %d and %d", line, column, tt.wantLine, tt.wantColumn)
				}
			})
		}
	})

	t.Run("leave Set NULL in the menu of a cell of each", func(t *testing.T) {
		tests := []struct {
			name string
			// cell is the text of the cell whose menu is opened, and col its column.
			cell string
			col  int
		}{
			{name: "sets a boolean to NULL", cell: "true", col: colDone},
			{name: "sets an enum to NULL", cell: "ok", col: colMood},
			{name: "sets a date to NULL", cell: "2026-03-04 05:06:07+09", col: colAt},
			{name: "sets JSON to NULL", cell: `{"a":1}`, col: colDoc},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				w := newCells(t)
				if err := w.tester.RightClick(tt.cell); err != nil {
					t.Fatal(err)
				}
				if err := w.tester.ChooseMenuItem(locales.EditSetNull()); err != nil {
					t.Fatal(err)
				}
				w.tester.Frame()
				if got, ok := w.pending(tt.col); !ok || got != null {
					t.Errorf("the edit is %v (set: %v), want NULL", got, ok)
				}
			})
		}
		t.Run("sets JSON to NULL while the value panel edits it, which drops what was typed", func(t *testing.T) {
			w := newCells(t)
			w.edit(`{"a":1}`)
			w.tester.Type("x")
			w.menu(`{"a":1}`, locales.EditSetNull())
			if got, _ := w.pending(colDoc); got != null || w.p.result.edits.doc != nil {
				t.Errorf("the edit is %v, the panel still edits %v, want NULL", got, w.p.result.edits.doc != nil)
			}
		})
	})

	t.Run("are those of a new row too", func(t *testing.T) {
		// begin adds a row and opens the editor of its cell in the column col, which shows DEFAULT as the others do.
		begin := func(t *testing.T, col int) (*cells, *edits) {
			t.Helper()
			w := newCells(t)
			r := w.p.result
			r.addRow()
			w.p.beginEdit(r, cell{0, col})
			w.tester.Frame()
			return w, r.edits
		}
		// want is what a commit writes for the new row.
		insert := func(column string, v string) []statement {
			return []statement{{sql: `INSERT INTO "public"."events" ("` + column + `") VALUES ($1)`, args: []driver.Value{text(v)}}}
		}
		t.Run("gives a boolean the value chosen in its list", func(t *testing.T) {
			w, e := begin(t, colDone)
			w.click("false")
			if got, want := e.statements(testDriver{}, w.p.result.rows), insert("done", "false"); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
		t.Run("leaves an enum to its default when its list is closed", func(t *testing.T) {
			w, e := begin(t, colMood)
			w.tester.Key(0, ui.KeyEscape)
			if e.editing || e.inserted[0][colMood] != nil {
				t.Errorf("still editing %v, the cell is %v, want it left to its default", e.editing, e.inserted[0][colMood])
			}
		})
		t.Run("gives a date the day chosen in the calendar, alone", func(t *testing.T) {
			w, e := begin(t, colAt)
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEnter)
			w.tester.Key(0, ui.KeyEnter)
			want := insert("at", w.tester.Now().Format("2006-01-02"))
			if got := e.statements(testDriver{}, w.p.result.rows); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
		t.Run("leaves a date to its default when its calendar is closed with no day chosen", func(t *testing.T) {
			w, e := begin(t, colAt)
			w.click(locales.EditCalendar())
			w.tester.Key(0, ui.KeyEscape)
			w.click("infinity")
			w.tester.Frame()
			if e.editing || e.inserted[0][colAt] != nil {
				t.Errorf("still editing %v, the cell is %v, want it left to its default", e.editing, e.inserted[0][colAt])
			}
		})
		t.Run("gives JSON the text applied in the value panel", func(t *testing.T) {
			w, e := begin(t, colDoc)
			if e.doc == nil {
				t.Fatal("the value panel does not edit the cell")
			}
			w.tester.Type(`{"n": 1}`)
			w.click(locales.ValueApply())
			if got, want := e.statements(testDriver{}, w.p.result.rows), insert("doc", `{"n": 1}`); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	})

	t.Run("go to a value by the letters typed", func(t *testing.T) {
		values := []string{"draft", "Active", "archived", "out_of_stock", "日本"}
		tests := []struct {
			name  string
			typed string
			// want is "" where no value starts so.
			want string
		}{
			{name: "goes to the first value that starts with the letter", typed: "a", want: "Active"},
			{name: "goes to the value that starts with all the letters", typed: "ar", want: "archived"},
			{name: "takes a letter of either case", typed: "AC", want: "Active"},
			{name: "goes to a value by a character that is no letter of English", typed: "日", want: "日本"},
			{name: "starts anew from the last letter when the letters lead nowhere", typed: "dro", want: "out_of_stock"},
			{name: "stays where it is when no value starts with the letter", typed: "z"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got, ok := startingWith(values, tt.typed); got != tt.want || ok != (tt.want != "") {
					t.Errorf("got %q, %v, want %q", got, ok, tt.want)
				}
			})
		}
	})
}
