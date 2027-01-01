package app

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// rowsOf returns the names of the rows of the tree in a sidebar of that width, from the top, each after a dot for every level it is inside another.
// The pages of the other spaces lie beside it, and are left out.
func rowsOf(tester *ui.Tester, width float32) []string {
	var rows []ui.AccessInfo
	for _, info := range tester.AccessAll() {
		if b := info.Bounds; info.Role == ui.RoleTreeItem && b.W > 0 && b.X >= 0 && b.X < width {
			rows = append(rows, info)
		}
	}
	slices.SortStableFunc(rows, func(a, b ui.AccessInfo) int { return int(a.Bounds.Y - b.Bounds.Y) })
	var out []string
	for _, row := range rows {
		out = append(out, strings.Repeat(".", row.Level-1)+row.Name)
	}
	return out
}

// groupsTest is the app of the cases of the groups, on files of its own.
type groupsTest struct {
	t      *testing.T
	a      *App
	tester *ui.Tester
	// conf and folds are the paths of config.toml and of the file of the folded groups.
	conf, folds string
	updates     chan func()
	// closed holds the connections disconnected, in order.
	closed []string
}

// start starts the app on the files, as a launch does, and draws its first frames.
func (g *groupsTest) start() {
	g.t.Helper()
	g.a = New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: g.conf,
		FoldsPath:  g.folds,
		Update:     func(fn func()) { g.updates <- fn },
	})
	disconnected := g.a.connections.onDisconnect
	g.a.connections.onDisconnect = func(conn string) {
		g.closed = append(g.closed, conn)
		disconnected(conn)
	}
	g.tester = ui.NewTester(g.a.View, 900, 700)
	g.settle()
}

// groupsApp starts the app on a config.toml holding conf.
func groupsApp(t *testing.T, conf string) *groupsTest {
	t.Helper()
	dir := t.TempDir()
	g := &groupsTest{t: t, conf: filepath.Join(dir, "config.toml"), folds: filepath.Join(dir, "groups.json"), updates: make(chan func(), 1)}
	g.write(conf)
	g.start()
	return g
}

