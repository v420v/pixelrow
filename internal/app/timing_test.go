package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// timedStatement is a statement of a text whose result arrives wait after the one before it.
type timedStatement struct {
	wait    time.Duration
	command string
	// err, if not nil, is what the statement fails with in place of a result, which ends the run.
	err error
}

// timedConn answers any text with the results of statements.
type timedConn struct {
	driver.Conn
	statements []timedStatement
}

func (c timedConn) Query(context.Context, string) (driver.Results, error) {
	return &timedRows{statements: c.statements, at: -1}, nil
}

// batchedConn is a timedConn whose server holds the results back to the end of the run.
type batchedConn struct{ timedConn }

func (c batchedConn) Query(ctx context.Context, sql string) (driver.Results, error) {
	res, err := c.timedConn.Query(ctx, sql)
	return batchedRows{res.(*timedRows)}, err
}

type batchedRows struct{ *timedRows }

func (batchedRows) Batched() bool { return true }

func (timedConn) Close() error { return nil }

func (timedConn) Ping(context.Context) error { return nil }

type timedRows struct {
	driver.Results
	statements []timedStatement
	// at is the statement whose result is read, and err what the run ended with.
	at  int
	err error
}

func (r *timedRows) NextResultSet() bool {
	r.at++
	if r.at >= len(r.statements) {
		return false
	}
	s := r.statements[r.at]
	time.Sleep(s.wait)
	r.err = s.err
	return s.err == nil
}
func (r *timedRows) Columns() []driver.Column { return nil }
func (r *timedRows) Next() bool               { return false }
func (r *timedRows) Command() string          { return r.statements[r.at].command }
func (r *timedRows) Close() error             { return r.err }

// timedRun runs text, whose statements the database answers as statements, in a pane with a history, and returns the pane once it shows their results.
// within is how long the test waited for them, which the run took no longer than.
func timedRun(t *testing.T, text string, statements ...timedStatement) (p *QueryPane, within time.Duration) {
	t.Helper()
	return runOn(t, timedConn{statements: statements}, text)
}

// runOn is timedRun on a session the test made.
func runOn(t *testing.T, conn driver.Conn, text string) (p *QueryPane, within time.Duration) {
	t.Helper()
	shows := make(chan func(), 1)
	open := func(context.Context) (driver.Conn, error) { return conn, nil }
	p = NewQueryPane(testDriver{}, open, func(fn func()) { shows <- fn })
	p.history = &history{}
	p.SetText(text)
	start := time.Now()
	p.runAll()
	select {
	case show := <-shows:
		within = time.Since(start)
		show()
	case <-time.After(5 * time.Second):
		t.Fatal("the pane showed nothing")
	}
	return p, within
}

// sum adds up the times the results of a run show.
func sum(rs []*result) time.Duration {
	var d time.Duration
	for _, r := range rs {
		d += r.elapsed
	}
	return d
}

