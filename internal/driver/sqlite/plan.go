package sqlite

import (
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Planner = Driver{}

// Plan reads the rows of EXPLAIN QUERY PLAN, each a step with its id and the id of the step it is under, which comes before it.
// The rows of a plain EXPLAIN are the instructions of the query's program, which hold no tree.
func (Driver) Plan(cols []driver.Column, rows [][]driver.Value) *driver.Plan {
	if len(cols) != 4 || cols[0].Name != "id" || cols[1].Name != "parent" || cols[2].Name != "notused" || cols[3].Name != "detail" {
		return nil
	}
	plan := &driver.Plan{}
	steps := map[string]*driver.PlanNode{}
	for _, row := range rows {
		if len(row) != 4 {
			return nil
		}
		id, under := row[0].Text, row[1].Text
		n := &driver.PlanNode{Operation: row[3].Text}
		// A scan and a search name their table next, and how they read it after.
		if verb, rest, ok := strings.Cut(n.Operation, " "); ok && (verb == "SCAN" || verb == "SEARCH") {
			n.Operation, n.Target = verb, rest
		}
		parent := steps[under]
		switch {
		// Rows that say of a step twice, or put it under a step that did not come first, are not a plan SQLite wrote: every step of them shows as the rows they are.
		case steps[id] != nil || parent == nil && under != "0":
			return nil
		case parent == nil:
			plan.Roots = append(plan.Roots, n)
		default:
			parent.Children = append(parent.Children, n)
		}
		steps[id] = n
	}
	if len(plan.Roots) == 0 {
		return nil
	}
	return plan
}
