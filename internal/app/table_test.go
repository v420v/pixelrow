package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// tableConn is a session on a table of rows rows, each an id and a name, that keeps the queries it is asked.
type tableConn struct {
	driver.Conn
	rows    int
	queries *[]string
	// scanned is set for rows that cost the database a scan each, as tableRows then reports.
	scanned bool
	// fails, if not nil, is what the next query fails with, once.
	fails *error
}

var pageOf = regexp.MustCompile(`LIMIT (\d+) OFFSET (\d+)$`)

func (tableConn) Describe(context.Context, string, string) (*driver.TableInfo, error) {
	return &driver.TableInfo{Columns: []driver.ColumnInfo{{Name: "id", PrimaryKey: true}, {Name: "name"}}}, nil
}

// Query answers with the rows of the page sql asks for, or with them all when it asks for none.
func (c tableConn) Query(_ context.Context, sql string) (driver.Results, error) {
	*c.queries = append(*c.queries, sql)
	if c.fails != nil && *c.fails != nil {
		err := *c.fails
		*c.fails = nil
		return nil, err
	}
	from, to := 0, c.rows
	if m := pageOf.FindStringSubmatch(sql); m != nil {
		limit, _ := strconv.Atoi(m[1])
		offset, _ := strconv.Atoi(m[2])
		from, to = min(offset, c.rows), min(offset+limit, c.rows)
	}
	return &tableRows{next: from, end: to, scanned: c.scanned}, nil
}

func (tableConn) Exec(context.Context, string, ...driver.Value) (int64, error) { return 1, nil }

func (tableConn) Close() error { return nil }

func (tableConn) Ping(context.Context) error { return nil }

// tableRows are the rows of tableConn from next to end.
type tableRows struct {
	driver.Results
	next, end int
	scanned   bool
	// set counts the calls of NextResultSet.
	set int
}

func (r *tableRows) NextResultSet() bool      { r.set++; return r.set == 1 }
func (r *tableRows) Columns() []driver.Column { return columns("id", "name") }
func (r *tableRows) Next() bool               { r.next++; return r.next <= r.end }
func (r *tableRows) Row() []driver.Value {
	return []driver.Value{text(strconv.Itoa(r.next)), text("user" + strconv.Itoa(r.next))}
}
func (r *tableRows) Command() string { return "SELECT" }
func (r *tableRows) Scanning() bool  { return r.scanned }
func (r *tableRows) Err() error      { return nil }
func (r *tableRows) Close() error    { return nil }

// tablePane returns a pane on the table users, of rows rows, that has read nothing yet.
// queries are those it has asked its database, and wait returns once it has shown what it last asked for.
func tablePane(t *testing.T, drv driver.Driver, rows int) (p *QueryPane, queries *[]string, wait func()) {
	t.Helper()
	queries = new([]string)
	// What the pane hands back is run by the test, as the app runs it on the thread of its views.
	shows := make(chan func(), 8)
	_, paged := drv.Select(driver.Query{})
	// The rows of a database that takes no page are scanned out of it.
	open := func(context.Context) (driver.Conn, error) {
		return tableConn{rows: rows, queries: queries, scanned: !paged}, nil
	}
	p = NewQueryPane(drv, open, func(fn func()) { shows <- fn })
	p.SetTable(&tableRef{schema: "public", table: "users", drv: drv, paged: paged}, "")
	wait = func() {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the pane showed nothing")
		}
	}
	return p, queries, wait
}

