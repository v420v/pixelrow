package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

func TestConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("[connections.first]\nhost = \"h\"\n")
	// updates holds what the app hands to the UI thread, for the test to run as that thread would.
	updates := make(chan func(), 1)
	a := New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: path,
		Update:     func(fn func()) { updates <- fn },
	})
	// The second case starts from the window the first one left.
	t.Run("is read when the app starts, before the sidebar is drawn", func(t *testing.T) {
		if _, ok := a.connections.conf("first"); !ok {
			t.Error("the app has no connection of the file before its first frame")
		}
	})
	t.Run("is read again off the UI thread when the user asks", func(t *testing.T) {
		tester := ui.NewTester(a.View, 600, 300)
		tester.Frame()
		write("[connections.second]\nhost = \"h\"\n")
		if err := tester.Click(locales.SidebarReload()); err != nil {
			t.Fatal(err)
		}
		if _, ok := a.connections.conf("second"); ok {
			t.Error("the click read the file itself, on the UI thread")
		}
		select {
		case apply := <-updates:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("the file was not read again")
		}
		tester.Frame()
		if !tester.HasText("second") || tester.HasText("first") {
			t.Errorf("the sidebar shows %q", tester.Texts())
		}
	})
}

// fakeSecrets is a keychain in memory, holding values by connection and then key.
// Get fails the test for a connection it holds nothing for, as only connections made in the app are looked for in it.
type fakeSecrets struct {
	t     *testing.T
	items map[string]map[string]string
}

func (f fakeSecrets) Get(_ context.Context, conn, key string) (string, error) {
	f.t.Helper()
	items, ok := f.items[conn]
	if !ok {
		f.t.Errorf("the keychain was asked for %s of %q", key, conn)
	}
	return items[key], nil
}

// Set with an empty value deletes the key, as the system's store does.
func (f fakeSecrets) Set(_ context.Context, conn, key, value string) error {
	if f.items[conn] == nil {
		f.items[conn] = map[string]string{}
	}
	f.items[conn][key] = value
	if value == "" {
		delete(f.items[conn], key)
	}
	return nil
}

func (f fakeSecrets) Delete(_ context.Context, conn string) error {
	delete(f.items, conn)
	return nil
}

// appWith starts the app on a config.toml holding conf, and a connections.toml holding mine with permissions mode.
// The driver it opens connections with records their config in opened, and updates holds what the app hands to the UI thread.
func appWith(t *testing.T, conf, mine string, mode os.FileMode, secrets Secrets) (a *App, opened *driver.Config, updates chan func()) {
	t.Helper()
	dir := t.TempDir()
	path, data := filepath.Join(dir, "config.toml"), filepath.Join(dir, "connections.toml")
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data, []byte(mine), mode); err != nil {
		t.Fatal(err)
	}
	opened, updates = new(driver.Config), make(chan func(), 1)
	a = New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{opened: opened}},
		ConfigPath: path,
		DataPath:   data,
		Secrets:    secrets,
		Update:     func(fn func()) { updates <- fn },
	})
	return a, opened, updates
}

