package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// sessionServer is a server and the sessions on it, which every sessionConn of it lists and stops.
type sessionServer struct {
	// mu guards the fields, which the app reads off the UI thread.
	mu       sync.Mutex
	sessions []driver.Session
	// refuses is what the server answers when asked to stop a session, or nil when it stops it.
	refuses error
	// canceled and terminated hold the ids the server was asked to stop, and read counts the times it listed its sessions.
	canceled, terminated []string
	read                 int
}

// sessionConn is a session of a sessionServer, with one schema of one table for the tree to show.
type sessionConn struct {
	driver.Conn
	server *sessionServer
}

func (sessionConn) Ping(context.Context) error                { return nil }
func (sessionConn) Close() error                              { return nil }
func (sessionConn) Schemas(context.Context) ([]string, error) { return []string{"shop"}, nil }
func (sessionConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "orders"}}, nil
}
func (sessionConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (sessionConn) Sequences(context.Context, string) ([]string, error)        { return nil, nil }
func (sessionConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }
func (sessionConn) Roles(context.Context) ([]driver.Role, error)               { return nil, nil }

func (c sessionConn) Sessions(context.Context) ([]driver.Session, error) {
	s := c.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read++
	return slices.Clone(s.sessions), nil
}

func (c sessionConn) CancelQuery(_ context.Context, id string) error {
	s := c.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canceled = append(s.canceled, id)
	if s.refuses != nil {
		return s.refuses
	}
	for i := range s.sessions {
		if s.sessions[i].ID == id {
			s.sessions[i].Busy, s.sessions[i].Elapsed, s.sessions[i].State = false, 0, "idle"
		}
	}
	return nil
}

func (c sessionConn) TerminateSession(_ context.Context, id string) error {
	s := c.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.terminated = append(s.terminated, id)
	if s.refuses != nil {
		return s.refuses
	}
	s.sessions = slices.DeleteFunc(s.sessions, func(x driver.Session) bool { return x.ID == id })
	return nil
}

// asked returns the ids the server was asked to cancel the query of and to terminate, and how many times it listed its sessions.
func (s *sessionServer) asked() (canceled, terminated []string, read int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.canceled), slices.Clone(s.terminated), s.read
}

