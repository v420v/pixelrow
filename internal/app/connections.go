package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// connections is the tree of the config file's connections, each holding its schemas and tables once opened.
type connections struct {
	path     string
	drivers  map[string]driver.Driver
	update   func(fn func())
	openFile func(path string) error
	// askpass is the path of the program that hands ssh a passphrase: the app itself.
	askpass string
	// tunnel, if not nil, opens a tunnel in place of ssh, as a test does so as to start no program.
	tunnel func(ctx context.Context, conf config.Connection) (passage, int, error)
	// onQuery, and those below that take a database, are called with "" for the connection's own, or with the name of another of its server.
	onQuery func(conn, database string)
	onTable func(conn, database, schema, table string)
	// onDisconnect is called after a connection is disconnected, or changed or removed in the config file.
	onDisconnect func(conn string)
	// onDump is called to dump table of schema, or the whole schema when table is "".
	onDump    func(conn, database, schema, table string)
	onDiagram func(conn, database, schema string)
	// onRoutine is called to open r of schema, as treeActions.openRoutine is.
	onRoutine func(conn, database, schema string, r driver.Routine, read func(done func(ddl string, err error)))
	// onSequence is called to open the sequence name of schema, as treeActions.openSequence is.
	onSequence func(conn, database, schema, name string, read func(done func(ddl string, err error)))
	// onTrigger is called to open t of schema, as treeActions.openTrigger is.
	onTrigger func(conn, database, schema string, t driver.Trigger, read func(done func(ddl string, err error)))
	// onRole is called to open r, as treeActions.openRole is.
	onRole func(conn string, r driver.Role, read func(done func(grants string, err error)))
	// onActivity is called to open the sessions of the server of a connection.
	onActivity func(conn string)
	// onLocks is called to open the lock waits of the server of a connection.
	onLocks func(conn string)
	// onRefresh is called when the user asks to read a connection's tables again.
	onRefresh func(conn string)
	// onRunFile is called to run a SQL file on a connection, in database when it is not "".
	onRunFile func(conn, database string)
	// onAdd opens the form of a new connection in space, and onEdit and onDelete act on a connection made in the app.
	// onDuplicate opens the form of a new connection that copies conn, of either file.
	onAdd       func(space string)
	onEdit      func(conn string)
	onDuplicate func(conn string)
	onDelete    func(conn string)
	// onImport opens the dialog that takes over the connections of another database client, and nil offers none.
	onImport func()
	// footer builds what shows under the tree in no more than height, or in what it needs while height is 0.
	footer func(c *ui.Context, height float32)
	// box is the whole sidebar, whose height as it was last laid out bounds the footer.
	box ui.Handle
	// scrolls holds where the tree of each space is scrolled to, by its name.
	// It is kept here and not by the tree, which is built anew as the sidebar hides and shows.
	scrolls map[string]*ui.ScrollState
	// hidden is set while the sidebar is out of the window, and the tabs take its room.
	hidden bool
	// font is the font of the editors, as the config file last gave it. Its zero fields are for the toolkit to fill.
	font ui.Font
	// keys are the keys of the actions, as the config file last gave them.
	keys keymap
	// limits are how many rows the panes read, as the config file last gave them. A zero field is for the pane to fill.
	limits config.Results
	// notifyAfter is how long work runs for before its end is notified of, as the config file last gave it, and 0 notifies of nothing.
	notifyAfter time.Duration
	// onLanguage, if not nil, is called with the language the config file names, as the catalogs have it, or "" for none.
	onLanguage func(tag string)
	// language is what onLanguage was last called with, once languageSet.
	language    string
	languageSet bool
	// onTheme, if not nil, is called with the theme the config file names, "light" or "dark", or "" for none.
	onTheme func(theme string)
	// theme is what onTheme was last called with, once themeSet.
	theme    string
	themeSet bool
	// onSweep is called to close the tabs of the space that shows, and canSweep tells whether it has any to close.
	onSweep  func()
	canSweep func() bool

	nodes []*connNode
	// spaces holds the nodes as the sidebar pages them, and is never empty.
	spaces []space
	// folded is not of the config file, so a reload leaves it as it is.
	folded map[config.Fold]bool
	// pager is where the pages of the spaces are scrolled to, which is all that says which space shows.
	pager ui.ScrollState
	// page is the size the pager was last laid out at, which each page is built to.
	page ui.Rect
	// goal is the space the pager is on its way to, while it is.
	goal  int
	swipe swipe
	// paged is whether a frame built the pager already, and so laid it out.
	paged   bool
	loadErr error
	// tools maps the programs the config file places to their paths.
	tools map[string]string
	// selected is the name of the connection new queries open on.
	selected      string
	selectedTable string
	fileErr       error
	// search is what the tree is narrowed down to, as typed.
	search    string
	searchBox ui.Handle
	// seeking is set while a hidden sidebar comes back for its search field to take the keyboard, and arrived is when the sidebar was all in the window, or zero before that.
	seeking bool
	arrived time.Time
	// away is set from when the sidebar hides until its pager is laid out again.
	// The pager says nothing of the space in view meanwhile, which is the one at goal.
	away bool

	// mu guards confs, tools, tunnels and what follows them, which connections being opened read off the UI thread.
	// The UI thread alone writes all of them but tunnels, so it reads those without the lock.
	mu      sync.RWMutex
	confs   map[string]config.Connection
	tunnels map[string]*tunnel
	// dataPath is the file of the connections made in the app, and "" reads none.
	dataPath string
	// secrets keeps the secrets of the connections made in the app, and nil leaves them in the file of dataPath.
	secrets Secrets
	// mine holds the names of the connections that show from the file of dataPath.
	mine map[string]bool
	// mineList is that file's connections as last read, in its order and without their secrets, even when config.toml failed and they do not show.
	mineList []config.Connection
	// mineErr is why that file could not be read, or nil.
	mineErr error
}

// space is the connections the config file puts under one name, which the sidebar shows as one page.
type space struct {
	// name is "" for the connections that name no space.
	name  string
	nodes []*connNode
	// loose are the nodes that name no group, which show first, and groups the others under the groups they name, as the nodes first name them.
	loose  []*connNode
	groups []connGroup
	// colors are what the config file gives the space to tint the app with while it shows: none, one, or the several of a gradient.
	colors []ui.Color
}

