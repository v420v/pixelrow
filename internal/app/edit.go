package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// tableRef is the table a pane was opened for, and what its rows are read under.
type tableRef struct {
	schema, table string
	drv           driver.Driver
	// paged is set where the database takes a condition, an order and a page, as drv.Select reports.
	paged bool
	// where is the condition the rows are read under, as the user wrote it after the word WHERE, or "" for every row.
	// What the field of the condition holds, the pane's editor, becomes it once entered.
	where string
	// query shows the query the rows on screen were read with while queryOpen is set, and is made when it opens.
	query     *editor.State
	queryOpen bool
	// suggesting is set while the field shows completions, which take Enter then.
	suggesting bool
	// order is the columns the database sorts the rows by, the first of them first, or none for the order of their keys.
	order []driver.Order
}

// cell is a place in a result: the row counts the rows read, or those shown, as its use says.
type cell struct{ row, col int }

// edits are the changes made to a result's rows and not yet committed to its table.
type edits struct {
	// table is the quoted name of the table, and columns the names of its columns, as the result has them.
	table   string
	columns []string
	// key lists the columns of the primary key, which tell a row from the others.
	key []int
	// locked marks the columns whose text is not what the database takes back, and those it takes no value for.
	locked []bool

	// cells holds the new values, by row read.
	cells   map[cell]driver.Value
	deleted map[int]bool
	// inserted are the new rows, the newest first, shown above the rows read. A nil value is left to its default.
	inserted [][]*driver.Value

	// values holds for each column the values it takes, or nil for one that takes any, and kinds what each column holds.
	// They choose the editor of a cell: a list of the values, the value panel for JSON, and a text input for the rest.
	values [][]string
	kinds  []driver.ColumnKind
	// timeOnly marks the columns of a time of day, which take no date: an empty cell of one gets no calendar.
	timeOnly []bool

	// editing is set while the cell at, of the rows shown, is edited from draft.
	editing bool
	at      cell
	draft   string
	// focused is set once the text input had the focus, so that losing it ends the edit.
	focused  bool
	list     listEdit
	calendar calendarEdit
	// doc is the text of the value panel while it edits the cell, and nil for a cell edited in the grid.
	doc *docEdit
	// back is set as an edit in the value panel ends, for the next build of the rows to take the keyboard back.
	back bool

	// err is why the last commit failed.
	err error
}

// newEdits returns nil for a result that cannot be edited: one without the table's columns, or of a table without a primary key.
func newEdits(t *tableRef, info *driver.TableInfo, cols []driver.Column) *edits {
	if len(cols) != len(info.Columns) {
		return nil
	}
	e := &edits{
		table:   t.drv.QuoteIdent(t.schema) + "." + t.drv.QuoteIdent(t.table),
		locked:  make([]bool, len(cols)),
		cells:   map[cell]driver.Value{},
		deleted: map[int]bool{},
	}
	for i, col := range info.Columns {
		if col.Name != cols[i].Name {
			return nil
		}
		e.columns = append(e.columns, col.Name)
		e.values = append(e.values, col.Values)
		e.kinds = append(e.kinds, cols[i].Kind)
		e.timeOnly = append(e.timeOnly, col.TimeOnly)
		// binary values show as hex, which MySQL would store as text. Parse them per driver to edit them.
		// A generated column takes no value at all.
		e.locked[i] = cols[i].Kind == driver.KindBinary || col.Generated
		if col.PrimaryKey {
			e.key = append(e.key, i)
		}
	}
	if len(e.key) == 0 {
		return nil
	}
	return e
}

func (e *edits) count() int {
	if e == nil {
		return 0
	}
	return len(e.cells) + len(e.deleted) + len(e.inserted)
}

func (e *edits) reset() {
	clear(e.cells)
	clear(e.deleted)
	e.inserted, e.editing, e.doc, e.err = nil, false, nil, nil
}

