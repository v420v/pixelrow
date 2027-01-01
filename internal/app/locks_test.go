package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// lockServer is a server and the lock waits on it, which every lockConn of it lists, and whose blocking sessions it stops.
type lockServer struct {
	// sessionServer guards the fields below with its mu too.
	sessionServer
	waits []driver.LockWait
	// refusesList is what the server answers when asked for its waits, or nil when it lists them.
	refusesList error
	// listed counts the times the server listed its waits.
	listed int
}

// lockConn is a session of a lockServer, with the tree of a sessionConn.
type lockConn struct {
	sessionConn
	locks *lockServer
}

func (c lockConn) LockWaits(context.Context) ([]driver.LockWait, error) {
	s := c.locks
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listed++
	if s.refusesList != nil {
		return nil, s.refusesList
	}
	return slices.Clone(s.waits), nil
}

func (c lockConn) CancelQuery(_ context.Context, id string) error {
	s := c.locks
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canceled = append(s.canceled, id)
	return s.unblock(id)
}

func (c lockConn) TerminateSession(_ context.Context, id string) error {
	s := c.locks
	s.mu.Lock()
	defer s.mu.Unlock()
	s.terminated = append(s.terminated, id)
	return s.unblock(id)
}

// unblock ends the waits for the session of id, unless the server refuses to stop it. The caller holds mu.
func (s *lockServer) unblock(id string) error {
	if s.refuses != nil {
		return s.refuses
	}
	s.waits = slices.DeleteFunc(s.waits, func(w driver.LockWait) bool { return w.Blocking.ID == id })
	return nil
}

// asked returns the ids the server was asked to cancel the query of and to terminate, and how many times it listed its waits.
func (s *lockServer) asked() (canceled, terminated []string, listed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.canceled), slices.Clone(s.terminated), s.listed
}

