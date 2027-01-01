package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3"

	"github.com/v420v/pixelrow/internal/driver"
)

// selectOf returns the query d reads the rows q asks for with.
func selectOf(d Driver, q driver.Query) string {
	sql, _ := d.Select(q)
	return sql
}

func TestQuoting(t *testing.T) {
	t.Run("of a name", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain name in double quotes", in: "notes", want: `"notes"`},
			{name: "keeps upper case and a space", in: "My Notes", want: `"My Notes"`},
			{name: "makes a keyword a name", in: "select", want: `"select"`},
			{name: "doubles a double quote", in: `a"b`, want: `"a""b"`},
			{name: "keeps what would end the name and go on inside the name", in: `x"; DROP TABLE t; --`, want: `"x""; DROP TABLE t; --"`},
			{name: "leaves a single quote as it is", in: "o'k", want: `"o'k"`},
			{name: "writes an empty name as two double quotes", in: "", want: `""`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("of a string", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain string in single quotes", in: "JP", want: "'JP'"},
			{name: "doubles a quote", in: "O'Brien", want: "'O''Brien'"},
			{name: "keeps what would end the string and go on inside the string", in: "x' OR '1'='1", want: "'x'' OR ''1''=''1'"},
			{name: "leaves a backslash as it is", in: `a\b`, want: `'a\b'`},
			{name: "leaves a double quote as it is", in: `a"b`, want: `'a"b'`},
			{name: "writes an empty string as two quotes", in: "", want: "''"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteString(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}

func TestStatements(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{
			name: "the query of a table reads every row of it",
			got:  selectOf(d, driver.Query{Schema: "main", Table: "notes"}),
			want: `SELECT * FROM "main"."notes"`,
		},
		{
			name: "the query of a table quotes the names that need it",
			got:  selectOf(d, driver.Query{Schema: "my db", Table: `a"b`}),
			want: `SELECT * FROM "my db"."a""b"`,
		},
		{
			name: "the first parameter is a question mark",
			got:  d.Placeholder(1),
			want: "?",
		},
		{
			name: "a later parameter is a question mark too",
			got:  d.Placeholder(7),
			want: "?",
		},
		{
			name: "a row of defaults is inserted with DEFAULT VALUES",
			got:  d.InsertDefaults(`"main"."notes"`),
			want: `INSERT INTO "main"."notes" DEFAULT VALUES`,
		},
		{
			name: "the schema of a table named without one is main",
			got:  d.DefaultSchema(""),
			want: "main",
		},
		{
			name: "the port is none, as there is no server",
			got:  d.DefaultPort(),
			want: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestReadingAQuery(t *testing.T) {
	d := Driver{}
	t.Run("in statements", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			want []string
		}{
			{
				name: "keeps a quote in a name in brackets from hiding the statement after it",
				sql:  "SELECT 1 AS [a'b]; DELETE FROM t; --'",
				want: []string{"SELECT 1 AS [a'b]", "DELETE FROM t"},
			},
			{
				name: "keeps a semicolon in a name in brackets in its statement",
				sql:  "SELECT 1 AS [a;b]",
				want: []string{"SELECT 1 AS [a;b]"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, s := range d.Statements(tt.sql) {
					got = append(got, tt.sql[s.Start:s.End])
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %q want %q", got, tt.want)
				}
			})
		}
	})
}

func TestDollars(t *testing.T) {
	t.Run("quote nothing, so a semicolon between two of them ends a statement", func(t *testing.T) {
		const sql = "SELECT $$ a; b $$"
		var got []string
		for _, s := range (Driver{}).Statements(sql) {
			got = append(got, sql[s.Start:s.End])
		}
		if want := []string{"SELECT $$ a", "b $$"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
}

func TestColumnKinds(t *testing.T) {
	t.Run("of a declared type", func(t *testing.T) {
		tests := []struct {
			name string
			// decl is the type the column was declared with.
			decl string
			// want is text when not set.
			want driver.ColumnKind
		}{
			{name: "INTEGER is a number", decl: "INTEGER", want: driver.KindNumber},
			{name: "integer in lower case is a number", decl: "integer", want: driver.KindNumber},
			{name: "unsigned big int is a number", decl: "unsigned big int", want: driver.KindNumber},
			{name: "REAL is a number", decl: "REAL", want: driver.KindNumber},
			{name: "FLOAT is a number", decl: "FLOAT", want: driver.KindNumber},
			{name: "DOUBLE PRECISION is a number", decl: "DOUBLE PRECISION", want: driver.KindNumber},
			{name: "NUMERIC is a number", decl: "NUMERIC", want: driver.KindNumber},
			{name: "DECIMAL with a precision and a scale is a number", decl: "DECIMAL(10,5)", want: driver.KindNumber},
			{name: "BOOLEAN is a boolean", decl: "BOOLEAN", want: driver.KindBool},
			{name: "bool in lower case is a boolean", decl: "bool", want: driver.KindBool},
			{name: "DATE is a time", decl: "DATE", want: driver.KindTime},
			{name: "DATETIME is a time", decl: "DATETIME", want: driver.KindTime},
			{name: "TIMESTAMP is a time", decl: "TIMESTAMP", want: driver.KindTime},
			{name: "BLOB is binary", decl: "BLOB", want: driver.KindBinary},
			{name: "VARBINARY with a length is binary", decl: "VARBINARY(16)", want: driver.KindBinary},
			{name: "JSON is a document", decl: "JSON", want: driver.KindJSON},
			{name: "jsonb is a document", decl: "jsonb", want: driver.KindJSON},
			{name: "TEXT is text", decl: "TEXT"},
			{name: "VARCHAR with a length is text", decl: "VARCHAR(20)"},
			{name: "CHARACTER with a length is text", decl: "CHARACTER(5)"},
			{name: "a column declared with no type is text", decl: ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := kindOf(tt.decl); got != tt.want {
					t.Errorf("got %d, want %d", got, tt.want)
				}
			})
		}
	})

	t.Run("of a value", func(t *testing.T) {
		tests := []struct {
			name string
			typ  sqlite3.Datatype
			// want is text when not set.
			want driver.ColumnKind
		}{
			{name: "an integer is a number", typ: sqlite3.INTEGER, want: driver.KindNumber},
			{name: "a float is a number", typ: sqlite3.FLOAT, want: driver.KindNumber},
			{name: "a blob is binary", typ: sqlite3.BLOB, want: driver.KindBinary},
			{name: "a text is text", typ: sqlite3.TEXT},
			{name: "NULL is text", typ: sqlite3.NULL},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := kindOfValue(tt.typ); got != tt.want {
					t.Errorf("got %d, want %d", got, tt.want)
				}
			})
		}
	})
}

func TestTableKinds(t *testing.T) {
	tests := []struct {
		name string
		// kind is what the database calls it.
		kind string
		want driver.TableKind
	}{
		{name: "lists a table as a table", kind: "table", want: driver.KindTable},
		{name: "lists a view as a view", kind: "view", want: driver.KindView},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tableKind(tt.kind); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("disk is gone")
	library := errors.New("sqlite3: no such table: x")
	tests := []struct {
		name string
		// canceled is set when the query was canceled before the error came.
		canceled bool
		err      error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{
			name: "reports no error where there is none",
			want: func(err error) bool { return err == nil },
		},
		{
			name: "passes on an error of the system as it is",
			err:  plain,
			want: func(err error) bool { return err == plain },
		},
		{
			name: "takes the name of the library off an error of the database",
			err:  library,
			want: func(err error) bool {
				de, ok := errors.AsType[*driver.Error](err)
				return ok && de.Message == "no such table: x"
			},
		},
		{
			name:     "reports an error after a cancel as the cancel",
			canceled: true,
			err:      library,
			want:     func(err error) bool { return errors.Is(err, context.Canceled) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.canceled {
				ctx = canceled
			}
			if got := wrapErr(ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}

// A database of SQLite is a file, so opening one needs no server: these cases make their files in a folder of the test.
func TestOpening(t *testing.T) {
	dir := t.TempDir()
	database := filepath.Join(dir, "notes.db")
	db, err := sqlite3.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(db.Exec("CREATE TABLE notes (id INTEGER PRIMARY KEY)"), db.Close()); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "letter.txt")
	if err := os.WriteFile(other, []byte(strings.Repeat("This is a letter, not a database. ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone.db")
	tests := []struct {
		name string
		cfg  driver.Config
		// want is a part of what the error says, and "" for a connection.
		want string
	}{
		{
			name: "opens a database",
			cfg:  driver.Config{Path: database},
		},
		{
			name: "opens a database read-only",
			cfg:  driver.Config{Path: database, ReadOnly: true},
		},
		{
			name: "opens a database with settings",
			cfg:  driver.Config{Path: database, Options: map[string]string{"busy_timeout": "1000", "foreign_keys": "off"}},
		},
		{
			name: "opens a database with a setting that is a string",
			cfg:  driver.Config{Path: database, Options: map[string]string{"encoding": "UTF-8"}},
		},
		{
			name: "refuses a connection with no path",
			want: "a SQLite connection needs path",
		},
		{
			name: "refuses a file that is not there",
			cfg:  driver.Config{Path: gone},
			want: "there is no file at " + gone,
		},
		{
			name: "refuses a folder",
			cfg:  driver.Config{Path: dir},
			want: dir + " is a folder, not a database file",
		},
		{
			name: "refuses a file that is no database",
			cfg:  driver.Config{Path: other},
			want: "not a database",
		},
		{
			name: "refuses a setting whose name would run a statement",
			cfg:  driver.Config{Path: database, Options: map[string]string{"a; DROP TABLE notes": "1"}},
			want: "options.a; DROP TABLE notes is not the name of a PRAGMA",
		},
		{
			name: "refuses a setting whose name starts with a digit",
			cfg:  driver.Config{Path: database, Options: map[string]string{"1x": "1"}},
			want: "options.1x is not the name of a PRAGMA",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := Driver{}.Open(context.Background(), tt.cfg)
			if conn != nil {
				defer conn.Close()
			}
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	// These two look at what the cases above left behind.
	t.Run("makes no file at a path that is misspelled", func(t *testing.T) {
		if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("opening made a file at %s", gone)
		}
	})
	t.Run("runs no statement written in the name of a setting", func(t *testing.T) {
		conn, err := Driver{}.Open(context.Background(), driver.Config{Path: database})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		tables, err := conn.Tables(context.Background(), "main")
		if err != nil || len(tables) != 1 || tables[0].Name != "notes" {
			t.Errorf("the database holds %v, %v", tables, err)
		}
	})
}

// A database of SQLite is a file, so these cases sort the rows of one in a folder of the test.
func TestOrdering(t *testing.T) {
	database := filepath.Join(t.TempDir(), "notes.db")
	db, err := sqlite3.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(db.Exec("CREATE TABLE notes (stars); INSERT INTO notes VALUES (2), (NULL), (1)"), db.Close()); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		descending bool
		want       []string
	}{
		{
			name: "puts NULL after every value, which SQLite sorts before them",
			want: []string{"1", "2", "NULL"},
		},
		{
			name:       "puts NULL before every value when descending",
			descending: true,
			want:       []string{"NULL", "2", "1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			d := Driver{}
			conn, err := d.Open(ctx, driver.Config{Path: database})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			res, err := conn.Query(ctx, selectOf(d, driver.Query{Schema: "main", Table: "notes", Order: []driver.Order{{Column: "stars", Descending: tt.descending}}}))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for res.NextResultSet() {
				for res.Next() {
					if v := res.Row()[0]; v.Null {
						got = append(got, "NULL")
					} else {
						got = append(got, v.Text)
					}
				}
			}
			if err := res.Close(); err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("got %q, %v\nwant %q", got, err, tt.want)
			}
		})
	}
}

func TestGeneratedColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Driver{}.Open(t.Context(), driver.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	const table = `CREATE TABLE lines (id INTEGER PRIMARY KEY, n INT, d INT DEFAULT 5, twice INT GENERATED ALWAYS AS (n * 2) STORED, thrice INT AS (n * 3) VIRTUAL)`
	if _, err := c.Exec(t.Context(), table); err != nil {
		t.Fatal(err)
	}
	info, err := c.Describe(t.Context(), "main", "lines")
	if err != nil {
		t.Fatal(err)
	}
	generated := map[string]bool{}
	for _, col := range info.Columns {
		generated[col.Name] = col.Generated
	}

	tests := []struct {
		name   string
		column string
		want   bool
	}{
		{name: "takes a value for a key the database numbers", column: "id"},
		{name: "takes a value for a plain column", column: "n"},
		{name: "takes a value for a column with a default", column: "d"},
		{name: "takes none for a column computed and stored", column: "twice", want: true},
		{name: "takes none for a column computed as it is read", column: "thrice", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := generated[tt.column]
			if !ok || got != tt.want {
				t.Errorf("got generated %v, listed %v, want %v", got, ok, tt.want)
			}
		})
	}
}

func TestColumnValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Driver{}.Open(t.Context(), driver.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	const table = `CREATE TABLE notes (id INTEGER PRIMARY KEY, pinned BOOLEAN NOT NULL DEFAULT 0, done bool, flags TINYINT(1), title TEXT, kind TEXT CHECK (kind IN ('a', 'b')), anything)`
	if _, err := c.Exec(t.Context(), table); err != nil {
		t.Fatal(err)
	}
	info, err := c.Describe(t.Context(), "main", "notes")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string][]string{}
	for _, col := range info.Columns {
		values[col.Name] = col.Values
	}

	tests := []struct {
		name   string
		column string
		// want is nil for a column that takes any value.
		want []string
	}{
		{name: "a column declared BOOLEAN takes 1 and 0, as SQLite keeps true and false", column: "pinned", want: []string{"1", "0"}},
		{name: "a column declared bool in small letters takes 1 and 0", column: "done", want: []string{"1", "0"}},
		{name: "a column declared TINYINT(1) takes any value", column: "flags"},
		{name: "a text takes any value", column: "title"},
		{name: "a text with a CHECK takes any value, as the database alone reads the check", column: "kind"},
		{name: "a column with no type takes any value", column: "anything"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := values[tt.column]
			if !ok || !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Errorf("got %q, listed %v, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestTimesOfDay(t *testing.T) {
	tests := []struct {
		name string
		// decl is the type as the column declares it.
		decl string
		want bool
	}{
		{name: "TIME holds no date", decl: "TIME", want: true},
		{name: "time in small letters, with a precision, holds no date", decl: "time(3)", want: true},
		{name: "DATE holds a date", decl: "DATE"},
		{name: "DATETIME holds a date", decl: "DATETIME"},
		{name: "TIMESTAMP holds a date", decl: "TIMESTAMP"},
		{name: "TIMESTAMP WITH TIME ZONE holds a date", decl: "TIMESTAMP WITH TIME ZONE"},
		{name: "TEXT is no time", decl: "TEXT"},
		{name: "a column with no type is no time", decl: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeOnly(tt.decl); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTriggers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Driver{}.Open(t.Context(), driver.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	const touch = `CREATE TRIGGER notes_touch AFTER UPDATE OF title ON notes
BEGIN
    UPDATE notes SET seen = seen + 1 WHERE id = new.id;
END`
	const quoted = `CREATE TRIGGER "Keep Tags" BEFORE DELETE ON "note tags" BEGIN SELECT raise(ABORT, 'a tag is kept'); END`
	for _, statement := range []string{
		`CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT, seen INT)`,
		`CREATE TABLE "note tags" (id INTEGER PRIMARY KEY)`,
		touch,
		quoted,
	} {
		if _, err := c.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("lists the triggers of a database by name, each with the table it is on", func(t *testing.T) {
		got, err := c.Triggers(t.Context(), "main")
		want := []driver.Trigger{{Name: "Keep Tags", Table: "note tags"}, {Name: "notes_touch", Table: "notes"}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("got %v, %v want %v", got, err, want)
		}
	})

	tests := []struct {
		name    string
		trigger driver.Trigger
		want    string
		// fails is a part of what the error says, and "" for a statement.
		fails string
	}{
		{
			name:    "writes the statement that creates a trigger as it was written",
			trigger: driver.Trigger{Name: "notes_touch", Table: "notes"},
			want:    touch,
		},
		{
			name:    "writes the statement of a trigger whose name needs quoting",
			trigger: driver.Trigger{Name: "Keep Tags", Table: "note tags"},
			want:    quoted,
		},
		{
			name:    "says of a trigger that is gone to refresh the connection",
			trigger: driver.Trigger{Name: "dropped", Table: "notes"},
			fails:   `"main" has no trigger "dropped" anymore: refresh the connection`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.Trigger(t.Context(), "main", tt.trigger)
			if tt.fails != "" {
				if err == nil || !strings.Contains(err.Error(), tt.fails) {
					t.Errorf("got %q, %v want an error that says %q", got, err, tt.fails)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v want %q", got, err, tt.want)
			}
		})
	}
}

func TestBinaryValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Driver{}.Open(t.Context(), driver.Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The first row of the table without a rowid is the one with the blobs, as its key sorts first.
	for _, sql := range []string{
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value, note TEXT, photo BLOB) WITHOUT ROWID`,
		`INSERT INTO settings VALUES ('a', x'C0FFEE', x'BEEF', x'FF'), ('b', 'dark', 'plain', NULL), ('c', 14, NULL, NULL)`,
	} {
		if _, err := c.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	res, err := c.Query(t.Context(), "SELECT * FROM settings ORDER BY key")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	if !res.NextResultSet() {
		t.Fatal(res.Err())
	}
	cols := res.Columns()
	var rows [][]driver.Value
	for res.Next() {
		rows = append(rows, slices.Clone(res.Row()))
	}
	if len(rows) != 3 {
		t.Fatalf("read %d rows, want 3: %v", len(rows), res.Err())
	}
	text := func(s string) driver.Value { return driver.Value{Text: s} }
	blob := func(s string) driver.Value { return driver.Value{Text: s, Binary: true} }

	t.Run("of a value", func(t *testing.T) {
		tests := []struct {
			name     string
			row, col int
			want     driver.Value
		}{
			{name: "marks a blob in a column without a type as binary", row: 0, col: 1, want: blob("0xc0ffee")},
			{name: "marks a blob in a column of text as binary", row: 0, col: 2, want: blob("0xbeef")},
			{name: "marks a blob in a column of blobs as binary", row: 0, col: 3, want: blob("0xff")},
			{name: "leaves a text beside a blob in its column as text", row: 1, col: 1, want: text("dark")},
			{name: "leaves a number beside a blob in its column as it is", row: 2, col: 1, want: text("14")},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := rows[tt.row][tt.col]; got != tt.want {
					t.Errorf("got %+v, want %+v", got, tt.want)
				}
			})
		}
	})
	t.Run("of a column", func(t *testing.T) {
		tests := []struct {
			name string
			col  int
			want driver.ColumnKind
		}{
			{name: "does not take a column without a type for binary because its first row holds a blob", col: 1, want: driver.KindText},
			{name: "does not take a column of text for binary because its first row holds a blob", col: 2, want: driver.KindText},
			{name: "takes a column declared as blobs for binary", col: 3, want: driver.KindBinary},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := cols[tt.col].Kind; got != tt.want {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		}
	})
}

func TestOtherDatabases(t *testing.T) {
	t.Run("a session lists none, as its schemas are the files attached to it", func(t *testing.T) {
		if _, ok := driver.Conn(&conn{}).(driver.Reaching); ok {
			t.Error("the session lists other databases")
		}
	})
}
