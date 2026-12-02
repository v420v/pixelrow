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
	h := &history{}
	for i := range historyMost + 5 {
		h.add(historyEntry{sql: "SELECT " + strconv.Itoa(i)})
	}
	// The newest comes first, and the oldest give way.
	if len(h.entries) != historyMost || h.entries[0].sql != "SELECT "+strconv.Itoa(historyMost+4) || h.entries[historyMost-1].sql != "SELECT 5" {
		t.Errorf("kept %d entries, from %q to %q", len(h.entries), h.entries[0].sql, h.entries[len(h.entries)-1].sql)
	}
}

func TestRecord(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name    string
		result  *result
		outcome string
		failed  bool
	}{
		{"rows", &result{columns: []ui.TableColumn{{Title: "id"}}, rows: make([][]driver.Value, 3), total: 3, elapsed: 5 * time.Millisecond}, "3 rows · 5 ms", false},
		{"a command", &result{command: "UPDATE 2", elapsed: 5 * time.Millisecond}, "UPDATE 2 · 5 ms", false},
		{"an error, by its first line", &result{err: errors.New("syntax error\nLINE 1: SELEC")}, "syntax error", true},
		{"an error of the database", &result{err: &driver.Error{Message: "relation \"x\" does not exist"}}, "ERROR: relation \"x\" does not exist", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &QueryPane{history: &history{}}
			p.record("  SELECT 1;\n", at, tt.result)
			got := p.history.entries[0]
			if got.sql != "SELECT 1;" || got.at != at || got.outcome != tt.outcome || got.failed != tt.failed {
				t.Errorf("got %+v, want outcome %q, failed %v", got, tt.outcome, tt.failed)
			}
		})
	}
	// A pane without a history keeps nothing, and does not mind.
	(&QueryPane{}).record("SELECT 1", at, &result{})
}

func TestHistoryView(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n[connections.b]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tt := ui.NewTester(a.View, 900, 500)
	a.newQuery("a")
	first := a.tabs[a.active].pane
	a.newQuery("a")
	second := a.tabs[a.active].pane
	a.newQuery("b")
	other := a.tabs[a.active].pane
	// The tabs of a connection share its history, and those of another have their own.
	if first.history != second.history || first.history == other.history {
		t.Fatal("the histories are not one for each connection")
	}
	first.record("SELECT *\n  FROM orders", time.Now(), &result{command: "SELECT 9", elapsed: time.Millisecond})

	a.show(1)
	tt.Frame()
	if err := tt.Click("History"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// A query shows on one line, and goes to the editor whole when chosen, without running.
	if err := tt.Click("SELECT * FROM orders"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if got := second.editor.Buffer.String(); got != "SELECT *\n  FROM orders" || second.historyOpen || second.busy() {
		t.Errorf("the editor holds %q, the history is open: %v, a query runs: %v", got, second.historyOpen, second.busy())
	}

	a.show(2)
	tt.Frame()
	if err := tt.Click("History"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("SELECT * FROM orders"); ok || !tt.HasText("No query has run on this connection yet") {
		t.Errorf("the history of another connection shows %q", tt.Texts())
	}
}
