package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestHistory(t *testing.T) {
	t.Run("of a connection", func(t *testing.T) {
		h := &history{}
		for i := range historyMost + 5 {
			h.add(historyEntry{sql: "SELECT " + strconv.Itoa(i)})
		}
		t.Run("puts the newest query first", func(t *testing.T) {
			if got, want := h.entries[0].sql, "SELECT "+strconv.Itoa(historyMost+4); got != want {
				t.Errorf("got %q first, want %q", got, want)
			}
		})
		t.Run("lets the oldest queries give way once it is full", func(t *testing.T) {
			if len(h.entries) != historyMost || h.entries[historyMost-1].sql != "SELECT 5" {
				t.Errorf("kept %d entries, from %q to %q", len(h.entries), h.entries[0].sql, h.entries[len(h.entries)-1].sql)
			}
		})
	})

	t.Run("of a query that ran", func(t *testing.T) {
		at := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
		tests := []struct {
			name   string
			result *result
			// took is the time of the whole run.
			took time.Duration
			// outcome is what the history says came of the query.
			outcome string
			failed  bool
		}{
			{
				name:    "says how many rows were read and how long it took",
				result:  &result{columns: []ui.TableColumn{{Title: "id"}}, rows: make([][]driver.Value, 3), total: 3, elapsed: 5 * time.Millisecond},
				took:    5 * time.Millisecond,
				outcome: "3 rows · 5 ms",
			},
			{
				name:    "says what a command did and how long it took",
				result:  &result{command: "UPDATE 2", elapsed: 5 * time.Millisecond},
				took:    5 * time.Millisecond,
				outcome: "UPDATE 2 · 5 ms",
			},
			{
				name:    "says how long the whole run took, where it ended at one statement of several",
				result:  &result{command: "UPDATE 2", elapsed: 5 * time.Millisecond},
				took:    40 * time.Millisecond,
				outcome: "UPDATE 2 · 40 ms",
			},
			{
				name:    "keeps the first line of an error",
				result:  &result{err: errors.New("syntax error\nLINE 1: SELEC")},
				outcome: "syntax error",
				failed:  true,
			},
			{
				name:    "keeps an error of the database as the screen shows it",
				result:  &result{err: &driver.Error{Message: "relation \"x\" does not exist"}},
				outcome: "ERROR: relation \"x\" does not exist",
				failed:  true,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := &QueryPane{history: &history{}}
				p.record("  SELECT 1;\n", at, tt.result, tt.took)
				got := p.history.entries[0]
				if got.sql != "SELECT 1;" || got.at != at || got.outcome != tt.outcome || got.failed != tt.failed {
					t.Errorf("got %+v, want outcome %q, failed %v", got, tt.outcome, tt.failed)
				}
			})
		}
		t.Run("keeps nothing in a pane without a history", func(t *testing.T) {
			// It does not mind: there is nothing to compare, only nothing to break.
			(&QueryPane{}).record("SELECT 1", at, &result{}, 0)
		})
	})

	t.Run("in the pane of a query", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n[connections.b]\nhost = \"h\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 900, 500)
		a.newQuery("a")
		first := a.tabs[a.active].pane
		a.newQuery("a")
		second := a.tabs[a.active].pane
		a.newQuery("b")
		other := a.tabs[a.active].pane
		// Each rule starts from where the one before it left the window, and none of the rest holds without this one.
		if !t.Run("is shared by the tabs of a connection, and apart from that of another", func(t *testing.T) {
			if first.history != second.history || first.history == other.history {
				t.Fatal("the histories are not one for each connection")
			}
		}) {
			return
		}
		first.record("SELECT *\n  FROM orders", time.Now(), &result{command: "SELECT 9", elapsed: time.Millisecond}, time.Millisecond)

		a.show(1)
		tester.Frame()
		if err := tester.Click("History"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		t.Run("shows a query of several lines on one line", func(t *testing.T) {
			if _, ok := tester.Find("SELECT * FROM orders"); !ok {
				t.Errorf("the query is not among %q", tester.Texts())
			}
		})
		if err := tester.Click("SELECT * FROM orders"); err != nil {
			t.Fatalf("%v: %q", err, tester.Texts())
		}
		tester.Frame()
		t.Run("puts the query chosen in the editor whole", func(t *testing.T) {
			if got, want := second.editor.Buffer.String(), "SELECT *\n  FROM orders"; got != want {
				t.Errorf("the editor holds %q, want %q", got, want)
			}
		})
		t.Run("closes once a query is chosen", func(t *testing.T) {
			if second.historyOpen {
				t.Error("the history is still open")
			}
		})
		t.Run("does not run the query chosen", func(t *testing.T) {
			if second.busy() {
				t.Error("a query runs")
			}
		})

		a.show(2)
		tester.Frame()
		if err := tester.Click("History"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		t.Run("does not show the queries of another connection", func(t *testing.T) {
			if _, ok := tester.Find("SELECT * FROM orders"); ok {
				t.Errorf("the history of another connection shows %q", tester.Texts())
			}
		})
		t.Run("says so when no query has run on the connection", func(t *testing.T) {
			if !tester.HasText("No query has run on this connection yet") {
				t.Errorf("the history of another connection shows %q", tester.Texts())
			}
		})
	})
}
