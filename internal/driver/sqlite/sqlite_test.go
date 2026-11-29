package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestQuoteIdent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "notes", `"notes"`},
		{"upper case and a space", "My Notes", `"My Notes"`},
		{"a keyword", "select", `"select"`},
		{"a quote", `a"b`, `"a""b"`},
		{"what would end the name and go on", `x"; DROP TABLE t; --`, `"x""; DROP TABLE t; --"`},
		{"a single quote is as it is", "o'k", `"o'k"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestQuoteString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "JP", "'JP'"},
		{"a quote", "O'Brien", "'O''Brien'"},
		{"what would end the string and go on", "x' OR '1'='1", "'x'' OR ''1''=''1'"},
		{"a backslash is as it is", `a\b`, `'a\b'`},
		{"a double quote is as it is", `a"b`, `'a"b'`},
		{"empty", "", "''"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteString(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestStatementParts(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"every row of a table", d.SelectAll("main", "notes"), `SELECT * FROM "main"."notes"`},
		{"every row of a table whose names need quotes", d.SelectAll("my db", `a"b`), `SELECT * FROM "my db"."a""b"`},
		{"the first parameter", d.Placeholder(1), "?"},
		{"a later parameter", d.Placeholder(7), "?"},
		{"a row of defaults", d.InsertDefaults(`"main"."notes"`), `INSERT INTO "main"."notes" DEFAULT VALUES`},
		{"the schema of a table named without one", d.DefaultSchema(""), "main"},
		{"no port, as there is no server", d.DefaultPort(), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		decl string
		want driver.ColumnKind
	}{
		{"INTEGER", driver.KindNumber},
		{"integer", driver.KindNumber},
		{"unsigned big int", driver.KindNumber},
		{"REAL", driver.KindNumber},
		{"FLOAT", driver.KindNumber},
		{"DOUBLE PRECISION", driver.KindNumber},
		{"NUMERIC", driver.KindNumber},
		{"DECIMAL(10,5)", driver.KindNumber},
		{"BOOLEAN", driver.KindBool},
		{"bool", driver.KindBool},
		{"DATE", driver.KindTime},
		{"DATETIME", driver.KindTime},
		{"TIMESTAMP", driver.KindTime},
		{"BLOB", driver.KindBinary},
		{"VARBINARY(16)", driver.KindBinary},
		{"JSON", driver.KindJSON},
		{"jsonb", driver.KindJSON},
		{"TEXT", driver.KindText},
		{"VARCHAR(20)", driver.KindText},
		{"CHARACTER(5)", driver.KindText},
		{"", driver.KindText},
	}
	for _, tt := range tests {
		t.Run(tt.decl, func(t *testing.T) {
			if got := kindOf(tt.decl); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestKindOfValue(t *testing.T) {
	tests := []struct {
		name string
		typ  sqlite3.Datatype
		want driver.ColumnKind
	}{
		{"an integer", sqlite3.INTEGER, driver.KindNumber},
		{"a float", sqlite3.FLOAT, driver.KindNumber},
		{"a blob", sqlite3.BLOB, driver.KindBinary},
		{"a text", sqlite3.TEXT, driver.KindText},
		{"NULL", sqlite3.NULL, driver.KindText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOfValue(tt.typ); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTableKind(t *testing.T) {
	tests := []struct {
		kind string
		want driver.TableKind
	}{
		{"table", driver.KindTable}, {"view", driver.KindView},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			if got := tableKind(tt.kind); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestWrapErr(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("disk is gone")
	library := errors.New("sqlite3: no such table: x")
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{"no error", context.Background(), nil, func(err error) bool { return err == nil }},
		{"an error of the system is as it is", context.Background(), plain, func(err error) bool { return err == plain }},
		{"an error of SQLite loses the name of the library", context.Background(), library, func(err error) bool {
			de, ok := errors.AsType[*driver.Error](err)
			return ok && de.Message == "no such table: x"
		}},
		{"an error after a cancel is the cancel", canceled, library, func(err error) bool { return errors.Is(err, context.Canceled) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapErr(tt.ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}

// A database of SQLite is a file, so opening one needs no server: these cases make their files in a folder of the test.
func TestOpenChecks(t *testing.T) {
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
		{"a database", driver.Config{Path: database}, ""},
		{"a database, read-only", driver.Config{Path: database, ReadOnly: true}, ""},
		{"with settings", driver.Config{Path: database, Options: map[string]string{"busy_timeout": "1000", "foreign_keys": "off"}}, ""},
		{"with a setting that is a string", driver.Config{Path: database, Options: map[string]string{"encoding": "UTF-8"}}, ""},
		{"no path", driver.Config{}, "a SQLite connection needs path"},
		{"a file that is not there", driver.Config{Path: gone}, "there is no file at " + gone},
		{"a folder", driver.Config{Path: dir}, dir + " is a folder, not a database file"},
		{"a file that is no database", driver.Config{Path: other}, "not a database"},
		{"a setting whose name would run a statement", driver.Config{Path: database, Options: map[string]string{"a; DROP TABLE notes": "1"}}, "options.a; DROP TABLE notes is not the name of a PRAGMA"},
		{"a setting whose name starts with a digit", driver.Config{Path: database, Options: map[string]string{"1x": "1"}}, "options.1x is not the name of a PRAGMA"},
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
	// A path that is misspelled makes no file, and nothing dropped the table.
	if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("opening made a file at %s", gone)
	}
	conn, err := Driver{}.Open(context.Background(), driver.Config{Path: database})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tables, err := conn.Tables(context.Background(), "main")
	if err != nil || len(tables) != 1 || tables[0].Name != "notes" {
		t.Errorf("the database holds %v, %v", tables, err)
	}
}