// connGroup is the connections of a space that name one group, which the sidebar shows under a row that folds.
type connGroup struct {
	name  string
	nodes []*connNode
}

// washStops is how many colors a wash has, however many its space gives: any two washes then blend stop by stop as the pager goes from one space to the next.
const washStops = 5

// stops returns the colors of sp spread over washStops places, each as a tint of base, or base alone for a space without colors.
func (sp space) stops(base ui.Color) (out [washStops]ui.Color) {
	for k := range out {
		out[k] = base
		if n := len(sp.colors); n > 0 {
			// Where the place falls among the colors, and how far past the one before it.
			at := float32(k) / (washStops - 1) * float32(n-1)
			i := min(int(at), n-1)
			color := sp.colors[i].MixOklab(sp.colors[min(i+1, n-1)], at-float32(i))
			out[k] = tint(base, color)
		}
	}
	return out
}

// wash paints a panel whose color is base in the colors of the space that shows, along angle as a gradient goes.
// On the way from one space to the next it is as far between their colors as the pager is between their pages.
func (s *connections) wash(e ui.Element, base ui.Color, angle float32) {
	// Without colors in the config file nothing is painted over what the panel has.
	if !slices.ContainsFunc(s.spaces, func(sp space) bool { return len(sp.colors) > 0 }) {
		return
	}
	var at float32
	if s.pager.MaxX > 0 {
		at = s.pager.X / s.pager.MaxX * float32(len(s.spaces)-1)
	}
	i := max(0, min(int(at), len(s.spaces)-1))
	from, to := s.spaces[i].stops(base), s.spaces[min(i+1, len(s.spaces)-1)].stops(base)
	stops := make([]ui.GradientStop, washStops)
	for k := range stops {
		stops[k] = ui.GradientStop{Color: from[k].MixOklab(to[k], at-float32(i)), At: float32(k) / (washStops - 1)}
	}
	e.LinearGradient(ui.LinearGradient{Angle: angle, Stops: stops})
}

// spacesOf groups nodes into their spaces: the one without a name first, then the others as nodes first name them.
// Without nodes there is still one space, for the sidebar to say so in.
func spacesOf(nodes []*connNode) []space {
	spaces := []space{{}}
	for _, n := range nodes {
		i := slices.IndexFunc(spaces, func(sp space) bool { return sp.name == n.conf.Space })
		if i < 0 {
			i = len(spaces)
			spaces = append(spaces, space{name: n.conf.Space})
		}
		sp := &spaces[i]
		sp.nodes = append(sp.nodes, n)
		if n.conf.Group == "" {
			sp.loose = append(sp.loose, n)
			continue
		}
		g := slices.IndexFunc(sp.groups, func(g connGroup) bool { return g.name == n.conf.Group })
		if g < 0 {
			g = len(sp.groups)
			sp.groups = append(sp.groups, connGroup{name: n.conf.Group})
		}
		sp.groups[g].nodes = append(sp.groups[g].nodes, n)
	}
	if len(spaces) > 1 && len(spaces[0].nodes) == 0 {
		spaces = spaces[1:]
	}
	return spaces
}

// shown is the index of the space whose page the pager is nearest to.
func (s *connections) shown() int {
	if s.away {
		return max(0, min(s.goal, len(s.spaces)-1))
	}
	if s.pager.MaxX <= 0 {
		return 0
	}
	last := len(s.spaces) - 1
	return min(last, int(s.pager.X/s.pager.MaxX*float32(last)+0.5))
}

// swipe is one sideways move of the fingers on a touchpad over the pager, which follows them until they leave.
type swipe struct {
	// on is whether the fingers are on the touchpad and the pager follows them.
	on bool
	// coasting is whether the fingers have left and what still comes is the system carrying their move on.
	coasting bool
	// last is when the fingers last moved.
	last time.Time
	// from is the space the swipe started at, start where the pager was then, and moved how far the fingers went since.
	from         int
	start, moved float32
}

const (
	// swipeStart is how far the fingers go, in DIPs, for letting go to change the space rather than bring the pager back.
	swipeStart = 20
	// swipeGap is how long fingers that the system does not carry on rest before they are taken to have left.
	swipeGap = 100 * time.Millisecond
)

// slide is how the pager goes to a space once the fingers leave: quickly, with none of the wait of the toolkit's snapping.
var slide = ui.Animation{Spring: ui.SpringOptions{Duration: 250 * time.Millisecond}}

// swiped takes the sideways scrolling of a touchpad over the pager, as HandleInput gives it.
// The pager follows the fingers, and goes to the next space the moment they leave, however short the way they went past swipeStart.
func (s *connections) swiped(ev ui.InputEvent) bool {
	// A wheel's notches go to the next space already, as the pager snaps.
	if ev.Kind != ui.InputScroll || !ev.Precise {
		return false
	}
	sw := &s.swipe
	if ev.Momentum {
		// The fingers left: what the system adds from here would carry the pager past the space next to it.
		if sw.on {
			s.letGo()
			sw.coasting = true
		}
		return sw.coasting
	}
	sw.coasting = false
	if !sw.on {
		// What goes up or down scrolls the page.
		if max(ev.DX, -ev.DX) <= max(ev.DY, -ev.DY) {
			return false
		}
		// From where the pager is going, so that swipes in a row each go one space further.
		from := s.shown()
		if s.pager.Scrolling() {
			from = s.goal
		}
		*sw = swipe{on: true, from: from, start: s.pager.X}
	}
	sw.last = ev.Time
	sw.moved += ev.DX
	// A new state, as one on its way somewhere (ScrollTo) would not stay where it is put.
	s.pager = ui.ScrollState{Handle: s.pager.Handle, X: max(0, min(sw.start+sw.moved, s.pager.MaxX)), MaxX: s.pager.MaxX}
	return true
}

// letGo ends the swipe as the fingers leave: on to the next space the way they went, or back where they went nowhere.
func (s *connections) letGo() {
	sw := &s.swipe
	sw.on = false
	switch {
	case sw.moved >= swipeStart:
		s.show(sw.from + 1)
	case sw.moved <= -swipeStart:
		s.show(sw.from - 1)
	default:
		s.show(sw.from)
	}
}

