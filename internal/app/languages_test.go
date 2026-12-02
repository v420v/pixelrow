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
	tests := []struct {
		name string
		tag  string
		// want is the language of the catalogs, and "?" for a tag that is refused.
		want string
	}{
		{"none named follows the system", "", ""},
		{"a language of the catalogs", "ja", "ja"},
		{"with a region", "ja-JP", "ja"},
		{"as a system writes it", "en_US.UTF-8", "en"},
		{"in capitals", "JA", "ja"},
		{"a language without a catalog", "fr", "?"},
		{"the name of a language rather than its tag", "日本語", "?"},
		{"no tag at all", "!", "?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := language(tt.tag)
			if err != nil {
				got = "?"
			}
			if got != tt.want {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestSidebarLanguage(t *testing.T) {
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
	tt := ui.NewTester(a.View, 600, 300)
	tt.Frame()
	if shown != "ja" || !tt.HasText("接続") || tt.HasText("CONNECTIONS") {
		t.Errorf("with language ja the app is told %q and shows %q", shown, tt.Texts())
	}
	if _, ok := tt.Find("再読み込み"); !ok {
		t.Errorf("the button that reloads has no Japanese name: %q", tt.Texts())
	}

	// Leaving it out goes back to the system's language, and the tree stays.
	write("[connections.a]\nhost = \"h\"\n")
	a.connections.reload()
	tt.Frame()
	if shown != "" || !tt.HasText("CONNECTIONS") {
		t.Errorf("without a language the app is told %q and shows %q", shown, tt.Texts())
	}

	// A language the app does not speak is told, in place of the tree, and changes nothing.
	write("language = \"fr\"\n[connections.a]\nhost = \"h\"\n")
	a.connections.reload()
	tt.Frame()
	if shown != "" || !tt.HasText(`unknown language "fr": write one of en, ja`) {
		t.Errorf("with language fr the app is told %q and shows %q", shown, tt.Texts())
	}
}