func TestConnectionsOfTheApp(t *testing.T) {
	const conf = "[connections.first]\nhost = \"h\"\npassword = \"config secret\"\n\n[connections.second]\nhost = \"h\"\n"
	const mine = "[connections.made]\nhost = \"h\"\n\n[connections.another]\nhost = \"h\"\n"
	keychain := func(t *testing.T) Secrets {
		return fakeSecrets{t: t, items: map[string]map[string]string{
			"made":    {"password": "stored secret"},
			"another": {},
		}}
	}

	t.Run("lists the connections of config.toml first, then those made in the app, each in its file's order", func(t *testing.T) {
		a, _, _ := appWith(t, conf, mine, 0o600, keychain(t))
		var got []string
		for _, n := range a.connections.nodes {
			got = append(got, n.conf.Name)
		}
		if want := []string{"first", "second", "made", "another"}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("takes the password of a connection made in the app from the keychain", func(t *testing.T) {
		a, opened, _ := appWith(t, conf, mine, 0o600, keychain(t))
		if _, err := a.connections.dial(t.Context(), "made", ""); err != nil {
			t.Fatal(err)
		}
		if opened.Password != "stored secret" {
			t.Errorf("got password %q, want %q", opened.Password, "stored secret")
		}
	})
	t.Run("never looks in the keychain for a connection of config.toml", func(t *testing.T) {
		a, opened, _ := appWith(t, conf, mine, 0o600, keychain(t))
		if _, err := a.connections.dial(t.Context(), "first", ""); err != nil {
			t.Fatal(err)
		}
		if opened.Password != "config secret" {
			t.Errorf("got password %q, want %q", opened.Password, "config secret")
		}
	})
	t.Run("keeps the secrets in connections.toml where the system has no keychain", func(t *testing.T) {
		a, opened, _ := appWith(t, conf, "[connections.made]\nhost = \"h\"\npassword = \"file secret\"\n", 0o600, nil)
		if _, err := a.connections.dial(t.Context(), "made", ""); err != nil {
			t.Fatal(err)
		}
		if opened.Password != "file secret" {
			t.Errorf("got password %q, want %q", opened.Password, "file secret")
		}
	})
	t.Run("refuses to load when both files name the same connection", func(t *testing.T) {
		a, _, _ := appWith(t, conf, "[connections.first]\nhost = \"h\"\n", 0o600, keychain(t))
		want := `connection "first" is in both config.toml and connections.toml: rename one of them`
		if a.connections.loadErr == nil || a.connections.loadErr.Error() != want {
			t.Errorf("got error %v, want %q", a.connections.loadErr, want)
		}
		if len(a.connections.nodes) != 0 {
			t.Errorf("the sidebar shows %d connections, want none", len(a.connections.nodes))
		}
	})
	t.Run("still shows the connections of config.toml when connections.toml cannot be read", func(t *testing.T) {
		a, _, _ := appWith(t, conf, mine, 0o644, keychain(t))
		tester := ui.NewTester(a.View, 600, 400)
		tester.Frame()
		if !tester.HasText("first") || !tester.HasText("chmod 600") {
			t.Errorf("the sidebar shows %q", tester.Texts())
		}
	})
	t.Run("keeps the connections made in the app open when connections.toml cannot be read again", func(t *testing.T) {
		a, opened, _ := appWith(t, conf, mine, 0o600, keychain(t))
		var closed []string
		a.connections.onDisconnect = func(conn string) { closed = append(closed, conn) }
		if err := os.Chmod(a.connections.dataPath, 0o644); err != nil {
			t.Fatal(err)
		}
		a.connections.reload()
		if len(closed) != 0 {
			t.Errorf("the reload disconnected %q", closed)
		}
		if a.connections.mineErr == nil {
			t.Error("the reload kept no error for connections.toml")
		}
		if _, err := a.connections.dial(t.Context(), "made", ""); err != nil {
			t.Fatal(err)
		}
		if opened.Password != "stored secret" {
			t.Errorf("got password %q, want %q", opened.Password, "stored secret")
		}
	})
	t.Run("gives a dump the password from the keychain", func(t *testing.T) {
		a, _, updates := appWith(t, conf, mine, 0o600, keychain(t))
		dir := t.TempDir()
		a.dumper.saveFile = func(name string) (string, error) { return filepath.Join(dir, name), nil }
		dumped := make(chan tools.DumpOptions, 1)
		a.dumper.run = func(_ *tools.Dumper, _ context.Context, _, _ string, o tools.DumpOptions, _ *atomic.Int64) (int64, error) {
			dumped <- o
			return 0, nil
		}
		a.dumper.ask("made", "", "public", "users")
		// Any file that exists stands for the program, which the fake run never starts.
		a.dumper.form.program = a.connections.path
		a.dumper.start()
		select {
		case o := <-dumped:
			if o.Password != "stored secret" {
				t.Errorf("got password %q, want %q", o.Password, "stored secret")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the dump did not run")
		}
		<-updates
	})
}
