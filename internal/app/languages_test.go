package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestLanguage(t *testing.T) {
	t.Run("named in the config file", func(t *testing.T) {
		tests := []struct {
			name string
			tag  string
			// want is the language of the catalogs, and "" for that of the system.
			want string
			// refused is set for a tag the app does not take.
			refused bool
		}{
			{name: "follows the system when none is named"},
			{name: "is taken when the catalogs have it", tag: "ja", want: "ja"},
			{name: "is taken with a region", tag: "ja-JP", want: "ja"},
			{name: "is taken as a system writes it", tag: "en_US.UTF-8", want: "en"},
			{name: "is taken in capitals", tag: "JA", want: "ja"},
			{name: "is refused when no catalog has it", tag: "fr", refused: true},
			{name: "is refused by its name rather than its tag", tag: "日本語", refused: true},
			{name: "is refused when it is no tag at all", tag: "!", refused: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := language(tt.tag)
				if (err != nil) != tt.refused || !tt.refused && got != tt.want {
					t.Errorf("got %q, %v, want %q, refused %v", got, err, tt.want, tt.refused)
				}
			})
		}
	})

	t.Run("of the window", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// The app shows what the toolkit is told to, which here is whatever the config file last named.
		shown := "unset"
		i18n.SetLocaleFunc(func() string { return shown })
		t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
		write("language = \"ja\"\n[connections.a]\nhost = \"h\"\n")
		a := New(Options{
			Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() },
			SetLanguage: func(tag string) { shown = tag },
		})
		tester := ui.NewTester(a.View, 600, 300)
		tester.Frame()
		// Each rule starts from what the one before it left in the config file.
		t.Run("is the one the config file names", func(t *testing.T) {
			if shown != "ja" || !tester.HasText("接続") || tester.HasText("CONNECTIONS") {
				t.Errorf("with language ja the app is told %q and shows %q", shown, tester.Texts())
			}
		})
		t.Run("names the button that reloads too", func(t *testing.T) {
			if _, ok := tester.Find("再読み込み"); !ok {
				t.Errorf("the button that reloads has no Japanese name: %q", tester.Texts())
			}
		})
		t.Run("goes back to that of the system when the config file names none", func(t *testing.T) {
			write("[connections.a]\nhost = \"h\"\n")
			a.connections.reload()
			tester.Frame()
			if shown != "" || !tester.HasText("CONNECTIONS") {
				t.Errorf("without a language the app is told %q and shows %q", shown, tester.Texts())
			}
		})
		t.Run("stays as it was when the config file names one the app does not speak, and the error is shown", func(t *testing.T) {
			write("language = \"fr\"\n[connections.a]\nhost = \"h\"\n")
			a.connections.reload()
			tester.Frame()
			if shown != "" || !tester.HasText(`unknown language "fr": write one of en, ja`) {
				t.Errorf("with language fr the app is told %q and shows %q", shown, tester.Texts())
			}
		})
	})
}
