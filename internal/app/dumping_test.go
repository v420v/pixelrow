package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// kindsConf has a connection of each kind of database that the dialogs of a dump and of a file tell apart.
const kindsConf = `[connections.pg]
host = "h"

[connections.roach]
kind = "cockroach"
host = "h"

[connections.my]
kind = "mysql"
host = "h"

[connections.lite]
kind = "sqlite"
path = "notes.db"

[connections.locked]
host = "h"
readonly = true
`

// kindsApp returns an app with the connections of kindsConf, and what runs the updates that its goroutines hand back.
func kindsApp(t *testing.T) (a *App, settle func()) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(kindsConf), 0o600); err != nil {
		t.Fatal(err)
	}
	updates := make(chan func(), 64)
	a = New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: path,
		Update:     func(fn func()) { updates <- fn },
	})
	return a, func() {
		t.Helper()
		for a.jobs.running != nil {
			select {
			case fn := <-updates:
				fn()
			case <-time.After(5 * time.Second):
				t.Fatal("the job did not end")
			}
		}
	}
}

// shows reports whether a text of the window is s and no more, where HasText would take a part of a longer one for it.
func shows(tester *ui.Tester, s string) bool {
	return slices.Contains(tester.Texts(), s)
}

func TestDumpFormat(t *testing.T) {
	const owners = "Owners and privileges"

	t.Run("the choice of a format", func(t *testing.T) {
		tests := []struct {
			name string
			conn string
			want bool
		}{
			{name: "offers the custom format on a PostgreSQL connection", conn: "pg", want: true},
			{name: "offers SQL alone on a CockroachDB connection", conn: "roach"},
			{name: "offers SQL alone on a MySQL connection", conn: "my"},
			{name: "offers SQL alone on a SQLite connection", conn: "lite"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, _ := kindsApp(t)
				tester := ui.NewTester(a.View, 900, 800)
				a.dumper.ask(tt.conn, "", "public", "users")
				tester.Frame()
				if !shows(tester, locales.DumpGzip()) {
					t.Fatal("the dialog of the dump does not show")
				}
				for _, text := range []string{locales.DumpFormat(), locales.DumpFormatSQL(), locales.DumpFormatCustom()} {
					if got := shows(tester, text); got != tt.want {
						t.Errorf("%q shows: %v, want %v", text, got, tt.want)
					}
				}
			})
		}
	})

	t.Run("the options of a format", func(t *testing.T) {
		tests := []struct {
			name   string
			custom bool
			// want is whether the options of a SQL file show: the drops, the owners and gzip.
			want bool
		}{
			{name: "shows the drops, the owners and gzip for SQL, which is chosen at first", want: true},
			{name: "hides the drops, the owners and gzip for the custom format", custom: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, _ := kindsApp(t)
				tester := ui.NewTester(a.View, 900, 800)
				a.dumper.ask("pg", "", "public", "users")
				tester.Frame()
				if tt.custom {
					if err := tester.Click(locales.DumpFormatCustom()); err != nil {
						t.Fatal(err)
					}
					tester.Frame()
				}
				if a.dumper.form.custom != tt.custom {
					t.Fatalf("the form asks for the custom format: %v, want %v", a.dumper.form.custom, tt.custom)
				}
				for _, text := range []string{locales.DumpDrop(), owners, locales.DumpGzip()} {
					if got := shows(tester, text); got != tt.want {
						t.Errorf("%q shows: %v, want %v", text, got, tt.want)
					}
				}
				for _, text := range []string{locales.DumpContent(), locales.DumpStructureOnly(), locales.DumpDataOnly()} {
					if !shows(tester, text) {
						t.Errorf("%q does not show", text)
					}
				}
			})
		}
	})

	t.Run("what is dumped", func(t *testing.T) {
		tests := []struct {
			name string
			// form is what the user set in the dialog.
			form       dumpForm
			wantName   string
			wantCustom bool
			wantDrop   bool
		}{
			{
				name:     "suggests a name ending in .sql for SQL, and passes the drops asked for",
				form:     dumpForm{drop: true},
				wantName: "pg-public.users.sql",
				wantDrop: true,
			},
			{
				name:       "suggests a name ending in .dump for an archive",
				form:       dumpForm{custom: true},
				wantName:   "pg-public.users.dump",
				wantCustom: true,
			},
			{
				name:       "neither compresses an archive again nor asks it for drops, whatever was checked for SQL before",
				form:       dumpForm{custom: true, drop: true, gzip: true},
				wantName:   "pg-public.users.dump",
				wantCustom: true,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, settle := kindsApp(t)
				dir := t.TempDir()
				a.dumper.saveFile = func(name string) (string, error) { return filepath.Join(dir, name), nil }
				var got tools.DumpOptions
				var gotPath string
				a.dumper.run = func(_ *tools.Dumper, _ context.Context, _, path string, o tools.DumpOptions, _ *atomic.Int64) (int64, error) {
					got, gotPath = o, path
					return 0, nil
				}
				a.dumper.ask("pg", "", "public", "users")
				f := a.dumper.form
				f.custom, f.drop, f.gzip = tt.form.custom, tt.form.drop, tt.form.gzip
				// Any file that exists stands for the program, which the fake run never starts.
				f.program = a.connections.path
				a.dumper.start()
				settle()
				if name := filepath.Base(gotPath); name != tt.wantName {
					t.Errorf("got the file %q, want %q", name, tt.wantName)
				}
				if got.Custom != tt.wantCustom || got.Drop != tt.wantDrop {
					t.Errorf("got custom %v and drop %v, want %v and %v", got.Custom, got.Drop, tt.wantCustom, tt.wantDrop)
				}
			})
		}
	})
}