func TestStatementTimes(t *testing.T) {
	const (
		ms    = time.Millisecond
		three = "UPDATE a; UPDATE b; UPDATE c"
		one   = "UPDATE a"
	)
	failure := &driver.Error{Message: `relation "c" does not exist`}

	t.Run("of a run of three statements", func(t *testing.T) {
		statements := []timedStatement{{wait: 1 * ms, command: "UPDATE 1"}, {wait: 4 * ms, command: "UPDATE 2"}, {wait: 2 * ms, command: "UPDATE 3"}}
		p, within := timedRun(t, three, statements...)
		tester := ui.NewTester(p.View, 900, 500)
		if len(p.results) != len(statements) {
			t.Fatalf("got %d results, want %d", len(p.results), len(statements))
		}

		t.Run("gives each result the time its own statement took", func(t *testing.T) {
			for i, r := range p.results {
				if r.elapsed < statements[i].wait {
					t.Errorf("result %d took %v, less than the %v its statement waited", i+1, r.elapsed, statements[i].wait)
				}
			}
		})
		t.Run("gives them times that add up to the time of the run", func(t *testing.T) {
			// Were each given the time of the whole run, the three would add up to three times what the run took.
			if got := sum(p.results); got < 7*ms || got > within {
				t.Errorf("the times add up to %v, want the 7ms the statements waited to the %v the run took", got, within)
			}
		})
		t.Run("shows the time of the result that is chosen in the status line", func(t *testing.T) {
			for i, r := range p.results {
				if err := tester.Click(locales.ResultSet(i + 1)); err != nil {
					t.Fatal(err)
				}
				tester.Frame()
				if want := statements[i].command + " · " + formatElapsed(r.elapsed); !tester.HasText(want) {
					t.Errorf("result %d shows %q, want %q among them", i+1, tester.Texts(), want)
				}
			}
		})
		t.Run("keeps the time of the whole run in the history", func(t *testing.T) {
			want := "UPDATE 3 · " + formatElapsed(sum(p.results))
			if got := p.history.entries[0].outcome; got != want {
				t.Errorf("the history says %q, want %q", got, want)
			}
		})
	})

	t.Run("of a run that fails at its third statement", func(t *testing.T) {
		statements := []timedStatement{{wait: 1 * ms, command: "UPDATE 1"}, {wait: 1 * ms, command: "UPDATE 2"}, {wait: 3 * ms, err: failure}}
		p, within := timedRun(t, three, statements...)
		tester := ui.NewTester(p.View, 900, 500)
		tester.Frame()
		if len(p.results) != len(statements) {
			t.Fatalf("got %d results, want %d", len(p.results), len(statements))
		}
		failed := p.results[2]

		t.Run("gives the statement that failed its own time", func(t *testing.T) {
			if failed.err == nil || failed.elapsed < statements[2].wait {
				t.Errorf("the result has the error %v and took %v, want the failure after at least %v", failed.err, failed.elapsed, statements[2].wait)
			}
			if got := sum(p.results); got < 5*ms || got > within {
				t.Errorf("the times add up to %v, want the 5ms the statements waited to the %v the run took", got, within)
			}
		})
		t.Run("shows that time beside the error", func(t *testing.T) {
			texts := tester.Texts()
			if !slices.Contains(texts, errorText(failure)) || !slices.Contains(texts, formatElapsed(failed.elapsed)) {
				t.Errorf("the status line is among %q, want %q and %q", texts, errorText(failure), formatElapsed(failed.elapsed))
			}
		})
	})

	t.Run("of a run that fails at the first of its statements", func(t *testing.T) {
		p, _ := timedRun(t, three, timedStatement{wait: 2 * ms, err: failure})
		tester := ui.NewTester(p.View, 900, 500)
		tester.Frame()
		t.Run("shows the time of that statement beside the error, though it is the one result", func(t *testing.T) {
			texts := tester.Texts()
			if len(p.results) != 1 || !slices.Contains(texts, errorText(failure)) || !slices.Contains(texts, formatElapsed(p.result.elapsed)) {
				t.Errorf("of %d results the status line is among %q, want %q and %q", len(p.results), texts, errorText(failure), formatElapsed(p.result.elapsed))
			}
		})
	})

	t.Run("of a database that holds its results back to the end of the run", func(t *testing.T) {
		statements := []timedStatement{{wait: 1 * ms, command: "UPDATE 1"}, {wait: 4 * ms, command: "UPDATE 2"}, {wait: 2 * ms, command: "UPDATE 3"}}
		p, within := runOn(t, batchedConn{timedConn{statements: statements}}, three)
		if len(p.results) != len(statements) {
			t.Fatalf("got %d results, want %d", len(p.results), len(statements))
		}
		// When a result arrived says nothing there: the first would take the time of them all.
		t.Run("gives each result the time of the whole run", func(t *testing.T) {
			for i, r := range p.results {
				if r.elapsed < 7*ms || r.elapsed > within || r.elapsed != p.results[0].elapsed {
					t.Errorf("result %d took %v, want the 7ms the statements waited to the %v the run took, as the first", i+1, r.elapsed, within)
				}
			}
		})
		t.Run("keeps the time of the run in the history, counted once", func(t *testing.T) {
			want := "UPDATE 3 · " + formatElapsed(p.results[0].elapsed)
			if got := p.history.entries[0].outcome; got != want {
				t.Errorf("the history says %q, want %q", got, want)
			}
		})
	})

	t.Run("of a run of one statement", func(t *testing.T) {
		t.Run("shows the time of the whole run", func(t *testing.T) {
			p, within := timedRun(t, one, timedStatement{wait: 2 * ms, command: "UPDATE 1"})
			tester := ui.NewTester(p.View, 900, 500)
			tester.Frame()
			r := p.result
			if len(p.results) != 1 || r.elapsed < 2*ms || r.elapsed > within {
				t.Fatalf("got %d results, the one shown of %v, want one of 2ms to %v", len(p.results), r.elapsed, within)
			}
			want := "UPDATE 1 · " + formatElapsed(r.elapsed)
			if !tester.HasText(want) || p.history.entries[0].outcome != want {
				t.Errorf("the status line is among %q and the history says %q, want %q in both", tester.Texts(), p.history.entries[0].outcome, want)
			}
		})
		t.Run("shows an error alone when it fails", func(t *testing.T) {
			p, _ := timedRun(t, one, timedStatement{wait: 2 * ms, err: failure})
			tester := ui.NewTester(p.View, 900, 500)
			tester.Frame()
			texts := tester.Texts()
			if !slices.Contains(texts, errorText(failure)) || slices.Contains(texts, formatElapsed(p.result.elapsed)) {
				t.Errorf("the status line is among %q, want %q and no time", texts, errorText(failure))
			}
		})
	})
}
