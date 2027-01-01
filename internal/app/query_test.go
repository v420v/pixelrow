package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/locales"
)

func TestRunningAQuery(t *testing.T) {
	// The query is one a user could have written to read a table of more rows than a result keeps.
	const sql = "SELECT * FROM users"
	p, queries, wait := tablePane(t, testDriver{}, maxRows+500)
	p.table = nil
	p.start(sql, 0)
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

	t.Run("of rows scanned out of the database at a cost each", func(t *testing.T) {
		p, _, wait := tablePane(t, keysDriver{}, maxRows+500)
		p.table = nil
		p.start("SHOW KEYS", 0)
		wait()
		r := p.result
		t.Run("stops reading at the rows a result keeps, and says so", func(t *testing.T) {
			if len(r.rows) != maxRows || !r.stopped || r.total != maxRows {
				t.Errorf("kept %d rows of %d read, stopped %v, want %d read and stopped", len(r.rows), r.total, r.stopped, maxRows)
			}
			if got, want := r.summary(), locales.ResultStopped(maxRows); !strings.HasPrefix(got, want) {
				t.Errorf("the status line says %q, want %q", got, want)
			}
		})
		t.Run("reads to the end where the rows are no more than a result keeps", func(t *testing.T) {
			p, _, wait := tablePane(t, keysDriver{}, maxRows)
			p.table = nil
			p.start("SHOW KEYS", 0)
			wait()
			if r := p.result; len(r.rows) != maxRows || r.stopped {
				t.Errorf("kept %d rows, stopped %v, want %d and not stopped", len(r.rows), r.stopped, maxRows)
			}
		})
	})
}
