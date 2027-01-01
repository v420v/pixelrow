package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// activity lists the sessions of the server of one connection, and stops one of them for the user.
type activity struct {
	// dial opens the session the list is read on and the others are stopped from.
	// It is kept from one reading to the next, so that the list shows it as the same session each time.
	dial   func(ctx context.Context) (driver.Conn, error)
	update func(fn func())
	// readOnly reports whether the connection is read-only, as the config file last had it.
	readOnly func() bool

	loading bool
	// again is set when the list was asked for while it was read, to read it once more after.
	again bool
	// err is why the list could not be read, and stopErr what the last attempt to stop a session ended with.
	// Either leaves the sessions last read to show.
	err, stopErr error
	sessions     []driver.Session
	list         ui.ListState
	// row is the row the user chose, or -1 for none, as after each reading, which orders the sessions anew.
	row int

	// asked is what the dialog asks the user to confirm while asking is set.
	asked  stopping
	asking bool
	// busy is set while a session is being stopped.
	busy bool

	// mu guards conn and closed, which the readings use off the UI thread.
	mu     sync.Mutex
	conn   driver.Conn
	closed bool
}

type stopping struct {
	session driver.Session
	// terminate closes the session, where the zero value stops its statement alone.
	terminate bool
}

// settle is how long the list waits to be read again after a session was stopped.
// A server answers once it has told the session to stop, not once it has, so the list read at once would show the session as it was.
// A session that takes longer shows as it was until the list is reloaded.
const settle = 300 * time.Millisecond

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
		err := a.withConn(func(ctx context.Context, server driver.Activity) (err error) {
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

func (a *activity) ask(s driver.Session, terminate bool) {
	if a.readOnly() || a.busy {
		return
	}
	a.asked, a.asking = stopping{session: s, terminate: terminate}, true
}

func (a *activity) confirm() {
	// Checked again here: the config file may have made the connection read-only while the dialog was open.
	if !a.asking || a.readOnly() || a.busy {
		a.asking = false
		return
	}
	asked := a.asked
	a.asking, a.busy, a.stopErr = false, true, nil
	go func() {
		err := a.withConn(func(ctx context.Context, server driver.Activity) error {
			if asked.terminate {
				return server.TerminateSession(ctx, asked.session.ID)
			}
			return server.CancelQuery(ctx, asked.session.ID)
		})
		if err == nil {
			time.Sleep(settle)
		}
		a.update(func() {
			a.busy, a.stopErr = false, err
			a.load()
		})
	}()
}

func (a *activity) withConn(fn func(ctx context.Context, server driver.Activity) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if a.closed {
		return context.Canceled
	}
	if a.conn == nil {
		conn, err := a.dial(ctx)
		if err != nil {
			return err
		}
		a.conn = conn
	}
	server, ok := a.conn.(driver.Activity)
	if !ok {
		return errNoActivity
	}
	err := fn(ctx, server)
	// The session may be the one that was stopped, by the user here or by someone else, and the next reading opens another.
	if err != nil && a.conn.Ping(ctx) != nil {
		a.conn.Close()
		a.conn = nil
	}
	return err
}

// drop closes the session, as its connection is disconnected, and the next reading opens another.
func (a *activity) drop() { a.end(false) }

// close closes the session for good, as the tab closes.
func (a *activity) close() { a.end(true) }

// A reading may hold the session, which is waited for off the UI thread.
func (a *activity) end(closed bool) {
	go func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.closed = a.closed || closed
		if a.conn != nil {
			a.conn.Close()
			a.conn = nil
		}
	}()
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
	t := c.Theme()
	locked := a.readOnly()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2), 0, t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.ActivityTitle()).FontSize(smallText).FontWeight(600).SingleLine()
			iconButton(c, iconReload, locales.ActivityReload()).Disabled(a.loading || a.busy).OnClick(a.reload)
			if a.loading || a.busy {
				ui.Spinner(c)
			}
			ui.Spacer(c)
			if locked {
				ui.Text(c, locales.ActivityReadOnly()).FontSize(smallText).TextColor(t.TextMuted).SingleLine().MinWidth(0).Shrink(1)
			}
		})
		hairline(c)
		a.listView(c, locked)
		hairline(c)
		ui.Row(c).FillWidth().MinHeight(rowHeight).Shrink(0).Padding(t.Space(0.5), t.Space(3)).AlignItems(ui.Center).FontSize(smallText).Children(func() {
			switch {
			case a.stopErr != nil:
				ui.Text(c, errorText(a.stopErr)).TextColor(t.Danger).Selectable()
			case a.err != nil:
				ui.Text(c, errorText(a.err)).TextColor(t.Danger).Selectable()
			default:
				ui.Text(c, locales.ActivitySessions(len(a.sessions))).TextColor(t.TextMuted)
			}
		})
	})
	a.dialog(c)
}

func (a *activity) listView(c *ui.Context, locked bool) {
	t := c.Theme()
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
		s := a.sessions[row]
		// The items stay, dimmed, so that a read-only connection shows what it holds back, and their tooltip says why.
		cancel := m.Item(locales.ActivityCancelQuery()).Disabled(locked)
		terminate := m.Item(locales.ActivityTerminate()).Disabled(locked)
		if locked {
			cancel.Tooltip(locales.ActivityReadOnly())
			terminate.Tooltip(locales.ActivityReadOnly())
		}
		if cancel.Chosen() {
			a.ask(s, false)
		}
		if terminate.Chosen() {
			a.ask(s, true)
		}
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
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
				text(s.ID, col).Shrink(0)
				if s.Own {
					// The row chosen is filled with the accent, which the muted text does not show on.
					mark := t.TextMuted
					if row == a.row {
						mark = t.AccentText
					}
					ui.Text(c, locales.ActivityOwn()).FontSize(tinyText).TextColor(mark).SingleLine()
				}
			})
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

func (a *activity) dialog(c *ui.Context) {
	t := c.Theme()
	s := a.asked.session
	title, body, confirm := locales.ActivityCancelTitle(s.ID), locales.ActivityCancelBody(s.User), locales.ActivityCancelQuery()
	if a.asked.terminate {
		title, body, confirm = locales.ActivityTerminateTitle(s.ID), locales.ActivityTerminateBody(s.User), locales.ActivityTerminate()
	}
	dialog(c, &a.asking, 420, func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, body).TextColor(t.TextMuted)
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { a.asking = false })
			primaryButton(c, confirm).OnClick(a.confirm)
		})
	})
}
