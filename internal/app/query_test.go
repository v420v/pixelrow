package app

import (
	"slices"
	"testing"
)

func TestRunningAQuery(t *testing.T) {
	// The query is one a user could have written to read a table of more rows than a result keeps.
	const sql = "SELECT * FROM users"
	p, queries, wait := tablePane(t, testDriver{}, maxRows+500)
	p.table = nil
	p.start(sql)
	wait()
	r := p.result

	t.Run("runs the query once, as it was written", func(t *testing.T) {
		if want := []string{sql}; !slices.Equal(*queries, want) {
			t.Errorf("got %q want %q", *queries, want)
		}
	})
	t.Run("reads its rows to the last, and keeps the first of them", func(t *testing.T) {
		if len(r.rows) != maxRows || r.total != maxRows+500 {
			t.Errorf("kept %d rows of %d, want %d of %d", len(r.rows), r.total, maxRows, maxRows+500)
		}
	})
	t.Run("asks the database nothing more as the rows are scrolled to their end", func(t *testing.T) {
		p.loadMore()
		if len(*queries) != 1 || p.busy() {
			t.Errorf("asked %d queries, busy %v", len(*queries), p.busy())
		}
	})
	t.Run("offers no row for editing, whatever table it reads", func(t *testing.T) {
		if r.edits != nil || r.editable(cell{0, 1}) {
			t.Error("a cell can be given a value")
		}
	})
}
