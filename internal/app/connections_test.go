package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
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
