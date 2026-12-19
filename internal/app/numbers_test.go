package app

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// namedConn is tableConn with rows that hold no number alone, so that a number in the window is that of a row: the row n holds "row n" and "user n".
type namedConn struct{ tableConn }

func (c namedConn) Query(ctx context.Context, sql string) (driver.Results, error) {
	res, err := c.tableConn.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return &namedRows{res.(*tableRows)}, nil
}

type namedRows struct{ *tableRows }

func (r *namedRows) Row() []driver.Value {
	return []driver.Value{text("row" + strconv.Itoa(r.next)), text("user" + strconv.Itoa(r.next))}
}

// numbered returns a window on the table users of rows rows, of which the first hundred are read, and its pane.
// wait returns once the pane has shown what it last asked its database for.
func numbered(t *testing.T, rows int) (tester *ui.Tester, p *QueryPane, wait func()) {
	t.Helper()
	shows := make(chan func(), 8)
	open := func(context.Context) (driver.Conn, error) {
		return namedConn{tableConn{rows: rows, queries: new([]string)}}, nil
	}
	p = NewQueryPane(testDriver{}, open, func(fn func()) { shows <- fn })
	p.SetTable(&tableRef{schema: "public", table: "users", drv: testDriver{}, paged: true}, "")
	wait = func() {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the pane showed nothing")
		}
	}
	tester = ui.NewTester(p.View, 600, 400)
	p.Reload()
	wait()
	tester.Frame()
	tester.Frame()
	return tester, p, wait
}

