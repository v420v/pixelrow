package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// planDriver is the driver of a database that tells the plan of a query: plan for every result, and none when it is nil.
type planDriver struct {
	testDriver
	plan *driver.Plan
	// scanned is set for a database whose rows are scanned out of it at a cost each, which the pane does not read past those it keeps.
	scanned bool
}

func (d planDriver) Select(q driver.Query) (string, bool) {
	sql, _ := d.testDriver.Select(q)
	return sql, !d.scanned
}

func (d planDriver) Plan([]driver.Column, [][]driver.Value) *driver.Plan { return d.plan }

// planPane returns a pane that has run an EXPLAIN on a database of drv, which answered it in rows rows.
func planPane(t *testing.T, drv driver.Driver, rows int) *QueryPane {
	t.Helper()
	shows := make(chan func(), 1)
	open := func(context.Context) (driver.Conn, error) {
		_, paged := drv.Select(driver.Query{})
		return tableConn{rows: rows, queries: new([]string), scanned: !paged}, nil
	}
	p := NewQueryPane(drv, open, func(fn func()) { shows <- fn })
	p.start("EXPLAIN SELECT * FROM orders", 0)
	select {
	case show := <-shows:
		show()
	case <-time.After(5 * time.Second):
		t.Fatal("the pane showed nothing")
	}
	return p
}

func TestPlanOfAQuery(t *testing.T) {
	scan := &driver.PlanNode{Operation: "Seq Scan", Target: "orders", Cost: "0.00..90.00", Details: []string{"Filter: (id > 3)"}}
	tree := &driver.Plan{
		Roots: []*driver.PlanNode{{Operation: "Sort", Cost: "162.34..162.96", Children: []*driver.PlanNode{scan}}},
		Notes: []string{"Planning Time: 4.493 ms"},
	}
	// The rows the database gave are those of tableConn, whose first holds user1.
	const row = "user1"

	t.Run("shows as a tree", func(t *testing.T) {
		p := planPane(t, planDriver{plan: tree}, 2)
		tester := ui.NewTester(p.View, 900, 500)
		tests := []struct {
			name string
			text string
		}{
			{name: "shows the step nothing reads from", text: "Sort"},
			{name: "shows the step under it, open", text: "Seq Scan"},
			{name: "shows the table a step reads beside what it does", text: "orders"},
			{name: "shows the cost of a step", text: "0.00..90.00"},
			{name: "shows the rest of what the database says of a step", text: "Filter: (id > 3)"},
			{name: "shows what the database says of the whole plan under the tree", text: "Planning Time: 4.493 ms"},
			{name: "heads the column of a number some step has", text: locales.PlanCost()},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if !tester.HasText(tt.text) {
					t.Errorf("%q does not show among %q", tt.text, tester.Texts())
				}
			})
		}
		t.Run("shows no column for a number no step has", func(t *testing.T) {
			if tester.HasText(locales.PlanActualTime()) || tester.HasText(locales.PlanLoops()) {
				t.Errorf("a column of a step that ran shows among %q", tester.Texts())
			}
		})
		t.Run("shows none of the rows the database gave", func(t *testing.T) {
			if tester.HasText(row) {
				t.Errorf("%q shows among %q", row, tester.Texts())
			}
		})
		t.Run("counts its steps in the status line", func(t *testing.T) {
			if got, want := p.result.summary(), locales.PlanSteps(2); !strings.HasPrefix(got, want) {
				t.Errorf("the status line says %q, want %q", got, want)
			}
		})
		t.Run("hides the steps under a step that is closed", func(t *testing.T) {
			p.result.plan.outline.Open.Remove(tree.Roots[0])
			tester.Frame()
			if tester.HasText("Seq Scan") || !tester.HasText("Sort") {
				t.Errorf("the steps that show are among %q, want Sort alone", tester.Texts())
			}
		})
		t.Run("shows the rows the database gave once Plan is clicked, and counts them", func(t *testing.T) {
			if err := tester.Click(locales.PlanTree()); err != nil {
				t.Fatal(err)
			}
			if !tester.HasText(row) || tester.HasText("Sort") {
				t.Errorf("after the click %q shows, want the rows", tester.Texts())
			}
			if got, want := p.result.summary(), locales.ResultRows(2); !strings.HasPrefix(got, want) {
				t.Errorf("the status line says %q, want %q", got, want)
			}
		})
		t.Run("shows the tree again once Plan is clicked again", func(t *testing.T) {
			if err := tester.Click(locales.PlanTree()); err != nil {
				t.Fatal(err)
			}
			if tester.HasText(row) || !tester.HasText("Sort") {
				t.Errorf("after the click %q shows, want the tree", tester.Texts())
			}
		})
	})

	t.Run("shows as the rows the database gave", func(t *testing.T) {
		tests := []struct {
			name string
			drv  driver.Driver
			// rows is how many the database answered in, and 2 when not set.
			rows int
		}{
			{name: "shows the rows of a result the database's driver reads no tree in", drv: planDriver{}},
			{name: "shows the rows of a database whose driver reads no plans", drv: testDriver{}},
			{name: "shows the rows of a plan of more rows than a result keeps, whose tree would be cut short", drv: planDriver{plan: tree}, rows: maxRows + 1},
			{name: "shows the rows of a plan the pane stopped reading before its end", drv: planDriver{plan: tree, scanned: true}, rows: maxRows + 1},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := planPane(t, tt.drv, max(tt.rows, 2))
				tester := ui.NewTester(p.View, 900, 500)
				if p.result.plan != nil || !tester.HasText(row) {
					t.Errorf("the result has the plan %v and shows %q, want no plan and the rows", p.result.plan, tester.Texts())
				}
				if labels := tester.Texts(); slices.Contains(labels, locales.PlanTree()) {
					t.Errorf("the button %q shows among %q", locales.PlanTree(), labels)
				}
			})
		}
	})
}
