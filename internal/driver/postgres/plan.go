package postgres

import (
	"strings"
	"unicode/utf8"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Planner = Driver{}

// Plan reads the plans PostgreSQL and CockroachDB write as text, which is what EXPLAIN gives unless it is asked for another format.
// A plan in JSON, XML or YAML is left as the rows it came in.
func (Driver) Plan(cols []driver.Column, rows [][]driver.Value) *driver.Plan {
	if lines, ok := driver.PlanLines(cols, rows, "QUERY PLAN"); ok {
		return textPlan(lines)
	}
	if lines, ok := driver.PlanLines(cols, rows, "info"); ok {
		return cockroachPlan(lines)
	}
	return nil
}

// textPlan reads a plan of PostgreSQL: the first line is its root, and a step under another starts with an arrow.
// A line without one, under a step, is a detail of that step, and the lines at the left edge after the last step are about the whole plan.
// PostgreSQL starts a row at each end of a line, those inside a value of the query too: a line at the left edge before the last step is the rest of the detail above it.
// What follows an empty line is left out of the tree, as the plan of another query a rule made is, and reads as about the whole plan.
func textPlan(lines []string) *driver.Plan {
	// The other formats start with a bracket or a dash, and a step with the capital of its name.
	if first := lines[0]; first == "" || first[0] < 'A' || first[0] > 'Z' {
		return nil
	}
	lastStep := 0
	for i, line := range lines {
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.TrimLeft(line, " "), "->") && line[0] == ' ' {
			lastStep = i
		}
	}
	var o driver.PlanOutline
	ended := false
	for i, line := range lines {
		text := strings.TrimLeft(line, " ")
		indent := len(line) - len(text)
		name, arrow := strings.CutPrefix(text, "->")
		last := o.Last()
		switch {
		case i == 0:
			o.Add(0, textStep(text))
		case text == "":
			ended = true
		case ended || indent == 0 && i > lastStep:
			ended = true
			o.Note(text)
		case indent == 0 && len(last.Details) > 0:
			last.Details[len(last.Details)-1] += "\n" + line
		case indent == 0:
			last.Details = append(last.Details, line)
		case arrow:
			o.Add(indent, textStep(name))
		case heads(lines[i+1:], indent):
			o.Add(indent, &driver.PlanNode{Operation: text})
		default:
			last.Details = append(last.Details, text)
		}
	}
	return o.Plan()
}

// heads reports whether a line indented by indent, and followed by rest, names the steps under it, as "InitPlan 1" and "CTE totals" do:
// their arrow is further in than the line, where the arrow of a step after a detail is right under it.
func heads(rest []string, indent int) bool {
	if len(rest) == 0 {
		return false
	}
	text := strings.TrimLeft(rest[0], " ")
	return strings.HasPrefix(text, "->") && len(rest[0])-len(text) > indent
}

func textStep(line string) *driver.PlanNode {
	n := driver.PlanStep(line)
	on, using := strings.Index(n.Operation, " on "), strings.Index(n.Operation, " using ")
	switch {
	case using >= 0 && (on < 0 || using < on):
		n.Operation, n.Target = n.Operation[:using], n.Operation[using+1:]
	case on >= 0:
		n.Operation, n.Target = n.Operation[:on], n.Operation[on+len(" on "):]
	}
	return n
}

// cockroachPlan reads a plan of CockroachDB: a step is a line with a bullet, drawn under the step that reads from it, and its details are the lines after it.
// The lines at the left edge, before the tree and after it, are about the whole plan.
// One of those before the tree says how the query is distributed, and the first step is at the left edge: a column named info that holds anything else is no plan, nor is a plan written another way, as EXPLAIN (OPT) writes it.
func cockroachPlan(lines []string) *driver.Plan {
	var o driver.PlanOutline
	distributed, ended := false, false
	for _, line := range lines {
		text := strings.TrimLeft(line, " │├└─")
		column := utf8.RuneCountInString(line) - utf8.RuneCountInString(text)
		name, bullet := strings.CutPrefix(text, "• ")
		last := o.Last()
		switch {
		case text == "":
		case bullet && !ended:
			if last == nil && (column != 0 || !distributed) {
				return nil
			}
			o.Add(column, &driver.PlanNode{Operation: name})
		case ended || column == 0:
			distributed = distributed || strings.HasPrefix(text, "distribution:")
			ended = last != nil
			o.Note(text)
		case last == nil:
			return nil
		default:
			cockroachDetail(last, text)
		}
	}
	return o.Plan()
}

func cockroachDetail(n *driver.PlanNode, text string) {
	key, value, _ := strings.Cut(text, ": ")
	switch key {
	case "table":
		n.Target = value
	case "estimated row count":
		// The count is followed by what share of the table it is, and how old that guess is.
		var about string
		n.Rows, about, _ = strings.Cut(value, " (")
		if about != "" {
			n.Details = append(n.Details, strings.TrimSuffix(about, ")"))
		}
	case "actual row count":
		n.ActualRows = value
	case "execution time":
		n.ActualTime = value
	default:
		n.Details = append(n.Details, text)
	}
}