func (g *groupsTest) write(conf string) {
	g.t.Helper()
	if err := os.WriteFile(g.conf, []byte(conf), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// settle lets the pager arrive at the space it is going to.
func (g *groupsTest) settle() {
	for range 2 {
		g.tester.Advance(time.Second)
		g.tester.Frame()
	}
}

func (g *groupsTest) click(text string) {
	g.t.Helper()
	if err := g.tester.Click(text); err != nil {
		g.t.Fatal(err)
	}
	g.settle()
}

// reload clicks Reload, and runs what the app hands to the UI thread once the files are read.
func (g *groupsTest) reload() {
	g.t.Helper()
	if err := g.tester.Click(locales.SidebarReload()); err != nil {
		g.t.Fatal(err)
	}
	select {
	case apply := <-g.updates:
		apply()
	case <-time.After(5 * time.Second):
		g.t.Fatal("the file was not read again")
	}
	g.settle()
}

// rows checks the rows of the tree of the space in view.
func (g *groupsTest) rows(want ...string) {
	g.t.Helper()
	if got := rowsOf(g.tester, g.a.sidebarWidth); !slices.Equal(got, want) {
		g.t.Errorf("the sidebar shows the rows %q\nwant %q", got, want)
	}
}

// conn writes a connection of config.toml named name, in space and group, of which "" is none.
func conn(name, space, group string) string {
	text := "[connections." + name + "]\nhost = \"h\"\n"
	if space != "" {
		text += "space = " + strconv.Quote(space) + "\n"
	}
	if group != "" {
		text += "group = " + strconv.Quote(group) + "\n"
	}
	return text
}

func TestGroups(t *testing.T) {
	t.Run("of the connections of a space", func(t *testing.T) {
		tests := []struct {
			name  string
			nodes []string
			// want is each space as "name: connections without a group | group: its connections".
			want []string
		}{
			{
				name:  "makes no group for connections that name none",
				nodes: []string{"a", "b@X"},
				want:  []string{": a", "X: b"},
			},
			{
				name:  "makes a group as soon as a connection names it",
				nodes: []string{"a@X/Development"},
				want:  []string{"X:  | Development: a"},
			},
			{
				name:  "puts the connections without a group first, and the groups as the file first names them",
				nodes: []string{"a@X/Production", "b@X", "c@X/Development", "d@X"},
				want:  []string{"X: b d | Production: a | Development: c"},
			},
			{
				name:  "keeps the connections of a group in the order of the file",
				nodes: []string{"b@X/G", "c@X", "a@X/G"},
				want:  []string{"X: c | G: b a"},
			},
			{
				name:  "keeps apart the groups that two spaces name alike",
				nodes: []string{"a@X/Production", "b@Y/Production"},
				want:  []string{"X:  | Production: a", "Y:  | Production: b"},
			},
			{
				name:  "groups the connections without a space in the space without a name",
				nodes: []string{"a@/G", "b"},
				want:  []string{": b | G: a"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, sp := range spacesOf(nodesOf(tt.nodes...)) {
					named := func(nodes []*connNode) string {
						var names []string
						for _, n := range nodes {
							names = append(names, n.conf.Name)
						}
						return strings.Join(names, " ")
					}
					line := sp.name + ": " + named(sp.loose)
					for _, g := range sp.groups {
						line += " | " + g.name + ": " + named(g.nodes)
					}
					got = append(got, line)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got  %q\nwant %q", got, tt.want)
				}
			})
		}
	})

	// Storefront has two groups, and a connection of none that the file lists between them. Support has a group named as one of Storefront's.
	const grouped = "" +
		"[connections.dev]\nhost = \"h\"\nspace = \"Storefront\"\ngroup = \"Development\"\n" +
		"[connections.prod]\nhost = \"h\"\nspace = \"Storefront\"\ngroup = \"Production\"\n" +
		"[connections.scratch]\nhost = \"h\"\nspace = \"Storefront\"\n" +
		"[connections.staging]\nhost = \"h\"\nspace = \"Storefront\"\ngroup = \"Development\"\n" +
		"[connections.helpdesk]\nhost = \"h\"\nspace = \"Support\"\ngroup = \"Production\"\n"

	t.Run("in the sidebar", func(t *testing.T) {
		g := groupsApp(t, grouped)
		s := g.a.connections
		// Each case starts from the window the one before it left.
		t.Run("shows the connections of a group under a row with its name, after those without a group", func(t *testing.T) {
			g.rows("scratch", "Development", ".dev", ".staging", "Production", ".prod")
		})
		t.Run("folds a group when its row is clicked, which hides its connections", func(t *testing.T) {
			g.click("Production")
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
		})
		t.Run("unfolds the group when its row is clicked again", func(t *testing.T) {
			g.click("Production")
			g.rows("scratch", "Development", ".dev", ".staging", "Production", ".prod")
		})
		t.Run("hides the tree of a connection of a folded group, and closes no connection", func(t *testing.T) {
			// A connection that answered, as the tree keeps one: the driver of the tests opens nothing.
			i := slices.IndexFunc(s.nodes, func(n *connNode) bool { return n.conf.Name == "prod" })
			opened := &browser{loaded: true, schemas: []*schemaNode{{name: "public", loaded: true, tables: []driver.Table{{Name: "orders"}}}}}
			s.nodes[i].open, s.nodes[i].browser = true, opened
			g.settle()
			g.rows("scratch", "Development", ".dev", ".staging", "Production", ".prod", "..public")
			g.click("Production")
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
			if s.nodes[i].browser != opened || !s.nodes[i].connected() || len(g.closed) != 0 {
				t.Errorf("folding its group left prod connected: %v, and disconnected %q", s.nodes[i].connected(), g.closed)
			}
		})
		t.Run("shows the tree of that connection again when the group is unfolded", func(t *testing.T) {
			g.click("Production")
			g.rows("scratch", "Development", ".dev", ".staging", "Production", ".prod", "..public")
			g.click("prod")
			g.rows("scratch", "Development", ".dev", ".staging", "Production", ".prod")
		})
		t.Run("folds a group of one space, and leaves the group another space names alike", func(t *testing.T) {
			g.click("Production")
			g.click("Support")
			g.rows("Production", ".helpdesk")
			g.click("Storefront")
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
		})
		t.Run("finds a connection of a folded group, and shows it under its group", func(t *testing.T) {
			s.search = "pro"
			g.settle()
			g.rows("Production", ".prod")
		})
		t.Run("leaves out of a search the groups it finds nothing in", func(t *testing.T) {
			s.search = "stag"
			g.settle()
			g.rows("Development", ".staging")
		})
		t.Run("leaves a group folded once the search is over", func(t *testing.T) {
			s.search = ""
			g.settle()
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
		})
		t.Run("keeps a group folded through Reload", func(t *testing.T) {
			g.write(grouped + conn("added", "Storefront", "Production"))
			g.reload()
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
			if _, ok := s.conf("added"); !ok {
				t.Error("the file was not read again")
			}
		})
		t.Run("keeps a group folded through the next launch", func(t *testing.T) {
			g.a.Close()
			g.start()
			g.rows("scratch", "Development", ".dev", ".staging", "Production")
			g.click("Support")
			g.rows("Production", ".helpdesk")
		})
		t.Run("keeps the folded groups in a file that its owner alone reads, by the names of the space and the group", func(t *testing.T) {
			got, err := config.LoadFolds(g.folds)
			if want := []config.Fold{{Space: "Storefront", Group: "Production"}}; err != nil || !slices.Equal(got, want) {
				t.Errorf("the file holds %v, %v want %v", got, err, want)
			}
		})
		t.Run("forgets a folded group that no connection names any more", func(t *testing.T) {
			g.write(conn("dev", "Storefront", "Development"))
			g.reload()
			g.a.Close()
			if got, err := config.LoadFolds(g.folds); err != nil || len(got) != 0 {
				t.Errorf("the file holds %v, %v want no group", got, err)
			}
		})
	})

	t.Run("in a config file that names none", func(t *testing.T) {
		g := groupsApp(t, conn("a", "", "")+conn("b", "", "")+conn("c", "Shop", ""))
		t.Run("shows the connections as rows of their own, with no row of a group", func(t *testing.T) {
			g.rows("a", "b")
			g.click("Shop")
			g.rows("c")
		})
		t.Run("keeps no file of folded groups", func(t *testing.T) {
			g.a.Close()
			if _, err := os.Stat(g.folds); !os.IsNotExist(err) {
				t.Errorf("the app wrote a file of folded groups: %v", err)
			}
		})
	})

	t.Run("in a space of many connections", func(t *testing.T) {
		text := ""
		for i := range 400 {
			text += conn("db"+strconv.Itoa(i), "", "Group "+strconv.Itoa(i/100))
		}
		g := groupsApp(t, text)
		for i := range 4 {
			g.a.connections.folded[config.Fold{Group: "Group " + strconv.Itoa(i)}] = true
		}
		g.settle()
		t.Run("builds the rows of the groups alone while they are folded, and none of their connections", func(t *testing.T) {
			g.rows("Group 0", "Group 1", "Group 2", "Group 3")
			if _, built := g.tester.Find("db0"); built {
				t.Error("a connection of a folded group was built")
			}
		})
		t.Run("builds the connections of the one group that is unfolded", func(t *testing.T) {
			g.click("Group 3")
			_, first := g.tester.Find("db300")
			_, other := g.tester.Find("db299")
			if !first || other {
				t.Errorf("unfolding Group 3 built db300: %v, and db299 of a folded group: %v", first, other)
			}
		})
	})
}