// show slides the pager to the space at index i, or the nearest there is.
func (s *connections) show(i int) {
	last := len(s.spaces) - 1
	if last < 1 {
		return
	}
	s.goal = max(0, min(i, last))
	// A pager that is away is placed at goal once it is back.
	if !s.away {
		s.pager.ScrollTo(s.pager.MaxX*float32(s.goal)/float32(last), 0, slide)
	}
}

// step stops at the first and the last space.
func (s *connections) step(n int) {
	// From where the pager is going, so that steps in a row each go one space further.
	s.show(s.at() + n)
}

// space is the name of the space that shows, which is "" before the config file is read.
func (s *connections) space() string {
	if len(s.spaces) == 0 {
		return ""
	}
	return s.spaces[s.shown()].name
}

// showSpace slides the pager to the space named name, if there is one and it does not show already.
func (s *connections) showSpace(name string) {
	i := slices.IndexFunc(s.spaces, func(sp space) bool { return sp.name == name })
	if i < 0 || i == s.shown() && !s.pager.Scrolling() {
		return
	}
	s.show(i)
}

// title is what the sidebar calls a space: the connections that name none are simply the connections.
func (sp space) title() string {
	if sp.name == "" {
		return locales.SidebarConnections()
	}
	return sp.name
}

type connNode struct {
	conf config.Connection
	open bool
	// browser is nil while the connection is not opened.
	browser *browser
}

func (s *connections) view(c *ui.Context) {
	t := c.Theme()

	// What the tree and the buttons mark with a fill lets the color of the shell under the panel through.
	// A themed panel paints its theme's background unless told what to paint.
	panel := ui.Themed(c, glass(c)).Fill().Background(ui.Transparent).Bind(&s.box)
	panel.Children(func() {
		// The part of the title bar over the sidebar, which the shell's colors run up into.
		titleStrip(c)
		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2), 0, t.Space(3)).Gap(t.Space(0.5)).AlignItems(ui.Center).Children(func() {
			heading(c, strings.ToUpper(s.spaces[s.shown()].title())).MinWidth(0).Shrink(1)
			ui.Spacer(c)
			iconButton(c, iconSweep, locales.SidebarCloseTabs()).Tooltip(locales.SidebarCloseTabsTip()).Disabled(!s.canSweep()).OnClick(s.onSweep)
			iconButton(c, iconFile, locales.SidebarOpenConfig()).Tooltip(locales.SidebarOpenConfigTip(s.path)).OnClick(s.openConfig)
			iconButton(c, iconReload, locales.SidebarReload()).Tooltip(locales.SidebarReloadTip()).OnClick(s.reloadAsked)
			// Without a file to save to, a new connection would fail on Save.
			if s.dataPath != "" {
				if s.onImport != nil {
					iconButton(c, iconImport, locales.SidebarImport()).Tooltip(locales.SidebarImportTip()).OnClick(s.onImport)
				}
				iconButton(c, iconPlus, locales.SidebarAddConnection()).Tooltip(locales.SidebarAddConnectionTip()).OnClick(func() { s.onAdd(s.space()) })
			}
		})
		// No room above: the heading's own bar already leaves as much as there is between the field and the tree.
		ui.Row(c).FillWidth().Shrink(0).Padding(0, t.Space(2), t.Space(1.5), t.Space(2)).Children(func() {
			field := ui.SearchField(c, &s.search).Bind(&s.searchBox).Label(locales.SidebarSearch()).Grow(1).MinWidth(0).Height(searchHeight).Padding(0, t.Space(2))
			quiet(c, field, s.searchBox.FocusWithin(c))
		})
		query := strings.ToLower(strings.TrimSpace(s.search))
		// A page is as large as the pager, which is known only once laid out: a frame built for another size asks for one more.
		// A pager back from a hidden sidebar has no size in its first frame, and its pages keep the one they had: without a size they would leave it nowhere to scroll to, and it would come back on the first space.
		back := s.paged && s.pager.Bounds(c) == (ui.Rect{})
		if b := s.pager.Bounds(c); !back && (b.W != s.page.W || b.H != s.page.H || !s.paged) {
			s.page, s.paged = b, true
			c.Invalidate()
		}
		// Laid out again, the pager knows how far it goes, which a reload while it was away may have changed.
		if s.away && !s.hidden && !back {
			s.away = false
			s.pager = ui.ScrollState{Handle: s.pager.Handle, MaxX: s.pager.MaxX}
			if last := len(s.spaces) - 1; last > 0 {
				s.pager.X = s.pager.MaxX * float32(min(s.goal, last)) / float32(last)
			}
			c.Invalidate()
		}
		// Fingers that leave slowly are carried on by nothing, so that only their rest tells that they left.
		if s.swipe.on {
			if rest := c.Now().Sub(s.swipe.last); rest >= swipeGap {
				s.letGo()
			} else {
				c.After(swipeGap - rest)
			}
		}
		// The snapping is for a wheel's notches, and for the pager to rest on a page whatever moves it: a touchpad goes through swiped.
		ui.ScrollHorizontal(c).Grow(1).FillWidth().ScrollSnap(ui.SnapMandatory).Scrollbars(false).TrackScroll(&s.pager).HandleInput(s.swiped).Children(func() {
			for _, sp := range s.spaces {
				// A space keeps how far down its page is scrolled while others come and go.
				c.Key(sp.name)
				// A search looks in the space that shows: each page holds what it finds among its own connections.
				s.tree(c, sp, query).TrackScroll(s.scroll(sp.name)).Size(s.page.W, s.page.H).Shrink(0).SnapAlign(ui.Start)
			}
		})
		s.dots(c)
		// A third, so that the tree stays in view however many tasks run.
		s.footer(c, s.box.Bounds(c).H/3)
		if s.fileErr != nil {
			ui.Divider(c)
			ui.Text(c, locales.SidebarConfigOpenFailed(s.fileErr.Error())).TextColor(t.Danger).FontSize(11).Padding(t.Space(2))
		}
	})
}

func (s *connections) toggle() {
	if !s.hidden && !s.away {
		s.goal = s.at()
		s.away = true
	}
	s.hidden, s.seeking = !s.hidden, false
}

// at is the space the pager shows, or is on its way to.
func (s *connections) at() int {
	if s.pager.Scrolling() {
		return s.goal
	}
	return s.shown()
}

