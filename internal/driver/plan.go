package driver

import "strings"

// Planner is what a Driver implements when its database tells the plan of a query, as the answer to an EXPLAIN, in rows that hold a tree.
type Planner interface {
	// Plan returns the tree the rows of a result tell.
	// It is nil for a result that is no plan, and for a plan in a form that holds no tree or that the driver does not read.
	Plan(cols []Column, rows [][]Value) *Plan
}

// Plan is how a database means to run a query, or how it ran it.
type Plan struct {
	// Roots are the steps no other step reads from: one, in most plans.
	Roots []*PlanNode
	// Notes are what the database wrote of the plan as a whole, such as how long the query took.
	Notes []string
}

// PlanNode is a step of a Plan.
// Each of its texts is as the database wrote it, and "" where it wrote none.
type PlanNode struct {
	// Operation is what the step does, such as "Seq Scan", and Target the table or index it does it to.
	Operation, Target string
	// Cost and Rows are what the database expects of the step.
	Cost, Rows string
	// ActualTime, ActualRows and Loops are what the step took, of a statement that ran the query.
	ActualTime, ActualRows, Loops string
	// Details are the rest of what the database wrote of the step, such as its condition.
	Details  []string
	Children []*PlanNode
}

// PlanOutline builds a Plan from steps written one to a line, each indented under the step that reads from it.
type PlanOutline struct {
	plan Plan
	// open are the steps that the next can be a child of, each with the column it was written at.
	open []outlined
}

type outlined struct {
	column int
	node   *PlanNode
}

// Add puts n, written at column, under the last step before it that was written further left.
func (o *PlanOutline) Add(column int, n *PlanNode) {
	for len(o.open) > 0 && o.open[len(o.open)-1].column >= column {
		o.open = o.open[:len(o.open)-1]
	}
	if len(o.open) == 0 {
		o.plan.Roots = append(o.plan.Roots, n)
	} else {
		parent := o.open[len(o.open)-1].node
		parent.Children = append(parent.Children, n)
	}
	o.open = append(o.open, outlined{column, n})
}

// Last is the step added last, or nil before the first.
func (o *PlanOutline) Last() *PlanNode {
	if len(o.open) == 0 {
		return nil
	}
	return o.open[len(o.open)-1].node
}

func (o *PlanOutline) Note(text string) {
	o.plan.Notes = append(o.plan.Notes, text)
}

// Plan is nil when no step was added.
func (o *PlanOutline) Plan() *Plan {
	if len(o.plan.Roots) == 0 {
		return nil
	}
	return &o.plan
}

// PlanLines returns the lines of a plan that a database wrote as text, a line to a row of the one column named column.
// It reports false for a result of another shape.
func PlanLines(cols []Column, rows [][]Value, column string) ([]string, bool) {
	if len(cols) != 1 || cols[0].Name != column || len(rows) == 0 {
		return nil, false
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		if len(row) != 1 || row[0].Null {
			return nil, false
		}
		lines[i] = row[0].Text
	}
	return lines, true
}

// numbers reads into n what a parenthesis after a step holds, such as "cost=0.00..12.00 rows=100 width=36".
// What n has no field for is added to its details.
func numbers(n *PlanNode, group string) {
	actual := false
	if rest, ok := strings.CutPrefix(group, "actual "); ok {
		actual, group = true, rest
	}
	var others []string
	for field := range strings.FieldsSeq(group) {
		key, value, _ := strings.Cut(field, "=")
		switch {
		case value == "":
			others = append(others, field)
		case key == "cost":
			n.Cost = value
		case key == "time":
			n.ActualTime = value
		case key == "loops":
			n.Loops = value
		case key == "rows" && actual:
			n.ActualRows = value
		case key == "rows":
			n.Rows = value
		default:
			others = append(others, field)
		}
	}
	if len(others) > 0 {
		n.Details = append(n.Details, strings.Join(others, " "))
	}
}

// stepNumbers are what the numbers of a step start with, after its name.
// PostgreSQL puts one space before those of a step that ran when it is asked for no costs, and two before the costs.
var stepNumbers = []string{"  (cost=", " (actual ", " (never executed)"}

// PlanStep reads a step as PostgreSQL and MySQL write it: its name, then its numbers in parentheses.
// The name is left whole in Operation, for the caller to tell its target from.
func PlanStep(line string) *PlanNode {
	at := len(line)
	for _, mark := range stepNumbers {
		if i := strings.Index(line, mark); i >= 0 && i < at {
			at = i
		}
	}
	n := &PlanNode{Operation: strings.TrimSpace(line[:at])}
	groups := line[at:]
	for {
		_, after, ok := strings.Cut(groups, "(")
		if !ok {
			return n
		}
		var group string
		group, groups, _ = strings.Cut(after, ")")
		numbers(n, group)
	}
}
