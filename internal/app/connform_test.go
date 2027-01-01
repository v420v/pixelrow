package app

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// dials counts the sessions the drivers of editorApp open and close.
// err, if not nil, is what opening one gives instead.
type dials struct {
	opened, closed atomic.Int32
	err            error
	// last is the config of the session opened last.
	last driver.Config
	// filePassword is what the password file of fileDialDriver keeps for every connection, or "" for none.
	filePassword string
}

// dialDriver opens sessions that answer a ping, on a server that listens on port, or on a file where port is 0.
type dialDriver struct {
	testDriver
	port  int
	dials *dials
}

func (d dialDriver) Open(_ context.Context, cfg driver.Config) (driver.Conn, error) {
	d.dials.opened.Add(1)
	d.dials.last = cfg
	if d.dials.err != nil {
		return nil, d.dials.err
	}
	return pingConn{dials: d.dials}, nil
}
func (d dialDriver) DefaultPort() int { return d.port }

// fileDialDriver is a dialDriver whose database has a password file.
type fileDialDriver struct{ dialDriver }

func (d fileDialDriver) FilePassword(driver.Config, string) (string, string, error) {
	if d.dials.filePassword == "" {
		return "", "", nil
	}
	return d.dials.filePassword, passwordFile, nil
}

// pingConn is a session that answers a ping and can do nothing else.
type pingConn struct {
	driver.Conn
	dials *dials
}

func (pingConn) Ping(context.Context) error { return nil }
func (c pingConn) Close() error {
	c.dials.closed.Add(1)
	return nil
}

var errKeychain = errors.New("the keychain timed out")

// deleteFails is a keychain that can do all but remove the secrets of a connection.
type deleteFails struct{ fakeSecrets }

func (deleteFails) Delete(context.Context, string) error { return errKeychain }

// editorTest is the app of one case of the dialog, with what it was started on.
type editorTest struct {
	t       *testing.T
	a       *App
	tester  *ui.Tester
	dials   *dials
	secrets fakeSecrets
	updates chan func()
	// data is the path of connections.toml, and chosen the file the system's dialog gives.
	data, chosen string
	// closed holds the connections disconnected, in order.
	closed []string
}

// editorApp starts the app on a config.toml holding conf, and a connections.toml holding mine with permissions mode.
// The keychain holds secrets, by connection and then key.
func editorApp(t *testing.T, conf, mine string, mode os.FileMode, secrets map[string]map[string]string) *editorTest {
	t.Helper()
	dir := t.TempDir()
	e := &editorTest{t: t, dials: &dials{}, secrets: fakeSecrets{t: t, items: secrets}, updates: make(chan func(), 1)}
	path := filepath.Join(dir, "config.toml")
	e.data, e.chosen = filepath.Join(dir, "connections.toml"), filepath.Join(dir, "chosen.db")
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.data, []byte(mine), mode); err != nil {
		t.Fatal(err)
	}
	e.a = New(Options{
		Drivers: map[string]driver.Driver{
			"postgres": fileDialDriver{dialDriver{port: 5432, dials: e.dials}},
			"sqlite":   dialDriver{dials: e.dials},
		},
		ConfigPath: path,
		DataPath:   e.data,
		Secrets:    e.secrets,
		Update:     func(fn func()) { e.updates <- fn },
		ChooseFile: func() (string, error) { return e.chosen, nil },
	})
	disconnected := e.a.connections.onDisconnect
	e.a.connections.onDisconnect = func(conn string) {
		e.closed = append(e.closed, conn)
		disconnected(conn)
	}
	e.tester = ui.NewTester(e.a.View, 900, 900)
	e.tester.Frame()
	return e
}

// next runs what the app handed to the UI thread, as that thread would, and draws the frame after it.
func (e *editorTest) next() {
	e.t.Helper()
	select {
	case fn := <-e.updates:
		fn()
	case <-time.After(5 * time.Second):
		e.t.Fatal("the app handed nothing back to the UI thread")
	}
	e.tester.Frame()
}

