package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

// sorted is the order the pane last asked the database for.
type sorted struct {
	// sql is the query that asked, and suffix what was put at its end to ask.
	sql, suffix string
	order       ui.SortOrder
	// from is the result whose header asked, until the one that answers has taken its table over.
	from *result
}

// sortBy puts the rows of r in the order its header was clicked into.
// Rows all read are sorted here, and those of the pane's table with more to read by the database, which knows them all.
func (p *QueryPane) sortBy(c *ui.Context, r *result) {
	col, err := strconv.Atoi(r.sort.Column)
	// A page on its way would arrive out of order, and a commit ends by reading the rows again.
	if err != nil || col < 0 || col >= len(r.cols) || p.busy() {
		r.sort = r.sortWas
		return
	}
	r.sortWas = r.sort
	if s, ok := p.ordered(r, col); ok {
		s.from = r
		p.sorted = s
		p.SetText(s.sql)
		p.Run(s.sql)
		return
	}
	// Rows read after these would not be in their order.
	p.stopStream()
	r.sortRows(col, r.sort.Descending)
	c.Invalidate()
}

// ordered returns the query that reads the rows of r in the order of its header, when the database can be asked for it:
// r holds rows of the pane's table with more to read, nothing of it is edited, and its query can take an ORDER BY at its end.
func (p *QueryPane) ordered(r *result, col int) (sorted, bool) {
	if p.table == nil || r.stream == nil && !r.stopped || r.edits.count() > 0 {
		return sorted{}, false
	}
	base := strings.TrimRight(strings.TrimSpace(r.sql), "; \t\r\n")
	// The order asked for before is replaced, not added to.
	if p.sorted.suffix != "" {
		base = strings.TrimSuffix(base, p.sorted.suffix)
	}
	// Only a SELECT takes an ORDER BY, which the commands of a database that is not SQL's are not.
	if !p.table.selects(base) || !strings.HasPrefix(strings.ToUpper(base), "SELECT ") {
		return sorted{}, false
	}
	// A word that only looks like one of these sorts the rows read instead, which breaks nothing.
	rest := strings.ToLower(strings.TrimPrefix(base, p.table.sql))
	for _, word := range []string{"order by", "limit", "offset", "fetch", "for ", "--", "/*"} {
		if strings.Contains(rest, word) {
			return sorted{}, false
		}
	}
	suffix := " ORDER BY " + p.table.drv.QuoteIdent(r.cols[col].Name)
	if r.sort.Descending {
		suffix += " DESC"
	}
	return sorted{sql: base + suffix, suffix: suffix, order: r.sort}, true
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

// inherit gives r, the rows the database put in order, the header that asked for them.
// It takes over the table they were asked from too, which keeps its columns as wide and as far sideways as the user left them.
func (p *QueryPane) inherit(r *result) {
	if r.sort != (ui.SortOrder{}) || r.sql != p.sorted.sql {
		return
	}
	r.sort, r.sortWas = p.sorted.order, p.sorted.order
	if old := p.sorted.from; old != nil && len(old.cols) == len(r.cols) {
		r.id, r.table = old.id, old.table
		r.table.ScrollTo(0, ui.Start)
	}
	p.sorted.from = nil
}
