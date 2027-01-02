package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// sizedTable is a table as a server has it: its structure, and what the server answers when asked for its sizes.
type sizedTable struct {
	// mu guards the fields below, which a test changes between two loads of the structure.
	mu   sync.Mutex
	size *driver.TableSize
	// refuses is what the server answers in place of the sizes, or nil when it gives them.
	refuses error
	// asked counts the times the sizes were asked for.
	asked int
}

// plainTableConn is a session of a database that gives no sizes: it describes the table and is no driver.Sizes.
type plainTableConn struct {
	driver.Conn
	table *sizedTable
}

func (plainTableConn) Describe(context.Context, string, string) (*driver.TableInfo, error) {
	return &driver.TableInfo{
		Columns: []driver.ColumnInfo{{Name: "id", Type: "bigint", PrimaryKey: true}, {Name: "bucket", Type: "integer"}},
		Indexes: []driver.Index{
			{Name: "many_rows_pkey", Columns: "id", Unique: true, Primary: true},
			{Name: "many_rows_bucket_idx", Columns: "bucket"},
		},
		DDL: "CREATE TABLE many_rows (id bigint PRIMARY KEY, bucket integer);",
	}, nil
}

func (plainTableConn) Close() error { return nil }

// sizeConn is a session of a database that gives sizes.
type sizeConn struct{ plainTableConn }

func (c sizeConn) Size(context.Context, string, string) (*driver.TableSize, error) {
	t := c.table
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asked++
	if t.refuses != nil {
		return nil, t.refuses
	}
	if t.size == nil {
		return nil, nil
	}
	size := *t.size
	size.Index = maps.Clone(size.Index)
	return &size, nil
}

// structureOf returns the structure view of the table of conn, drawn once it has been read.
// wait returns once the view has shown what it read last.
func structureOf(t *testing.T, conn driver.Conn) (s *structure, tester *ui.Tester, wait func()) {
	t.Helper()
	// What the view hands back is run by the test, as the app runs it on the thread of its views.
	shows := make(chan func(), 8)
	s = &structure{
		dial:   func(context.Context) (driver.Conn, error) { return conn, nil },
		update: func(fn func()) { shows <- fn },
		schema: "showcase",
		table:  "many_rows",
	}
	tester = ui.NewTester(s.view, 1100, 800)
	wait = func() {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the structure was not read")
		}
		tester.Frame()
	}
	tester.Frame()
	wait()
	return s, tester, wait
}

// figuresOf returns the four figures of the section of sizes as the view writes them, in its order, or nil when it has no such section.
func figuresOf(texts []string) []string {
	i := slices.Index(texts, strings.ToUpper(locales.StructureSize()))
	if i < 0 {
		return nil
	}
	var figures []string
	for _, label := range []string{locales.StructureRows(), locales.StructureData(), locales.StructureIndexes(), locales.StructureTotal()} {
		j := slices.Index(texts[i:], label)
		if j < 0 || i+j+1 >= len(texts) {
			return nil
		}
		figures = append(figures, texts[i+j+1])
	}
	return figures
}