// A sidebar on its way in has no field yet, which the handle waits for.
func (s *connections) focusSearch() {
	s.seeking, s.arrived, s.hidden = true, time.Time{}, false
	s.searchBox.Focus()
}

// arrive is called as the window is built with the sidebar all in it.
// The window is built anew around a sidebar that arrived, and the editor of a query takes the keyboard in the frame it first shows, whatever else asked for it in that frame.
// So the search field that brought the sidebar back asks for the keyboard again in a frame after that one.
func (s *connections) arrive(c *ui.Context) {
	if !s.seeking {
		return
	}
	switch now := c.Now(); {
	case s.arrived.IsZero():
		s.arrived = now
	case now.After(s.arrived):
		s.seeking = false
		s.searchBox.Focus()
		return
	}
	c.After(time.Millisecond)
}

func (s *connections) scroll(space string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	if s.scrolls[space] == nil {
		s.scrolls[space] = &ui.ScrollState{}
	}
	return s.scrolls[space]
}

// tree builds the connections of sp that query finds, as wide as the sidebar and scrolling by itself.
func (s *connections) tree(c *ui.Context, sp space, query string) ui.Element {
	t := c.Theme()
	return ui.Scroll(c).FillWidth().Padding(0, t.Space(2), t.Space(1), t.Space(2)).Children(func() {
		found := false
		for _, n := range sp.nodes {
			found = found || s.found(n, query)
		}
		if s.mineErr != nil {
			ui.Text(c, locales.SidebarConnectionsReadFailed(s.mineErr.Error())).TextColor(t.Danger).Padding(t.Space(2)).Selectable()
		}
		switch {
		case s.loadErr != nil:
			ui.Text(c, locales.SidebarConfigReadFailed(s.loadErr.Error())).TextColor(t.Danger).Padding(t.Space(2)).Selectable()
		case len(s.nodes) == 0:
			ui.Text(c, locales.SidebarNoConnections()).TextColor(t.TextMuted).Padding(t.Space(2))
		case !found:
			ui.Text(c, locales.SidebarNothingMatches()).TextColor(t.TextMuted).Padding(t.Space(2))
		}
		ui.Tree(c, func() {
			for _, n := range sp.loose {
				if s.found(n, query) {
					s.connItem(c, n, query)
				}
			}
			for _, g := range sp.groups {
				s.groupItem(c, sp.name, g, query)
			}
		})
	})
}

// A folded group builds none of its connections, and so opens none.
func (s *connections) groupItem(c *ui.Context, space string, g connGroup, query string) {
	searching := query != ""
	if searching && !slices.ContainsFunc(g.nodes, func(n *connNode) bool { return s.found(n, query) }) {
		return
	}
	fold := config.Fold{Space: space, Group: g.name}
	// What a search finds in a folded group shows under it, and the group is folded again once the search is over.
	open := searching || !s.folded[fold]
	row := ui.TreeItem(c, "", &open, func() {
		for _, n := range g.nodes {
			if s.found(n, query) {
				s.connItem(c, n, query)
			}
		}
	}).Label(g.name)
	chosenLook(c, row, false)
	row.Children(func() {
		treeIcon(c, iconFolder, c.Theme().TextMuted)
		ui.Text(c, g.name).SingleLine()
	})
	if searching {
		return
	}
	// A click on the name folds the group too: the tree itself sets open for a click on the arrow alone.
	if row.Clicked() {
		open = !open
	}
	if open == s.folded[fold] {
		if s.folded == nil {
			s.folded = map[config.Fold]bool{}
		}
		s.folded[fold] = !open
	}
}

// folds are the groups to keep folded, in an order that is the same from one run to the next, so that their file changes only when they do.
func (s *connections) folds() []config.Fold {
	var out []config.Fold
	for fold, folded := range s.folded {
		// A group that no connection names any more is forgotten, but not while a file that failed to read may still name it.
		gone := s.loadErr == nil && s.mineErr == nil && !slices.ContainsFunc(s.nodes, func(n *connNode) bool {
			return n.conf.Space == fold.Space && n.conf.Group == fold.Group
		})
		if folded && !gone {
			out = append(out, fold)
		}
	}
	slices.SortFunc(out, func(a, b config.Fold) int {
		return cmp.Or(strings.Compare(a.Space, b.Space), strings.Compare(a.Group, b.Group))
	})
	return out
}

func (s *connections) groupsIn(space string) []string {
	names := []string{}
	for _, sp := range s.spaces {
		if sp.name == space {
			for _, g := range sp.groups {
				names = append(names, g.name)
			}
		}
	}
	return names
}

// dots builds one dot for each space, to see which one shows and to go to another without a swipe.
func (s *connections) dots(c *ui.Context) {
	if len(s.spaces) < 2 {
		return
	}
	t := c.Theme()
	shown := s.shown()
	ui.Row(c).FillWidth().Shrink(0).Center().Padding(t.Space(1), t.Space(2)).Children(func() {
		for i, sp := range s.spaces {
			// A shade of the text, which shows on whatever color the space gives the sidebar, as the border's would not.
			color := t.Text.Alpha(0.25)
			if i == shown {
				color = t.Text
			}
			c.Key(sp.name)
			// The room around the dot is pressed with it, as the dot alone is hard to hit.
			ui.Column(c).Padding(t.Space(1)).Label(sp.title()).Tooltip(sp.title()).OnClick(func() {
				s.show(i)
			}).Children(func() {
				colorDot(c, color)
			})
		}
	})
}

// found reports whether the search finds n: by its own name, or by a schema or table it has read.
func (s *connections) found(n *connNode, query string) bool {
	return hasText(n.conf.Name, query) || n.browser != nil && n.browser.found(query)
}

// hasText reports whether name holds query, which is in lower case. An empty query is held by every name.
func hasText(name, query string) bool {
	return strings.Contains(strings.ToLower(name), query)
}

