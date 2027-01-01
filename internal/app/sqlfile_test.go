package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// An archive of pg_dump is known by these bytes at its start.
const archiveData = "PGDMP\x01\x10\x00the rest of an archive"

// chosen writes a file of data under name, and makes it the file the user chooses to run.
func chosen(t *testing.T, a *App, name, data string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	a.fileRunner.chooseFile = func() (string, error) { return path, nil }
}

// ranWith replaces what runs a file by what keeps the name of the program and the options it was given, and starts nothing.
func ranWith(a *App) (program *string, options *tools.RunOptions) {
	program, options = new(string), new(tools.RunOptions)
	a.fileRunner.run = func(client *tools.Client, _ context.Context, _, _ string, o tools.RunOptions, _ *atomic.Int64) error {
		*program, *options = client.Name, o
		return nil
	}
	return program, options
}

func TestRunningAFile(t *testing.T) {
	t.Run("asks for the program", func(t *testing.T) {
		tests := []struct {
			name string
			file string
			data string
			want string
		}{
			{name: "psql for a SQL file", file: "shop.sql", data: "SELECT 1;\n", want: "psql"},
			{name: "pg_restore for an archive", file: "shop.dump", data: archiveData, want: "pg_restore"},
			{name: "pg_restore for an archive whose name ends in .sql", file: "shop.sql", data: archiveData, want: "pg_restore"},
			{name: "psql for a SQL file whose name ends in .dump", file: "shop.dump", data: "SELECT 1;\n", want: "psql"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, settle := kindsApp(t)
				chosen(t, a, tt.file, tt.data)
				program, _ := ranWith(a)
				a.fileRunner.ask("pg", "")
				tester := ui.NewTester(a.View, 900, 800)
				tester.Frame()
				if !shows(tester, tt.want) {
					t.Errorf("the dialog does not ask for %s: it shows %q", tt.want, tester.Texts())
				}
				a.fileRunner.form.program = a.connections.path
				a.fileRunner.start()
				settle()
				if *program != tt.want {
					t.Errorf("ran %q, want %s", *program, tt.want)
				}
			})
		}
	})

	t.Run("offers the options", func(t *testing.T) {
		tests := []struct {
			name string
			data string
			// want is whether the options of a restore show: the drops and the owners.
			want bool
		}{
			{name: "of a SQL file alone for a SQL file", data: "SELECT 1;\n"},
			{name: "of drops and of owners too for an archive", data: archiveData, want: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, _ := kindsApp(t)
				chosen(t, a, "shop.dump", tt.data)
				a.fileRunner.ask("pg", "")
				tester := ui.NewTester(a.View, 900, 800)
				tester.Frame()
				for _, text := range []string{locales.SqlFileKeepGoing(), locales.SqlFileSingle()} {
					if !shows(tester, text) {
						t.Errorf("%q does not show", text)
					}
				}
				for _, text := range []string{locales.DumpDrop(), locales.SqlFileOwners()} {
					if got := shows(tester, text); got != tt.want {
						t.Errorf("%q shows: %v, want %v", text, got, tt.want)
					}
				}
				if f := a.fileRunner.form; f.drop || f.owners || f.keepGoing || f.single {
					t.Errorf("an option is on before the user checked it: %+v", f)
				}
			})
		}
	})

	t.Run("gives the restore of an archive", func(t *testing.T) {
		tests := []struct {
			name string
			// form is what the user checked in the dialog.
			form fileForm
			want tools.RunOptions
		}{
			{name: "nothing that was not asked for"},
			{name: "the drops asked for", form: fileForm{drop: true}, want: tools.RunOptions{Drop: true}},
			{name: "the owners and privileges asked for", form: fileForm{owners: true}, want: tools.RunOptions{Owners: true}},
			{name: "the order to keep going", form: fileForm{keepGoing: true}, want: tools.RunOptions{KeepGoing: true}},
			{name: "the one transaction asked for", form: fileForm{single: true}, want: tools.RunOptions{SingleTransaction: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, settle := kindsApp(t)
				chosen(t, a, "shop.dump", archiveData)
				_, got := ranWith(a)
				a.fileRunner.ask("pg", "")
				f := a.fileRunner.form
				f.drop, f.owners, f.keepGoing, f.single = tt.form.drop, tt.form.owners, tt.form.keepGoing, tt.form.single
				f.program = a.connections.path
				a.fileRunner.start()
				settle()
				got.Target = tools.Target{}
				if !reflect.DeepEqual(*got, tt.want) {
					t.Errorf("got %+v, want %+v", *got, tt.want)
				}
			})
		}
	})

	t.Run("refuses an archive", func(t *testing.T) {
		tests := []struct {
			name string
			conn string
		}{
			{name: "on a MySQL connection", conn: "my"},
			{name: "on a SQLite connection", conn: "lite"},
			{name: "on a CockroachDB connection", conn: "roach"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, _ := kindsApp(t)
				chosen(t, a, "shop.dump", archiveData)
				program, _ := ranWith(a)
				a.fileRunner.ask(tt.conn, "")
				f := a.fileRunner.form
				if f == nil || !a.fileRunner.asking {
					t.Fatal("the dialog does not show")
				}
				for _, part := range []string{"archive of pg_dump", "PostgreSQL connection"} {
					if !strings.Contains(f.err, part) {
						t.Errorf("the dialog says %q, want it to name %q", f.err, part)
					}
				}
				tester := ui.NewTester(a.View, 900, 800)
				tester.Frame()
				if !shows(tester, f.err) {
					t.Errorf("the error does not show among %q", tester.Texts())
				}
				f.program = a.connections.path
				// The button is disabled, so the click may be refused: what counts is that neither it nor the handler starts a run.
				_ = tester.Click(locales.QueryRun())
				tester.Frame()
				a.fileRunner.start()
				if a.jobs.running != nil || *program != "" {
					t.Errorf("a run started, of %q", *program)
				}
			})
		}
	})

	t.Run("restores no archive on a read-only connection", func(t *testing.T) {
		a, _ := kindsApp(t)
		chosen(t, a, "shop.dump", archiveData)
		program, _ := ranWith(a)
		a.fileRunner.ask("locked", "")
		if a.fileRunner.asking || a.fileRunner.form != nil || a.jobs.running != nil || *program != "" {
			t.Errorf("the dialog shows: %v, and %q ran", a.fileRunner.asking, *program)
		}
		// The same archive is taken on the connection beside it, so that the case does not pass for a reason of its own.
		a.fileRunner.ask("pg", "")
		if !a.fileRunner.asking || a.fileRunner.form.client.Name != "pg_restore" {
			t.Fatal("a connection that is not read-only does not restore it either")
		}
	})
}