func TestActivity(t *testing.T) {
	dir := t.TempDir()
	path, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
	// The writable connection is checked beside the read-only one, so that a case does not pass for a reason of its own.
	conf := "[connections.free]\nhost = \"h\"\n\n[connections.locked]\nhost = \"h\"\nreadonly = true\n\n[connections.plain]\nkind = \"sqlite\"\npath = \"p.db\"\n"
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	// The sessions as the server lists them, by their ids, which is not the order the tab shows them in.
	server := &sessionServer{sessions: []driver.Session{
		{ID: "11", User: "app", Database: "shop", State: "idle", Query: "COMMIT"},
		{ID: "12", User: "report", Database: "shop", State: "active", Busy: true, Elapsed: 5 * time.Second, Query: "SELECT count(*) FROM orders"},
		{ID: "13", User: "ann", Database: "shop", State: "active", Busy: true, Elapsed: 90 * time.Second, Query: "SELECT pg_sleep(600)"},
		{ID: "14", User: "postgres", Database: "shop", State: "active", Busy: true, Query: "SELECT pid FROM pg_stat_activity", Own: true},
	}}
	shows := make(chan func(), 8)
	a := New(Options{
		Drivers: map[string]driver.Driver{
			"postgres": connDriver{conn: sessionConn{server: server}},
			// A database that lists no sessions: its session is no driver.Activity.
			"sqlite": connDriver{conn: roleConn{}},
		},
		ConfigPath: path,
		TabsPath:   kept,
		Update:     func(fn func()) { shows <- fn },
	})
	tester := ui.NewTester(a.View, 1300, 600)
	tester.Frame()
	// until runs what the app hands to the UI thread until the window is as ready says.
	until := func(t *testing.T, ready func() bool) {
		t.Helper()
		for !ready() {
			select {
			case show := <-shows:
				show()
			case <-time.After(5 * time.Second):
				t.Fatalf("the window never showed what was waited for, but %q", tester.Texts())
			}
			tester.Frame()
		}
	}
	click := func(t *testing.T, label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	// connect opens the connection named conn in the tree, and waits for its tables.
	connect := func(t *testing.T, conn string) *connNode {
		t.Helper()
		click(t, conn)
		i := slices.IndexFunc(a.connections.nodes, func(n *connNode) bool { return n.conf.Name == conn })
		n := a.connections.nodes[i]
		until(t, func() bool { return n.connected() && len(n.browser.schemas) > 0 && n.browser.schemas[0].loaded })
		return n
	}
	// menu opens the menu of what shows label and chooses item of it, and returns why it could not.
	menu := func(t *testing.T, label, item string) error {
		t.Helper()
		if err := tester.RightClick(label); err != nil {
			t.Fatal(err)
		}
		defer tester.Frame()
		defer tester.CloseMenu()
		return tester.ChooseMenuItem(item)
	}
	// open opens the tab of Activity of conn from its menu, and waits for its list.
	open := func(t *testing.T, conn string) *activity {
		t.Helper()
		_, _, read := server.asked()
		if err := menu(t, conn, locales.SidebarActivity()); err != nil {
			t.Fatal(err)
		}
		tb := a.tabs[a.active]
		if tb.activity == nil {
			t.Fatalf("the tab %q in front is not one of sessions", tb.title)
		}
		until(t, func() bool {
			_, _, now := server.asked()
			return now > read && !tb.activity.loading
		})
		return tb.activity
	}
	// settled waits for the list to be read again after a session was stopped, or not, and for the tab to show it.
	settled := func(t *testing.T, act *activity) {
		t.Helper()
		until(t, func() bool { return !act.busy && !act.loading })
	}

	free := connect(t, "free")
	// Each case starts from the tree, the tabs and the sessions the one before it left.
	t.Run("offers Activity in the menu of an open connection whose database lists its sessions", func(t *testing.T) {
		if err := tester.RightClick("free"); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		if items := tester.Menu(); !slices.Contains(items, locales.SidebarActivity()) {
			t.Errorf("the menu has %q", items)
		}
	})
	t.Run("offers no Activity for a connection whose database lists no sessions", func(t *testing.T) {
		connect(t, "plain")
		if err := tester.RightClick("plain"); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		if items := tester.Menu(); slices.Contains(items, locales.SidebarActivity()) || !slices.Contains(items, locales.SidebarNewQuery()) {
			t.Errorf("the menu has %q", items)
		}
	})
	t.Run("offers no Activity for a connection that is not open, whose database is not known yet", func(t *testing.T) {
		if err := tester.RightClick("locked"); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		if items := tester.Menu(); slices.Contains(items, locales.SidebarActivity()) {
			t.Errorf("the menu has %q", items)
		}
	})

	act := open(t, "free")
	t.Run("opens a tab that lists each session with its id, user, database, state and statement", func(t *testing.T) {
		texts := tester.Texts()
		for _, want := range []string{locales.ActivityTitle(), "13", "ann", "shop", "active", "SELECT pg_sleep(600)", "idle", "COMMIT", locales.ActivitySessions(4)} {
			if !slices.Contains(texts, want) {
				t.Errorf("the tab does not show %q, but %q", want, texts)
			}
		}
	})
	t.Run("shows how long a statement has run, and nothing for a session that runs none", func(t *testing.T) {
		texts := tester.Texts()
		if !slices.Contains(texts, "1:30") || !slices.Contains(texts, "0:05") || !slices.Contains(texts, "0:00") {
			t.Errorf("the tab shows %q", texts)
		}
		if got := len(texts) - len(slices.DeleteFunc(slices.Clone(texts), func(s string) bool { return s == "1:30" || s == "0:05" || s == "0:00" })); got != 3 {
			t.Errorf("got %d times want 3, one for each session that runs a statement", got)
		}
	})
	t.Run("sorts the sessions by how long their statement has run, longest first, and those that run none last", func(t *testing.T) {
		var got []string
		for _, s := range act.sessions {
			got = append(got, s.ID)
		}
		if want := []string{"13", "12", "14", "11"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
		texts := tester.Texts()
		if long, short, none := slices.Index(texts, "ann"), slices.Index(texts, "report"), slices.Index(texts, "app"); long > short || short > none {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("lists the sessions the app opened itself, and marks them", func(t *testing.T) {
		texts := tester.Texts()
		if !slices.Contains(texts, "14") || !slices.Contains(texts, locales.ActivityOwn()) {
			t.Errorf("the tab shows %q", texts)
		}
		if n := len(texts) - len(slices.DeleteFunc(slices.Clone(texts), func(s string) bool { return s == locales.ActivityOwn() })); n != 1 {
			t.Errorf("got %d sessions marked want 1", n)
		}
	})
	t.Run("does not read the list again by itself", func(t *testing.T) {
		_, _, read := server.asked()
		tester.Advance(time.Minute)
		tester.Frame()
		select {
		case <-shows:
			t.Error("the app read something")
		case <-time.After(50 * time.Millisecond):
		}
		if _, _, now := server.asked(); now != read {
			t.Errorf("the list was read %d times more", now-read)
		}
	})
	t.Run("reads the list again on Reload Activity", func(t *testing.T) {
		server.mu.Lock()
		server.sessions = append(server.sessions, driver.Session{ID: "15", User: "late", Database: "shop", State: "idle"})
		server.mu.Unlock()
		if tester.HasText("late") {
			t.Fatal("the session shows before the list is read again")
		}
		click(t, locales.ActivityReload())
		until(t, func() bool { return tester.HasText("late") })
		if !tester.HasText(locales.ActivitySessions(5)) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("asks before it cancels a query, naming the id and the user of the session", func(t *testing.T) {
		if err := menu(t, "SELECT pg_sleep(600)", locales.ActivityCancelQuery()); err != nil {
			t.Fatal(err)
		}
		if !tester.HasText(locales.ActivityCancelTitle("13")) || !tester.HasText(locales.ActivityCancelBody("ann")) {
			t.Errorf("the dialog shows %q", tester.Texts())
		}
		if canceled, _, _ := server.asked(); len(canceled) != 0 {
			t.Errorf("the server was asked to cancel %q before the user confirmed", canceled)
		}
	})
	t.Run("cancels no query when the user chooses Cancel in the dialog", func(t *testing.T) {
		click(t, locales.CommonCancel())
		if tester.HasText(locales.ActivityCancelTitle("13")) {
			t.Error("the dialog still shows")
		}
		select {
		case <-shows:
			t.Error("the app did something")
		case <-time.After(50 * time.Millisecond):
		}
		if canceled, terminated, _ := server.asked(); len(canceled)+len(terminated) != 0 {
			t.Errorf("the server was asked to cancel %q and to terminate %q", canceled, terminated)
		}
	})
	t.Run("cancels the query once confirmed, keeps its session and reads the list again", func(t *testing.T) {
		_, _, read := server.asked()
		if err := menu(t, "SELECT pg_sleep(600)", locales.ActivityCancelQuery()); err != nil {
			t.Fatal(err)
		}
		// The button of the dialog, which has the name of the item.
		click(t, locales.ActivityCancelQuery())
		settled(t, act)
		canceled, terminated, now := server.asked()
		if !slices.Equal(canceled, []string{"13"}) || len(terminated) != 0 {
			t.Errorf("the server was asked to cancel %q and to terminate %q", canceled, terminated)
		}
		texts := tester.Texts()
		if now != read+1 || !slices.Contains(texts, "ann") || slices.Contains(texts, "1:30") {
			t.Errorf("the list was read %d times more, and shows %q", now-read, texts)
		}
	})
	t.Run("asks before it terminates a session, and terminates none when the user chooses Cancel", func(t *testing.T) {
		if err := menu(t, "SELECT count(*) FROM orders", locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		if !tester.HasText(locales.ActivityTerminateTitle("12")) || !tester.HasText(locales.ActivityTerminateBody("report")) {
			t.Errorf("the dialog shows %q", tester.Texts())
		}
		click(t, locales.CommonCancel())
		if _, terminated, _ := server.asked(); len(terminated) != 0 || !tester.HasText("report") {
			t.Errorf("the server was asked to terminate %q", terminated)
		}
	})
	t.Run("terminates the session once confirmed, which is gone from the list read again", func(t *testing.T) {
		if err := menu(t, "SELECT count(*) FROM orders", locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		click(t, locales.ActivityTerminate())
		settled(t, act)
		if _, terminated, _ := server.asked(); !slices.Equal(terminated, []string{"12"}) {
			t.Errorf("the server was asked to terminate %q", terminated)
		}
		if texts := tester.Texts(); slices.Contains(texts, "report") || !slices.Contains(texts, locales.ActivitySessions(4)) {
			t.Errorf("the tab shows %q", texts)
		}
	})
	const denied = "permission denied to terminate process"
	// refused asks the server to terminate the session that waits, which it refuses, and waits for the tab to say so.
	refused := func(t *testing.T) {
		t.Helper()
		server.mu.Lock()
		server.refuses = &driver.Error{Message: denied}
		server.mu.Unlock()
		defer func() {
			server.mu.Lock()
			server.refuses = nil
			server.mu.Unlock()
		}()
		if err := menu(t, "COMMIT", locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		click(t, locales.ActivityTerminate())
		settled(t, act)
		if !tester.HasText(locales.QueryError(denied)) {
			t.Fatalf("the tab does not say why, but %q", tester.Texts())
		}
	}
	t.Run("shows what the database says when it refuses, and keeps the list", func(t *testing.T) {
		refused(t)
		texts := tester.Texts()
		if !slices.Contains(texts, "COMMIT") || !slices.Contains(texts, "ann") || len(act.sessions) != 4 {
			t.Errorf("the list shows %q", texts)
		}
	})
	t.Run("takes what the database said away on Reload Activity", func(t *testing.T) {
		click(t, locales.ActivityReload())
		settled(t, act)
		if tester.HasText(locales.QueryError(denied)) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("takes what the database said away when Activity is chosen again", func(t *testing.T) {
		refused(t)
		open(t, "free")
		if tester.HasText(locales.QueryError(denied)) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("keeps the menu of a row on its session when the list is read again under it, in another order", func(t *testing.T) {
		row := slices.IndexFunc(act.sessions, func(s driver.Session) bool { return s.ID == "11" })
		if err := tester.RightClick("COMMIT"); err != nil {
			t.Fatal(err)
		}
		// The session that came last now runs the longest statement, and is first.
		late := func(busy bool, elapsed time.Duration) {
			server.mu.Lock()
			defer server.mu.Unlock()
			i := slices.IndexFunc(server.sessions, func(s driver.Session) bool { return s.ID == "15" })
			server.sessions[i].Busy, server.sessions[i].Elapsed = busy, elapsed
		}
		late(true, time.Hour)
		defer func() {
			late(false, 0)
			act.asking = false
			act.reload()
			settled(t, act)
		}()
		act.reload()
		settled(t, act)
		if act.sessions[row].ID == "11" {
			t.Fatalf("the row %d still holds the session the menu was opened on", row)
		}
		if err := tester.ChooseMenuItem(locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if !act.asking || act.asked.session.ID != "11" || !tester.HasText(locales.ActivityTerminateTitle("11")) {
			t.Errorf("the dialog asks to terminate session %s, and the menu was of session 11", act.asked.session.ID)
		}
	})
	t.Run("opens no menu on a row while the list is read", func(t *testing.T) {
		act.loading = true
		defer func() { act.loading = false }()
		tester.Frame()
		if err := tester.RightClick("COMMIT"); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		if items := tester.Menu(); len(items) != 0 {
			t.Errorf("the menu has %q", items)
		}
	})
	t.Run("comes back to the tab of a connection that is open already, and reads the list again", func(t *testing.T) {
		a.newQuery("free")
		tabs := len(a.tabs)
		if again := open(t, "free"); again != act || len(a.tabs) != tabs {
			t.Errorf("got %d tabs want %d, with the same list in front", len(a.tabs), tabs)
		}
	})
	t.Run("does not keep the tab for the next run, which would open it as an empty query", func(t *testing.T) {
		a.keep()
		tabs, err := config.LoadTabs(kept)
		if err != nil {
			t.Fatal(err)
		}
		if len(tabs.Tabs) != 1 || tabs.Tabs[0].Title == locales.ActivityTitle() || tabs.Front != 0 {
			t.Errorf("kept %+v with tab %d in front, want the query alone", tabs.Tabs, tabs.Front)
		}
	})
	t.Run("opens another session for the list after its connection was disconnected", func(t *testing.T) {
		a.connections.disconnect(free)
		tester.Frame()
		connect(t, "free")
		if again := open(t, "free"); again != act || act.err != nil || len(act.sessions) != 4 {
			t.Errorf("the list has %d sessions and says %v", len(act.sessions), act.err)
		}
	})

	t.Run("lists the sessions of a read-only connection, offers neither action and says why", func(t *testing.T) {
		connect(t, "locked")
		locked := open(t, "locked")
		texts := tester.Texts()
		if !slices.Contains(texts, "SELECT pg_sleep(600)") || !slices.Contains(texts, locales.ActivitySessions(4)) {
			t.Fatalf("the tab shows %q", texts)
		}
		if !slices.Contains(texts, locales.ActivityReadOnly()) {
			t.Errorf("the tab does not say why, but %q", texts)
		}
		for _, item := range []string{locales.ActivityCancelQuery(), locales.ActivityTerminate()} {
			if err := menu(t, "SELECT pg_sleep(600)", item); err == nil {
				t.Errorf("the item %q was chosen", item)
			}
		}
		// What the menu does is refused too, and not only its items.
		canceled, terminated, _ := server.asked()
		locked.ask(locked.sessions[0], true)
		locked.asking = true
		locked.confirm()
		select {
		case <-shows:
			t.Error("the app did something")
		case <-time.After(50 * time.Millisecond):
		}
		if nowCanceled, nowTerminated, _ := server.asked(); len(nowCanceled) != len(canceled) || len(nowTerminated) != len(terminated) || locked.asking {
			t.Errorf("the server was asked to cancel %q and to terminate %q, and the dialog shows: %v", nowCanceled, nowTerminated, locked.asking)
		}
	})

	t.Run("does not bring the tab back with Reopen Closed Tab, which would open it as an empty query", func(t *testing.T) {
		before := len(a.closed)
		a.closeTab(a.active)
		tester.Frame()
		if len(a.closed) != before {
			t.Errorf("the app remembers %+v to reopen", a.closed[before:])
		}
	})
}

func TestTimeOfAStatement(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "shows a statement that has just started as no time at all", d: 400 * time.Millisecond, want: "0:00"},
		{name: "shows seconds with two digits", d: 7 * time.Second, want: "0:07"},
		{name: "shows minutes before the seconds", d: 12*time.Minute + 30*time.Second, want: "12:30"},
		{name: "shows hours before the minutes, which then have two digits", d: time.Hour + 2*time.Minute + 3*time.Second, want: "1:02:03"},
		{name: "counts the hours on past a day", d: 49 * time.Hour, want: "49:00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clock(tt.d); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestOrderOfSessions(t *testing.T) {
	busy := func(id string, elapsed time.Duration) driver.Session {
		return driver.Session{ID: id, Busy: true, Elapsed: elapsed}
	}
	tests := []struct {
		name     string
		sessions []driver.Session
		want     []string
	}{
		{name: "puts the statement that has run longest first", sessions: []driver.Session{busy("a", time.Second), busy("b", time.Hour), busy("c", time.Minute)}, want: []string{"b", "c", "a"}},
		{name: "puts a session that runs no statement after those that do", sessions: []driver.Session{{ID: "idle"}, busy("a", 0)}, want: []string{"a", "idle"}},
		{name: "keeps the sessions that run none in the order the database gave them", sessions: []driver.Session{{ID: "2"}, {ID: "1"}, {ID: "3"}}, want: []string{"2", "1", "3"}},
		{name: "keeps statements that have run as long in the order the database gave them", sessions: []driver.Session{busy("y", time.Second), busy("x", time.Second)}, want: []string{"y", "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []string
			for _, s := range longestFirst(tt.sessions) {
				ids = append(ids, s.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("got %q want %q", ids, tt.want)
			}
		})
	}
}