// connItem builds the item of n. A query that is not "" narrows the tree down to what holds it.
func (s *connections) connItem(c *ui.Context, n *connNode, query string) {
	name := n.conf.Name
	// A connection found by its own name shows everything it holds.
	if hasText(name, query) {
		query = ""
	}
	// Opening the item connects, and closing one that failed lets the next opening try again.
	if n.open && n.browser == nil {
		s.connect(n)
	}
	if !n.open && n.browser != nil && n.browser.err != nil {
		n.browser.close()
		n.browser = nil
	}

	chosen := s.selected == name && s.selectedTable == ""
	// What the search found inside shows without changing whether the item is open once the search is over.
	open, searching := &n.open, query != ""
	if searching {
		open = new(true)
	}
	// The row has no label of the tree's own: the logo goes before the name, where a label would come first.
	item := ui.TreeItem(c, "", open, func() {
		if n.browser != nil {
			n.browser.items(c, &s.selectedTable, name, query, s.actions(n, ""))
		}
	}).Label(name).Tooltip(n.conf.Kind + " · " + address(n.conf) + readOnlyNote(n.conf))
	chosenLook(c, item, chosen)
	t := c.Theme()
	dot, state := t.Border, locales.SidebarNotConnected()
	switch {
	case n.connected():
		dot, state = t.Success, locales.SidebarConnected()
	case n.browser != nil && n.browser.err != nil:
		dot, state = t.Danger, locales.SidebarConnectFailed()
	case n.browser != nil:
		dot, state = t.Warning, locales.SidebarConnecting()
	}
	item.Children(func() {
		logo(c, n.conf.Kind)
		ui.Column(c).Width(t.Space(1))
		ui.Text(c, name).SingleLine()
		ui.Column(c).Width(t.Space(1.5))
		// The address gives way long before the name does when the sidebar is narrow.
		ui.Text(c, s.hostPort(n.conf)).SingleLine().FontSize(smallText).TextColor(t.TextMuted).MinWidth(0).Shrink(100)
		if n.conf.Color != "" {
			ui.Column(c).Width(t.Space(1))
			colorDot(c, ui.Hex(n.conf.Color))
		}
		ui.Spacer(c)
		ui.Column(c).Width(8).Height(8).Radius(4).Shrink(0).Background(dot).Label(name + ": " + state)
	})

	var disconnect, refresh bool
	item.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.SidebarNewQuery()).Chosen() {
			s.selected, s.selectedTable = name, ""
			s.onQuery(name, "")
		}
		if m.Item(locales.SidebarRunFile()).Disabled(n.conf.ReadOnly || tools.Clients[n.conf.Kind] == nil).Chosen() {
			s.onRunFile(name, "")
		}
		// Whether a database lists its sessions or its lock waits is known of a session of it, so the items are of a connection that is open.
		if n.browser != nil && n.browser.activity && m.Item(locales.SidebarActivity()).Chosen() {
			s.onActivity(name)
		}
		if n.browser != nil && n.browser.locks && m.Item(locales.SidebarLocks()).Chosen() {
			s.onLocks(name)
		}
		m.Separator()
		if m.Item(locales.SidebarRefresh()).Disabled(n.browser == nil).Chosen() {
			refresh = true
		}
		if m.Item(locales.SidebarDisconnect()).Disabled(n.browser == nil).Chosen() {
			disconnect = true
		}
		m.Separator()
		// The app writes connections.toml alone: config.toml is the user's, comments and all.
		mine := s.mine[name]
		edit := m.Item(locales.SidebarEditConnection()).Disabled(!mine)
		// Without a file to save to, the copy would fail on Save.
		duplicate := s.dataPath != "" && m.Item(locales.SidebarDuplicateConnection()).Chosen()
		remove := m.Item(locales.SidebarDeleteConnection()).Disabled(!mine)
		if !mine {
			edit.Tooltip(locales.SidebarEditInConfig(s.path))
			remove.Tooltip(locales.SidebarEditInConfig(s.path))
		}
		if edit.Chosen() {
			s.onEdit(name)
		}
		if duplicate {
			s.onDuplicate(name)
		}
		if remove.Chosen() {
			s.onDelete(name)
		}
	})
	switch {
	case disconnect:
		s.disconnect(n)
	case refresh:
		n.browser.load()
		s.onRefresh(name)
	case item.Clicked():
		// A click on the name chooses the connection and opens it, not only its arrow.
		s.selected, s.selectedTable = name, ""
		if !searching {
			n.open = !n.open
		}
	}
}

// actions is what the items of a database do in the tree of n: the connection's own for "", or another of its server.
func (s *connections) actions(n *connNode, database string) treeActions {
	name := n.conf.Name
	actions := treeActions{
		openTable: func(schema, table string) {
			s.selected = name
			s.onTable(name, database, schema, table)
		},
		openRole: func(r driver.Role, read func(done func(grants string, err error))) {
			s.selected = name
			s.onRole(name, r, read)
		},
		openRoutine: func(schema string, r driver.Routine, read func(done func(ddl string, err error))) {
			s.selected = name
			s.onRoutine(name, database, schema, r, read)
		},
		openSequence: func(schema, sequence string, read func(done func(ddl string, err error))) {
			s.selected = name
			s.onSequence(name, database, schema, sequence, read)
		},
		openTrigger: func(schema string, t driver.Trigger, read func(done func(ddl string, err error))) {
			s.selected = name
			s.onTrigger(name, database, schema, t, read)
		},
		dump:     s.dumpIn(n, database),
		diagram:  func(schema string) { s.onDiagram(name, database, schema) },
		readOnly: n.conf.ReadOnly,
	}
	if database != "" {
		return actions
	}
	actions.runFile = s.runFileIn(n)
	actions.within = func(database string) treeActions { return s.actions(n, database) }
	actions.newQuery = func(database string) {
		s.selected, s.selectedTable = name, ""
		s.onQuery(name, database)
	}
	// The client is another program, which the read-only setting of the app's own sessions does not hold back.
	if tools.Clients[n.conf.Kind] != nil && !n.conf.ReadOnly {
		actions.runFileOn = func(database string) { s.onRunFile(name, database) }
	}
	actions.reread = func() { s.onRefresh(name) }
	return actions
}

// dumpIn returns what dumps a schema or a table of a database of n, or nil where no program does.
func (s *connections) dumpIn(n *connNode, database string) func(schema, table string) {
	if tools.Dumpers[n.conf.Kind] == nil {
		return nil
	}
	return func(schema, table string) { s.onDump(n.conf.Name, database, schema, table) }
}

