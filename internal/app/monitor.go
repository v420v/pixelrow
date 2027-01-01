package app

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// monitor is what the tabs of Activity and of Locks share: the session their list is read on, and stopping a session of the server for the user.
type monitor struct {
	// dial opens the session the list is read on and the others are stopped from.
	// It is kept from one reading to the next, so that the list shows it as the same session each time.
	dial   func(ctx context.Context) (driver.Conn, error)
	update func(fn func())
	// readOnly reports whether the connection is read-only, as the config file last had it.
	readOnly func() bool
	// after is called on the UI thread once a session was stopped, or the server refused to, for the tab to read its list again.
	after func()

	// stopErr is what the last attempt to stop a session ended with, which leaves the list last read to show.
	stopErr error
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

func (m *monitor) ask(s driver.Session, terminate bool) {
	if m.readOnly() || m.busy {
		return
	}
	m.asked, m.asking = stopping{session: s, terminate: terminate}, true
}

func (m *monitor) confirm() {
	// Checked again here: the config file may have made the connection read-only while the dialog was open.
	if !m.asking || m.readOnly() || m.busy {
		m.asking = false
		return
	}
	asked := m.asked
	m.asking, m.busy, m.stopErr = false, true, nil
	go func() {
		err := m.withConn(func(ctx context.Context, conn driver.Conn) error {
			server, ok := conn.(driver.Activity)
			switch {
			case !ok:
				return errNoActivity
			case asked.terminate:
				return server.TerminateSession(ctx, asked.session.ID)
			}
			return server.CancelQuery(ctx, asked.session.ID)
		})
		if err == nil {
			time.Sleep(settle)
		}
		m.update(func() {
			m.busy, m.stopErr = false, err
			m.after()
		})
	}()
}

func (m *monitor) withConn(fn func(ctx context.Context, conn driver.Conn) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if m.closed {
		return context.Canceled
	}
	if m.conn == nil {
		conn, err := m.dial(ctx)
		if err != nil {
			return err
		}
		m.conn = conn
	}
	err := fn(ctx, m.conn)
	// The session may be the one that was stopped, by the user here or by someone else, and the next reading opens another.
	if err != nil && m.conn.Ping(ctx) != nil {
		m.conn.Close()
		m.conn = nil
	}
	return err
}

// drop closes the session, as its connection is disconnected, and the next reading opens another.
func (m *monitor) drop() { m.end(false) }

// close closes the session for good, as the tab closes.
func (m *monitor) close() { m.end(true) }

// A reading may hold the session, which is waited for off the UI thread.
func (m *monitor) end(closed bool) {
	go func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.closed = m.closed || closed
		if m.conn != nil {
			m.conn.Close()
			m.conn = nil
		}
	}()
}

// stopMenu fills the menu of a row with what stops s.
func (m *monitor) stopMenu(menu *ui.Menu, s driver.Session) {
	locked := m.readOnly()
	// The items stay, dimmed, so that a read-only connection shows what it holds back, and their tooltip says why.
	cancel := menu.Item(locales.ActivityCancelQuery()).Disabled(locked)
	terminate := menu.Item(locales.ActivityTerminate()).Disabled(locked)
	if locked {
		cancel.Tooltip(locales.ActivityReadOnly())
		terminate.Tooltip(locales.ActivityReadOnly())
	}
	if cancel.Chosen() {
		m.ask(s, false)
	}
	if terminate.Chosen() {
		m.ask(s, true)
	}
}

// shown is what differs between the tabs of a monitor around their list.
type shown struct {
	// title heads the bar, and reload names the button that reads the list again.
	title, reload string
	loading       bool
	// err is why the list could not be read, or nil.
	err error
	// count is the line under the list, which an error takes the place of.
	count string
}

// show lays out a tab: its bar, what list builds, and the line under it, with the dialog that asks before a session is stopped.
func (m *monitor) show(c *ui.Context, f shown, reload, list func()) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2), 0, t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, f.title).FontSize(smallText).FontWeight(600).SingleLine()
			iconButton(c, iconReload, f.reload).Disabled(f.loading || m.busy).OnClick(reload)
			if f.loading || m.busy {
				ui.Spinner(c)
			}
			ui.Spacer(c)
			if m.readOnly() {
				ui.Text(c, locales.ActivityReadOnly()).FontSize(smallText).TextColor(t.TextMuted).SingleLine().MinWidth(0).Shrink(1)
			}
		})
		hairline(c)
		list()
		hairline(c)
		ui.Row(c).FillWidth().MinHeight(rowHeight).Shrink(0).Padding(t.Space(0.5), t.Space(3)).AlignItems(ui.Center).FontSize(smallText).Children(func() {
			switch {
			case m.stopErr != nil:
				ui.Text(c, errorText(m.stopErr)).TextColor(t.Danger).Selectable()
			case f.err != nil:
				ui.Text(c, errorText(f.err)).TextColor(t.Danger).Selectable()
			default:
				ui.Text(c, f.count).TextColor(t.TextMuted)
			}
		})
	})
	m.dialog(c)
}

// sessionID shows id, the cell of the id of a session, with the mark of a session the app opened beside it when own is set.
// chosen is set in the row the user chose.
func sessionID(c *ui.Context, id ui.Element, own, chosen bool) {
	t := c.Theme()
	ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
		id.Shrink(0)
		if own {
			// The row chosen is filled with the accent, which the muted text does not show on.
			mark := t.TextMuted
			if chosen {
				mark = t.AccentText
			}
			ui.Text(c, locales.ActivityOwn()).FontSize(tinyText).TextColor(mark).SingleLine()
		}
	})
}

func (m *monitor) dialog(c *ui.Context) {
	t := c.Theme()
	s := m.asked.session
	title, body, confirm := locales.ActivityCancelTitle(s.ID), locales.ActivityCancelBody(s.User), locales.ActivityCancelQuery()
	if m.asked.terminate {
		title, body, confirm = locales.ActivityTerminateTitle(s.ID), locales.ActivityTerminateBody(s.User), locales.ActivityTerminate()
	}
	dialog(c, &m.asking, 420, func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, body).TextColor(t.TextMuted)
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { m.asking = false })
			primaryButton(c, confirm).OnClick(m.confirm)
		})
	})
}
