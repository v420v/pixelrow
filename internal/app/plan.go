package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// plan is the tree of a result that is the plan of a query, which shows in place of the rows the database wrote it in.
type plan struct {
	tree *driver.Plan
	// fields are those of planFields that a step of the tree has something for, which are the columns after the first.
	fields []int
	steps  int
	// outline has every step open at first.
	outline ui.OutlineState[*driver.PlanNode]
	// row is the row the keys move from, or -1 for none.
	row int
	// rows is set while the result shows as the rows the database gave, in place of the tree.
	rows bool
}

// planFields are what the columns after the first can show of a step, in their order.
var planFields = []struct {
	id    string
	title func() string
	of    func(n *driver.PlanNode) string
	width float32
	align ui.Align
}{
	{id: "cost", title: locales.PlanCost, of: func(n *driver.PlanNode) string { return n.Cost }, width: 130, align: ui.End},
	{id: "rows", title: locales.PlanRows, of: func(n *driver.PlanNode) string { return n.Rows }, width: 90, align: ui.End},
	{id: "time", title: locales.PlanActualTime, of: func(n *driver.PlanNode) string { return n.ActualTime }, width: 130, align: ui.End},
	{id: "actualRows", title: locales.PlanActualRows, of: func(n *driver.PlanNode) string { return n.ActualRows }, width: 110, align: ui.End},
	{id: "loops", title: locales.PlanLoops, of: func(n *driver.PlanNode) string { return n.Loops }, width: 60, align: ui.End},
	{id: "details", title: locales.PlanDetails, of: func(n *driver.PlanNode) string { return strings.Join(n.Details, " · ") }, width: 480},
}

// planOf returns the tree drv reads in the rows of r, or nil where it reads none: the result then shows as any other.
// A plan of more rows than a result keeps reads as none, as its tree would end where the rows kept do.
func planOf(drv driver.Driver, r *result) *plan {
	planner, ok := drv.(driver.Planner)
	if !ok || len(r.rows) == 0 || r.total > len(r.rows) || r.stopped {
		return nil
	}
	tree := planner.Plan(r.cols, r.rows)
	if tree == nil {
		return nil
	}
	p := &plan{tree: tree, row: -1}
	// The rows of the outline are made once, as the tree does not change.
	p.outline.Generation = 1
	has := make([]bool, len(planFields))
	var walk func(nodes []*driver.PlanNode)
	walk = func(nodes []*driver.PlanNode) {
		for _, n := range nodes {
			p.steps++
			for i, f := range planFields {
				has[i] = has[i] || f.of(n) != ""
			}
			if len(n.Children) > 0 {
				p.outline.Open.Add(n)
				walk(n.Children)
			}
		}
	}
	walk(tree.Roots)
	for i, shown := range has {
		if shown {
			p.fields = append(p.fields, i)
		}
	}
	return p
}

func (r *result) planned() bool {
	return r.plan != nil && !r.plan.rows
}

func (p *QueryPane) planView(c *ui.Context, r *result) {
	t := c.Theme()
	pl := r.plan
	cols := []ui.TableColumn{{Title: locales.PlanOperation(), ID: "operation", Width: 360, MinWidth: 80}}
	for _, i := range pl.fields {
		f := planFields[i]
		cols = append(cols, ui.TableColumn{Title: f.title(), ID: f.id, Width: f.width, MinWidth: 40, Align: f.align})
	}
	pl.outline.List.Selected = &pl.row
	pl.outline.List.RowHeight = rowHeight
	pl.outline.List.Label = func(row int) string { return pl.outline.Item(row).Operation }
	// What a cell holds is cut to its column as a cell of rows is, so that a long detail costs what shows of it.
	width := func(col int) float32 {
		if set, ok := pl.outline.List.Columns.Widths[cols[col].ID]; ok {
			return set
		}
		return cols[col].Width
	}
	text := func(s string, col int) ui.Element {
		return ui.Text(c, cut(s, width(col))).Font(monospace).FontSize(smallText).SingleLine()
	}
	ui.Column(c).Fill().Children(func() {
		c.Key(r.id)
		ui.OutlineTable(c, &pl.outline, cols, pl.tree.Roots, func(n *driver.PlanNode) []*driver.PlanNode { return n.Children }, func(n *driver.PlanNode, col int) {
			if col > 0 {
				text(planFields[pl.fields[col-1]].of(n), col)
				return
			}
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				text(n.Operation, col).Shrink(0)
				if n.Target != "" {
					text(n.Target, col).TextColor(t.TextMuted)
				}
			})
		}).Grow(1).FillWidth()
		if len(pl.tree.Notes) > 0 {
			hairline(c)
			ui.Scroll(c).FillWidth().Shrink(0).MaxHeight(3 * rowHeight).Children(func() {
				ui.Text(c, strings.Join(pl.tree.Notes, " · ")).FontSize(smallText).TextColor(t.TextMuted).Selectable().Padding(t.Space(1.5), t.Space(3))
			})
		}
	})
}