// runFileIn returns what runs a SQL file in a schema of n, or nil where a file cannot be aimed at one.
func (s *connections) runFileIn(n *connNode) func(schema string) {
	// The client is another program, which the read-only setting of the app's own sessions does not hold back.
	if client := tools.Clients[n.conf.Kind]; client == nil || !client.PerSchema || n.conf.ReadOnly {
		return nil
	}
	return func(schema string) { s.onRunFile(n.conf.Name, schema) }
}

// refresh reads again what the tree shows of the connection named conn, in each of its databases that is open.
func (s *connections) refresh(conn string) {
	for _, n := range s.nodes {
		if n.conf.Name == conn && n.browser != nil {
			n.browser.load()
			for _, d := range n.browser.others {
				if d.browser != nil {
					d.browser.load()
				}
			}
		}
	}
}

// connected reports whether the connection has been opened and answered.
func (n *connNode) connected() bool { return n.browser != nil && n.browser.loaded }

func (s *connections) connect(n *connNode) {
	n.browser = s.browse(n.conf.Name, "")
	n.browser.load()
}

// browse returns what reads a database of the connection named name for the tree: the connection's own for "", or another of its server.
// It connects to nothing until it is told to load.
func (s *connections) browse(name, database string) *browser {
	ctx, stop := context.WithCancel(context.Background())
	b := &browser{
		open:   func(ctx context.Context) (driver.Conn, error) { return s.dial(ctx, name, database) },
		update: s.update,
		ctx:    ctx,
		stop:   stop,
		nested: database != "",
	}
	if !b.nested {
		b.other = func(database string) *browser { return s.browse(name, database) }
	}
	return b
}

// opened reports whether the user has the connection named name open in the sidebar, whether or not it answered.
func (s *connections) opened(name string) bool {
	return slices.ContainsFunc(s.nodes, func(n *connNode) bool { return n.conf.Name == name && n.browser != nil })
}

func (s *connections) disconnect(n *connNode) {
	if n.browser != nil {
		n.browser.close()
		n.browser = nil
	}
	n.open = false
	s.onDisconnect(n.conf.Name)
	s.closeTunnel(n.conf.Name)
}

// reload reads the config file again, on the thread of the caller.
// It is for the start of the app, before there is a frame to keep waiting.
func (s *connections) reload() { s.apply(s.read()) }

// reloadAsked reads the config file again for the user, off the UI thread.
func (s *connections) reloadAsked() {
	go func() {
		file, mine, mineErr, err := s.read()
		s.update(func() { s.apply(file, mine, mineErr, err) })
	}()
}

// read returns what the config file holds, and the connections made in the app with why they could not be read.
// It touches nothing but the files, so it can run off the UI thread.
func (s *connections) read() (file config.File, mine []config.Connection, mineErr, err error) {
	if s.dataPath != "" {
		mine, mineErr = config.LoadConnections(s.dataPath)
	}
	// A first run leaves an example to start from.
	if err := config.Create(s.path); err != nil {
		return config.File{}, mine, mineErr, err
	}
	file, err = config.Load(s.path)
	return file, mine, mineErr, err
}

// apply shows what read returned. Connections the files changed or removed are disconnected.
func (s *connections) apply(file config.File, mine []config.Connection, mineErr, err error) {
	s.mu.Lock()
	s.mineErr = mineErr
	if mineErr == nil {
		// Kept whatever else fails, as what the connections made in the app are saved from.
		// Without a keychain the file is where the secrets stay, so they are kept to be saved again.
		s.mineList = slices.Clone(mine)
		if s.secrets != nil {
			for i := range s.mineList {
				for _, field := range secretsOf(&s.mineList[i]) {
					*field = ""
				}
			}
		}
	}
	s.mu.Unlock()
	// A file that cannot be read again keeps the connections it last gave, as config.toml does, so that their tabs stay open.
	if mineErr != nil {
		mine = nil
		for _, n := range s.nodes {
			if s.mine[n.conf.Name] {
				mine = append(mine, n.conf)
			}
		}
	}

	s.loadErr = err
	if err != nil {
		// The connections already open stay as they are until the file reads again.
		return
	}

	// A language the app does not speak is a mistake of the file as any other, rather than English without a word.
	lang, err := language(file.Language)
	if err != nil {
		s.loadErr = err
		return
	}
	keys, err := newKeymap(file.Keys)
	if err != nil {
		s.loadErr = err
		return
	}
	s.keys = keys
	if s.onLanguage != nil && (lang != s.language || !s.languageSet) {
		s.language, s.languageSet = lang, true
		s.onLanguage(lang)
	}
	if s.onTheme != nil && (file.Theme != s.theme || !s.themeSet) {
		s.theme, s.themeSet = file.Theme, true
		s.onTheme(file.Theme)
	}
	s.font = editorFont(file.Editor)
	s.limits = file.Results
	s.notifyAfter = notifyAfter
	if file.NotifyAfter > 0 || file.NoNotify {
		s.notifyAfter = time.Duration(file.NotifyAfter) * time.Second
	}

	names := map[string]bool{}
	for _, conf := range mine {
		names[conf.Name] = true
		if slices.ContainsFunc(file.Connections, func(c config.Connection) bool { return c.Name == conf.Name }) {
			s.loadErr = fmt.Errorf("connection %q is in both config.toml and connections.toml: rename one of them", conf.Name)
			return
		}
	}
	list := slices.Concat(file.Connections, mine)
	for _, conf := range list {
		drv := s.drivers[conf.Kind]
		if _, reads := drv.(driver.PasswordFiler); conf.PasswordFile != "" && drv != nil && !reads {
			s.loadErr = fmt.Errorf("connection %q sets password_file, which a connection of kind %q does not read: remove it", conf.Name, conf.Kind)
			return
		}
	}

	old := map[string]*connNode{}
	for _, n := range s.nodes {
		old[n.conf.Name] = n
	}
	confs := map[string]config.Connection{}
	nodes := make([]*connNode, len(list))
	for i, conf := range list {
		confs[conf.Name] = conf
		n := old[conf.Name]
		if n != nil && reflect.DeepEqual(n.conf, conf) {
			delete(old, conf.Name)
		} else {
			n = &connNode{conf: conf}
		}
		nodes[i] = n
	}
	s.mu.Lock()
	s.confs, s.tools, s.mine = confs, file.Tools, names
	s.mu.Unlock()
	s.nodes, s.spaces = nodes, spacesOf(nodes)
	for i, sp := range s.spaces {
		for _, color := range file.Spaces[sp.name].Colors {
			s.spaces[i].colors = append(s.spaces[i].colors, ui.Hex(color))
		}
	}
	for _, n := range old {
		if n.browser != nil {
			n.browser.close()
		}
		s.onDisconnect(n.conf.Name)
		s.closeTunnel(n.conf.Name)
	}
	if _, ok := confs[s.selected]; !ok {
		s.selected, s.selectedTable = "", ""
	}
}