func TestRowNumbers(t *testing.T) {
	// box returns where the window shows text.
	box := func(t *testing.T, tester *ui.Tester, text string) ui.Rect {
		t.Helper()
		at, ok := tester.Find(text)
		if !ok {
			t.Fatalf("the window does not show %q among %q", text, tester.Texts())
		}
		return at
	}
	click := func(t *testing.T, tester *ui.Tester, mods ui.Modifiers, text string) {
		t.Helper()
		if err := tester.ClickWith(mods, text); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	// choose opens the menu of what shows text and chooses item there.
	choose := func(t *testing.T, tester *ui.Tester, text, item string) {
		t.Helper()
		if err := tester.RightClick(text); err != nil {
			t.Fatal(err)
		}
		if err := tester.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v, in the menu %q", err, tester.Menu())
		}
		tester.Frame()
	}

	t.Run("in the rows", func(t *testing.T) {
		tester, _, _ := numbered(t, 3)
		t.Run("numbers each row from 1, before its first column", func(t *testing.T) {
			for n := 1; n <= 3; n++ {
				number, first := box(t, tester, strconv.Itoa(n)), box(t, tester, "row"+strconv.Itoa(n))
				if number.X+number.W > first.X || number.Y+number.H < first.Y || number.Y > first.Y+first.H {
					t.Errorf("the number %d is at %v and its row at %v, want the number before it on its line", n, number, first)
				}
			}
		})
		t.Run("numbers no row that is not there", func(t *testing.T) {
			if _, ok := tester.Find("4"); ok {
				t.Errorf("the window shows a number 4 for 3 rows: %q", tester.Texts())
			}
		})
	})

	t.Run("in a table read a page at a time", func(t *testing.T) {
		tester, p, wait := numbered(t, 250)
		t.Run("reads the next rows when the numbers of the last ones read come into view", func(t *testing.T) {
			at := box(t, tester, "row1")
			tester.Scroll(at.X, at.Y, 0, float32(100*rowHeight))
			tester.Frame()
			wait()
			tester.Frame()
			if len(p.result.rows) != 200 {
				t.Errorf("read %d rows, want 200", len(p.result.rows))
			}
		})
		t.Run("numbers the rows read later after those read before", func(t *testing.T) {
			number, first := box(t, tester, "100"), box(t, tester, "row100")
			if number.Y+number.H < first.Y || number.Y > first.Y+first.H {
				t.Errorf("the number 100 is at %v and the row 100 at %v, want them on one line", number, first)
			}
		})
	})

	t.Run("as a way to choose rows", func(t *testing.T) {
		tester, p, _ := numbered(t, 5)
		r := p.result
		chosen := func() (rows, cols []int) { return r.chosenCells(cell{}, false) }
		t.Run("chooses every column of the row whose number is clicked", func(t *testing.T) {
			click(t, tester, 0, "2")
			if rows, cols := chosen(); !slices.Equal(rows, []int{1}) || !slices.Equal(cols, []int{0, 1}) {
				t.Errorf("chose the rows %v and the columns %v, want the row 1 and the columns 0 and 1", rows, cols)
			}
		})
		t.Run("chooses the rows from the one chosen to the one whose number is clicked with Shift", func(t *testing.T) {
			click(t, tester, ui.Shift, "4")
			if rows, cols := chosen(); !slices.Equal(rows, []int{1, 2, 3}) || !slices.Equal(cols, []int{0, 1}) {
				t.Errorf("chose the rows %v and the columns %v, want the rows 1 to 3 and the columns 0 and 1", rows, cols)
			}
		})
		t.Run("keeps the keys on a column of the result, never on the numbers", func(t *testing.T) {
			if got := r.table.Cells.Cursor; got != "0" && got != "1" {
				t.Errorf("the keys are on the column %q, want one of the result's", got)
			}
		})
		t.Run("chooses every row when the corner above the numbers is clicked, and sorts by nothing", func(t *testing.T) {
			at := box(t, tester, "1")
			tester.ClickAt(at.X+at.W/2, at.Y-rowHeight)
			tester.Frame()
			if rows, cols := chosen(); len(rows) != 5 || !slices.Equal(cols, []int{0, 1}) || len(r.sort) != 0 {
				t.Errorf("chose the rows %v and the columns %v, sorted by %v, want every row and column and no sort", rows, cols, r.sort)
			}
		})
		t.Run("chooses one cell when a cell is clicked after a number", func(t *testing.T) {
			click(t, tester, 0, "user3")
			if rows, cols := chosen(); !slices.Equal(rows, []int{2}) || !slices.Equal(cols, []int{1}) {
				t.Errorf("chose the rows %v and the columns %v, want the row 2 and the column 1", rows, cols)
			}
		})
	})

	t.Run("in the menus", func(t *testing.T) {
		for _, c := range []struct {
			name string
			// do is what the user does before the copy.
			do   func(t *testing.T, tester *ui.Tester)
			menu string
			want string
		}{
			{
				name: "copies the whole row from the menu of its number",
				menu: "2",
				want: "row2\tuser2",
			},
			{
				name: "copies every row chosen from the menu of the number of one of them",
				do: func(t *testing.T, tester *ui.Tester) {
					click(t, tester, 0, "1")
					click(t, tester, ui.Shift, "2")
				},
				menu: "2",
				want: "row1\tuser1\nrow2\tuser2",
			},
			{
				name: "copies the one row from the menu of a number outside the rows chosen",
				do: func(t *testing.T, tester *ui.Tester) {
					click(t, tester, 0, "1")
					click(t, tester, ui.Shift, "2")
				},
				menu: "4",
				want: "row4\tuser4",
			},
			{
				name: "copies the cell clicked from the menu of a cell, and not the one beside it",
				menu: "user3",
				want: "user3",
			},
			{
				name: "copies the block chosen from the menu of a cell in its first column",
				do: func(t *testing.T, tester *ui.Tester) {
					click(t, tester, 0, "row1")
					click(t, tester, ui.Shift, "user2")
				},
				menu: "row2",
				want: "row1\tuser1\nrow2\tuser2",
			},
			{
				name: "copies the cell clicked from the menu of a cell outside the block chosen",
				do: func(t *testing.T, tester *ui.Tester) {
					click(t, tester, 0, "row1")
					click(t, tester, ui.Shift, "row2")
				},
				menu: "user2",
				want: "user2",
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				tester, _, _ := numbered(t, 5)
				if c.do != nil {
					c.do(t, tester)
				}
				choose(t, tester, c.menu, locales.CopyCopy())
				if got := tester.Clipboard(); got != c.want {
					t.Errorf("copied %q want %q", got, c.want)
				}
			})
		}
		t.Run("deletes the row from the menu of its number", func(t *testing.T) {
			tester, p, _ := numbered(t, 5)
			choose(t, tester, "3", locales.EditDeleteRow())
			if got := p.result.edits.deleted; len(got) != 1 || !got[2] {
				t.Errorf("deleted the rows %v, want the row 2", got)
			}
		})
		t.Run("has nothing that is of one cell in the menu of a number", func(t *testing.T) {
			tester, _, _ := numbered(t, 5)
			if err := tester.RightClick("3"); err != nil {
				t.Fatal(err)
			}
			for _, item := range []string{locales.EditViewValue(), locales.EditEdit(), locales.EditSetNull()} {
				if slices.Contains(tester.Menu(), item) {
					t.Errorf("the menu of a number has %q: %q", item, tester.Menu())
				}
			}
		})
	})

	t.Run("beside the cells", func(t *testing.T) {
		tester, p, _ := numbered(t, 5)
		t.Run("edits no cell when a number is double clicked", func(t *testing.T) {
			at := box(t, tester, "3")
			tester.ClickAt(at.X+at.W/2, at.Y+at.H/2)
			tester.ClickAt(at.X+at.W/2, at.Y+at.H/2)
			tester.Frame()
			if e := p.result.edits; e.editing {
				t.Errorf("editing the cell at %v, want none", e.at)
			}
		})
		t.Run("edits the cell that is double clicked", func(t *testing.T) {
			at := box(t, tester, "user4")
			tester.ClickAt(at.X+at.W/2, at.Y+at.H/2)
			tester.ClickAt(at.X+at.W/2, at.Y+at.H/2)
			tester.Frame()
			if e := p.result.edits; !e.editing || e.at != (cell{3, 1}) {
				t.Errorf("editing: %v, at %v, want the cell of the row 3 and the column 1", e.editing, e.at)
			}
			p.result.endEdit(false)
			tester.Frame()
		})
		t.Run("edits the cell the keys are on when Enter is pressed after a number was clicked", func(t *testing.T) {
			click(t, tester, 0, "user2")
			click(t, tester, 0, "5")
			tester.Key(0, ui.KeyEnter)
			tester.Frame()
			if e := p.result.edits; !e.editing || e.at != (cell{4, 1}) {
				t.Errorf("editing: %v, at %v, want the cell of the row 4 and the column 1", e.editing, e.at)
			}
			p.result.endEdit(false)
			tester.Frame()
		})
		t.Run("edits the cell the keys are on when Enter is pressed, and not the one beside it", func(t *testing.T) {
			click(t, tester, 0, "user2")
			tester.Key(0, ui.KeyEnter)
			tester.Frame()
			if e := p.result.edits; !e.editing || e.at != (cell{1, 1}) {
				t.Errorf("editing: %v, at %v, want the cell of the row 1 and the column 1", e.editing, e.at)
			}
		})
	})

	t.Run("in a column as wide as the number of the last row", func(t *testing.T) {
		for _, c := range []struct {
			name      string
			rows      int
			wantAs    int
			wantWider int
		}{
			{name: "is as wide for no rows as for a few, so that the column stays where it is as rows come", rows: 0, wantAs: 99},
			{name: "is as wide for 100 rows as for 999", rows: 100, wantAs: 999, wantWider: 99},
			{name: "is wider for 1000 rows than for 999", rows: 1000, wantAs: 9999, wantWider: 999},
		} {
			t.Run(c.name, func(t *testing.T) {
				got := numbers(c.rows).Width
				if as := numbers(c.wantAs).Width; got != as {
					t.Errorf("the column is %v wide for %d rows and %v for %d, want the same", got, c.rows, as, c.wantAs)
				}
				if narrower := numbers(c.wantWider).Width; c.wantWider > 0 && got <= narrower {
					t.Errorf("the column is %v wide for %d rows and %v for %d, want it wider", got, c.rows, narrower, c.wantWider)
				}
			})
		}
		t.Run("is no column to sort by, to move or to resize", func(t *testing.T) {
			if col := numbers(5); !col.Fixed || !col.RowHeader || col.Sortable {
				t.Errorf("the column is fixed: %v, of row headers: %v, sortable: %v", col.Fixed, col.RowHeader, col.Sortable)
			}
		})
		t.Run("shows the whole of a number of four digits", func(t *testing.T) {
			tester, p, wait := numbered(t, 1200)
			for len(p.result.rows) < 1100 {
				p.loadMore()
				wait()
			}
			tester.Frame()
			at := box(t, tester, "row1")
			tester.Scroll(at.X, at.Y, 0, float32(1040*rowHeight))
			tester.Frame()
			tester.Frame()
			number, first := box(t, tester, "1045"), box(t, tester, "row1045")
			if number.W <= 0 || number.X+number.W > first.X {
				t.Errorf("the number 1045 is at %v and its row at %v, want it whole before the row", number, first)
			}
		})
	})
}
