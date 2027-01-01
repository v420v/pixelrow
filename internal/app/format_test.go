package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestCounts(t *testing.T) {
	t.Run("in figures", func(t *testing.T) {
		tests := []struct {
			name string
			n    int
			want string
		}{
			{name: "write zero as it is", want: "0"},
			{name: "write one digit as it is", n: 7, want: "7"},
			{name: "write three digits without a comma", n: 999, want: "999"},
			{name: "set the thousands apart with a comma", n: 1000, want: "1,000"},
			{name: "set the thousands of five digits apart", n: 12345, want: "12,345"},
			{name: "set the thousands of six digits apart", n: 123456, want: "123,456"},
			{name: "set the millions apart too", n: 1234567, want: "1,234,567"},
			{name: "set every three digits of a billion apart", n: 1000000000, want: "1,000,000,000"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := group(tt.n); got != tt.want {
					t.Errorf("group(%d) = %s, want %s", tt.n, got, tt.want)
				}
			})
		}
	})

	// The catalogs count in the words of each language, with the thousands set apart.
	t.Run("in the words of a language", func(t *testing.T) {
		tests := []struct {
			name string
			got  string
			want string
		}{
			{name: "say rows of no row", got: locales.ResultRows(0), want: "0 rows"},
			{name: "say row of one", got: locales.ResultRows(1), want: "1 row"},
			{name: "say rows of two", got: locales.ResultRows(2), want: "2 rows"},
			{name: "set the thousands of rows apart", got: locales.ResultRows(1500), want: "1,500 rows"},
			{name: "say column of one more", got: locales.RelationsMoreColumns(1), want: "1 more column"},
			{name: "say columns of several more", got: locales.RelationsMoreColumns(3), want: "3 more columns"},
			{name: "have one word for a row and for rows in Japanese", got: locales.In("ja").ResultRows(1), want: "1 行"},
			{name: "set the thousands of rows apart in Japanese", got: locales.In("ja").ResultRows(1500), want: "1,500 行"},
			{name: "say how many more columns in Japanese", got: locales.In("ja").RelationsMoreColumns(3), want: "他 3 カラム"},
			{name: "say how many of the rows are shown", got: locales.ResultShowingFirst(1000, 25000), want: "Showing first 1,000 of 25,000 rows"},
			{name: "say how many of the rows are shown in Japanese", got: locales.In("ja").ResultShowingFirst(1000, 25000), want: "25,000 行のうち最初の 1,000 行を表示"},
			{name: "say row of one exported, and the file it went to", got: locales.ExportDone(1, "a.csv"), want: "Exported 1 row to a.csv"},
			{name: "say how many rows were exported in Japanese", got: locales.In("ja").ExportDone(1200, "a.csv"), want: "1,200 行を a.csv にエクスポートしました"},
			{name: "say table refers of one", got: locales.RelationsReferTo(1), want: "1 table refers to it"},
			{name: "say tables refer of two", got: locales.RelationsReferTo(2), want: "2 tables refer to it"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if tt.got != tt.want {
					t.Errorf("got %q, want %q", tt.got, tt.want)
				}
			})
		}
	})
}

func TestTimeTaken(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "shows no time as 0 ms", want: "0 ms"},
		{name: "shows less than a millisecond as 0 ms", d: 500 * time.Microsecond, want: "0 ms"},
		{name: "shows milliseconds whole", d: 42 * time.Millisecond, want: "42 ms"},
		{name: "stays in milliseconds below a second", d: 999 * time.Millisecond, want: "999 ms"},
		{name: "shows a second with two decimals", d: time.Second, want: "1.00 s"},
		{name: "shows a part of a second in its decimals", d: 1500 * time.Millisecond, want: "1.50 s"},
		{name: "stays in seconds past a minute", d: 90 * time.Second, want: "90.00 s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatElapsed(tt.d); got != tt.want {
				t.Errorf("formatElapsed(%v) = %s, want %s", tt.d, got, tt.want)
			}
		})
	}
}