// language returns the language of the catalogs for the one the config file names, as "ja" for "ja-JP", and "" for none named.
func language(tag string) (string, error) {
	if tag == "" {
		return "", nil
	}
	spoken := locales.Catalog.Languages()
	// A tag that names no language at all matches nothing either.
	if match := i18n.Match([]string{i18n.Normalize(tag)}, spoken); match != "" {
		return match, nil
	}
	return "", fmt.Errorf("unknown language %q: write one of %s, or leave it out to follow the language of the system", tag, strings.Join(spoken, ", "))
}

func (s *connections) openConfig() {
	s.fileErr = s.openFile(s.path)
}

// conf returns the connection named name as the config file last had it. It is safe from any goroutine.
func (s *connections) conf(name string) (config.Connection, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	conf, ok := s.confs[name]
	return conf, ok
}

// dial opens a session on a database of the connection named name: the connection's own for "", or another of its server.
// It runs off the UI thread.
func (s *connections) dial(ctx context.Context, name, database string) (driver.Conn, error) {
	conf, ok := s.conf(name)
	if !ok {
		return nil, fmt.Errorf("connection %q is no longer in the config file", name)
	}
	conf, err := s.reveal(ctx, conf)
	if err != nil {
		return nil, err
	}
	drv := s.drivers[conf.Kind]
	if drv == nil {
		return nil, fmt.Errorf("unknown kind %q of connection %q", conf.Kind, conf.Name)
	}
	database = cmp.Or(database, conf.Database)
	filed, from, err := s.filePassword(conf, database)
	if err != nil {
		return nil, err
	}
	// The tunnel is asked for with the connection as it is, whatever the database of the session and the password its file keeps for that one.
	// One asked for with either changed would be opened again, and cut every session that goes through it.
	host, port, err := s.endpoint(ctx, conf)
	if err != nil {
		return nil, err
	}
	cfg := driverConfig(filed, host, port)
	cfg.Database = database
	session, err := drv.Open(ctx, cfg)
	return session, fromFile(err, from)
}

// filePassword returns conf with the password that the file of its kind keeps for it, and the path of that file, or conf as it is and "" when it has a password or the file has none.
// conf has its secrets revealed, and database is the one the session opens.
// The file is asked by the host and the port of conf, before a tunnel moves them. It runs off the UI thread.
func (s *connections) filePassword(conf config.Connection, database string) (config.Connection, string, error) {
	filer, ok := s.drivers[conf.Kind].(driver.PasswordFiler)
	if !ok || conf.Password != "" {
		return conf, "", nil
	}
	password, from, err := filer.FilePassword(driver.Config{
		Host: conf.Host, Port: conf.Port, User: conf.User, Database: database, Options: conf.Options,
	}, conf.PasswordFile)
	if err != nil {
		return config.Connection{}, "", err
	}
	conf.Password = password
	return conf, from, nil
}

// fromFile adds to what the database said as a session opened that the password came from the file at path, which is where to correct it.
// path is "" for a password of no file. The app cannot tell a refused password from the database's other errors, so each of them gets it.
func fromFile(err error, path string) error {
	de, ok := errors.AsType[*driver.Error](err)
	if !ok || path == "" {
		return err
	}
	said := *de
	said.Detail = strings.TrimPrefix(said.Detail+" · the password is from "+path, " · ")
	return &said
}

// driverConfig is what a driver opens conf with, which has its secrets revealed, at host and port: the database's own, or its tunnel's.
func driverConfig(conf config.Connection, host string, port int) driver.Config {
	return driver.Config{
		Host:       host,
		Port:       port,
		User:       conf.User,
		Password:   conf.Password,
		Database:   conf.Database,
		Path:       conf.Path,
		ReadOnly:   conf.ReadOnly,
		Options:    conf.Options,
		ServerName: tlsName(conf),
	}
}

// reveal returns conf with the secrets the keychain keeps for it, when it is a connection made in the app and there is a keychain.
// It runs off the UI thread, as the keychain may wait on the user.
func (s *connections) reveal(ctx context.Context, conf config.Connection) (config.Connection, error) {
	s.mu.RLock()
	store, mine := s.secrets, s.mine[conf.Name]
	s.mu.RUnlock()
	if store == nil || !mine {
		return conf, nil
	}
	for key, field := range secretsOf(&conf) {
		value, err := store.Get(ctx, conf.Name, key)
		if err != nil {
			return config.Connection{}, err
		}
		*field = value
	}
	return conf, nil
}

// secretsOf points at the fields of conf that a keychain keeps, by their keys of tools.SecretKeys.
func secretsOf(conf *config.Connection) map[string]*string {
	return map[string]*string{"password": &conf.Password, "ssh-passphrase": &conf.SSH.Passphrase, "ssh-password": &conf.SSH.Password}
}

// reach reveals the secrets of conf into o, which names its database, with where that is reached through its tunnel, if it has one.
// It runs off the UI thread, for the programs of the jobs.
func (s *connections) reach(ctx context.Context, conf config.Connection, o *tools.Target) error {
	conf, err := s.reveal(ctx, conf)
	if err != nil {
		return err
	}
	filed, _, err := s.filePassword(conf, o.Database)
	if err != nil {
		return err
	}
	o.Password = filed.Password
	// With the connection as it is, as dial asks for the tunnel.
	o.Host, o.Port, err = s.endpoint(ctx, conf)
	return err
}

// target is the database of conf as a dump or a SQL file reaches it, before its tunnel moves the host and the port.
func target(conf config.Connection, database string) tools.Target {
	return tools.Target{
		Host: conf.Host, Port: conf.Port, User: conf.User, Password: conf.Password, Database: database, Path: conf.Path,
		Options: conf.Options, ServerName: tlsName(conf),
	}
}

