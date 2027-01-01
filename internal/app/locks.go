package app

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// locks lists the lock waits of the server of one connection, and stops the session that blocks one for the user.
type locks struct {
	*monitor

	loading bool
	// again is set when the list was asked for while it was read, to read it once more after.
	again bool
	// read is set once the list was read. Before that, and once a reading failed, a list without a wait does not say that no session waits.
	read bool
	// err is why the list could not be read, which leaves the waits last read to show.
	err   error
	waits []driver.LockWait
	list  ui.ListState
	// row is the row the user chose, or -1 for none, as after each reading, which orders the waits anew.
	row int
}

// errNoLocks is for a connection whose database changed under an open tab to one that lists no lock waits.
var errNoLocks = errors.New("this database does not list its lock waits: close the tab")

// Reading the list again for the user takes away what the last attempt to stop a session ended with.
func (l *locks) reload() {
	l.stopErr = nil
	l.load()
}

func (l *locks) load() {
	if l.loading {
		l.again = true
		return
	}
	l.loading = true
	go func() {
		var waits []driver.LockWait
		err := l.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			server, ok := conn.(driver.Locks)
			if !ok {
				return errNoLocks
			}
			waits, err = server.LockWaits(ctx)
			return err
		})
		l.update(func() {
			l.loading, l.err = false, err
			if err == nil {
				for i := range waits {
					waits[i].Waiting.Query = oneLine(waits[i].Waiting.Query)
					waits[i].Blocking.Query = oneLine(waits[i].Blocking.Query)
				}
				l.waits, l.row, l.read = longestWaitFirst(waits), -1, true
			}
			if l.again {
				l.again = false
				l.load()
			}
		})
	}()
}

// The waits the server gives no time for come after those it times, in the order they came in.
func longestWaitFirst(waits []driver.LockWait) []driver.LockWait {
	slices.SortStableFunc(waits, func(x, y driver.LockWait) int {
		switch {
		case x.Timed && y.Timed:
			return cmp.Compare(y.Waited, x.Waited)
		case x.Timed:
			return -1
		case y.Timed:
			return 1
		}
		return 0
	})
	return waits
}

// blocker is what the list shows as the statement of a session that blocks another.
// One that runs nothing, as one idle in a transaction, shows its state: the statement a database keeps of it has ended, and is not what holds the lock up.
// A server that keeps the state from the user gives it none, and says so in place of the statement.
func blocker(s driver.Session) string {
	if s.Busy || s.State == "" {
		return s.Query
	}
	return s.State
}

// The titles are read as the list is built, in the language of the window.
var lockColumns = []struct {
	id    string
	title func() string
	width float32
	align ui.Align
}{
	{id: "waiting", title: locales.LocksWaitingID, width: 130},
	{id: "waiting-user", title: locales.LocksWaitingUser, width: 110},
	{id: "waiting-statement", title: locales.LocksWaitingStatement, width: 300},
	{id: "waited", title: locales.LocksWaited, width: 70, align: ui.End},
	{id: "table", title: locales.LocksTable, width: 160},
	{id: "lock", title: locales.LocksLock, width: 230},
	{id: "blocking", title: locales.LocksBlockingID, width: 130},
	{id: "blocking-user", title: locales.LocksBlockingUser, width: 110},
	{id: "blocking-statement", title: locales.LocksBlockingStatement, width: 300},
}

func (l *locks) view(c *ui.Context) {
	l.show(c, shown{
		title:   locales.LocksTitle(),
		reload:  locales.LocksReload(),
		loading: l.loading,
		err:     l.err,
		count:   locales.LocksWaits(len(l.waits)),
	}, l.reload, func() { l.listView(c) })
}

func (l *locks) listView(c *ui.Context) {
	if l.read && l.err == nil && len(l.waits) == 0 {
		t := c.Theme()
		ui.Column(c).Grow(1).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.LocksNone()).FontSize(smallText).TextColor(t.TextMuted)
		})
		return
	}
	cols := make([]ui.TableColumn, len(lockColumns))
	for i, col := range lockColumns {
		cols[i] = ui.TableColumn{Title: col.title(), ID: col.id, Width: col.width, MinWidth: 40, Align: col.align}
	}
	// A server lists a pair of sessions once, so the two ids are a wait.
	pair := func(row int) string { return l.waits[row].Waiting.ID + " " + l.waits[row].Blocking.ID }
	l.list.RowHeight = rowHeight
	l.list.Selected = &l.row
	l.list.Label = pair
	// A row is its wait, so that the menu open on a row stays that wait's when the list is read again and orders them anew.
	l.list.Key = func(row int) any { return pair(row) }
	l.list.CellMenu = func(m *ui.Menu, row, _ int) {
		// No menu while the list is read or a session is stopped: the rows are about to be others.
		if l.loading || l.busy || row >= len(l.waits) {
			return
		}
		l.stopMenu(m, l.waits[row].Blocking)
	}
	// A statement is cut to its column as a cell of rows is, so that a long one costs what shows of it.
	text := func(s string, col int) ui.Element {
		width := cols[col].Width
		if set, ok := l.list.Columns.Widths[cols[col].ID]; ok {
			width = set
		}
		return ui.Text(c, cut(s, width)).Font(monospace).FontSize(smallText).SingleLine()
	}
	ui.Table(c, &l.list, cols, len(l.waits), func(row, col int) {
		w := l.waits[row]
		switch col {
		case 0:
			sessionID(c, func() ui.Element { return text(w.Waiting.ID, col) }, w.Waiting.Own, row == l.row)
		case 1:
			text(w.Waiting.User, col)
		case 2:
			text(w.Waiting.Query, col)
		case 3:
			if w.Timed {
				text(clock(w.Waited), col)
			}
		case 4:
			text(w.Table, col)
		case 5:
			text(w.Kind, col)
		case 6:
			sessionID(c, func() ui.Element { return text(w.Blocking.ID, col) }, w.Blocking.Own, row == l.row)
		case 7:
			text(w.Blocking.User, col)
		case 8:
			text(blocker(w.Blocking), col)
		}
	}).Grow(1).FillWidth()
}