func TestRowsOfATable(t *testing.T) {
	const all = `SELECT * FROM "public"."users"`

	t.Run("of a database of SQL", func(t *testing.T) {
		p, queries, wait := tablePane(t, testDriver{}, 250)
		tester := ui.NewTester(p.View, 600, 400)
		// last is the query the pane asked last.
		last := func() string { return (*queries)[len(*queries)-1] }
		// Each step starts from where the one before it left the pane.
		t.Run("are read a hundred at first, in the order of the key of the table", func(t *testing.T) {
			p.Reload()
			wait()
			if want := all + ` ORDER BY "id" LIMIT 100 OFFSET 0`; last() != want || len(p.result.rows) != 100 {
				t.Errorf("asked %q and read %d rows, want %q", last(), len(p.result.rows), want)
			}
		})
		t.Run("are read a hundred more when the end of those read comes into view", func(t *testing.T) {
			p.loadMore()
			wait()
			if want := all + ` ORDER BY "id" LIMIT 100 OFFSET 100`; last() != want || len(p.result.rows) != 200 {
				t.Errorf("asked %q and read %d rows, want %q", last(), len(p.result.rows), want)
			}
		})
		t.Run("are read again as far as they were read once an edit is committed", func(t *testing.T) {
			p.result.edits.deleted = map[int]bool{0: true}
			p.commit()
			// The commit shows first, and then the rows it reads again.
			wait()
			wait()
			if want := all + ` ORDER BY "id" LIMIT 200 OFFSET 0`; last() != want || len(p.result.rows) != 200 {
				t.Errorf("asked %q and read %d rows, want %q", last(), len(p.result.rows), want)
			}
		})
		t.Run("are asked for no more once a page comes short", func(t *testing.T) {
			p.loadMore()
			wait()
			asked := len(*queries)
			p.loadMore()
			if len(p.result.rows) != 250 || len(*queries) != asked || p.busy() {
				t.Errorf("read %d rows and asked %d more queries", len(p.result.rows), len(*queries)-asked)
			}
		})
		t.Run("are read again from the first under the condition entered", func(t *testing.T) {
			tester.Frame()
			if err := tester.Click(locales.TableFilter()); err != nil {
				t.Fatal(err)
			}
			tester.Type("where id > 1 -- some")
			tester.Key(0, ui.KeyEnter)
			wait()
			if want := all + " WHERE (id > 1 -- some\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; last() != want {
				t.Errorf("asked %q want %q", last(), want)
			}
		})
		t.Run("show the whole query they were read with at the button of the field", func(t *testing.T) {
			tester.Frame()
			if err := tester.Click(locales.TableQuery()); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			want := all + " WHERE (id > 1 -- some\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"
			if got := p.table.query.Buffer.String(); !p.table.queryOpen || got != want {
				t.Errorf("open %v, showing %q want %q", p.table.queryOpen, got, want)
			}
			tester.Key(0, ui.KeyEscape)
			tester.Frame()
		})
		t.Run("are read again in the order of a header clicked, by the database", func(t *testing.T) {
			tester.Frame()
			if err := tester.Click("name"); err != nil {
				t.Fatal(err)
			}
			wait()
			if want := all + " WHERE (id > 1 -- some\n) ORDER BY \"name\", \"id\" LIMIT 100 OFFSET 0"; last() != want {
				t.Errorf("asked %q want %q", last(), want)
			}
		})
		t.Run("are read the other way on the second click of the header", func(t *testing.T) {
			tester.Frame()
			if err := tester.Click("name"); err != nil {
				t.Fatal(err)
			}
			wait()
			if want := all + " WHERE (id > 1 -- some\n) ORDER BY \"name\" DESC, \"id\" LIMIT 100 OFFSET 0"; last() != want {
				t.Errorf("asked %q want %q", last(), want)
			}
		})
		// The second header is not the key's, which the query orders by after the others in any case.
		heldSteps := []struct {
			name   string
			mods   ui.Modifiers
			header string
			// want is how the query orders the rows, and columns how many headers show an order.
			want    string
			columns int
		}{
			{name: "are read in the order of another header alone on a plain click of it", header: "id", want: `"id"`, columns: 1},
			{name: "are sorted by a second column, where the first is equal, on a Shift-click of its header", mods: ui.Shift, header: "name", want: `"id", "name"`, columns: 2},
			{name: "are read the other way in the second column on its second Shift-click", mods: ui.Shift, header: "name", want: `"id", "name" DESC`, columns: 2},
			{name: "are sorted by the first column alone again on the third Shift-click of the second", mods: ui.Shift, header: "name", want: `"id"`, columns: 1},
			{name: "are read the other way in the only column on a Shift-click of it", mods: ui.Shift, header: "id", want: `"id" DESC`, columns: 1},
			{name: "are read in the order of the key again once no header is in the order", mods: ui.Shift, header: "id", want: `"id"`},
			// The steps after these start from the order the rows had before them.
			{name: "are read in the order of a header clicked after no header was in the order", header: "name", want: `"name", "id"`, columns: 1},
			{name: "are read the other way on the second click of that header", header: "name", want: `"name" DESC, "id"`, columns: 1},
		}
		for _, tt := range heldSteps {
			t.Run(tt.name, func(t *testing.T) {
				tester.Frame()
				asked := len(*queries)
				if err := tester.ClickWith(tt.mods, tt.header); err != nil {
					t.Fatal(err)
				}
				wait()
				tester.Frame()
				want := all + " WHERE (id > 1 -- some\n) ORDER BY " + tt.want + " LIMIT 100 OFFSET 0"
				if last() != want || len(*queries) != asked+1 || len(p.result.sort) != tt.columns {
					t.Errorf("asked %q, %d queries, with %d headers in the order\nwant  %q, 1 query, with %d", last(), len(*queries)-asked, len(p.result.sort), want, tt.columns)
				}
			})
		}
		t.Run("are all written by an export, under the condition and in the order shown, on a session of its own", func(t *testing.T) {
			read, _, _ := p.exportRows(p.result)
			var out strings.Builder
			var n atomic.Int64
			if err := read(context.Background(), newRowWriter(&out, formatCSV, true), &n); err != nil {
				t.Fatal(err)
			}
			if want := all + " WHERE (id > 1 -- some\n) ORDER BY \"name\" DESC, \"id\""; last() != want || n.Load() != 250 {
				t.Errorf("asked %q and wrote %d rows, want %q and 250", last(), n.Load(), want)
			}
		})
		t.Run("are sorted as read while they have edits another query would lose, and no page more is asked for", func(t *testing.T) {
			r := p.result
			r.edits.deleted = map[int]bool{0: true}
			asked := len(*queries)
			tester.Frame()
			if err := tester.Click("id"); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			p.loadMore()
			if len(*queries) != asked || r.more || !r.stopped {
				t.Errorf("asked %d more queries, more %v, stopped %v", len(*queries)-asked, r.more, r.stopped)
			}
			// The ids are text, so the second click, which sorts them from the last, puts 99 first.
			if err := tester.Click("id"); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			if got := r.rows[0][0].Text; got != "99" {
				t.Errorf("the first row is %s, not 99", got)
			}
		})
		t.Run("are written by an export in the order last clicked, though it was sorted here", func(t *testing.T) {
			read, _, _ := p.exportRows(p.result)
			var n atomic.Int64
			if err := read(context.Background(), newRowWriter(io.Discard, formatCSV, true), &n); err != nil {
				t.Fatal(err)
			}
			if want := all + " WHERE (id > 1 -- some\n) ORDER BY \"id\" DESC"; last() != want {
				t.Errorf("asked %q want %q", last(), want)
			}
		})
	})

	t.Run("of a database that takes no condition, order or page", func(t *testing.T) {
		p, queries, wait := tablePane(t, keysDriver{}, 250)
		tester := ui.NewTester(p.View, 600, 400)
		p.Reload()
		wait()
		tester.Frame()
		t.Run("are read at once", func(t *testing.T) {
			if want := []string{"SHOW KEYS users"}; !slices.Equal(*queries, want) || len(p.result.rows) != 250 || p.result.more {
				t.Errorf("asked %q and read %d rows, want %q and 250", *queries, len(p.result.rows), want)
			}
		})
		t.Run("have no field for a condition", func(t *testing.T) {
			if tester.HasText(locales.TableFilter()) {
				t.Error("the pane shows the field")
			}
		})
		t.Run("are sorted as read by a click on a header", func(t *testing.T) {
			if err := tester.Click("name"); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			if err := tester.Click("name"); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			if len(*queries) != 1 || p.result.rows[0][1].Text != "user99" {
				t.Errorf("asked %d queries, and the first row is %s", len(*queries), p.result.rows[0][1].Text)
			}
		})
	})

	t.Run("after a page that fails", func(t *testing.T) {
		p, queries, wait := tablePane(t, testDriver{}, 250)
		fails := new(error)
		open := p.open
		p.open = func(ctx context.Context) (driver.Conn, error) {
			conn, err := open(ctx)
			c := conn.(tableConn)
			c.fails = fails
			return c, err
		}
		p.Reload()
		wait()
		*fails = errors.New("the server went away")
		p.loadMore()
		wait()
		r := p.result
		t.Run("stay as they were read, with what went wrong in place of their count", func(t *testing.T) {
			if len(r.rows) != 100 || r.err != nil || r.pageErr == nil {
				t.Errorf("read %d rows, err %v, pageErr %v", len(r.rows), r.err, r.pageErr)
			}
		})
		t.Run("are asked for no more until they are read again", func(t *testing.T) {
			asked := len(*queries)
			p.loadMore()
			if len(*queries) != asked || p.busy() {
				t.Errorf("asked %d more queries", len(*queries)-asked)
			}
			p.Reload()
			wait()
			if p.result.pageErr != nil || !p.result.more {
				t.Errorf("pageErr %v, more %v", p.result.pageErr, p.result.more)
			}
		})
	})

	t.Run("under a condition typed but not entered", func(t *testing.T) {
		p, queries, wait := tablePane(t, testDriver{}, 3)
		p.editor.Buffer.Set(" id = 2 ")
		p.Reload()
		wait()
		t.Run("are read under it when they are read again", func(t *testing.T) {
			if want := all + " WHERE (id = 2\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; (*queries)[0] != want {
				t.Errorf("asked %q want %q", (*queries)[0], want)
			}
		})
		t.Run("are written by an export as read, with no query, when all of them were read", func(t *testing.T) {
			read, kept, _ := p.exportRows(p.result)
			var n atomic.Int64
			if err := read(context.Background(), newRowWriter(io.Discard, formatCSV, true), &n); err != nil {
				t.Fatal(err)
			}
			if len(*queries) != 1 || kept != 3 || n.Load() != 3 {
				t.Errorf("asked %d queries, kept %d and wrote %d rows", len(*queries), kept, n.Load())
			}
		})
	})

	t.Run("of such a database with more than a result keeps", func(t *testing.T) {
		p, _, wait := tablePane(t, keysDriver{}, maxRows+500)
		p.Reload()
		wait()
		t.Run("are read as far as a result keeps, and said to go on", func(t *testing.T) {
			if r := p.result; len(r.rows) != maxRows || !r.stopped || r.more {
				t.Errorf("read %d rows, stopped %v, more %v", len(r.rows), r.stopped, r.more)
			}
		})
		t.Run("are all written by an export", func(t *testing.T) {
			read, _, _ := p.exportRows(p.result)
			var n atomic.Int64
			if err := read(context.Background(), newRowWriter(io.Discard, formatCSV, true), &n); err != nil || n.Load() != maxRows+500 {
				t.Errorf("wrote %d rows: %v", n.Load(), err)
			}
		})
	})

	t.Run("that a foreign key points at", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		queries := new([]string)
		shows := make(chan func(), 8)
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: tableConn{rows: 3, queries: queries}}},
			ConfigPath: path,
			Update:     func(fn func()) { shows <- fn },
		})
		wait := func() {
			t.Helper()
			select {
			case show := <-shows:
				show()
			case <-time.After(5 * time.Second):
				t.Fatal("the tab showed nothing")
			}
		}
		a.openRows("free", "", "public", "users", `"id" = 2`)
		wait()
		t.Run("are read under the condition of the key", func(t *testing.T) {
			if want := all + " WHERE (\"id\" = 2\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; !slices.Contains(*queries, want) {
				t.Errorf("asked %q want %q", *queries, want)
			}
		})
		t.Run("are read under the condition of another key in the tab the table already has", func(t *testing.T) {
			a.openRows("free", "", "public", "users", `"id" = 3`)
			wait()
			if want := all + " WHERE (\"id\" = 3\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; (*queries)[len(*queries)-1] != want || len(a.tabs) != 1 {
				t.Errorf("asked %q in %d tabs, want %q in one", *queries, len(a.tabs), want)
			}
			a.openRows("free", "", "public", "users", `"id" = 2`)
			wait()
		})
		t.Run("show the condition in its field, to change", func(t *testing.T) {
			if got := a.tabs[a.active].pane.editor.Buffer.String(); got != `WHERE "id" = 2` {
				t.Errorf("the field holds %q", got)
			}
		})
	})
}

