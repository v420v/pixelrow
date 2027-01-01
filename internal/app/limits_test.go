package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
)

func TestRowLimits(t *testing.T) {
	t.Run("of the result of a query", func(t *testing.T) {
		p, _, wait := tablePane(t, testDriver{}, 700)
		p.table = nil
		limits := config.Results{MaxRows: 200}
		p.limits = &limits
		p.start("SELECT * FROM users", 0)
		wait()
		// Each rule starts from where the one before it left the pane.
		t.Run("keeps as many rows as the config file names, and counts the rest", func(t *testing.T) {
			if r := p.result; len(r.rows) != 200 || r.total != 700 {
				t.Errorf("kept %d rows of %d, want 200 of 700", len(r.rows), r.total)
			}
		})
		t.Run("leaves the result that shows as it is when the number changes", func(t *testing.T) {
			limits.MaxRows = 300
			if r := p.result; len(r.rows) != 200 {
				t.Errorf("kept %d rows, want the 200 it had", len(r.rows))
			}
		})
		t.Run("keeps the new number of rows from the next run on", func(t *testing.T) {
			p.start("SELECT * FROM users", 0)
			wait()
			if r := p.result; len(r.rows) != 300 || r.total != 700 {
				t.Errorf("kept %d rows of %d, want 300 of 700", len(r.rows), r.total)
			}
		})
		t.Run("keeps the app's own thousand when the config file names none any more", func(t *testing.T) {
			limits.MaxRows = 0
			p.start("SELECT * FROM users", 0)
			wait()
			if r := p.result; len(r.rows) != 700 || r.total != 700 {
				t.Errorf("kept %d rows of %d, want all 700", len(r.rows), r.total)
			}
		})
	})

	t.Run("of rows scanned at a cost each stops reading at the number the config file names", func(t *testing.T) {
		p, _, wait := tablePane(t, keysDriver{}, 700)
		p.limits = &config.Results{MaxRows: 200}
		p.Reload()
		wait()
		if r := p.result; len(r.rows) != 200 || !r.stopped {
			t.Errorf("kept %d rows, stopped %v, want 200 and stopped", len(r.rows), r.stopped)
		}
	})

	t.Run("of the rows of a table", func(t *testing.T) {
		const all = `SELECT * FROM "public"."users"`
		p, queries, wait := tablePane(t, testDriver{}, 120)
		p.limits = &config.Results{PageRows: 50}
		last := func() string { return (*queries)[len(*queries)-1] }
		// Each rule starts from where the one before it left the pane.
		t.Run("loads as many at first as the config file names", func(t *testing.T) {
			p.Reload()
			wait()
			if want := all + ` ORDER BY "id" LIMIT 50 OFFSET 0`; last() != want || len(p.result.rows) != 50 || !p.result.more {
				t.Errorf("asked %q and read %d rows, more %v, want %q", last(), len(p.result.rows), p.result.more, want)
			}
		})
		t.Run("loads as many again from where the last ended", func(t *testing.T) {
			p.loadMore()
			wait()
			if want := all + ` ORDER BY "id" LIMIT 50 OFFSET 50`; last() != want || len(p.result.rows) != 100 || !p.result.more {
				t.Errorf("asked %q and read %d rows, more %v, want %q", last(), len(p.result.rows), p.result.more, want)
			}
		})
		t.Run("takes a page that comes short as the last", func(t *testing.T) {
			p.loadMore()
			wait()
			if len(p.result.rows) != 120 || p.result.more {
				t.Errorf("read %d rows, more %v, want 120 and no more", len(p.result.rows), p.result.more)
			}
		})
	})

	t.Run("are read again from the config file without a restart", func(t *testing.T) {
		const conn = "[connections.a]\nhost = \"h\"\n"
		path := filepath.Join(t.TempDir(), "config.toml")
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(conn)
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 800, 500)
		tester.Frame()
		a.newQuery("a")
		tester.Frame()
		p := a.tabs[0].pane
		if p.rowLimit() != maxRows || p.pageRows() != tablePage {
			t.Errorf("got %d and %d, want the app's own %d and %d", p.rowLimit(), p.pageRows(), maxRows, tablePage)
		}
		write(conn + "[results]\nmax_rows = 5000\npage_rows = 500\n")
		a.connections.reload()
		if p.rowLimit() != 5000 || p.pageRows() != 500 {
			t.Errorf("got %d and %d, want 5000 and 500", p.rowLimit(), p.pageRows())
		}
	})
}