// idle fails the test if the app handed anything to the UI thread, which a refused save must not.
func (e *editorTest) idle() {
	e.t.Helper()
	select {
	case <-e.updates:
		e.t.Error("the app went on to save")
	case <-time.After(50 * time.Millisecond):
	}
}

// click clicks what is labeled label and draws the frame after it.
func (e *editorTest) click(label string) {
	e.t.Helper()
	if err := e.tester.Click(label); err != nil {
		e.t.Fatal(err)
	}
	e.tester.Frame()
}

// fill types text at the end of the field labeled label.
func (e *editorTest) fill(label, text string) {
	e.t.Helper()
	e.click(label)
	e.tester.Type(text)
	e.tester.Frame()
}

// menu chooses item in the context menu of the connection conn.
func (e *editorTest) menu(conn, item string) error {
	e.t.Helper()
	if err := e.tester.RightClick(conn); err != nil {
		e.t.Fatal(err)
	}
	defer e.tester.Frame()
	defer e.tester.CloseMenu()
	return e.tester.ChooseMenuItem(item)
}

// shown returns the names of the connections the sidebar shows.
func (e *editorTest) shown() []string {
	var out []string
	for _, n := range e.a.connections.nodes {
		out = append(out, n.conf.Name)
	}
	return out
}

// saved returns what connections.toml holds.
func (e *editorTest) saved() []config.Connection {
	e.t.Helper()
	conns, err := config.LoadConnections(e.data)
	if err != nil {
		e.t.Fatal(err)
	}
	return conns
}

// names gives the names of conns, in their order.
func names(conns []config.Connection) []string {
	var out []string
	for _, conn := range conns {
		out = append(out, conn.Name)
	}
	return out
}

