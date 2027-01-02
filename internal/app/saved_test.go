package app

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// savedTest is the app of one case of the saved queries, on the connections a and b of a config file.
type savedTest struct {
	t      *testing.T
	a      *App
	tester *ui.Tester
	// conf and path are the config file and queries.json.
	conf, path string
}

// savedApp starts the app on a queries.json that holds file, or on none for "".
func savedApp(t *testing.T, file string) *savedTest {
	t.Helper()
	dir := t.TempDir()
	s := &savedTest{t: t, conf: filepath.Join(dir, "config.toml"), path: filepath.Join(dir, "queries.json")}
	if err := os.WriteFile(s.conf, []byte("[connections.a]\nhost = \"h\"\n[connections.b]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if file != "" {
		if err := os.WriteFile(s.path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.start()
	return s
}

// start starts the app again on the files of the test, as after it was quit.
func (s *savedTest) start() {
	s.a = New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: s.conf, QueriesPath: s.path, Update: func(fn func()) { fn() }})
	s.tester = ui.NewTester(s.a.View, 900, 600)
	s.tester.Frame()
}

// query opens a query on conn that holds text, and returns its pane.
func (s *savedTest) query(conn, text string) *QueryPane {
	s.t.Helper()
	s.a.newQuery(conn)
	p := s.a.tabs[s.a.active].pane
	p.SetText(text)
	s.tester.Frame()
	return p
}

func (s *savedTest) click(label string) {
	s.t.Helper()
	if err := s.tester.Click(label); err != nil {
		s.t.Fatalf("%v: the window shows %q", err, s.tester.Texts())
	}
	s.tester.Frame()
}

// save saves the text of the query in front under name, which is typed after the name the dialog suggests.
func (s *savedTest) save(name string) {
	s.t.Helper()
	s.click(locales.SavedTitle())
	s.click(locales.SavedSave())
	s.tester.Type(name)
	s.tester.Frame()
	s.click(locales.SavedConfirm())
}

// menu chooses item in the menu of the saved query name, in the list of the query in front.
func (s *savedTest) menu(name, item string) {
	s.t.Helper()
	s.click(locales.SavedTitle())
	if err := s.tester.RightClick(name); err != nil {
		s.t.Fatalf("%v: the window shows %q", err, s.tester.Texts())
	}
	err := s.tester.ChooseMenuItem(item)
	s.tester.CloseMenu()
	s.tester.Frame()
	if err != nil {
		s.t.Fatal(err)
	}
}

// listed returns the names of the saved queries the list of the query in front shows, in its order.
func (s *savedTest) listed(names ...string) []string {
	s.t.Helper()
	s.click(locales.SavedTitle())
	defer s.click(locales.SavedTitle())
	var got []string
	for _, text := range s.tester.Texts() {
		if slices.Contains(names, text) {
			got = append(got, text)
		}
	}
	// A row has its name as its label and as its text.
	return slices.Compact(got)
}

// file returns what queries.json holds.
func (s *savedTest) file() map[string][]config.Query {
	s.t.Helper()
	got, err := config.LoadQueries(s.path)
	if err != nil {
		s.t.Fatal(err)
	}
	return got
}

func TestSavedQueries(t *testing.T) {
	const orders = "SELECT *\n  FROM orders\n WHERE late;\n"

	t.Run("shows a query saved with a name in every query tab of its connection, and in none of another", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", "SELECT 1")
		s.query("b", "SELECT 2")
		s.query("a", orders)
		s.save("Late orders")
		for tab, want := range []bool{true, false, true} {
			s.a.show(tab)
			s.tester.Frame()
			if got := len(s.listed("Late orders")) == 1; got != want {
				t.Errorf("tab %d of %q lists the query: %v, want %v", tab, s.a.tabs[tab].conn, got, want)
			}
		}
	})
	t.Run("saves the whole text of the editor as written, not the selection", func(t *testing.T) {
		s := savedApp(t, "")
		p := s.query("a", orders)
		p.editor.Select(0, 6)
		s.save("Late orders")
		if got, want := s.file(), map[string][]config.Query{"a": {{Name: "Late orders", Text: orders}}}; !reflect.DeepEqual(got, want) {
			t.Errorf("queries.json holds %+v, want %+v", got, want)
		}
	})
	t.Run("writes queries.json at once, for its owner alone to read", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no such modes")
		}
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		info, err := os.Stat(s.path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("got %v, %v want a file of mode 0600", info, err)
		}
	})
	t.Run("has the saved queries after the app is quit and started again", func(t *testing.T) {
		for _, conf := range []string{"", "restore_tabs = false\n"} {
			s := savedApp(t, "")
			text, err := os.ReadFile(s.conf)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.conf, append([]byte(conf), text...), 0o600); err != nil {
				t.Fatal(err)
			}
			s.start()
			s.query("a", orders)
			s.save("Late orders")
			s.a.Close()
			s.start()
			s.query("a", "")
			if got := s.listed("Late orders"); len(got) != 1 {
				t.Errorf("with %q the list shows %q after a restart, want the query saved", conf, s.tester.Texts())
			}
		}
	})
	t.Run("puts the whole text of the query chosen in the editor, and runs nothing", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		p := s.query("a", "SELECT 1")
		s.click(locales.SavedTitle())
		if !s.tester.HasText("SELECT *") {
			t.Errorf("the list shows %q, want the first line of the query", s.tester.Texts())
		}
		s.click("Late orders")
		if got := p.editor.Buffer.String(); got != orders {
			t.Errorf("the editor holds %q, want %q", got, orders)
		}
		if p.busy() || p.result != nil || p.savedOpen {
			t.Errorf("busy %v, result %v, list open %v: want a query that did not run and a closed list", p.busy(), p.result, p.savedOpen)
		}
	})
	t.Run("lists the saved queries by name without regard to case", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", "SELECT 1")
		for _, name := range []string{"beta", "Gamma", "alpha", "Beta"} {
			s.a.tabs[s.a.active].pane.savedName = ""
			s.save(name)
		}
		want := []string{"alpha", "Beta", "beta", "Gamma"}
		if got := s.listed(want...); !slices.Equal(got, want) {
			t.Errorf("the list shows %q, want %q", got, want)
		}
	})
	t.Run("has no Saved in the tab of a table", func(t *testing.T) {
		s := savedApp(t, "")
		p := s.query("a", "SELECT 1")
		if _, ok := s.tester.Find(locales.SavedTitle()); !ok {
			t.Fatalf("a query has no Saved: %q", s.tester.Texts())
		}
		p.table = &tableRef{schema: "public", table: "users"}
		s.tester.Frame()
		if _, ok := s.tester.Find(locales.SavedTitle()); ok {
			t.Error("the tab of a table has Saved")
		}
	})
	t.Run("does not offer Save Query… while the editor is empty", func(t *testing.T) {
		s := savedApp(t, "")
		p := s.query("a", " \n")
		s.click(locales.SavedTitle())
		_ = s.tester.Click(locales.SavedSave())
		s.tester.Frame()
		if p.savedAsk.open {
			t.Error("the dialog opened for an empty editor")
		}
	})
	t.Run("refuses a name of spaces alone, and says what to write", func(t *testing.T) {
		s := savedApp(t, "")
		p := s.query("a", orders)
		s.save("   ")
		if !p.savedAsk.open || !s.tester.HasText(locales.SavedNeedsName()) {
			t.Errorf("the window shows %q, want %q in the dialog", s.tester.Texts(), locales.SavedNeedsName())
		}
		if got := s.file(); len(got) != 0 {
			t.Errorf("queries.json holds %+v", got)
		}
	})
	t.Run("trims the name it saves under", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("  Late orders ")
		if got := s.file()["a"]; len(got) != 1 || got[0].Name != "Late orders" {
			t.Errorf("queries.json holds %+v", got)
		}
	})
	t.Run("suggests the name of the saved query the tab last took its text from", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		p := s.query("a", "")
		s.click(locales.SavedTitle())
		s.click("Late orders")
		s.click(locales.SavedTitle())
		s.click(locales.SavedSave())
		if p.savedAsk.name != "Late orders" {
			t.Errorf("the dialog suggests %q", p.savedAsk.name)
		}
	})
	t.Run("asks before it replaces a saved query of the same name", func(t *testing.T) {
		tests := []struct {
			name string
			// answer is the button clicked in the dialog that asks, and want the text saved after it.
			answer, want string
		}{
			{name: "and Replace replaces its text", answer: locales.SavedReplace(), want: "SELECT 2"},
			{name: "and Cancel leaves its text as it was", answer: locales.CommonCancel(), want: orders},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				s := savedApp(t, "")
				s.query("a", orders)
				s.save("Late orders")
				p := s.query("a", "SELECT 2")
				s.save("Late orders")
				if !s.tester.HasText(locales.SavedReplaceTitle("Late orders")) {
					t.Fatalf("the window shows %q, want a dialog that asks", s.tester.Texts())
				}
				if got := s.file()["a"][0].Text; got != orders {
					t.Fatalf("the text was replaced by %q before the user confirmed", got)
				}
				s.click(tt.answer)
				if got := s.file()["a"]; len(got) != 1 || got[0].Text != tt.want || p.savedAsk.open {
					t.Errorf("queries.json holds %+v, dialog open %v, want the text %q and no dialog", got, p.savedAsk.open, tt.want)
				}
			})
		}
	})
	t.Run("renames a saved query, and keeps its text", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		s.menu("Late orders", locales.SavedRename())
		s.tester.Type(" of May")
		s.tester.Frame()
		s.click(locales.SavedRenameConfirm())
		if got, want := s.file()["a"], []config.Query{{Name: "Late orders of May", Text: orders}}; !slices.Equal(got, want) {
			t.Errorf("queries.json holds %+v, want %+v", got, want)
		}
		if got := s.listed("Late orders", "Late orders of May"); !slices.Equal(got, []string{"Late orders of May"}) {
			t.Errorf("the list shows %q", got)
		}
	})
	t.Run("refuses to rename a saved query to the name of another of the connection", func(t *testing.T) {
		s := savedApp(t, "")
		p := s.query("a", orders)
		s.save("Late")
		p.savedName = ""
		s.save("Late orders")
		s.menu("Late", locales.SavedRename())
		s.tester.Type(" orders")
		s.tester.Frame()
		s.click(locales.SavedRenameConfirm())
		if !p.savedAsk.open || !s.tester.HasText(locales.SavedNameTaken("Late orders")) {
			t.Errorf("the window shows %q, want %q in the dialog", s.tester.Texts(), locales.SavedNameTaken("Late orders"))
		}
		if got := s.file()["a"]; len(got) != 2 || got[0].Name != "Late" {
			t.Errorf("queries.json holds %+v", got)
		}
	})
	t.Run("deletes a saved query from the list and from the file, only after the user confirms", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		s.menu("Late orders", locales.SavedDelete())
		if !s.tester.HasText(locales.SavedDeleteTitle("Late orders")) || len(s.file()["a"]) != 1 {
			t.Fatalf("the window shows %q and the file holds %+v, want a dialog that asks and the query still saved", s.tester.Texts(), s.file())
		}
		s.click(locales.SavedDeleteConfirm())
		if got := s.file(); len(got) != 0 {
			t.Errorf("queries.json still holds %+v", got)
		}
		if got := s.listed("Late orders"); len(got) != 0 {
			t.Errorf("the list still shows %q", got)
		}
	})
	t.Run("keeps a saved query when the dialog that asks to delete it is canceled", func(t *testing.T) {
		s := savedApp(t, "")
		s.query("a", orders)
		s.save("Late orders")
		s.menu("Late orders", locales.SavedDelete())
		s.click(locales.CommonCancel())
		if got := s.file()["a"]; len(got) != 1 {
			t.Errorf("queries.json holds %+v", got)
		}
	})
	t.Run("keeps the saved queries of a name no connection has, for a connection of that name", func(t *testing.T) {
		s := savedApp(t, `{"queries": {"gone": [{"name": "kept", "text": "SELECT 0"}]}}`)
		s.query("a", orders)
		s.save("Late orders")
		if got := s.file()["gone"]; len(got) != 1 || got[0].Text != "SELECT 0" {
			t.Errorf("queries.json holds %+v for the connection that is gone", got)
		}
	})

	t.Run("with a queries.json that is not valid JSON", func(t *testing.T) {
		const broken = `{"queries": {"a": [`
		held := func(t *testing.T, s *savedTest) {
			t.Helper()
			if got, err := os.ReadFile(s.path); err != nil || string(got) != broken {
				t.Errorf("queries.json holds %q, %v want it as it was", got, err)
			}
		}
		t.Run("says in Saved what is wrong, with the path of the file", func(t *testing.T) {
			s := savedApp(t, broken)
			s.query("a", orders)
			s.click(locales.SavedTitle())
			if !slices.ContainsFunc(s.tester.Texts(), func(text string) bool {
				return strings.Contains(text, s.path) && text == locales.SavedBroken(s.a.saved.err.Error())
			}) {
				t.Errorf("the list shows %q, want what is wrong with %s", s.tester.Texts(), s.path)
			}
			held(t, s)
		})
		t.Run("refuses to save, says why, and leaves the file as it was", func(t *testing.T) {
			s := savedApp(t, broken)
			p := s.query("a", orders)
			s.save("Late orders")
			if !p.savedAsk.open || !strings.Contains(p.savedAsk.err, s.path) {
				t.Errorf("the dialog is open: %v, and says %q, want it open and naming %s", p.savedAsk.open, p.savedAsk.err, s.path)
			}
			held(t, s)
		})
		t.Run("leaves the file as it was when a connection is renamed or deleted", func(t *testing.T) {
			s := savedApp(t, broken)
			if err := s.a.saved.carry("a", "c"); err != nil {
				t.Error(err)
			}
			if err := s.a.saved.drop("a"); err != nil {
				t.Error(err)
			}
			held(t, s)
		})
	})

	t.Run("of a connection made in the app", func(t *testing.T) {
		const conf = "[connections.first]\nhost = \"h\"\n"
		const mine = "[connections.made]\nhost = \"h\"\n"
		kept := []config.Query{{Name: "Late orders", Text: orders}, {Name: "users", Text: "SELECT 1"}}
		// made starts the app on the connection made, with the queries kept saved for it in a file.
		made := func(t *testing.T) (*editorTest, *savedQueries) {
			t.Helper()
			e := editorApp(t, conf, mine, 0o600, map[string]map[string]string{"made": {"password": "kept"}})
			saved := e.a.saved
			saved.path = filepath.Join(filepath.Dir(e.data), "queries.json")
			for _, q := range kept {
				if err := saved.put("made", q.Name, q.Text); err != nil {
					t.Fatal(err)
				}
			}
			return e, saved
		}
		file := func(t *testing.T, saved *savedQueries) map[string][]config.Query {
			t.Helper()
			got, err := config.LoadQueries(saved.path)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		t.Run("follow the connection to the name it is renamed to", func(t *testing.T) {
			e, saved := made(t)
			if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
				t.Fatal(err)
			}
			e.fill(locales.ConnFormName(), "-renamed")
			e.click(locales.ConnFormSave())
			e.next()
			if got, want := file(t, saved), map[string][]config.Query{"made-renamed": kept}; !reflect.DeepEqual(got, want) {
				t.Errorf("queries.json holds %+v, want %+v", got, want)
			}
		})
		t.Run("are reported at the foot of the sidebar when they cannot follow a renamed connection", func(t *testing.T) {
			e, saved := made(t)
			// A file of the folder stands where a folder would have to be, so that nothing can be written.
			saved.path = filepath.Join(e.data, "queries.json")
			if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
				t.Fatal(err)
			}
			e.fill(locales.ConnFormName(), "-renamed")
			e.click(locales.ConnFormSave())
			e.next()
			want := locales.SavedNotWritten("made-renamed", "")
			if !slices.ContainsFunc(e.tester.Texts(), func(text string) bool { return strings.HasPrefix(text, want) }) {
				t.Errorf("the window shows %q, want a text that starts with %q", e.tester.Texts(), want)
			}
		})
		t.Run("stay as they are when the connection is saved under the name it had", func(t *testing.T) {
			e, saved := made(t)
			if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
				t.Fatal(err)
			}
			e.fill(locales.ConnFormHost(), "2")
			e.click(locales.ConnFormSave())
			e.next()
			if got, want := file(t, saved), map[string][]config.Query{"made": kept}; !reflect.DeepEqual(got, want) {
				t.Errorf("queries.json holds %+v, want %+v", got, want)
			}
		})
		t.Run("are deleted with the connection, which its dialog says with how many they are", func(t *testing.T) {
			e, saved := made(t)
			if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
				t.Fatal(err)
			}
			if want := locales.ConnDeleteQueries(2); !e.tester.HasText(want) {
				t.Errorf("the dialog shows %q, want %q", e.tester.Texts(), want)
			}
			if got := file(t, saved)["made"]; len(got) != 2 {
				t.Fatalf("queries.json holds %+v before the user confirmed", got)
			}
			e.click(locales.ConnDeleteConfirm())
			e.next()
			if got := file(t, saved); len(got) != 0 {
				t.Errorf("queries.json still holds %+v", got)
			}
		})
		t.Run("are not saved from a tab whose connection was renamed or deleted, which the list says", func(t *testing.T) {
			for _, tt := range []struct {
				name string
				// change renames or deletes the connection made, as the user does.
				change func(e *editorTest)
				want   map[string][]config.Query
			}{
				{
					name: "a tab opened before its connection was renamed saves nothing under the old name",
					change: func(e *editorTest) {
						if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
							t.Fatal(err)
						}
						e.fill(locales.ConnFormName(), "-renamed")
						e.click(locales.ConnFormSave())
					},
					want: map[string][]config.Query{"made-renamed": kept},
				},
				{
					name: "a tab opened before its connection was deleted saves nothing",
					change: func(e *editorTest) {
						if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
							t.Fatal(err)
						}
						e.click(locales.ConnDeleteConfirm())
					},
					want: map[string][]config.Query{},
				},
			} {
				t.Run(tt.name, func(t *testing.T) {
					e, saved := made(t)
					e.a.newQuery("made")
					p := e.a.tabs[e.a.active].pane
					p.SetText("SELECT 1")
					e.tester.Frame()
					tt.change(e)
					e.next()
					e.click(locales.SavedTitle())
					if want := locales.SavedGone("made"); !e.tester.HasText(want) {
						t.Errorf("the list shows %q, want %q", e.tester.Texts(), want)
					}
					_ = e.tester.Click(locales.SavedSave())
					e.tester.Frame()
					if p.savedAsk.open {
						t.Error("Save Query… asks for a name in a tab whose connection is gone")
					}
					// A file left with no query reads as no map at all.
					if got := file(t, saved); len(got)+len(tt.want) > 0 && !reflect.DeepEqual(got, tt.want) {
						t.Errorf("queries.json holds %+v, want %+v", got, tt.want)
					}
				})
			}
		})
		t.Run("are not copied to a duplicate of the connection", func(t *testing.T) {
			e, saved := made(t)
			if err := e.menu("made", locales.SidebarDuplicateConnection()); err != nil {
				t.Fatal(err)
			}
			e.click(locales.ConnFormSave())
			e.next()
			if got, want := names(e.saved()), []string{"made", "made (2)"}; !slices.Equal(got, want) {
				t.Fatalf("connections.toml holds %q, want %q", got, want)
			}
			if got, want := file(t, saved), map[string][]config.Query{"made": kept}; !reflect.DeepEqual(got, want) {
				t.Errorf("queries.json holds %+v, want %+v", got, want)
			}
			if got := saved.byConn["made (2)"]; len(got) != 0 {
				t.Errorf("the duplicate has the saved queries %+v", got)
			}
		})
		t.Run("say nothing in the dialog that deletes a connection without any", func(t *testing.T) {
			e, _ := made(t)
			e.a.saved.byConn = map[string][]config.Query{}
			if err := e.menu("made", locales.SidebarDeleteConnection()); err != nil {
				t.Fatal(err)
			}
			if e.tester.HasText(locales.ConnDeleteQueries(1)) || e.tester.HasText(locales.ConnDeleteQueries(0)) {
				t.Errorf("the dialog shows %q", e.tester.Texts())
			}
		})
	})
}
