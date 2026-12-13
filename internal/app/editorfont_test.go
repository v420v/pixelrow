package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestEditorFont(t *testing.T) {
	const conn = "[connections.a]\nhost = \"h\"\n"
	tests := []struct {
		name string
		// table is the [editor] table of the config file.
		table string
		// want has a zero field for what the toolkit decides itself.
		want ui.Font
	}{
		{
			name: "is the app's own when the config file names none",
		},
		{
			name:  "is the one the config file names, with the system's monospaced font for what it lacks",
			table: "[editor]\nfont = \"JetBrains Mono\"\n",
			want:  ui.Font{Family: "JetBrains Mono, monospace"},
		},
		{
			name:  "has the size the config file names",
			table: "[editor]\nsize = 16\n",
			want:  ui.Font{Size: 16},
		},
		{
			name:  "has both the font and the size the config file names",
			table: "[editor]\nfont = \"Menlo\"\nsize = 11.5\n",
			want:  ui.Font{Family: "Menlo, monospace", Size: 11.5},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(conn+tt.table), 0o600); err != nil {
				t.Fatal(err)
			}
			a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
			tester := ui.NewTester(a.View, 800, 500)
			tester.Frame()
			a.newQuery("a")
			tester.Frame()
			if got := a.tabs[0].pane.editor.Font; got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("changes in the tabs already open when the config file is read again", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(conn)
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 800, 500)
		tester.Frame()
		a.newQuery("a")
		tester.Frame()
		write(conn + "[editor]\nsize = 20\n")
		a.connections.reload()
		tester.Frame()
		if got, want := a.tabs[0].pane.editor.Font, (ui.Font{Size: 20}); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
		// Each rule starts from what the one before it left in the config file.
		t.Run("stays as it is through a config file with a mistake", func(t *testing.T) {
			write(conn + "[editor]\nsize = 2\n")
			a.connections.reload()
			tester.Frame()
			if got, want := a.tabs[0].pane.editor.Font, (ui.Font{Size: 20}); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
		t.Run("goes back to the app's own when the config file names none any more", func(t *testing.T) {
			write(conn)
			a.connections.reload()
			tester.Frame()
			if got := a.tabs[0].pane.editor.Font; got != (ui.Font{}) {
				t.Errorf("got %+v, want the zero font", got)
			}
		})
	})
}
