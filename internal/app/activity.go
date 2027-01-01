package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// activity lists the sessions of the server of one connection, and stops one of them for the user.
type activity struct {
	*monitor

	loading bool
	// again is set when the list was asked for while it was read, to read it once more after.
	again bool
	// err is why the list could not be read, which leaves the sessions last read to show.
	err      error
	sessions []driver.Session
	list     ui.ListState
	// row is the row the user chose, or -1 for none, as after each reading, which orders the sessions anew.
	row int
}

// errNoActivity is for a connection whose database changed under an open tab to one that lists no sessions.
var errNoActivity = errors.New("this database does not list its sessions: close the tab")

// Reading the list again for the user takes away what the last attempt to stop a session ended with.
func (a *activity) reload() {
	a.stopErr = nil
	a.load()
}

func (a *activity) load() {
	if a.loading {
		a.again = true
		return
	}
	a.loading = true
	go func() {
		var sessions []driver.Session
		err := a.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			server, ok := conn.(driver.Activity)
			if !ok {
				return errNoActivity
			}
			sessions, err = server.Sessions(ctx)
			return err
		})
		a.update(func() {
			a.loading, a.err = false, err
			if err == nil {
				for i := range sessions {
					sessions[i].Query = oneLine(sessions[i].Query)
				}
				a.sessions, a.row = longestFirst(sessions), -1
			}
			if a.again {
				a.again = false
				a.load()
			}
		})
	}()
}

// statementShown is how many bytes of a statement the list keeps at most, which is more than a column as wide as a screen shows.
const statementShown = 4096

// oneLine is called as the list is read and not as it is built, which is for every row in view at every frame.
func oneLine(query string) string {
	if len(query) > statementShown {
		query = strings.ToValidUTF8(query[:statementShown], "")
	}
	return strings.Join(strings.Fields(query), " ")
}

// The sessions that run no statement come after those that do, in the order they came in.
func longestFirst(sessions []driver.Session) []driver.Session {
	slices.SortStableFunc(sessions, func(x, y driver.Session) int {
		switch {
		case x.Busy && y.Busy:
			return cmp.Compare(y.Elapsed, x.Elapsed)
		case x.Busy:
			return -1
		case y.Busy:
			return 1
		}
		return 0
	})
	return sessions
}

// The titles are read as the list is built, in the language of the window.
var activityColumns = []struct {
	id    string
	title func() string
	width float32
	align ui.Align
}{
	{id: "id", title: locales.ActivityID, width: 130},
	{id: "user", title: locales.ActivityUser, width: 130},
	{id: "database", title: locales.ActivityDatabase, width: 130},
	{id: "state", title: locales.ActivityState, width: 170},
	{id: "time", title: locales.ActivityTime, width: 80, align: ui.End},
	{id: "statement", title: locales.ActivityStatement, width: 640},
}

func (a *activity) view(c *ui.Context) {
	a.show(c, shown{
		title:   locales.ActivityTitle(),
		reload:  locales.ActivityReload(),
		loading: a.loading,
		err:     a.err,
		count:   locales.ActivitySessions(len(a.sessions)),
	}, a.reload, func() { a.listView(c) })
}

func (a *activity) listView(c *ui.Context) {
	cols := make([]ui.TableColumn, len(activityColumns))
	for i, col := range activityColumns {
		cols[i] = ui.TableColumn{Title: col.title(), ID: col.id, Width: col.width, MinWidth: 40, Align: col.align}
	}
	a.list.RowHeight = rowHeight
	a.list.Selected = &a.row
	a.list.Label = func(row int) string { return a.sessions[row].ID }
	// A row is its session, so that the menu open on a row stays that session's when the list is read again and orders them anew.
	a.list.Key = func(row int) any { return a.sessions[row].ID }
	a.list.CellMenu = func(m *ui.Menu, row, _ int) {
		// No menu while the list is read or a session is stopped: the rows are about to be others.
		if a.loading || a.busy || row >= len(a.sessions) {
			return
		}
		a.stopMenu(m, a.sessions[row])
	}
	// A statement is cut to its column as a cell of rows is, so that a long one costs what shows of it.
	text := func(s string, col int) ui.Element {
		width := cols[col].Width
		if set, ok := a.list.Columns.Widths[cols[col].ID]; ok {
			width = set
		}
		return ui.Text(c, cut(s, width)).Font(monospace).FontSize(smallText).SingleLine()
	}
	ui.Table(c, &a.list, cols, len(a.sessions), func(row, col int) {
		s := a.sessions[row]
		switch col {
		case 0:
			sessionID(c, func() ui.Element { return text(s.ID, col) }, s.Own, row == a.row)
		case 1:
			text(s.User, col)
		case 2:
			text(s.Database, col)
		case 3:
			text(s.State, col)
		case 4:
			if s.Busy {
				text(clock(s.Elapsed), col)
			}
		case 5:
			text(s.Query, col)
		}
	}).Grow(1).FillWidth()
}

// As a clock shows it, such as 0:07, 12:30 or 1:02:03, which reads the same in every language.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
