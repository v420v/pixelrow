package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// link is a foreign key of the table a result shows, by the columns of the result.
type link struct {
	schema, table string
	// cols are the columns of the result that hold the key, and refs the columns of table they point at, in matching order.
	cols []int
	refs []string
}

// newLinks returns the foreign key that each column of a result of info's table belongs to.
// A column of several keys gets the first of them.
func newLinks(info *driver.TableInfo, cols []driver.Column) map[int]*link {
	index := map[string]int{}
	for i, col := range cols {
		// A name the result has twice tells no column from the other.
		if _, twice := index[col.Name]; twice {
			index[col.Name] = -1
			continue
		}
		index[col.Name] = i
	}
	links := map[int]*link{}
keys:
	for _, fk := range info.ForeignKeys {
		names, refs := strings.Split(fk.Columns, ", "), strings.Split(fk.RefColumns, ", ")
		if len(names) != len(refs) {
			continue
		}
		l := &link{schema: fk.RefSchema, table: fk.RefTable, refs: refs}
		for _, name := range names {
			i, ok := index[name]
			if !ok || i < 0 {
				continue keys
			}
			l.cols = append(l.cols, i)
		}
		for _, i := range l.cols {
			if links[i] == nil {
				links[i] = l
			}
		}
	}
	return links
}

// referred is the rows a cell of a foreign key points at.
type referred struct {
	schema, table string
	// cond is the condition of SQL that holds for them.
	cond string
}

var plainNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// target returns what the cell at, of the rows shown, points at, when it is of a foreign key that has a value.
func (p *QueryPane) target(r *result, at cell) (referred, bool) {
	l := r.links[at.col]
	if l == nil || p.table == nil || p.follow == nil {
		return referred{}, false
	}
	drv := p.table.drv
	var parts []string
	for i, col := range l.cols {
		v := r.valueAt(cell{at.row, col})
		// A key with a NULL points at no row.
		if v.Null {
			return referred{}, false
		}
		// The value is in the text of the query, which runs with no parameters: a number as it is, as not every database takes one in quotes.
		text := drv.QuoteString(v.Text)
		if r.cols[col].Kind == driver.KindNumber && plainNumber.MatchString(v.Text) {
			text = v.Text
		}
		parts = append(parts, drv.QuoteIdent(l.refs[i])+" = "+text)
	}
	return referred{schema: l.schema, table: l.table, cond: strings.Join(parts, " AND ")}, true
}

// followSize is the room every cell of a foreign key's column keeps for its button, so that no value moves as the button shows, and all line up.
const followSize = 18

// linkedCell builds a cell of a foreign key's column: its value, with a button that opens the row it points at while the pointer is over the cell.
func (p *QueryPane) linkedCell(c *ui.Context, r *result, at cell, value func() ui.Element) {
	t := c.Theme()
	to, ok := p.target(r, at)
	row := ui.Row(c).Grow(1).MinWidth(0).Gap(t.Space(1)).AlignItems(ui.Center)
	row.Children(func() {
		end := r.columns[at.col].Align == ui.End
		if end {
			ui.Spacer(c)
		}
		value().Shrink(1).MinWidth(0)
		if !end {
			ui.Spacer(c)
		}
		ui.Row(c).Size(followSize, followSize).Shrink(0).Children(func() {
			if !ok || !row.Hovered() {
				return
			}
			label := locales.FollowOpen(to.table, to.cond)
			b := ui.ButtonBase(c).Label(label).Tooltip(label).Size(followSize, followSize).Radius(itemRadius).TextColor(t.Accent)
			switch {
			case b.Pressed():
				b.Background(t.SurfacePressed)
			case b.Hovered():
				b.Background(t.SurfaceHover)
			}
			b.Children(func() {
				ui.Icon(c, iconFollow).Size(12, 12)
			}).OnClick(func() { p.follow(to.schema, to.table, to.cond) })
		})
	})
}