// connDriver is testDriver whose sessions are all conn.
type connDriver struct {
	testDriver
	conn driver.Conn
}

func (d connDriver) Open(context.Context, driver.Config) (driver.Conn, error) { return d.conn, nil }

func TestConditionOfATable(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "is what follows the word WHERE", text: "WHERE age > 20", want: "age > 20"},
		{name: "takes the word in any case", text: "where age > 20", want: "age > 20"},
		{name: "leaves out the space around it", text: "  WHERE\n age > 20 ", want: "age > 20"},
		{name: "takes a parenthesis right after the word", text: "WHERE(age > 20)", want: "(age > 20)"},
		{name: "is read as written when the word is left out", text: "age > 20", want: "age > 20"},
		{name: "is none when only the word is written", text: "WHERE", want: ""},
		{name: "keeps a column whose name starts with where", text: "where_from = 1", want: "where_from = 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := condition(tt.text); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}

	t.Run("is completed as the end of the query of its table", func(t *testing.T) {
		p, _, _ := tablePane(t, testDriver{}, 3)
		var text string
		var caret int
		p.Complete = func(sql string, offset int, _ func(int, []editor.Completion)) { text, caret = sql, offset }
		p.editor.Buffer.Set("WHERE na")
		p.offer(len("WHERE na"))
		want := `SELECT * FROM "public"."users" WHERE na`
		if text != want || caret != len(want) {
			t.Errorf("asked for %q at %d, want %q at its end", text, caret, want)
		}
		p.editor.Buffer.Set("na")
		p.offer(len("na"))
		if text != want {
			t.Errorf("asked for %q without the word, want %q", text, want)
		}
	})
}