// statement is one change to the table, with the values of its placeholders.
type statement struct {
	sql  string
	args []driver.Value
}

// statements returns what commits the edits to the table, given the rows read.
func (e *edits) statements(drv driver.Driver, rows [][]driver.Value) []statement {
	// where names the row by the key it was read with, after the args before it.
	where := func(row int, args []driver.Value) (string, []driver.Value) {
		var parts []string
		for _, col := range e.key {
			args = append(args, rows[row][col])
			parts = append(parts, drv.QuoteIdent(e.columns[col])+" = "+drv.Placeholder(len(args)))
		}
		return " WHERE " + strings.Join(parts, " AND "), args
	}

	var out []statement
	for _, row := range slices.Sorted(maps.Keys(e.deleted)) {
		cond, args := where(row, nil)
		out = append(out, statement{"DELETE FROM " + e.table + cond, args})
	}

	changed := map[int][]int{}
	for at := range e.cells {
		if !e.deleted[at.row] {
			changed[at.row] = append(changed[at.row], at.col)
		}
	}
	for _, row := range slices.Sorted(maps.Keys(changed)) {
		var sets []string
		var args []driver.Value
		for _, col := range slices.Sorted(slices.Values(changed[row])) {
			args = append(args, e.cells[cell{row, col}])
			sets = append(sets, drv.QuoteIdent(e.columns[col])+" = "+drv.Placeholder(len(args)))
		}
		cond, args := where(row, args)
		out = append(out, statement{"UPDATE " + e.table + " SET " + strings.Join(sets, ", ") + cond, args})
	}

	for _, row := range slices.Backward(e.inserted) {
		var names, values []string
		var args []driver.Value
		for col, v := range row {
			if v != nil {
				args = append(args, *v)
				names = append(names, drv.QuoteIdent(e.columns[col]))
				values = append(values, drv.Placeholder(len(args)))
			}
		}
		if len(names) == 0 {
			out = append(out, statement{drv.InsertDefaults(e.table), nil})
			continue
		}
		out = append(out, statement{"INSERT INTO " + e.table + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")", args})
	}
	return out
}

// shown returns the number of rows the table shows: the new rows, then the rows read.
func (r *result) shown() int {
	if r.edits == nil {
		return len(r.rows)
	}
	return len(r.edits.inserted) + len(r.rows)
}

// settable reports whether the cell at, of the rows shown, can be given a value.
func (r *result) settable(at cell) bool {
	e := r.edits
	if e == nil || at.row < 0 || at.row >= r.shown() || at.col < 0 || at.col >= len(e.columns) {
		return false
	}
	return !e.locked[at.col] && !e.deleted[at.row-len(e.inserted)]
}

// editable reports whether the value of the cell at can be changed by typing, which starts from its text.
// A binary value in a column that takes values, as any of SQLite may hold a blob, shows a text that is not what to write back.
func (r *result) editable(at cell) bool {
	return r.settable(at) && !r.valueAt(at).Binary
}

func (r *result) setCell(at cell, v driver.Value) {
	e := r.edits
	if !r.settable(at) {
		return
	}
	if at.row < len(e.inserted) {
		e.inserted[at.row][at.col] = &v
		return
	}
	at.row -= len(e.inserted)
	if r.rows[at.row][at.col] == v {
		delete(e.cells, at)
	} else {
		e.cells[at] = v
	}
}

func (r *result) beginEdit(at cell) {
	e := r.edits
	if !r.editable(at) {
		return
	}
	if !r.closeEdit() {
		return
	}
	// A new cell left to its default starts empty, as NULL does.
	v := r.valueAt(at)
	e.editing, e.at, e.focused, e.draft = true, at, false, v.Text
	e.list, e.calendar, e.doc = listEdit{}, calendarEdit{}, nil
	// The editor of this cell takes the keyboard, not the rows.
	e.back = false
	switch e.editor(at.col) {
	case editList:
		from := listValue{text: v.Text, set: !v.Null}
		e.list = listEdit{open: true, from: from, value: from}
	case editDoc:
		e.doc = newDocEdit(v)
	}
}