func TestLocks(t *testing.T) {
	dir := t.TempDir()
	path, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
	// The writable connection is checked beside the read-only one, so that a case does not pass for a reason of its own.
	conf := "[connections.free]\nhost = \"h\"\n\n[connections.locked]\nhost = \"h\"\nreadonly = true\n\n[connections.plain]\nkind = \"sqlite\"\npath = \"p.db\"\n\n[connections.sessions]\nkind = \"mysql\"\nhost = \"h\"\n"
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	const (
		update = "UPDATE orders SET total = 0 WHERE id = 7"
		alter  = "ALTER TABLE customers ADD COLUMN note text"
		remove = "DELETE FROM carts"
	)
	// The waits as the server lists them, which is not the order the tab shows them in.
	waits := []driver.LockWait{
		{
			Waiting:  driver.Session{ID: "25", User: "cron", State: "active", Busy: true, Query: remove},
			Blocking: driver.Session{ID: "24", User: "ops", Query: "<insufficient privilege>"},
			Table:    "public.carts", Kind: "relation RowExclusiveLock",
		},
		{
			Waiting:  driver.Session{ID: "23", User: "report", State: "active", Busy: true, Query: alter, Own: true},
			Blocking: driver.Session{ID: "22", User: "batch", State: "active", Busy: true, Query: "VACUUM FULL customers"},
			Timed:    true, Waited: 5 * time.Second, Table: "public.customers", Kind: "relation AccessExclusiveLock",
		},
		{
			Waiting:  driver.Session{ID: "21", User: "ann", State: "active", Busy: true, Query: update},
			Blocking: driver.Session{ID: "20", User: "app", State: "idle in transaction", Query: "SELECT * FROM orders FOR UPDATE"},
			Timed:    true, Waited: 90 * time.Second, Table: "public.orders", Kind: "transactionid ShareLock",
		},
	}
	server := &lockServer{waits: slices.Clone(waits)}
	shows := make(chan func(), 8)
	a := New(Options{
		Drivers: map[string]driver.Driver{
			"postgres": connDriver{conn: lockConn{sessionConn: sessionConn{server: &sessionServer{}}, locks: server}},
			// A database that lists its sessions and not its lock waits: its session is a driver.Activity and no driver.Locks.
			"mysql": connDriver{conn: sessionConn{server: &sessionServer{}}},
			// A database that lists neither.
			"sqlite": connDriver{conn: roleConn{}},
		},
		ConfigPath: path,
		TabsPath:   kept,
		Update:     func(fn func()) { shows <- fn },
	})
	tester := ui.NewTester(a.View, 1700, 600)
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
	// idle fails the test if the app hands anything to the UI thread.
	idle := func(t *testing.T) {
		t.Helper()
		select {
		case <-shows:
			t.Error("the app did something")
		case <-time.After(50 * time.Millisecond):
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
	// items returns the menu of the connection named conn.
	items := func(t *testing.T, conn string) []string {
		t.Helper()
		if err := tester.RightClick(conn); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		return tester.Menu()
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
	// settled waits for the list to be read, after a session was stopped or not, and for the tab to show it.
	settled := func(t *testing.T, l *locks) {
		t.Helper()
		until(t, func() bool { return !l.busy && !l.loading })
	}
	// open opens the tab of Locks of conn from its menu, and waits for its list.
	open := func(t *testing.T, conn string) *locks {
		t.Helper()
		_, _, listed := server.asked()
		if err := menu(t, conn, locales.SidebarLocks()); err != nil {
			t.Fatal(err)
		}
		tb := a.tabs[a.active]
		if tb.locks == nil {
			t.Fatalf("the tab %q in front is not one of lock waits", tb.title)
		}
		until(t, func() bool {
			_, _, now := server.asked()
			return now > listed && !tb.locks.loading
		})
		return tb.locks
	}
	// reload reads the list again with the button of the tab.
	reload := func(t *testing.T, l *locks) {
		t.Helper()
		click(t, locales.LocksReload())
		settled(t, l)
	}
	// set changes what the server does from now on.
	set := func(fn func()) {
		server.mu.Lock()
		defer server.mu.Unlock()
		fn()
	}
	// times counts the texts of the window that are text.
	times := func(text string) int {
		n := 0
		for _, s := range tester.Texts() {
			if s == text {
				n++
			}
		}
		return n
	}

	free := connect(t, "free")
	// Each case starts from the tree, the tabs and the waits the one before it left.
	t.Run("offers Locks below Activity in the menu of an open connection whose database lists its lock waits", func(t *testing.T) {
		got := items(t, "free")
		if i := slices.Index(got, locales.SidebarActivity()); i < 0 || i+1 >= len(got) || got[i+1] != locales.SidebarLocks() {
			t.Errorf("the menu has %q", got)
		}
	})
	t.Run("offers no Locks for a connection whose database lists its sessions and not its lock waits", func(t *testing.T) {
		connect(t, "sessions")
		if got := items(t, "sessions"); slices.Contains(got, locales.SidebarLocks()) || !slices.Contains(got, locales.SidebarActivity()) {
			t.Errorf("the menu has %q", got)
		}
	})
	t.Run("offers no Locks for a connection whose database lists neither", func(t *testing.T) {
		connect(t, "plain")
		if got := items(t, "plain"); slices.Contains(got, locales.SidebarLocks()) || !slices.Contains(got, locales.SidebarNewQuery()) {
			t.Errorf("the menu has %q", got)
		}
	})
	t.Run("offers no Locks for a connection that is not open, whose database is not known yet", func(t *testing.T) {
		if got := items(t, "locked"); slices.Contains(got, locales.SidebarLocks()) {
			t.Errorf("the menu has %q", got)
		}
	})

	l := open(t, "free")
	t.Run("opens a tab that lists each wait with the id, the user and the statement of both sessions, the table and the kind of the lock", func(t *testing.T) {
		texts := tester.Texts()
		for _, want := range []string{
			locales.LocksTitle(), locales.LocksWaits(3),
			"23", "report", alter, "public.customers", "relation AccessExclusiveLock", "22", "batch", "VACUUM FULL customers",
			"21", "ann", update, "public.orders", "transactionid ShareLock", "20", "app",
		} {
			if !slices.Contains(texts, want) {
				t.Errorf("the tab does not show %q, but %q", want, texts)
			}
		}
	})
	t.Run("shows the state of a blocking session that runs nothing in place of the statement it ran last", func(t *testing.T) {
		texts := tester.Texts()
		if !slices.Contains(texts, "idle in transaction") || slices.Contains(texts, "SELECT * FROM orders FOR UPDATE") {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("shows what the database gives for the statement of a blocking session whose state it keeps from the user", func(t *testing.T) {
		if !tester.HasText("<insufficient privilege>") {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("shows how long a wait has lasted, and nothing where the database does not say", func(t *testing.T) {
		if times("1:30") != 1 || times("0:05") != 1 || times("0:00") != 0 {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("sorts the waits by how long they have lasted, longest first, and those without a time last", func(t *testing.T) {
		var got []string
		for _, w := range l.waits {
			got = append(got, w.Waiting.ID)
		}
		if want := []string{"21", "23", "25"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
		texts := tester.Texts()
		if long, short, none := slices.Index(texts, "ann"), slices.Index(texts, "report"), slices.Index(texts, "cron"); long > short || short > none {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("marks a session the app opened, as Activity does", func(t *testing.T) {
		if got := times(locales.ActivityOwn()); got != 1 {
			t.Errorf("got %d sessions marked want 1, of %q", got, tester.Texts())
		}
	})
	t.Run("does not read the list again by itself", func(t *testing.T) {
		_, _, listed := server.asked()
		tester.Advance(time.Minute)
		tester.Frame()
		idle(t)
		if _, _, now := server.asked(); now != listed {
			t.Errorf("the list was read %d times more", now-listed)
		}
	})
	t.Run("reads the list again on Reload Locks, and a wait that ended is gone from it", func(t *testing.T) {
		set(func() {
			server.waits = slices.DeleteFunc(server.waits, func(w driver.LockWait) bool { return w.Waiting.ID == "25" })
		})
		if !tester.HasText(remove) {
			t.Fatal("the wait is gone before the list is read again")
		}
		reload(t, l)
		if texts := tester.Texts(); slices.Contains(texts, remove) || !slices.Contains(texts, locales.LocksWaits(2)) {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("asks before it cancels the query of the blocking session, naming its id and its user", func(t *testing.T) {
		if err := menu(t, alter, locales.ActivityCancelQuery()); err != nil {
			t.Fatal(err)
		}
		if !tester.HasText(locales.ActivityCancelTitle("22")) || !tester.HasText(locales.ActivityCancelBody("batch")) {
			t.Errorf("the dialog shows %q", tester.Texts())
		}
		if canceled, _, _ := server.asked(); len(canceled) != 0 {
			t.Errorf("the server was asked to cancel %q before the user confirmed", canceled)
		}
	})
	t.Run("cancels no query when the user chooses Cancel in the dialog", func(t *testing.T) {
		click(t, locales.CommonCancel())
		if tester.HasText(locales.ActivityCancelTitle("22")) {
			t.Error("the dialog still shows")
		}
		idle(t)
		if canceled, terminated, _ := server.asked(); len(canceled)+len(terminated) != 0 {
			t.Errorf("the server was asked to cancel %q and to terminate %q", canceled, terminated)
		}
	})
	t.Run("cancels the query of the blocking session once confirmed, and reads the list again, which the wait is gone from", func(t *testing.T) {
		_, _, listed := server.asked()
		if err := menu(t, alter, locales.ActivityCancelQuery()); err != nil {
			t.Fatal(err)
		}
		// The button of the dialog, which has the name of the item.
		click(t, locales.ActivityCancelQuery())
		settled(t, l)
		canceled, terminated, now := server.asked()
		if !slices.Equal(canceled, []string{"22"}) || len(terminated) != 0 {
			t.Errorf("the server was asked to cancel %q and to terminate %q", canceled, terminated)
		}
		texts := tester.Texts()
		if now != listed+1 || slices.Contains(texts, alter) || !slices.Contains(texts, update) {
			t.Errorf("the list was read %d times more, and shows %q", now-listed, texts)
		}
	})
	t.Run("asks before it terminates the blocking session, and terminates none when the user chooses Cancel", func(t *testing.T) {
		if err := menu(t, update, locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		if !tester.HasText(locales.ActivityTerminateTitle("20")) || !tester.HasText(locales.ActivityTerminateBody("app")) {
			t.Errorf("the dialog shows %q", tester.Texts())
		}
		click(t, locales.CommonCancel())
		if _, terminated, _ := server.asked(); len(terminated) != 0 || !tester.HasText(update) {
			t.Errorf("the server was asked to terminate %q", terminated)
		}
	})
	const denied = "permission denied to terminate process"
	t.Run("shows what the database says when it refuses to stop a session, and keeps the list", func(t *testing.T) {
		set(func() { server.refuses = &driver.Error{Message: denied} })
		defer set(func() { server.refuses = nil })
		if err := menu(t, update, locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		click(t, locales.ActivityTerminate())
		settled(t, l)
		if texts := tester.Texts(); !slices.Contains(texts, locales.QueryError(denied)) || !slices.Contains(texts, update) {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("takes what the database said away on Reload Locks", func(t *testing.T) {
		reload(t, l)
		if tester.HasText(locales.QueryError(denied)) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("shows what the database says when it refuses to list its waits, and keeps the list read before", func(t *testing.T) {
		const refused = "permission denied for view innodb_lock_waits"
		set(func() { server.refusesList = &driver.Error{Message: refused} })
		reload(t, l)
		if texts := tester.Texts(); !slices.Contains(texts, locales.QueryError(refused)) || !slices.Contains(texts, update) {
			t.Errorf("the tab shows %q", texts)
		}
		set(func() { server.refusesList = nil })
		reload(t, l)
		if texts := tester.Texts(); slices.Contains(texts, locales.QueryError(refused)) || !slices.Contains(texts, locales.LocksWaits(1)) {
			t.Errorf("the tab shows %q once the database lists them again", texts)
		}
	})
	t.Run("comes back to the tab of a connection that is open already, and reads the list again", func(t *testing.T) {
		a.newQuery("free")
		tabs := len(a.tabs)
		if again := open(t, "free"); again != l || len(a.tabs) != tabs {
			t.Errorf("got %d tabs want %d, with the same list in front", len(a.tabs), tabs)
		}
	})
	t.Run("does not keep the tab for the next run, which would open it as an empty query", func(t *testing.T) {
		a.keep()
		tabs, err := config.LoadTabs(kept)
		if err != nil {
			t.Fatal(err)
		}
		if len(tabs.Tabs) != 1 || tabs.Tabs[0].Title == locales.LocksTitle() || tabs.Front != 0 {
			t.Errorf("kept %+v with tab %d in front, want the query alone", tabs.Tabs, tabs.Front)
		}
	})
	t.Run("opens another session for the list after its connection was disconnected", func(t *testing.T) {
		a.connections.disconnect(free)
		tester.Frame()
		connect(t, "free")
		if again := open(t, "free"); again != l || l.err != nil || len(l.waits) != 1 {
			t.Errorf("the list has %d waits and says %v", len(l.waits), l.err)
		}
	})

	t.Run("lists the waits of a read-only connection, offers neither action and says why", func(t *testing.T) {
		connect(t, "locked")
		locked := open(t, "locked")
		texts := tester.Texts()
		if !slices.Contains(texts, update) || !slices.Contains(texts, locales.LocksWaits(1)) {
			t.Fatalf("the tab shows %q", texts)
		}
		if !slices.Contains(texts, locales.ActivityReadOnly()) {
			t.Errorf("the tab does not say why, but %q", texts)
		}
		for _, item := range []string{locales.ActivityCancelQuery(), locales.ActivityTerminate()} {
			if err := menu(t, update, item); err == nil {
				t.Errorf("the item %q was chosen", item)
			}
		}
		// What the menu does is refused too, and not only its items.
		canceled, terminated, _ := server.asked()
		locked.ask(locked.waits[0].Blocking, true)
		locked.asking = true
		locked.confirm()
		idle(t)
		if nowCanceled, nowTerminated, _ := server.asked(); len(nowCanceled) != len(canceled) || len(nowTerminated) != len(terminated) || locked.asking {
			t.Errorf("the server was asked to cancel %q and to terminate %q, and the dialog shows: %v", nowCanceled, nowTerminated, locked.asking)
		}
		a.closeTab(a.active)
		tester.Frame()
	})

	t.Run("terminates the blocking session once confirmed, which ends the wait", func(t *testing.T) {
		if again := open(t, "free"); again != l {
			t.Fatal("the tab in front is another")
		}
		if err := menu(t, update, locales.ActivityTerminate()); err != nil {
			t.Fatal(err)
		}
		click(t, locales.ActivityTerminate())
		settled(t, l)
		if _, terminated, _ := server.asked(); !slices.Equal(terminated[len(terminated)-1:], []string{"20"}) {
			t.Errorf("the server was asked to terminate %q", terminated)
		}
		if tester.HasText(update) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("says that no session is waiting for a lock when the database lists no wait", func(t *testing.T) {
		if texts := tester.Texts(); !slices.Contains(texts, locales.LocksNone()) || slices.Contains(texts, locales.LocksWaitingStatement()) {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("does not say that no session is waiting once the database refuses to list its waits", func(t *testing.T) {
		const refused = "permission denied for view innodb_lock_waits"
		set(func() { server.refusesList = &driver.Error{Message: refused} })
		defer set(func() { server.refusesList = nil })
		reload(t, l)
		if texts := tester.Texts(); slices.Contains(texts, locales.LocksNone()) || !slices.Contains(texts, locales.QueryError(refused)) {
			t.Errorf("the tab shows %q", texts)
		}
	})
	t.Run("lists the waits again once there is one", func(t *testing.T) {
		set(func() { server.waits = slices.Clone(waits[2:]) })
		reload(t, l)
		if texts := tester.Texts(); slices.Contains(texts, locales.LocksNone()) || !slices.Contains(texts, update) {
			t.Errorf("the tab shows %q", texts)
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

func TestOrderOfLockWaits(t *testing.T) {
	timed := func(id string, waited time.Duration) driver.LockWait {
		return driver.LockWait{Waiting: driver.Session{ID: id}, Timed: true, Waited: waited}
	}
	untimed := func(id string) driver.LockWait { return driver.LockWait{Waiting: driver.Session{ID: id}} }
	tests := []struct {
		name  string
		waits []driver.LockWait
		want  []string
	}{
		{name: "puts the wait that has lasted longest first", waits: []driver.LockWait{timed("a", time.Second), timed("b", time.Hour), timed("c", time.Minute)}, want: []string{"b", "c", "a"}},
		{name: "puts a wait the database gives no time for after those it times", waits: []driver.LockWait{untimed("old"), timed("a", 0)}, want: []string{"a", "old"}},
		{name: "keeps the waits without a time in the order the database gave them", waits: []driver.LockWait{untimed("2"), untimed("1"), untimed("3")}, want: []string{"2", "1", "3"}},
		{name: "keeps waits that have lasted as long in the order the database gave them", waits: []driver.LockWait{timed("y", time.Second), timed("x", time.Second)}, want: []string{"y", "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []string
			for _, w := range longestWaitFirst(tt.waits) {
				ids = append(ids, w.Waiting.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("got %q want %q", ids, tt.want)
			}
		})
	}
}

func TestStatementOfABlockingSession(t *testing.T) {
	tests := []struct {
		name    string
		session driver.Session
		want    string
	}{
		{name: "shows the statement a blocking session runs", session: driver.Session{State: "active", Busy: true, Query: "VACUUM FULL customers"}, want: "VACUUM FULL customers"},
		{name: "shows the state of a session idle in a transaction, and not the statement it ran last", session: driver.Session{State: "idle in transaction", Query: "SELECT 1"}, want: "idle in transaction"},
		{name: "shows the state of a session that waits for a statement and keeps none", session: driver.Session{State: "Sleep"}, want: "Sleep"},
		{name: "shows what the database gives for the statement when it keeps the state from the user", session: driver.Session{Query: "<insufficient privilege>"}, want: "<insufficient privilege>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := blocker(tt.session); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}