// tlsName is the host the certificate of conf's server is checked against when it is reached through a tunnel, or "".
func tlsName(conf config.Connection) string {
	if conf.SSH.Host == "" {
		return ""
	}
	return conf.Host
}

// tunnel is the SSH tunnel of one connection, shared by all its sessions.
type tunnel struct {
	// mu is held while the tunnel opens, so that sessions starting together wait for one ssh rather than start several.
	mu sync.Mutex
	// conf is what the tunnel was opened for: a change in the config file needs a new one.
	conf config.Connection
	open passage
	// port is the port on 127.0.0.1 that leads to the database while open is set.
	port int
}

// passage is an SSH tunnel that is open, as a *tools.Tunnel is.
type passage interface {
	Alive() bool
	Close()
}

// endpoint returns where to connect to reach the database of conf: the database itself, or the local end of its SSH tunnel, opened if needed.
// conf has its secrets revealed. It runs off the UI thread.
func (s *connections) endpoint(ctx context.Context, conf config.Connection) (host string, port int, err error) {
	if conf.SSH.Host == "" {
		return conf.Host, conf.Port, nil
	}
	s.mu.Lock()
	if s.tunnels == nil {
		s.tunnels = map[string]*tunnel{}
	}
	t := s.tunnels[conf.Name]
	if t == nil {
		t = &tunnel{}
		s.tunnels[conf.Name] = t
	}
	s.mu.Unlock()

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open != nil && (!t.open.Alive() || !reflect.DeepEqual(t.conf, conf)) {
		t.open.Close()
		t.open = nil
	}
	if t.open == nil {
		opened, port, err := s.tunnelTo(ctx, conf)
		if err != nil {
			return "", 0, err
		}
		t.open, t.port, t.conf = opened, port, conf
	}
	return "127.0.0.1", t.port, nil
}

func (s *connections) tunnelTo(ctx context.Context, conf config.Connection) (passage, int, error) {
	if s.tunnel != nil {
		return s.tunnel(ctx, conf)
	}
	opened, err := s.openTunnel(ctx, conf)
	if err != nil {
		return nil, 0, err
	}
	return opened, opened.Port, nil
}

// openTunnel starts an SSH tunnel of its own to the database of conf, which has its secrets revealed, where endpoint shares one.
// It runs off the UI thread.
func (s *connections) openTunnel(ctx context.Context, conf config.Connection) (*tools.Tunnel, error) {
	s.mu.RLock()
	program := s.tools["ssh"]
	s.mu.RUnlock()
	ssh, err := tools.Find("ssh", program)
	if err != nil {
		return nil, err
	}
	remote := conf.Port
	if remote == 0 {
		remote = s.drivers[conf.Kind].DefaultPort()
	}
	server := tools.Server{
		Destination: conf.SSH.Destination(),
		Port:        conf.SSH.Port,
		Key:         conf.SSH.Key,
		Passphrase:  conf.SSH.Passphrase,
		Password:    conf.SSH.Password,
		Askpass:     s.askpass,
	}
	opened, err := tools.OpenTunnel(ctx, ssh, server, conf.Host, remote)
	if err != nil {
		return nil, fmt.Errorf("SSH tunnel through %s: %w", conf.SSH.Destination(), err)
	}
	return opened, nil
}

// Sessions through the tunnel are cut.
func (s *connections) closeTunnel(name string) {
	s.mu.Lock()
	t := s.tunnels[name]
	delete(s.tunnels, name)
	s.mu.Unlock()
	if t == nil {
		return
	}
	// The tunnel may be opening, which is waited for off the UI thread.
	go func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.open != nil {
			t.open.Close()
			t.open = nil
		}
	}()
}

// Close ends every SSH tunnel, and waits for them, as the app quits: an ssh left running would outlive it.
func (s *connections) Close() {
	s.mu.Lock()
	tunnels := s.tunnels
	s.tunnels = nil
	s.mu.Unlock()
	for _, t := range tunnels {
		t.mu.Lock()
		if t.open != nil {
			t.open.Close()
			t.open = nil
		}
		t.mu.Unlock()
	}
}

// address describes where conn points, as user@host:port/database, with the SSH server it goes through.
// hostPort is where the database of conn listens, with the port its kind uses when conn names none.
func (s *connections) hostPort(conn config.Connection) string {
	// The folders of a file would push its name out of a narrow sidebar.
	if conn.Path != "" {
		return filepath.Base(conn.Path)
	}
	port := conn.Port
	if drv := s.drivers[conn.Kind]; port == 0 && drv != nil {
		port = drv.DefaultPort()
	}
	if port == 0 {
		return conn.Host
	}
	return net.JoinHostPort(conn.Host, strconv.Itoa(port))
}

func address(conn config.Connection) string {
	if conn.Path != "" {
		return conn.Path
	}
	s := conn.Host
	if conn.User != "" {
		s = conn.User + "@" + s
	}
	if conn.Port != 0 {
		s += ":" + strconv.Itoa(conn.Port)
	}
	if conn.Database != "" {
		s += "/" + conn.Database
	}
	if conn.SSH.Host != "" {
		s += " via " + conn.SSH.Destination()
	}
	return s
}

func colorDot(c *ui.Context, color ui.Color) {
	ui.Column(c).Width(7).Height(7).Radius(4).Shrink(0).Background(color)
}

func readOnlyNote(conn config.Connection) string {
	if conn.ReadOnly {
		return " · " + locales.SidebarReadOnly()
	}
	return ""
}

// chosenLook marks the item of the tree that is chosen with a quiet fill, where the theme's own would fill it with the accent.
func chosenLook(c *ui.Context, item ui.Element, chosen bool) {
	// Rounded as the search field above the tree is, whose sides the tree keeps to.
	item.Radius(itemRadius)
	if chosen {
		item.Background(c.Theme().SurfacePressed)
	}
}

// The system's monospaced font follows the one the table names, for what that one lacks, or when the system does not have it.
func editorFont(e config.Editor) ui.Font {
	font := ui.Font{Size: float32(e.Size)}
	if e.Font != "" {
		font.Family = e.Font + ", " + monospace
	}
	return font
}