func TestSizesOfATable(t *testing.T) {
	figure := func(n int64) driver.Figure { return driver.Figure{N: n, Known: true} }
	// The figures PostgreSQL gives of showcase.many_rows of the connection shop.
	full := driver.TableSize{
		Rows: figure(250000), Data: figure(17113088), Indexes: figure(7471104), Total: figure(24584192),
		Index: map[string]int64{"many_rows_pkey": 5627904, "many_rows_bucket_idx": 1843200},
	}
	with := func(change func(*driver.TableSize)) *driver.TableSize {
		size := full
		size.Index = maps.Clone(full.Index)
		change(&size)
		return &size
	}
	heading := strings.ToUpper(locales.StructureSize())

	t.Run("are shown in the structure", func(t *testing.T) {
		tests := []struct {
			name string
			// plain is set for a database that gives no sizes.
			plain   bool
			size    *driver.TableSize
			refuses error
			// figures are the rows, the data, the indexes and the total as the section writes them, or nil for no section.
			figures []string
			// indexes are the sizes the list of indexes writes, the primary key first, or nil for no column of them.
			indexes []string
			// says is a text the section shows in place of its figures.
			says string
		}{
			{
				name:    "shows the rows as an estimate, and the data, the indexes and their total in bytes",
				size:    &full,
				figures: []string{"~250,000", "16.3 MB", "7.1 MB", "23.4 MB"},
				indexes: []string{"5.4 MB", "1.8 MB"},
			},
			{
				name:    "shows — for the rows of a table the database has no estimate of",
				size:    with(func(s *driver.TableSize) { s.Rows = driver.Figure{} }),
				figures: []string{"—", "16.3 MB", "7.1 MB", "23.4 MB"},
				indexes: []string{"5.4 MB", "1.8 MB"},
			},
			{
				name:    "shows — for an index whose size the database does not give",
				size:    with(func(s *driver.TableSize) { delete(s.Index, "many_rows_pkey") }),
				figures: []string{"~250,000", "16.3 MB", "7.1 MB", "23.4 MB"},
				indexes: []string{"—", "1.8 MB"},
			},
			{
				name:    "shows — for every index when the database gives the size of none",
				size:    with(func(s *driver.TableSize) { s.Index = nil }),
				figures: []string{"~250,000", "16.3 MB", "7.1 MB", "23.4 MB"},
				indexes: []string{"—", "—"},
			},
			{
				name:    "shows why the sizes could not be read in place of the figures, beside the columns, the indexes and the DDL",
				refuses: &driver.Error{Message: "permission denied for table many_rows"},
				says:    "permission denied for table many_rows",
				indexes: []string{"—", "—"},
			},
			{name: "has no section and no column of sizes for a view, which stores nothing"},
			{name: "has no section and no column of sizes on a database that gives none", plain: true, size: &full},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				table := &sizedTable{size: tt.size, refuses: tt.refuses}
				var conn driver.Conn = sizeConn{plainTableConn{table: table}}
				if tt.plain {
					conn = plainTableConn{table: table}
				}
				s, tester, _ := structureOf(t, conn)
				texts := tester.Texts()

				if got := figuresOf(texts); !slices.Equal(got, tt.figures) {
					t.Errorf("the figures are %q want %q", got, tt.figures)
				}
				section := tt.figures != nil || tt.says != ""
				if got := slices.Contains(texts, heading); got != section {
					t.Errorf("the section shows: %v want %v", got, section)
				}
				if tt.says != "" && !tester.HasText(tt.says) {
					t.Errorf("the section does not say %q, but %q", tt.says, texts)
				}
				if size, columns := slices.Index(texts, heading), slices.Index(texts, strings.ToUpper(locales.StructureColumns())); section && size > columns {
					t.Errorf("the section is below the columns: %q", texts)
				}

				var indexes []string
				if i := slices.Index(texts, locales.StructureSize()); i >= 0 {
					if texts[i-1] != locales.StructureKind() {
						t.Errorf("the column of sizes comes after %q want %q", texts[i-1], locales.StructureKind())
					}
					// Each row of the list ends with its size, after the name of its index and what else it says of it.
					for _, name := range []string{"many_rows_pkey", "many_rows_bucket_idx"} {
						row := texts[slices.Index(texts, name):]
						indexes = append(indexes, row[slices.IndexFunc(row, func(s string) bool { return s == unknown || strings.HasSuffix(s, " MB") })])
					}
				}
				if !slices.Equal(indexes, tt.indexes) {
					t.Errorf("the sizes of the indexes are %q want %q", indexes, tt.indexes)
				}

				for _, want := range []string{"bucket", "many_rows_bucket_idx"} {
					if !slices.Contains(texts, want) {
						t.Errorf("the structure does not list %q: %q", want, texts)
					}
				}
				if s.ddl == nil {
					t.Error("the structure has no DDL")
				}
			})
		}
	})

	t.Run("are read with the structure", func(t *testing.T) {
		table := &sizedTable{size: &full}
		s, tester, wait := structureOf(t, sizeConn{plainTableConn{table: table}})
		asked := func() int {
			table.mu.Lock()
			defer table.mu.Unlock()
			return table.asked
		}
		// Each step starts from where the one before it left the view.
		t.Run("are read once as the structure is first shown, and not again as it is drawn", func(t *testing.T) {
			tester.Frame()
			tester.Frame()
			if got := asked(); got != 1 || s.loading {
				t.Errorf("the sizes were asked for %d times", got)
			}
		})
		t.Run("are read again on Reload Structure, and show what the table has grown to", func(t *testing.T) {
			table.mu.Lock()
			table.size = &driver.TableSize{Rows: figure(500000), Data: figure(34226176), Indexes: figure(14942208), Total: figure(49168384)}
			table.mu.Unlock()
			if err := tester.Click(locales.StructureReload()); err != nil {
				t.Fatal(err)
			}
			wait()
			want := []string{"~500,000", "32.6 MB", "14.2 MB", "46.9 MB"}
			if got := figuresOf(tester.Texts()); asked() != 2 || !slices.Equal(got, want) {
				t.Errorf("asked %d times and shows %q want %q", asked(), got, want)
			}
		})
		t.Run("give way to the reason once a reload cannot read them", func(t *testing.T) {
			table.mu.Lock()
			table.refuses = errors.New("the server went away")
			table.mu.Unlock()
			if err := tester.Click(locales.StructureReload()); err != nil {
				t.Fatal(err)
			}
			wait()
			if got := figuresOf(tester.Texts()); got != nil || !tester.HasText("the server went away") {
				t.Errorf("the section shows %q after a reload that failed: %q", got, tester.Texts())
			}
		})
	})

	t.Run("are read on a read-only connection", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if err := os.WriteFile(path, []byte("[connections.locked]\nhost = \"h\"\nreadonly = true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		shows := make(chan func(), 8)
		var opened driver.Config
		drv := configDriver{connDriver: connDriver{conn: sizeConn{plainTableConn{table: &sizedTable{size: &full}}}}, opened: &opened}
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": drv},
			ConfigPath: path,
			TabsPath:   filepath.Join(dir, "tabs.json"),
			Update:     func(fn func()) { shows <- fn },
		})
		s := a.tableTab("locked", "", "showcase", "many_rows", "", drv).structure
		tester := ui.NewTester(s.view, 1100, 800)
		tester.Frame()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the structure was not read")
		}
		tester.Frame()
		want := []string{"~250,000", "16.3 MB", "7.1 MB", "23.4 MB"}
		if got := figuresOf(tester.Texts()); !opened.ReadOnly || !slices.Equal(got, want) {
			t.Errorf("a session that is read-only: %v, and shows %q want %q", opened.ReadOnly, got, want)
		}
	})
}

// configDriver is connDriver that keeps the config its last session was opened with.
type configDriver struct {
	connDriver
	opened *driver.Config
}

func (d configDriver) Open(_ context.Context, conf driver.Config) (driver.Conn, error) {
	*d.opened = conf
	return d.conn, nil
}