// closeEdit ends the edit of a cell, keeping what its editor holds, for what is about to change the rows or edit another cell.
// It reports false, and leaves the edit as it is, for a text typed into the value panel that is not JSON, which the panel then says.
func (r *result) closeEdit() bool {
	e := r.edits
	if e == nil || !e.editing {
		return true
	}
	if e.doc != nil {
		if !e.doc.check() {
			return false
		}
		e.back = true
	}
	r.endEdit(true)
	return true
}

// A list keeps only a value that was chosen, and the value panel a text that was typed in, which closeEdit has checked.
func (r *result) endEdit(keep bool) {
	e := r.edits
	if e == nil || !e.editing {
		return
	}
	e.editing = false
	doc := e.doc
	e.doc = nil
	e.unfill()
	switch {
	case !keep:
		return
	case doc != nil:
		if !doc.typed() {
			return
		}
		e.draft = doc.text.Buffer.String()
	case e.editor(e.at.col) == editList:
		if e.list.value == e.list.from {
			return
		}
		e.draft = e.list.value.text
	// A look at the calendar of a cell that holds nothing is no edit of it.
	case e.calendar.looked && e.draft == "" && r.valueAt(e.at).Null:
		return
	}
	r.setCell(e.at, driver.Value{Text: e.draft})
}

func (r *result) addRow() {
	e := r.edits
	if !r.closeEdit() {
		return
	}
	e.inserted = append([][]*driver.Value{make([]*driver.Value, len(e.columns))}, e.inserted...)
	// The rows chosen are held by their place, which the new row moved.
	r.chosen.Clear()
	r.row = -1
	r.table.ScrollTo(0, ui.Start)
}

// duplicateRows adds a new row for each of the rows chosen, or for the row clicked when it is not one of them, with its values as they show.
// The columns of the key are left to their defaults, so that a key the database makes is a new one, and so are those that cannot be edited.
// A binary value in a column that can be is left out alone, as its text would be stored in place of its bytes.
func (r *result) duplicateRows(clicked int) {
	e := r.edits
	if !r.closeEdit() {
		return
	}
	rows := []int{clicked}
	if r.chosen.Has(clicked) {
		rows = slices.Sorted(r.chosen.All())
	}
	var copies [][]*driver.Value
	for _, row := range rows {
		if row < 0 || row >= r.shown() {
			continue
		}
		values := make([]*driver.Value, len(e.columns))
		for col := range values {
			if e.locked[col] || slices.Contains(e.key, col) {
				continue
			}
			if row < len(e.inserted) {
				if v := e.inserted[row][col]; v != nil {
					values[col] = new(*v)
				}
				continue
			}
			at := cell{row - len(e.inserted), col}
			v, edited := e.cells[at]
			if !edited {
				v = r.rows[at.row][at.col]
			}
			if v.Binary {
				continue
			}
			values[col] = &v
		}
		copies = append(copies, values)
	}
	// The newest row is first and committed last, so the copies are committed in the order of their rows.
	slices.Reverse(copies)
	e.inserted = append(copies, e.inserted...)
	// The rows chosen are held by their place, which the new rows moved.
	r.chosen.Clear()
	r.row = -1
	r.table.ScrollTo(0, ui.Start)
}

// deleteRows marks the rows chosen, or the row clicked when it is not one of them, as deleted, or as kept when the row clicked was deleted.
// A new row is dropped instead.
func (r *result) deleteRows(clicked int) {
	e := r.edits
	if !r.closeEdit() {
		return
	}
	rows := []int{clicked}
	if r.chosen.Has(clicked) {
		rows = slices.Sorted(r.chosen.All())
	}
	remove := !e.deleted[clicked-len(e.inserted)]
	created := len(e.inserted)
	for _, row := range slices.Backward(rows) {
		switch {
		case row >= r.shown():
		case row >= len(e.inserted) && remove:
			e.deleted[row-len(e.inserted)] = true
		case row >= len(e.inserted):
			delete(e.deleted, row-len(e.inserted))
		case remove:
			e.inserted = slices.Delete(e.inserted, row, row+1)
		}
	}
	if len(e.inserted) != created {
		r.chosen.Clear()
		r.row = -1
	}
}