func TestFileSize(t *testing.T) {
	tests := []struct {
		name string
		n    int64
		want string
	}{
		{name: "shows an empty file as 0 B", want: "0 B"},
		{name: "stays in bytes below 1024", n: 1023, want: "1023 B"},
		{name: "shows 1024 bytes as a kilobyte", n: 1024, want: "1.0 KB"},
		{name: "shows a part of a kilobyte in one decimal", n: 1536, want: "1.5 KB"},
		{name: "stays in kilobytes a byte below a megabyte", n: 1<<20 - 1, want: "1024.0 KB"},
		{name: "shows 1024 kilobytes as a megabyte", n: 1 << 20, want: "1.0 MB"},
		{name: "shows megabytes with one decimal", n: 5 << 20, want: "5.0 MB"},
		{name: "shows a gigabyte with two decimals", n: 1 << 30, want: "1.00 GB"},
		{name: "shows a part of a gigabyte in its decimals", n: 3 << 29, want: "1.50 GB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatBytes(tt.n); got != tt.want {
				t.Errorf("formatBytes(%d) = %s, want %s", tt.n, got, tt.want)
			}
		})
	}
}

func TestDumpSuggestedName(t *testing.T) {
	tests := []struct {
		name string
		form dumpForm
		want string
	}{
		{name: "names the connection and the schema, as a SQL file", form: dumpForm{schema: "public"}, want: "local-public.sql"},
		{name: "names the table of a dump of one table", form: dumpForm{schema: "public", table: "users"}, want: "local-public.users.sql"},
		{name: "ends in .gz when the dump is to be compressed", form: dumpForm{schema: "public", gzip: true}, want: "local-public.sql.gz"},
		{name: "ends in .dump for an archive in the custom format", form: dumpForm{schema: "public", custom: true}, want: "local-public.dump"},
		{name: "ends in .dump alone for an archive, which is compressed already", form: dumpForm{schema: "public", custom: true, gzip: true}, want: "local-public.dump"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.form.conf.Name = "local"
			if got := tt.form.fileName(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDumpSavedPath(t *testing.T) {
	tests := []struct {
		name   string
		gzip   bool
		custom bool
		path   string
		want   string
	}{
		{name: "saves where the user chose", path: "/tmp/shop.sql", want: "/tmp/shop.sql"},
		{name: "saves an archive where the user chose, with no ending added", gzip: true, custom: true, path: "/tmp/shop.dump", want: "/tmp/shop.dump"},
		{name: "keeps the ending of a dump to compress", gzip: true, path: "/tmp/shop.sql.gz", want: "/tmp/shop.sql.gz"},
		{name: "adds .gz to a dump to compress whose name lost it", gzip: true, path: "/tmp/backup.sql", want: "/tmp/backup.sql.gz"},
		{name: "takes an ending in capitals as it is", gzip: true, path: "/tmp/SHOP.SQL.GZ", want: "/tmp/SHOP.SQL.GZ"},
		{name: "leaves a name ending in .gz that the user typed, which compresses the dump too", path: "/tmp/shop.sql.gz", want: "/tmp/shop.sql.gz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := dumpForm{gzip: tt.gzip, custom: tt.custom}
			if got := f.saved(tt.path); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDumpFileName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "keeps what a file name can hold", in: "local-public.users_2", want: "local-public.users_2"},
		{name: "replaces a space with an underscore", in: "my db", want: "my_db"},
		{name: "replaces slashes", in: "a/b\\c", want: "a_b_c"},
		{name: "replaces what a shell reads", in: "a;b$c", want: "a_b_c"},
		{name: "replaces other scripts a rune at a time", in: "日本", want: "__"},
		{name: "is empty for an empty name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileName(tt.in); got != tt.want {
				t.Errorf("fileName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "says Canceled of a query that was canceled",
			err:  context.Canceled,
			want: "Canceled",
		},
		{
			name: "says Canceled of a canceled query that is wrapped",
			err:  fmt.Errorf("query: %w", context.Canceled),
			want: "Canceled",
		},
		{
			name: "shows an error of the app as it is",
			err:  errors.New("connection refused"),
			want: "connection refused",
		},
		{
			name: "marks an error of the database as ERROR",
			err:  &driver.Error{Message: "relation \"x\" does not exist"},
			want: `ERROR: relation "x" does not exist`,
		},
		{
			name: "adds the detail the database gives",
			err:  &driver.Error{Message: "duplicate key", Detail: "Key (id)=(1) already exists."},
			want: "ERROR: duplicate key · Key (id)=(1) already exists.",
		},
		{
			name: "adds the hint the database gives",
			err:  &driver.Error{Message: "column \"nmae\" does not exist", Hint: "Perhaps you meant \"name\"."},
			want: `ERROR: column "nmae" does not exist · Hint: Perhaps you meant "name".`,
		},
		{
			name: "adds the detail and then the hint",
			err:  &driver.Error{Message: "m", Detail: "d", Hint: "h"},
			want: "ERROR: m · d · Hint: h",
		},
		{
			name: "shows an error of the database that is wrapped without what wraps it",
			err:  fmt.Errorf("commit: %w", &driver.Error{Message: "m"}),
			want: "ERROR: m",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errorText(tt.err); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSidebarSearch(t *testing.T) {
	tests := []struct {
		name string
		in   string
		// query is what is searched for, in lower case as the sidebar passes it.
		query string
		// want is set where the name is found.
		want bool
	}{
		{name: "finds a name by its start", in: "customers", query: "cust", want: true},
		{name: "finds a name by its middle", in: "customers", query: "tome", want: true},
		{name: "finds a name written in upper case", in: "Customers", query: "cust", want: true},
		{name: "finds every name when nothing is searched for", in: "customers", want: true},
		{name: "does not find a name that lacks the text", in: "customers", query: "order"},
		{name: "does not find a name shorter than the text", in: "ab", query: "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasText(tt.in, tt.query); got != tt.want {
				t.Errorf("hasText(%q, %q) = %v, want %v", tt.in, tt.query, got, tt.want)
			}
		})
	}
}

func TestResultSummary(t *testing.T) {
	rows := func(n int) [][]driver.Value { return make([][]driver.Value, n) }
	one := []ui.TableColumn{{Title: "id"}}
	tests := []struct {
		name string
		// result is what the query gave. Every one took 5 ms.
		result *result
		want   string
	}{
		{
			name:   "shows the command tag of a statement",
			result: &result{command: "UPDATE 3"},
			want:   "UPDATE 3 · 5 ms",
		},
		{
			name:   "says Done of a statement without a command tag",
			result: &result{},
			want:   "Done · 5 ms",
		},
		{
			name:   "says 0 rows of a query that read none",
			result: &result{columns: one},
			want:   "0 rows · 5 ms",
		},
		{
			name:   "says row of one",
			result: &result{columns: one, rows: rows(1), total: 1},
			want:   "1 row · 5 ms",
		},
		{
			name:   "sets the thousands of rows apart",
			result: &result{columns: one, rows: rows(1500)},
			want:   "1,500 rows · 5 ms",
		},
		{
			name:   "says how many rows are shown when more were read than are kept",
			result: &result{columns: one, rows: rows(1000), total: 25000},
			want:   "Showing first 1,000 of 25,000 rows · 5 ms",
		},
		{
			name:   "puts a plus after the count while the table may have more rows",
			result: &result{columns: one, rows: rows(500), more: true},
			want:   "500+ rows · 5 ms",
		},
		{
			name:   "says that reading was stopped",
			result: &result{columns: one, rows: rows(500), stopped: true},
			want:   "First 500 rows, reading stopped · 5 ms",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.result.elapsed = 5 * time.Millisecond
			if got := tt.result.summary(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
