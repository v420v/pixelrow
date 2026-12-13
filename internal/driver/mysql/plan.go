package mysql

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Planner = Driver{}

// Plan reads the plans that hold a tree: MySQL's in the format TREE, which EXPLAIN ANALYZE writes too, and TiDB's.
// The table that EXPLAIN gives in MySQL and MariaDB without a format has a row to a table of the query, and no tree, and a plan in JSON is left as it came.
func (Driver) Plan(cols []driver.Column, rows [][]driver.Value) *driver.Plan {
	// MySQL writes the whole plan in one value.
	if lines, ok := driver.PlanLines(cols, rows, "EXPLAIN"); ok {
		if len(lines) != 1 {
			return nil
		}
		return treePlan(strings.Split(lines[0], "\n"))
	}
	return tidbPlan(cols, rows)
}

// treePlan reads a plan of MySQL, where every step is a line that starts with an arrow, indented under the step that reads from it.
func treePlan(lines []string) *driver.Plan {
	var o driver.PlanOutline
	for _, line := range lines {
		text := strings.TrimLeft(line, " ")
		name, arrow := strings.CutPrefix(text, "-> ")
		switch {
		case text == "":
		case !arrow:
			return nil
		default:
			o.Add(len(line)-len(text), treeStep(name))
		}
	}
	return o.Plan()
}

// A step is written as "Table scan on posts", with what it reads, or as "Filter: (id > 1)", with what it does it by.
func treeStep(line string) *driver.PlanNode {
	n := driver.PlanStep(line)
	on, by := strings.Index(n.Operation, " on "), strings.Index(n.Operation, ": ")
	switch {
	case by >= 0 && (on < 0 || by < on):
		n.Details = slices.Insert(n.Details, 0, n.Operation[by+len(": "):])
		n.Operation = n.Operation[:by]
	case on >= 0:
		n.Operation, n.Target = n.Operation[:on], n.Operation[on+len(" on "):]
	}
	return n
}

// tidbPlan reads a plan of TiDB: a row to a step, whose id is drawn under the step that reads from it.
func tidbPlan(cols []driver.Column, rows [][]driver.Value) *driver.Plan {
	names := make([]string, len(cols))
	for i, col := range cols {
		names[i] = col.Name
	}
	if len(names) == 0 || names[0] != "id" || !slices.Contains(names, "estRows") || !slices.Contains(names, "task") {
		return nil
	}
	var o driver.PlanOutline
	for _, row := range rows {
		if len(row) != len(names) {
			return nil
		}
		id := row[0].Text
		name := strings.TrimLeft(id, " │├└─")
		n := &driver.PlanNode{Operation: name}
		for i, v := range row[1:] {
			if v.Null || v.Text == "" || v.Text == "N/A" {
				continue
			}
			switch name := names[i+1]; name {
			case "estRows":
				n.Rows = v.Text
			case "actRows":
				n.ActualRows = v.Text
			case "access object":
				n.Target = v.Text
			case "execution info":
				tidbRun(n, v.Text)
			case "task", "operator info":
				n.Details = append(n.Details, v.Text)
			default:
				n.Details = append(n.Details, name+": "+v.Text)
			}
		}
		o.Add(utf8.RuneCountInString(id)-utf8.RuneCountInString(name), n)
	}
	return o.Plan()
}

// tidbRun reads what TiDB tells of a step it ran, which starts with its time and its loops, as "time:2.1ms, loops:2, …".
// A step run inside the storage tells them another way, and is left as a detail.
func tidbRun(n *driver.PlanNode, info string) {
	if after, ok := strings.CutPrefix(info, "time:"); ok {
		n.ActualTime, info, _ = strings.Cut(after, ", ")
		if after, ok := strings.CutPrefix(info, "loops:"); ok {
			n.Loops, info, _ = strings.Cut(after, ", ")
		}
	}
	if info != "" {
		n.Details = append(n.Details, info)
	}
}
