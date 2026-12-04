package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

// sorted is the order the pane last asked the database for the rows of its table in.
type sorted struct {
	order ui.SortOrder
	// from is the result the rows were asked again from, until the one that answers has taken its table over.
	from *result
	// stay is set where the rows that answer are left as far down as those of from were.
	stay bool
}

// sortBy puts the rows of r in the order its header was clicked into.
// The rows of the pane's table are read again in that order from its database, which knows them all, and any others are sorted here.
func (p *QueryPane) sortBy(c *ui.Context, r *result) {
	col, err := strconv.Atoi(r.sort.Column)
	// A page on its way would arrive out of order, and a commit ends by reading the rows again.
	if err != nil || col < 0 || col >= len(r.cols) || p.busy() {
		r.sort = r.sortWas
		return
	}
	r.sortWas = r.sort
	if r.query != nil && p.table.paged {
		// The order is the table's from here on: of the rows a commit reads again, and of those an export writes.
		p.table.order, p.table.descending = r.cols[col].Name, r.sort.Descending
		r.query.Order, r.query.Descending = p.table.order, p.table.descending
		p.sorted.order = r.sort
		// Edits not yet committed would be lost to the rows read again, so the rows read are sorted then.
		if r.edits.count() == 0 {
			p.loadTable(tablePage, false)
			return
		}
	}
	// Rows read after these would not be in their order.
	p.stopStream()
	r.more, r.stopped = false, r.stopped || r.more
	r.sortRows(col, r.sort.Descending)
	c.Invalidate()
}

// sortRows sorts the rows read by the values they were read with in col, and keeps the edits on the rows they were made to.
// The rows not yet committed stay above them.
func (r *result) sortRows(col int, descending bool) {
	if r.edits != nil && r.edits.editing {
		r.endEdit(true)
	}
	number := r.cols[col].Kind == driver.KindNumber
	order := make([]int, len(r.rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		n := compareValues(r.rows[a][col], r.rows[b][col], number)
		if descending {
			return -n
		}
		return n
	})
	rows, to := make([][]driver.Value, len(order)), make([]int, len(order))
	for i, from := range order {
		rows[i], to[from] = r.rows[from], i
	}
	r.rows = rows
	if e := r.edits; e != nil {
		cells, deleted := make(map[cell]driver.Value, len(e.cells)), make(map[int]bool, len(e.deleted))
		for at, v := range e.cells {
			cells[cell{to[at.row], at.col}] = v
		}
		for row := range e.deleted {
			deleted[to[row]] = true
		}
		e.cells, e.deleted = cells, deleted
	}
	// What was chosen was chosen by its place, which is now another row's.
	r.chosen.Clear()
	r.row = -1
}

// compareValues orders NULL after every value, as PostgreSQL does, and numbers by what they are worth where both are numbers.
func compareValues(a, b driver.Value, number bool) int {
	switch {
	case a.Null && b.Null:
		return 0
	case a.Null:
		return 1
	case b.Null:
		return -1
	}
	if number {
		x, errX := strconv.ParseFloat(a.Text, 64)
		y, errY := strconv.ParseFloat(b.Text, 64)
		if n := cmp.Compare(x, y); errX == nil && errY == nil && n != 0 {
			return n
		}
	}
	return strings.Compare(a.Text, b.Text)
}

// inherit gives r, rows of the pane's table, the header of the order they were asked for in.
// It takes over the table of the rows they replace too, which keeps its columns as wide and as far sideways as the user left them.
func (p *QueryPane) inherit(r *result) {
	if r.query == nil {
		return
	}
	if r.sort == (ui.SortOrder{}) {
		r.sort, r.sortWas = p.sorted.order, p.sorted.order
	}
	old := p.sorted.from
	if old == nil || old == r {
		return
	}
	if len(old.cols) == len(r.cols) {
		r.id, r.table = old.id, old.table
		if !p.sorted.stay {
			r.table.ScrollTo(0, ui.Start)
		}
	}
	p.sorted.from, p.sorted.stay = nil, false
}