func TestTheConnectionDialog(t *testing.T) {
	const conf = "[connections.first]\nhost = \"h\"\n"
	// made goes through an SSH server, so that the keychain holds a passphrase for it.
	const mine = "[connections.made]\nhost = \"h\"\n\n[connections.made.ssh]\nhost = \"bastion\"\n"
	stored := func() map[string]map[string]string {
		return map[string]map[string]string{"made": {"password": "kept", "ssh-passphrase": "phrase"}}
	}

	t.Run("offers no + when the app has no file to save a connection to", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 900, 900)
		tester.Frame()
		if err := tester.Click(locales.SidebarAddConnection()); err == nil {
			t.Error("got a + to click")
		}
	})

	t.Run("adds a connection to connections.toml and its password to the keychain", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "db.example")
		e.fill(locales.ConnFormPassword(), "secret")
		e.click(locales.ConnFormSave())
		e.next()
		got := e.saved()
		if len(got) != 1 || got[0].Name != "added" || got[0].Host != "db.example" || got[0].Password != "" {
			t.Errorf("connections.toml holds %+v", got)
		}
		if p := e.secrets.items["added"]["password"]; p != "secret" {
			t.Errorf("the keychain holds password %q, want %q", p, "secret")
		}
		if !e.tester.HasText("added") || e.tester.HasText(locales.ConnFormNewTitle()) {
			t.Errorf("the window shows %q", e.tester.Texts())
		}
	})
	t.Run("starts a new connection in the space that shows", func(t *testing.T) {
		e := editorApp(t, "[connections.first]\nhost = \"h\"\nspace = \"work\"\n", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		if got := e.a.editor.form.space; got != "work" {
			t.Errorf("the form starts in space %q, want %q", got, "work")
		}
	})
	t.Run("saves the group typed beside the space with the connection", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "db.example")
		e.fill(locales.ConnFormSpace(), "work")
		e.fill(locales.ConnFormGroup(), "Staging")
		e.click(locales.ConnFormSave())
		e.next()
		if got := e.saved(); len(got) != 1 || got[0].Space != "work" || got[0].Group != "Staging" {
			t.Errorf("connections.toml holds %+v, want one connection of the group Staging of the space work", got)
		}
	})
	t.Run("suggests the groups of the space the form names, and none of another space", func(t *testing.T) {
		const grouped = "[connections.a]\nhost = \"h\"\nspace = \"work\"\ngroup = \"Development\"\n" +
			"[connections.b]\nhost = \"h\"\nspace = \"work\"\ngroup = \"Production\"\n" +
			"[connections.c]\nhost = \"h\"\nspace = \"play\"\ngroup = \"Private\"\n"
		e := editorApp(t, grouped, "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		// Each of the three names has a p, and those that start with what was typed come first.
		e.fill(locales.ConnFormGroup(), "p")
		var got []string
		for _, info := range e.tester.AccessAll() {
			if info.Role == ui.RoleListItem {
				got = append(got, info.Name)
			}
		}
		if want := []string{"Production", "Development"}; !slices.Equal(got, want) {
			t.Errorf("the field suggests %q, want %q", got, want)
		}
	})
	t.Run("shows the group of the connection edited, and keeps it when nothing is changed", func(t *testing.T) {
		e := editorApp(t, conf, "[connections.made]\nhost = \"h\"\ngroup = \"Staging\"\n", 0o600, map[string]map[string]string{"made": {}})
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		if got := e.a.editor.form.group; got != "Staging" {
			t.Errorf("the form shows the group %q, want %q", got, "Staging")
		}
		e.click(locales.ConnFormSave())
		e.next()
		if got := e.saved(); len(got) != 1 || got[0].Group != "Staging" {
			t.Errorf("connections.toml holds %+v, want the group Staging", got)
		}
	})
	t.Run("puts the caret in the name as the dialog opens", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.tester.Type("x")
		e.tester.Frame()
		if got := e.a.editor.form.name; got != "x" {
			t.Errorf("the name is %q, want %q", got, "x")
		}
	})
	t.Run("changes the fields to those of the kind chosen from the list", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.click("postgres")
		e.click("sqlite")
		if !e.tester.HasText(locales.ConnFormPath()) || e.tester.HasText(locales.ConnFormHost()) {
			t.Errorf("the window shows %q", e.tester.Texts())
		}
	})
	t.Run("keeps the form open when Enter follows a kind chosen from the list", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.click("postgres")
		e.click("sqlite")
		e.tester.Key(0, ui.KeyEnter)
		e.tester.Frame()
		if !e.a.editor.editing {
			t.Error("the dialog closed")
		}
	})
	t.Run("keeps the buttons of the dialog in a window too low for its fields", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.tester.SetSize(700, 420)
		e.click(locales.SidebarAddConnection())
		if at, ok := e.tester.Find(locales.ConnFormSave()); !ok || at.Y+at.H > 420 {
			t.Errorf("Save is at %v, found %v, in a window 420 high", at, ok)
		}
	})
	t.Run("starts the color of a connection without one as a color that shows", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.click(locales.ConnFormColor())
		if got := e.a.editor.form.color; got.A != 255 {
			t.Errorf("the color is %v, which the picker keeps as see-through whatever is picked", got)
		}
	})
	t.Run("closes without saving when the dialog is closed", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.click(locales.CommonCancel())
		e.idle()
		if e.a.editor.editing || e.tester.HasText("added") {
			t.Errorf("the window shows %q", e.tester.Texts())
		}
	})
	t.Run("returns the focus to the button that opened the dialog when it closes", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.click(locales.SidebarAddConnection())
		e.tester.Key(0, ui.KeyEscape)
		e.tester.Frame()
		if !e.tester.Focused(locales.SidebarAddConnection()) {
			t.Error("the focus is elsewhere")
		}
	})
	t.Run("keeps the saved password when its field is left empty", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		if p := e.secrets.items["made"]["password"]; p != "kept" {
			t.Errorf("the keychain holds password %q, want %q", p, "kept")
		}
	})
	t.Run("keeps the saved password when its removal is taken back", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormClearSecret())
		e.click(locales.ConnFormClearSecret())
		e.click(locales.ConnFormSave())
		e.next()
		if p := e.secrets.items["made"]["password"]; p != "kept" {
			t.Errorf("the keychain holds password %q, want %q", p, "kept")
		}
	})
	t.Run("removes the saved password when asked to", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormClearSecret())
		e.click(locales.ConnFormSave())
		e.next()
		if p, ok := e.secrets.items["made"]["password"]; ok {
			t.Errorf("the keychain still holds password %q", p)
		}
		if p := e.secrets.items["made"]["ssh-passphrase"]; p != "phrase" {
			t.Errorf("the keychain holds passphrase %q, want %q", p, "phrase")
		}
	})
	t.Run("saves only the fields of the kind chosen last", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "file")
		e.fill(locales.ConnFormHost(), "h")
		e.a.editor.form.kind = "sqlite"
		e.tester.Frame()
		e.click(locales.ConnFormChooseFile())
		e.click(locales.ConnFormSave())
		e.next()
		got := e.saved()
		if len(got) != 1 || got[0].Path != e.chosen || got[0].Host != "" {
			t.Errorf("connections.toml holds %+v", got)
		}
	})
	t.Run("refuses a name another connection has, in either file", func(t *testing.T) {
		for _, name := range []string{"first", "made"} {
			e := editorApp(t, conf, mine, 0o600, stored())
			e.click(locales.SidebarAddConnection())
			e.fill(locales.ConnFormName(), name)
			e.fill(locales.ConnFormHost(), "h")
			e.click(locales.ConnFormSave())
			if !e.tester.HasText(locales.ConnFormNameTaken(name)) {
				t.Errorf("the window shows %q", e.tester.Texts())
			}
			e.idle()
		}
	})
	t.Run("moves the secrets to the new name when a connection is renamed, and disconnects the tabs of the old one", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		e.a.newQuery("made")
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.fill(locales.ConnFormName(), "-renamed")
		e.click(locales.ConnFormSave())
		e.next()
		if got, want := names(e.saved()), []string{"made-renamed"}; !slices.Equal(got, want) {
			t.Errorf("connections.toml holds %q, want %q", got, want)
		}
		if got := e.secrets.items["made-renamed"]; got["password"] != "kept" || got["ssh-passphrase"] != "phrase" {
			t.Errorf("the keychain holds %q for the new name", got)
		}
		if got, ok := e.secrets.items["made"]; ok {
			t.Errorf("the keychain still holds %q for the old name", got)
		}
		if !slices.Contains(e.closed, "made") {
			t.Errorf("disconnected %q, want the old name among them", e.closed)
		}
	})
	t.Run("disconnects a connection whose password changed", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.fill(locales.ConnFormPassword(), "new")
		e.click(locales.ConnFormSave())
		e.next()
		if !slices.Contains(e.closed, "made") {
			t.Errorf("disconnected %q, want %q among them", e.closed, "made")
		}
		if p := e.secrets.items["made"]["password"]; p != "new" {
			t.Errorf("the keychain holds password %q, want %q", p, "new")
		}
	})
	t.Run("keeps a connection connected when it is saved unchanged", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		if slices.Contains(e.closed, "made") {
			t.Errorf("disconnected %q", e.closed)
		}
	})
	t.Run("saves a renamed connection, and says so, when the keychain cannot remove the secrets of the old name", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		e.a.connections.secrets = deleteFails{e.secrets}
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.fill(locales.ConnFormName(), "-renamed")
		e.click(locales.ConnFormSave())
		e.next()
		if got, want := names(e.saved()), []string{"made-renamed"}; !slices.Equal(got, want) {
			t.Errorf("connections.toml holds %q, want %q", got, want)
		}
		if got, want := e.shown(), []string{"first", "made-renamed"}; !slices.Equal(got, want) {
			t.Errorf("the sidebar shows %q, want %q", got, want)
		}
		if e.a.editor.editing {
			t.Error("the form is still open")
		}
		if want := locales.ConnSecretsLeft("made", errKeychain.Error()); !e.tester.HasText(want) {
			t.Errorf("the window shows %q, want %q among them", e.tester.Texts(), want)
		}
		if got := e.secrets.items["made-renamed"]["password"]; got != "kept" {
			t.Errorf("the keychain holds password %q for the new name, want %q", got, "kept")
		}
	})
	t.Run("removes a deleted connection from the sidebar, and says so, when the keychain cannot remove its secrets", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		e.a.connections.secrets = deleteFails{e.secrets}
		if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnDeleteConfirm())
		e.next()
		if got, want := e.shown(), []string{"first"}; !slices.Equal(got, want) {
			t.Errorf("the sidebar shows %q, want %q", got, want)
		}
		if e.a.editor.deleting {
			t.Error("the dialog is still open")
		}
		if want := locales.ConnSecretsLeft("made", errKeychain.Error()); !e.tester.HasText(want) {
			t.Errorf("the window shows %q, want %q among them", e.tester.Texts(), want)
		}
	})
	t.Run("deletes a connection and its secrets only after the user confirms", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
			t.Fatal(err)
		}
		if !e.tester.HasText(locales.ConnDeleteTitle("made")) {
			t.Errorf("the window shows %q", e.tester.Texts())
		}
		if len(e.saved()) != 1 || e.secrets.items["made"] == nil {
			t.Fatal("the connection was deleted before the user confirmed")
		}
		e.click(locales.ConnDeleteConfirm())
		e.next()
		if got := e.saved(); len(got) != 0 {
			t.Errorf("connections.toml still holds %q", names(got))
		}
		if got, ok := e.secrets.items["made"]; ok {
			t.Errorf("the keychain still holds %q", got)
		}
		if got, want := e.shown(), []string{"first"}; !slices.Equal(got, want) {
			t.Errorf("the sidebar shows %q, want %q", got, want)
		}
	})
	t.Run("mentions the keychain when deleting only where there is one", func(t *testing.T) {
		for _, keychain := range []bool{true, false} {
			e := editorApp(t, conf, mine, 0o600, stored())
			if !keychain {
				e.a.connections.secrets = nil
			}
			if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
				t.Fatal(err)
			}
			if got := e.tester.HasText(locales.ConnDeleteBody()); got != keychain {
				t.Errorf("with a keychain %v, the dialog mentions it: %v", keychain, got)
			}
		}
	})
	t.Run("duplicates a connection under a name not taken, with its settings and its secrets", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		e.a.newQuery("made")
		if err := e.menu("made", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		saved := e.saved()
		if got, want := names(saved), []string{"made", "made (2)"}; !slices.Equal(got, want) {
			t.Fatalf("connections.toml holds %q, want %q", got, want)
		}
		if c := saved[1]; c.Host != "h" || c.SSH.Host != "bastion" {
			t.Errorf("the copy has host %q through %q, want h through bastion", c.Host, c.SSH.Host)
		}
		if got := e.secrets.items["made (2)"]; got["password"] != "kept" || got["ssh-passphrase"] != "phrase" {
			t.Errorf("the keychain holds %q for the copy", got)
		}
		if got := e.secrets.items["made"]; got["password"] != "kept" || got["ssh-passphrase"] != "phrase" {
			t.Errorf("the keychain holds %q for the original", got)
		}
		if len(e.closed) != 0 {
			t.Errorf("disconnected %q, want none", e.closed)
		}
	})
	t.Run("duplicates a connection into the space and the group of the one it copies", func(t *testing.T) {
		e := editorApp(t, "[connections.first]\nhost = \"h\"\nspace = \"work\"\ngroup = \"Staging\"\n", "", 0o600, map[string]map[string]string{})
		if err := e.menu("first", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		if got := e.saved(); len(got) != 1 || got[0].Name != "first (2)" || got[0].Space != "work" || got[0].Group != "Staging" {
			t.Errorf("connections.toml holds %+v, want a copy in the group Staging of the space work", got)
		}
	})
	t.Run("counts on when the name with a number is taken too", func(t *testing.T) {
		e := editorApp(t, conf, mine+"\n[connections.\"made (2)\"]\nhost = \"h\"\n", 0o600, stored())
		if err := e.menu("made", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		if got := e.a.editor.form.name; got != "made (3)" {
			t.Errorf("got the name %q, want %q", got, "made (3)")
		}
	})
	t.Run("saves a copy without the password removed in its form, and leaves the original its own", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormClearSecret())
		e.click(locales.ConnFormSave())
		e.next()
		if p, ok := e.secrets.items["made (2)"]["password"]; ok {
			t.Errorf("the keychain holds password %q for the copy", p)
		}
		if p := e.secrets.items["made (2)"]["ssh-passphrase"]; p != "phrase" {
			t.Errorf("the keychain holds passphrase %q for the copy, want %q", p, "phrase")
		}
		if p := e.secrets.items["made"]["password"]; p != "kept" {
			t.Errorf("the keychain holds password %q for the original, want %q", p, "kept")
		}
	})
	t.Run("adds nothing when the form of a copy is canceled", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		if err := e.menu("made", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.CommonCancel())
		e.idle()
		if got, want := names(e.saved()), []string{"made"}; !slices.Equal(got, want) {
			t.Errorf("connections.toml holds %q, want %q", got, want)
		}
		if got, ok := e.secrets.items["made (2)"]; ok {
			t.Errorf("the keychain holds %q for a copy never saved", got)
		}
	})
	t.Run("duplicates a connection of config.toml into connections.toml, with the password that file gives", func(t *testing.T) {
		e := editorApp(t, "[connections.first]\nhost = \"h\"\npassword = \"written\"\n", mine, 0o600, stored())
		if err := e.menu("first", locales.SidebarDuplicateConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		if got, want := names(e.saved()), []string{"made", "first (2)"}; !slices.Equal(got, want) {
			t.Errorf("connections.toml holds %q, want %q", got, want)
		}
		if p := e.secrets.items["first (2)"]["password"]; p != "written" {
			t.Errorf("the keychain holds password %q for the copy, want %q", p, "written")
		}
	})
	t.Run("offers no duplicate when the app has no file to save a connection to", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 900, 900)
		tester.Frame()
		if err := tester.RightClick("first"); err != nil {
			t.Fatal(err)
		}
		if err := tester.ChooseMenuItem(locales.SidebarDuplicateConnection()); err == nil {
			t.Error("got a duplicate to choose")
		}
	})
	t.Run("offers no edit or delete for a connection of config.toml", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o600, stored())
		for _, item := range []string{locales.SidebarEditConnection(), locales.SidebarDeleteConnection()} {
			if err := e.menu("first", item); err == nil {
				t.Errorf("%q could be chosen", item)
			}
		}
	})
	t.Run("saves nothing while connections.toml cannot be read", func(t *testing.T) {
		e := editorApp(t, conf, mine, 0o644, stored())
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "other")
		e.fill(locales.ConnFormHost(), "h")
		e.click(locales.ConnFormSave())
		if want := locales.ConnFormFileBroken(e.data, e.a.connections.mineErr.Error()); !e.tester.HasText(want) {
			t.Errorf("the window shows %q, want %q among them", e.tester.Texts(), want)
		}
		e.idle()
		if data, _ := os.ReadFile(e.data); !bytes.Equal(data, []byte(mine)) {
			t.Errorf("connections.toml holds %q", data)
		}
	})
	t.Run("connects only when Test is clicked, not on save", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.fill(locales.ConnFormPassword(), "secret")
		e.click(locales.ConnFormSave())
		e.next()
		if n := e.dials.opened.Load(); n != 0 {
			t.Fatalf("saving opened %d sessions", n)
		}
		if err := e.menu("added", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormTest())
		e.next()
		if opened, closed := e.dials.opened.Load(), e.dials.closed.Load(); opened != 1 || closed != 1 {
			t.Errorf("Test opened %d sessions and closed %d, want 1 and 1", opened, closed)
		}
		if !e.tester.HasText(locales.ConnFormTestOK()) {
			t.Errorf("the window shows %q", e.tester.Texts())
		}
	})
	t.Run("keeps each secret under a key that deleting the connection removes", func(t *testing.T) {
		got := slices.Sorted(maps.Keys(secretsOf(&config.Connection{})))
		if want := slices.Sorted(slices.Values(tools.SecretKeys)); !slices.Equal(got, want) {
			t.Errorf("got keys %q, want %q", got, want)
		}
	})
	t.Run("shows why Test failed", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, nil)
		e.dials.err = errors.New("connection refused")
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.click(locales.ConnFormTest())
		e.next()
		if want := locales.ConnFormTestFailed("connection refused"); !e.tester.HasText(want) {
			t.Errorf("the window shows %q, want %q among them", e.tester.Texts(), want)
		}
	})
}
