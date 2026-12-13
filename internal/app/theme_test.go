package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestTheme(t *testing.T) {
	const conn = "[connections.a]\nhost = \"h\"\n"
	path := filepath.Join(t.TempDir(), "config.toml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// told is what the window was last told, and times how often.
	told, times := "unset", 0
	write("theme = \"dark\"\n" + conn)
	a := New(Options{
		Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() },
		SetTheme: func(theme string) { told, times = theme, times+1 },
	})
	tester := ui.NewTester(a.View, 600, 300)
	tester.Frame()
	// Each rule starts from what the one before it left in the config file.
	t.Run("is the one the config file names", func(t *testing.T) {
		if told != "dark" {
			t.Errorf("the window is told %q, want dark", told)
		}
	})
	t.Run("is not set again by a reload that names the same one", func(t *testing.T) {
		before := times
		a.connections.reload()
		if times != before {
			t.Errorf("the window is told %d times more", times-before)
		}
	})
	t.Run("changes when the config file names another", func(t *testing.T) {
		write("theme = \"light\"\n" + conn)
		a.connections.reload()
		if told != "light" {
			t.Errorf("the window is told %q, want light", told)
		}
	})
	t.Run("stays as it was through a config file with a mistake, and the error is shown", func(t *testing.T) {
		write("theme = \"sepia\"\n" + conn)
		a.connections.reload()
		tester.Frame()
		if told != "light" || !tester.HasText(`unknown theme "sepia": write one of light, dark, system`) {
			t.Errorf("the window is told %q and shows %q", told, tester.Texts())
		}
	})
	t.Run("follows the system again when the config file names none", func(t *testing.T) {
		write(conn)
		a.connections.reload()
		if told != "" {
			t.Errorf("the window is told %q, want the system's", told)
		}
	})
}