func (r *result) drawn(s string, col int) string {
	width := r.columns[col].Width
	if set, ok := r.table.Columns.Widths[r.columns[col].ID]; ok {
		width = set
	}
	return cut(s, width)
}

// cut returns the start of s that a cell of this width draws: more runes than show in it, and no more.
// Laying out the whole of each long value took seconds when a tab came to the front. The inspector shows the whole value.
func cut(s string, width float32) string {
	// No glyph of the cells' font is this narrow, so what is cut is out of sight.
	runes := int(width) / 4
	if len(s) <= runes {
		return s
	}
	n := 0
	for i := range s {
		if n == runes {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

// cellView builds the cell at, of the rows shown.
func (p *QueryPane) cellView(c *ui.Context, r *result, at cell) {
	t := c.Theme()
	e := r.edits
	if e != nil && e.editing && e.at == at {
		switch e.editor(at.col) {
		case editList:
			if p.listCell(c, r) {
				return
			}
		case editText:
			p.textCell(c, r)
			return
		}
	}

	created := 0
	if e != nil {
		created = len(e.inserted)
	}
	var v driver.Value
	color := t.Text
	deleted := false
	if at.row < created {
		set := e.inserted[at.row][at.col]
		if set == nil {
			ui.Text(c, "DEFAULT").Italic().TextColor(t.Success).Font(monospace).FontSize(smallText).SingleLine()
			return
		}
		v, color = *set, t.Success
	} else {
		at.row -= created
		v = r.rows[at.row][at.col]
		if e != nil {
			if edited, ok := e.cells[at]; ok {
				v, color = edited, t.Warning
			}
			if deleted = e.deleted[at.row]; deleted {
				color = t.Danger
			}
		}
		at.row += created
	}
	value := func() ui.Element {
		text := ui.Text(c, r.drawn(v.Text, at.col))
		if v.Null {
			text = ui.Text(c, "NULL").Italic()
			if color == t.Text {
				color = t.TextMuted
			}
		}
		if deleted {
			text.Strikethrough()
		}
		return text.TextColor(color).Font(monospace).FontSize(smallText).SingleLine()
	}
	if r.links[at.col] != nil {
		p.linkedCell(c, r, at, value)
		return
	}
	value()
}

// cellMenu is the context menu of the cells of a result: what copies them, and with editing what changes them.
func (p *QueryPane) cellMenu(c *ui.Context, r *result, editing bool) func(m *ui.Menu, row, col int) {
	// col is the table's, which counts the numbers of the rows as its first column.
	return func(m *ui.Menu, row, col int) {
		if col == 0 {
			// The menu of a number is that of its row: every column of the rows chosen, which the click that opened it made this row alone unless it was one of them.
			rows, _ := r.chosenCells(cell{}, false)
			cols := make([]int, len(r.cols))
			for i := range cols {
				cols[i] = i
			}
			r.copyItems(c, m, rows, cols)
			if editing {
				m.Separator()
				r.rowItems(m, row)
			}
			return
		}
		at := cell{row, col - 1}
		rows, cols := r.chosenCells(at, true)
		r.copyItems(c, m, rows, cols)
		// The click that opened the menu put the keys on its cell, which is the one the panel shows.
		if m.Item(locales.EditViewValue()).Chosen() {
			p.inspector.open = true
		}
		if to, ok := p.target(r, at); ok && m.Item(locales.EditOpenReferenced()).Chosen() {
			p.follow(to.schema, to.table, to.cond)
		}
		if !editing {
			return
		}
		m.Separator()
		if m.Item(locales.EditEdit()).Disabled(!r.editable(at)).Chosen() {
			p.beginEdit(r, at)
		}
		if m.Item(locales.EditSetNull()).Disabled(!r.settable(at)).Chosen() {
			// NULL takes the place of what the cell's own editor holds, and another cell's editor keeps what it holds.
			if e := r.edits; e.editing && e.at == at {
				r.endEdit(false)
			} else if !r.closeEdit() {
				return
			}
			r.setCell(at, driver.Value{Null: true})
		}
		m.Separator()
		r.rowItems(m, row)
	}
}

func (r *result) rowItems(m *ui.Menu, row int) {
	e := r.edits
	if m.Item(locales.EditAddRow()).Chosen() {
		r.addRow()
	}
	if m.Item(locales.EditDuplicateRow()).Chosen() {
		r.duplicateRows(row)
	}
	if e.deleted[row-len(e.inserted)] {
		if m.Item(locales.EditRestoreRow()).Chosen() {
			r.deleteRows(row)
		}
	} else if m.Item(locales.EditDeleteRow()).Danger().Chosen() {
		r.deleteRows(row)
	}
}

// editBar builds the buttons that add a row and that commit or discard the edits, at the end of the status bar.
func (p *QueryPane) editBar(c *ui.Context, r *result) {
	t := c.Theme()
	e := r.edits
	iconButton(c, iconPlus, locales.EditAddRow()).OnClick(r.addRow)
	n := e.count()
	if n == 0 {
		return
	}
	ui.Text(c, locales.EditChanges(n)).TextColor(t.Warning).SingleLine()
	ui.Button(c, locales.EditDiscard()).Height(24).OnClick(e.reset)
	ui.PrimaryButton(c, locales.EditCommit()).Height(24).Tooltip(locales.EditCommitTip()).OnClick(p.commit)
}

// commit writes the edits of the result shown to its table in one transaction, and reads the table again.
func (p *QueryPane) commit() {
	r := p.result
	if r == nil || r.edits == nil || p.busy() {
		return
	}
	e := r.edits
	// A text in the value panel that is not JSON stays there, with what is wrong with it, and nothing is written.
	if e.doc != nil && !p.applyDoc(r) {
		return
	}
	if e.count() == 0 {
		return
	}
	r.endEdit(true)
	e.err = nil
	stmts := e.statements(p.table.drv, r.rows)

	ctx, cancel := context.WithCancel(context.Background())
	p.running, p.cancel = true, cancel
	go func() {
		p.session.Lock()
		err := p.apply(ctx, stmts)
		p.dropDeadConn(err)
		p.session.Unlock()
		p.update(func() {
			p.running = false
			closing := p.closing
			p.settle()
			if err != nil {
				e.err = err
				return
			}
			e.reset()
			if !closing {
				// As many rows as were read, left where they are, so that the user is not taken back from where they were.
				p.loadTable(max(len(r.rows), p.pageRows()), true)
			}
		})
	}()
}

func (p *QueryPane) apply(ctx context.Context, stmts []statement) error {
	if err := p.connect(ctx); err != nil {
		return err
	}
	if _, err := p.conn.Exec(ctx, "BEGIN"); err != nil {
		return err
	}
	for _, s := range stmts {
		n, err := p.conn.Exec(ctx, s.sql, s.args...)
		// A row gone since it was read changes no row and is not reported: MySQL also counts 0 for a row
		// that already had the values. Compare what was read in WHERE to catch edits made elsewhere.
		if err == nil && n > 1 {
			err = fmt.Errorf("%s would change %s rows instead of one", s.sql, strconv.FormatInt(n, 10))
		}
		if err != nil {
			// The cancel that stopped the statement must not stop its rollback.
			undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			p.conn.Exec(undo, "ROLLBACK")
			cancel()
			return err
		}
	}
	_, err := p.conn.Exec(ctx, "COMMIT")
	return err
}
