// Package app holds the screens of the app.
package app

import (
	"cmp"
	"context"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// App is the main window: the tree of connections beside the tabs of queries.
type App struct {
	drivers map[string]driver.Driver
	update  func(fn func())
	// saveFile asks where to save a file, for the panes to export to.
	saveFile func(name string) (string, error)

	connections  *connections
	dumper       *dumper
	editor       *connEditor
	fileRunner   *fileRunner
	jobs         *jobs
	sidebarWidth float32

	// histories holds the queries run by hand since the app started, by connection.
	histories map[string]*history
	// catalogs holds the tables known for completion, by connection.
	catalogs map[string]*catalog

	// tabs are those of every space. A tab belongs to the space of its connection, and the bars show those of the space in view.
	// active is the place among them of the tab in front: the one the area with the focus shows.
	tabs   []*tab
	active int
	// bar is the tabs of the space in view, in every area, as arrange last found them.
	bar []*tab
	// layouts holds how the tabs of each space are laid out, by its name, once the space has been in view.
	layouts map[string]*area
	// areas counts the areas of tabs made, to tell them apart.
	areas int
	// focus is the id of the area that shows the tab in front. What opens a tab opens it there, and the shortcuts of a query run its query.
	focus int
	// refocus is set when the focus went to another area by other means than a press in it, as by a tab let go there.
	// The tab that area shows then takes the keyboard, which would stay in the area that had it and type there.
	refocus bool
	// front is the id of the tab last in front in each space, to come back to.
	front map[string]int
	// ids counts the tabs opened, and queries those opened as blank queries, to tell them apart.
	ids     int
	queries int
	// tabsPath is the file the tabs are kept in from one run to the next, and "" keeps none.
	tabsPath string
	// unread holds the tabs of the last run that this one could not open because its connections could not be read, to keep for the next.
	unread []config.Tab
}

// tab is one query pane, with a database session of its own on one connection.
type tab struct {
	id   int
	conn string
	// table is the key of the table the tab was opened for, or "" for a blank query.
	table string
	title string
	pane  *QueryPane
	// area is the id of the area that holds the tab, and 0 until arrange gives it one.
	area int
	// structure and relations are nil for a blank query.
	structure *structure
	relations *relations
	// diagram is set for the tab of a schema's diagram, which shows nothing else.
	diagram *erDiagram
	// view is 0 for the rows, 1 for the structure and 2 for the relations.
	view int
	// asleep is set for a tab kept from the last run that reads from its database to show anything, until the user connects it.
	// Showing it would otherwise connect to a database the user did not open.
	asleep bool
}

// Options is what the app needs from the system around it.
type Options struct {
	// Drivers maps a connection's kind to its driver.
	Drivers    map[string]driver.Driver
	ConfigPath string
	// DataPath is the file of the connections made in the app, and "" reads none.
	DataPath string
	// TabsPath is the file the tabs are kept in from one run to the next, and "" keeps none.
	TabsPath string
	// Secrets keeps the secrets of the connections made in the app, and nil keeps them in the file of DataPath.
	Secrets Secrets
	// Update runs a function on the UI thread and redraws, as Window.Update does.
	Update   func(fn func())
	OpenFile func(path string) error
	// SaveFile asks where to save a file named name, and returns "" when the user cancels.
	SaveFile func(name string) (string, error)
	// ChooseFile asks for a file to open, and returns "" when the user cancels.
	ChooseFile func() (string, error)
	// SetLanguage, if not nil, makes the app show the language tag, one of its catalogs', or the system's for "", as App.SetLocale does.
	SetLanguage func(tag string)
	// SetTheme, if not nil, makes the app light for "light", dark for "dark", and as the system is for "".
	SetTheme func(theme string)
	// Askpass is the path of a program that calls tools.Askpass, for ssh to get passphrases from: the app's own executable.
	Askpass string
}

// Secrets is a credential store of the system, as tools.Store is.
// Its methods wait on the system, so they are called off the UI thread.
type Secrets interface {
	// Get gives "" and no error when the store holds nothing for conn and key.
	Get(ctx context.Context, conn, key string) (string, error)
	Set(ctx context.Context, conn, key, value string) error
	Delete(ctx context.Context, conn string) error
}

func New(o Options) *App {
	a := &App{drivers: o.Drivers, update: o.Update, saveFile: o.SaveFile, sidebarWidth: 260, tabsPath: o.TabsPath}
	a.connections = &connections{
		path:         o.ConfigPath,
		drivers:      o.Drivers,
		update:       o.Update,
		openFile:     o.OpenFile,
		askpass:      o.Askpass,
		dataPath:     o.DataPath,
		secrets:      o.Secrets,
		onQuery:      a.newQuery,
		onTable:      a.openTable,
		onDisconnect: a.disconnected,
		onLanguage:   o.SetLanguage,
		onTheme:      o.SetTheme,
		// A config file that cannot be read leaves no spaces, and the sidebar still has a page to say so on.
		spaces: spacesOf(nil),
	}
	a.jobs = &jobs{update: o.Update}
	a.editor = &connEditor{connections: a.connections, update: o.Update, jobs: a.jobs, chooseFile: o.ChooseFile}
	a.connections.onAdd, a.connections.onEdit, a.connections.onDelete = a.editor.add, a.editor.edit, a.editor.remove
	a.dumper = &dumper{connections: a.connections, update: o.Update, jobs: a.jobs, saveFile: o.SaveFile, run: (*tools.Dumper).Run}
	a.fileRunner = &fileRunner{connections: a.connections, jobs: a.jobs, chooseFile: o.ChooseFile}
	a.connections.onDump = a.dumper.ask
	a.connections.onDiagram = a.openDiagram
	a.connections.onRoutine = a.openRoutine
	a.connections.onRole = a.openRole
	a.connections.onRefresh = func(conn string) { delete(a.catalogs, conn) }
	a.connections.onRunFile = a.fileRunner.ask
	a.connections.footer = a.jobs.view
	a.connections.onSweep, a.connections.canSweep = a.sweep, func() bool { return slices.ContainsFunc(a.bar, a.sweeps) }
	// Read here and not by the sidebar as it is drawn: a view reads no file, and the first frame is already in the language the file names.
	a.connections.reload()
	a.restore()
	return a
}

// Close ends what would outlive the app, as it quits.
func (a *App) Close() {
	a.keep()
	a.connections.Close()
}

func (a *App) View(c *ui.Context) {
	useTheme(c)
	c.OnWindowShortcut(ui.Cmd, ui.KeyT, func() {
		if a.connections.selected != "" {
			a.newQuery(a.connections.selected)
		}
	})
	// The window is one shell in the colors of the space that shows: the sidebar lies on it, and the tabs are a sheet set into it.
	t := c.Theme()
	shell := ui.Themed(c, bare(c)).Fill().Background(t.Surface)
	a.connections.wash(shell, t.Surface, 180)
	shell.Children(func() {
		ui.Split(c, &a.sidebarWidth, func() { a.connections.view(c) }, func() {
			// The sheet goes up beside the window's buttons while the sidebar is under them, and starts below them when they are over it: on the right, or wider than the sidebar.
			top := float32(shellGap)
			if bar := c.TitleBar(); bar.Right > 0 || a.sidebarWidth < bar.Left {
				top = max(top, bar.Height)
			}
			// What shows of the shell around the sheet moves the window, as the title bar the sheet leaves no room for would.
			// It is built beside the sheet and not around it, as a handle around it would take every press the sheet leaves, such as one on a label.
			edge := func() ui.Element { return ui.Column(c).Shrink(0).DragWindow() }
			ui.Column(c).Fill().Children(func() {
				edge().FillWidth().Height(top)
				// No edge on the left, where the sidebar keeps its own room from the sheet.
				ui.Row(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					// The sheet is one color to its edges, its bars too, so that it is told from the shell all the way around without a line.
					ui.Themed(c, t).Grow(1).MinWidth(0).Radius(sheetRadius).Clip().Background(t.Background).Shadow(0, 2, 12, 0, sheetShadow).Children(func() { a.tabsView(c) })
					edge().Width(shellGap)
				})
				edge().FillWidth().Height(shellGap)
			})
		}).Fill()
	})
	a.dumper.dialog(c)
	a.fileRunner.dialog(c)
	a.editor.dialog(c)
}

// titleStrip builds the part of the title bar at the top of a panel, in a window whose title bar the app draws under the window's buttons.
// It moves the window as a title bar does, and takes no room in a window with a title bar of its own, or in full screen.
func titleStrip(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Height(c.TitleBar().Height).Shrink(0).DragWindow()
}

func (a *App) tabsView(c *ui.Context) {
	t := c.Theme()
	root := a.arrange()
	if len(a.bar) == 0 {
		ui.Column(c).Fill().Center().Gap(t.Space(1.5)).Children(func() {
			ui.Text(c, locales.TabsEmpty()).FontSize(15).FontWeight(600)
			ui.Text(c, locales.TabsEmptyHint()).FontSize(smallText).TextColor(t.TextMuted)
		})
		return
	}

	act := tabAction{close: -1, from: -1}
	leaves, splits := root.place(frame{w: 1, h: 1})
	// The areas are built side by side in the sheet whatever the tree is, each placed by its frame: one built inside the halves of a split would lose what it holds, as where its editor is scrolled to, whenever an area beside it is split or closed.
	sheet := ui.Column(c).Fill()
	room := sheet.Bounds()
	sheet.Children(func() {
		for _, p := range leaves {
			a.areaView(c, p, len(leaves) > 1, &act)
		}
		for _, p := range splits {
			lineView(c, p, room)
		}
	})
	a.refocus = false
	switch {
	case act.close >= 0:
		a.closeTab(act.close)
	case act.from >= 0:
		a.moveTab(act.from, act.to, act.area)
	case act.dropped != 0:
		a.dropTab(act.dropped, act.area, act.side)
	case act.focus != 0:
		if i := a.tabIndex(act.focus); i >= 0 {
			a.active = i
		}
	}
}

// tabAction is what the user did to the tabs while they were built, to apply once the loop over them is done.
type tabAction struct {
	// close is the index of the tab to close, or -1.
	close int
	// from and to are where a tab dragged to a bar was and where it goes, and from is -1 when none was dropped on one.
	from, to int
	// dropped is the id of a tab let go over what an area shows, on side of it, or 0.
	dropped int
	side    side
	// area is the id of the area a dragged tab goes to.
	area int
	// focus is the id of the tab shown by an area that was pressed, or 0.
	focus int
}

// draggedTab is the id of the tab a drag carries.
type draggedTab int

type barKey int

// several is set when the space has other areas, and the one with the focus is to be told from them.
func (a *App) areaView(c *ui.Context, p placed, several bool, act *tabAction) {
	r := p.area
	tb := r.bar[r.chosen]
	// Read each time, so a color or readonly changed in the config file shows after a reload.
	if conf, ok := a.connections.conf(tb.conn); ok {
		a.mark(tb.pane, conf)
	}
	// One tab at a time, as it comes to the front, so that opening a connection does not open a session for each of its tabs at once.
	if tb.asleep && a.connections.opened(tb.conn) {
		a.wake(tb)
	}
	tb.pane.aside = r.id != a.focus
	// The editor of a query takes the keyboard, to be typed in. A tab without one takes it from the editor that has it, which would otherwise go on being typed in.
	refocus := a.refocus && r.id == a.focus
	typed := !tb.asleep && tb.diagram == nil && tb.view == 0 && tb.pane.table == nil
	tb.pane.grab = refocus && typed
	within := func(e ui.Element) ui.Element {
		return e.Absolute().LeftPercent(p.x * 100).TopPercent(p.y * 100).WidthPercent(p.w * 100).HeightPercent(p.h * 100)
	}
	// The key gives each tab its own editor and table state, which it keeps as it goes from one area to another.
	c.Key([2]int{tb.id, tb.view})
	// The room of the bar is left above it, which is built after it to lie over it.
	body := within(ui.Column(c)).Padding(barHeight+1, 0, 0, 0)
	body.Children(func() {
		shown := ui.Column(c).Fill()
		if several && refocus && !typed {
			shown.Focus()
		}
		landing := sideMiddle
		id, over := ui.DragOver[draggedTab](shown)
		if over {
			x, y, _ := shown.PointerPosition()
			size := shown.Bounds()
			landing = sideAt(x, y, size.W, size.H)
			over = a.lands(int(id), r, landing)
		}
		if id, ok := ui.Drop[draggedTab](shown); ok {
			x, y, _ := shown.PointerPosition()
			size := shown.Bounds()
			act.dropped, act.area, act.side = int(id), r.id, sideAt(x, y, size.W, size.H)
		}
		shown.Children(func() {
			switch {
			case tb.asleep:
				a.asleepView(c, tb)
			case tb.diagram != nil:
				tb.diagram.view(c)
			case tb.structure != nil && tb.view == 1:
				tb.structure.view(c)
			case tb.relations != nil && tb.view == 2:
				tb.relations.view(c)
			default:
				tb.pane.View(c)
			}
			if over {
				landingView(c, landing)
			}
		})
	})
	c.Key(barKey(r.id))
	top := within(ui.Column(c)).Height(barHeight + 1)
	if several && r.id == a.focus {
		// A line of the accent along the top tells the area with the focus from the others.
		top.InsetShadow(0, 2, 0, 0, c.Theme().Accent)
	}
	top.Children(func() {
		// No scroll bar, which would lie over the tabs and take the clicks meant for them: the bar scrolls by wheel and by swipe.
		bar := ui.ScrollHorizontal(c).FillWidth().Shrink(0).Scrollbars(false)
		bar.Children(func() {
			a.tabBar(c, r, several, act)
		})
		// Let go past the last tab, a dragged tab goes to the end.
		if id, ok := ui.Drop[draggedTab](bar); ok {
			act.from, act.to, act.area = a.tabIndex(int(id)), len(a.tabs)-1, r.id
		}
		hairline(c)
	})
	if several && r.id != a.focus && (body.PressedInside() || top.PressedInside()) {
		act.focus = tb.id
	}
}

// The shade is over the part of an area that a tab let go there would take: all of it for the middle, and the half on its side otherwise.
func landingView(c *ui.Context, s side) {
	t := c.Theme()
	e := ui.Column(c).Absolute().LeftPercent(0).TopPercent(0).WidthPercent(100).HeightPercent(100)
	switch s {
	case sideLeft:
		e.WidthPercent(50)
	case sideRight:
		e.LeftPercent(50).WidthPercent(50)
	case sideUp:
		e.HeightPercent(50)
	case sideDown:
		e.TopPercent(50).HeightPercent(50)
	}
	e.Background(t.Accent.Alpha(0.14)).Border(1, t.Accent.Alpha(0.6))
}

// The pointer drags the line between the halves of an area that is split, to give one more of the room and the other less.
// room is where the sheet of the areas lies, to know how far a drag goes in the shares of the halves.
func lineView(c *ui.Context, p placed, room ui.Rect) {
	t := c.Theme()
	r := p.area
	// Wider than the line that shows, for the pointer to find it.
	const grip = 7
	c.Key(r)
	handle := ui.Column(c).Absolute().Center()
	if r.down {
		handle.LeftPercent(p.x*100).WidthPercent(p.w*100).TopPercent((p.y+p.h*r.share)*100).Height(grip).Translate(0, -(grip-1)/2).Cursor(ui.CursorResizeNS)
	} else {
		handle.TopPercent(p.y*100).HeightPercent(p.h*100).LeftPercent((p.x+p.w*r.share)*100).Width(grip).Translate(-(grip-1)/2, 0).Cursor(ui.CursorResizeEW)
	}
	// The share is written as the view is built, as the toolkit has no handler for a drag: it gives each move to one build alone, so that a view built twice for a frame moves the line once.
	dx, dy, held := handle.Dragged()
	if held {
		if r.down {
			r.drag(dy, room.H*p.h)
		} else {
			r.drag(dx, room.W*p.w)
		}
	}
	color := t.Border
	if held || handle.Hovered() {
		color = t.Accent
	}
	handle.Children(func() {
		line := ui.Column(c).Shrink(0).Background(color)
		if r.down {
			line.FillWidth().Height(1)
		} else {
			line.FillHeight().Width(1)
		}
	})
}

func (a *App) tabBar(c *ui.Context, r *area, several bool, act *tabAction) {
	t := c.Theme()
	tabs := ui.TabsBase(c, &r.chosen, len(r.bar))
	// The tabs lie on the bar as the items of the tree lie on the sidebar: rounded, and apart.
	tabs.List.Height(barHeight).AlignItems(ui.Center).Gap(2).Padding(0, t.Space(2)).Children(func() {
		for at, tb := range r.bar {
			// The index among all the tabs, which is what closing and moving go by.
			i := slices.Index(a.tabs, tb)
			c.Key(tb.id)
			// The tabs keep their width and the bar scrolls, rather than squeeze them until none can be read.
			item := tabs.Tab(at).Row().Shrink(0).Height(tabHeight).Gap(t.Space(1.5)).AlignItems(ui.Center).Padding(0, t.Space(1.5), 0, t.Space(3)).
				BorderWidth(0, 0, 0, 0).Radius(itemRadius)
			// The tab shown is marked as the item chosen in the tree is, and the others stay back.
			// Among several areas, only the one with the focus marks its tab so: the others mark theirs as a tab under the pointer.
			name, title := t.TextMuted, t.TextMuted
			switch {
			case tb.id == r.front && r.id == a.focus:
				name, title = t.Text, t.Text
				item.Background(glass(c).SurfacePressed)
			case tb.id == r.front:
				name, title = t.Text, t.Text
				item.Background(glass(c).SurfaceHover)
			case item.Hovered():
				// A shade that the color of the bar shows through.
				item.Background(glass(c).SurfaceHover)
			}
			if tb.id == r.front {
				// A tab opened or chosen from elsewhere, as from the tree, can be out of view.
				if r.revealed != tb.id {
					r.revealed = tb.id
					item.ScrollIntoView()
				}
			}
			item.ContextMenu(func(m *ui.Menu) {
				// A tab alone in its area has no other to leave behind in it.
				if len(r.bar) > 1 {
					if m.Item(locales.TabsSplitRight()).Chosen() {
						act.dropped, act.area, act.side = tb.id, r.id, sideRight
					}
					if m.Item(locales.TabsSplitDown()).Chosen() {
						act.dropped, act.area, act.side = tb.id, r.id, sideDown
					}
					m.Separator()
				}
				if m.Item(locales.TabsClose()).Chosen() {
					act.close = i
				}
			})
			item.Drag(draggedTab(tb.id))
			if item.Dragging() {
				item.Opacity(0.4)
			}
			// A line on the edge the dragged tab would land beside: it takes this tab's place, pushing it the other way.
			if id, over := ui.DragOver[draggedTab](item); over && int(id) != tb.id {
				edge := float32(2)
				if a.tabIndex(int(id)) < i {
					edge = -2
				}
				item.InsetShadow(edge, 0, 0, 0, t.Accent)
			}
			if id, ok := ui.Drop[draggedTab](item); ok {
				act.from, act.to, act.area = a.tabIndex(int(id)), i, r.id
			}
			item.Children(func() {
				// The connection's color marks its tabs, in full on the one shown.
				if conf, _ := a.connections.conf(tb.conn); conf.Color != "" {
					dot := ui.Hex(conf.Color)
					if tb.id != r.front {
						dot = dot.Alpha(0.45)
					}
					colorDot(c, dot)
				}
				ui.Text(c, tb.conn).FontSize(smallText).FontWeight(600).TextColor(name).SingleLine()
				ui.Text(c, tb.title).FontSize(smallText).TextColor(title).SingleLine()
				if iconButton(c, iconClose, locales.TabsCloseNamed(tb.conn, tb.title)).Size(18, 18).Clicked() {
					act.close = i
				}
			})
		}
	})
}

func (a *App) newQuery(conn string) {
	a.queries++
	a.addTab(conn, "", locales.TabsQuery(a.queries))
}

func (a *App) openTable(conn, schema, table string) {
	a.openRows(conn, schema, table, "")
}

// openRows opens the table as openTable does, on the rows that cond holds for unless it is "".
func (a *App) openRows(conn, schema, table, cond string) {
	conf, ok := a.connections.conf(conn)
	if !ok {
		return
	}
	drv := a.drivers[conf.Kind]
	if drv == nil {
		return
	}
	key := schema + "\x00" + table
	for i, tb := range a.tabs {
		if tb.conn == conn && tb.table == key {
			a.show(i)
			tb.asleep = false
			// A pane with edits not yet committed reads nothing, so its condition is left to say what its rows are of.
			if cond != "" && !tb.pane.busy() && !tb.pane.unsaved() {
				tb.view = 0
				tb.pane.setCondition(cond)
			}
			tb.pane.Reload()
			return
		}
	}
	a.tableTab(conn, schema, table, cond, drv).pane.Reload()
}

// tableTab adds the tab of the table, under cond, and reads nothing yet.
func (a *App) tableTab(conn, schema, table, cond string, drv driver.Driver) *tab {
	tb := a.addTab(conn, schema+"\x00"+table, table)
	tb.structure = &structure{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn) },
		update: a.update,
		schema: schema,
		table:  table,
		font:   &a.connections.font,
	}
	tb.relations = &relations{
		dial:   tb.structure.dial,
		update: a.update,
		schema: schema,
		table:  table,
		// A table of the diagram opens on its own relations, so that the user can walk from table to table.
		open: func(schema, table string) {
			a.openTable(conn, schema, table)
			a.tabs[a.active].view = 2
		},
	}
	// Each view of the table ends its bar with the switch to the others.
	views := func(c *ui.Context) {
		for view, v := range []struct {
			icon  *ui.SVG
			label string
		}{{iconRows, locales.TabsData()}, {iconFields, locales.TabsStructure()}, {iconLinks, locales.TabsRelations()}} {
			toggleButton(c, v.icon, v.label, tb.view == view).OnClick(func() { tb.view = view })
		}
	}
	tb.pane.Trailing, tb.structure.trailing, tb.relations.trailing = views, views, views
	_, paged := drv.Select(driver.Query{Schema: schema, Table: table})
	tb.pane.SetTable(&tableRef{schema: schema, table: table, drv: drv, paged: paged}, cond)
	return tb
}

func (a *App) openDiagram(conn, schema string) {
	// No table has a name with this byte, so the key cannot be that of a table's tab.
	key := "\x00diagram\x00" + schema
	for i, tb := range a.tabs {
		if tb.conn == conn && tb.table == key {
			a.show(i)
			a.wake(tb)
			return
		}
	}
	a.diagramTab(conn, schema)
}

// The tab is a query like any other, for the user to change what it holds and run it.
func (a *App) openRoutine(conn, schema string, r driver.Routine, read func(done func(ddl string, err error))) {
	a.openText(conn, "\x00routine\x00"+schema+"\x00"+routineKey(r), r.Name, read)
}

func (a *App) openRole(conn string, r driver.Role, read func(done func(grants string, err error))) {
	a.openText(conn, "\x00role\x00"+r.Name+"\x00"+r.Host, roleName(r), read)
}

// read reads the text of the query off the UI thread, and hands it to done on it.
// key tells the tab from the others of conn, and starts with a byte no table has in its name, so that it cannot be that of a table's tab.
func (a *App) openText(conn, key, title string, read func(done func(text string, err error))) {
	for i, tb := range a.tabs {
		if tb.conn == conn && tb.table == key {
			a.show(i)
			return
		}
	}
	tb := a.addTab(conn, key, title)
	pane := tb.pane
	read(func(text string, err error) {
		switch {
		case err != nil:
			pane.result = &result{err: err}
			pane.results = []*result{pane.result}
		// What the user wrote while it was read stays.
		case pane.editor.Buffer.String() == "":
			pane.SetText(text)
			return
		}
		// The tab does not hold what was asked for, so the next click opens one that tries again.
		tb.table = ""
	})
}

func (a *App) diagramTab(conn, schema string) *tab {
	tb := a.addTab(conn, "\x00diagram\x00"+schema, schema)
	tb.diagram = &erDiagram{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn) },
		update: a.update,
		schema: schema,
		open:   func(table string) { a.openTable(conn, schema, table) },
	}
	return tb
}

func (a *App) addTab(conn, table, title string) *tab {
	a.ids++
	conf, _ := a.connections.conf(conn)
	pane := NewQueryPane(a.drivers[conf.Kind], func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn) }, a.update)
	pane.Connection = conn
	pane.font = &a.connections.font
	pane.saveFile, pane.jobs = a.saveFile, a.jobs
	if a.histories == nil {
		a.histories = map[string]*history{}
	}
	if a.histories[conn] == nil {
		a.histories[conn] = &history{}
	}
	pane.history = a.histories[conn]
	pane.follow = func(schema, table, cond string) { a.openRows(conn, schema, table, cond) }
	a.mark(pane, conf)
	pane.Complete = func(text string, offset int, show func(start int, items []editor.Completion)) {
		a.catalog(conn).complete(text, offset, show)
	}
	tb := &tab{id: a.ids, conn: conn, table: table, title: title, pane: pane}
	// Beside the tab in front of its space, which is in the area with the focus there.
	if i := a.tabIndex(a.front[conf.Space]); i >= 0 {
		tb.area = a.tabs[i].area
	}
	a.tabs = append(a.tabs, tb)
	a.show(len(a.tabs) - 1)
	return tb
}

// show brings tab i to the front, and into view the space it belongs to.
func (a *App) show(i int) {
	a.refocus = a.refocus || a.tabs[i].area != a.focus
	a.active = i
	if conf, ok := a.connections.conf(a.tabs[i].conn); ok {
		if a.front == nil {
			a.front = map[string]int{}
		}
		a.front[conf.Space] = a.tabs[i].id
		a.connections.showSpace(conf.Space)
	}
}

// arrange gives each area of the space in view the tabs of its bar, closes the areas left without one, and brings a tab of the space to the front when the tab in front is of another.
// It returns the tree of the areas, and is safe to call again before anything changes.
func (a *App) arrange() *area {
	space := a.connections.space()
	if a.layouts == nil {
		a.layouts = map[string]*area{}
	}
	if a.front == nil {
		a.front = map[string]int{}
	}
	root := a.layouts[space]
	if root == nil {
		a.areas++
		root = &area{id: a.areas}
	}
	// The bar of an area out of view is built again when its space comes back, at its start, and scrolls to its tab again then.
	for name, other := range a.layouts {
		if name != space {
			for _, leaf := range other.leaves() {
				leaf.revealed = 0
			}
		}
	}
	leaves := root.leaves()
	for _, leaf := range leaves {
		// What a bar chose is among the tabs it was built with.
		if leaf.chosen != leaf.chosenWas && leaf.chosen < len(leaf.bar) {
			if i := slices.Index(a.tabs, leaf.bar[leaf.chosen]); i >= 0 {
				a.active = i
			}
		}
		leaf.bar = leaf.bar[:0]
	}

	a.bar = a.bar[:0]
	for _, tb := range a.tabs {
		// A tab whose connection left the config file belongs nowhere, and shows everywhere rather than hide what was typed in it.
		if conf, ok := a.connections.conf(tb.conn); !ok || conf.Space == space {
			a.bar = append(a.bar, tb)
		}
	}
	// A tab with no area here, as one new to the space or one that shows in every space, goes where the tab last in front here is.
	home := leaves[0]
	if i := a.tabIndex(a.front[space]); i >= 0 {
		home = cmp.Or(root.find(a.tabs[i].area), home)
	}
	for _, tb := range a.bar {
		leaf := root.find(tb.area)
		if leaf == nil {
			leaf, tb.area = home, home.id
		}
		leaf.bar = append(leaf.bar, tb)
	}
	for _, leaf := range leaves {
		if len(leaf.bar) == 0 {
			// The last area stays, for the tabs the space gets next.
			root = cmp.Or(root.without(leaf.id), root)
		}
	}
	a.layouts[space] = root
	if len(a.bar) == 0 {
		return root
	}

	a.active = min(a.active, len(a.tabs)-1)
	shown := a.tabs[a.active]
	if !slices.Contains(a.bar, shown) {
		// The tab last in front here, or, as when that one was closed, the one that took its place among the tabs.
		at := slices.IndexFunc(a.bar, func(tb *tab) bool { return tb.id == a.front[space] })
		if at < 0 {
			at = slices.IndexFunc(a.bar, func(tb *tab) bool { return slices.Index(a.tabs, tb) >= a.active })
		}
		if at < 0 {
			at = len(a.bar) - 1
		}
		shown = a.bar[at]
		a.active = slices.Index(a.tabs, shown)
	}
	a.focus, a.front[space] = shown.area, shown.id
	for _, leaf := range root.leaves() {
		if leaf.id == a.focus {
			leaf.front = shown.id
		}
		at := slices.IndexFunc(leaf.bar, func(tb *tab) bool { return tb.id == leaf.front })
		if at < 0 {
			// The tab the area showed was closed or went to another area, and the one that took its place in the bar shows.
			at = min(leaf.chosenWas, len(leaf.bar)-1)
		}
		leaf.chosen, leaf.chosenWas, leaf.front = at, at, leaf.bar[at].id
	}
	return root
}

func (a *App) mark(pane *QueryPane, conf config.Connection) {
	pane.Address, pane.ReadOnly = address(conf), conf.ReadOnly
	pane.Color = ui.Color{}
	if conf.Color != "" {
		pane.Color = ui.Hex(conf.Color)
	}
}

func (a *App) tabIndex(id int) int {
	return slices.IndexFunc(a.tabs, func(tb *tab) bool { return tb.id == id })
}

// The tab shown stays shown, unless the tab moved comes to another area, which then shows it and has the focus.
func (a *App) moveTab(from, to, area int) {
	if from < 0 || to < 0 || from >= len(a.tabs) || to >= len(a.tabs) {
		return
	}
	shown := a.tabs[a.active]
	moved := a.tabs[from]
	a.tabs = slices.Delete(a.tabs, from, from+1)
	a.tabs = slices.Insert(a.tabs, to, moved)
	if moved.area != area {
		moved.area, shown, a.refocus = area, moved, true
	}
	a.active = slices.Index(a.tabs, shown)
}

// lands reports whether letting the tab of id go on side s of the area r changes anything.
// It does not in the area the tab is in already, nor beside it when the tab is alone there, as the split would leave that area without a tab.
func (a *App) lands(id int, r *area, s side) bool {
	i := a.tabIndex(id)
	if i < 0 {
		return false
	}
	return a.tabs[i].area != r.id || s != sideMiddle && len(r.bar) > 1
}

// dropTab moves the tab of id to the area at of the space in view, or, for a side of it, to a new area there that takes half its room.
// The tab comes to the front, in the area it went to.
func (a *App) dropTab(id, at int, s side) {
	space := a.connections.space()
	root := a.layouts[space]
	if root == nil {
		return
	}
	r, i := root.find(at), a.tabIndex(id)
	if r == nil || i < 0 || !a.lands(id, r, s) {
		return
	}
	if s != sideMiddle {
		a.areas++
		a.layouts[space] = root.split(at, s, a.areas)
		at = a.areas
	}
	a.moveTab(i, i, at)
}

// catalog returns what is known of the tables of the connection named conn, shared by its tabs.
func (a *App) catalog(conn string) *catalog {
	if cat := a.catalogs[conn]; cat != nil {
		return cat
	}
	conf, _ := a.connections.conf(conn)
	cat := &catalog{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn) },
		update: a.update,
		drv:    a.drivers[conf.Kind],
	}
	if cat.drv != nil {
		cat.defaultSchema = cat.drv.DefaultSchema(conf.Database)
	}
	if a.catalogs == nil {
		a.catalogs = map[string]*catalog{}
	}
	a.catalogs[conn] = cat
	return cat
}

func (a *App) closeTab(i int) {
	closed, shown := a.tabs[i], a.tabs[a.active]
	closed.pane.Close()
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if shown != closed {
		a.active = slices.Index(a.tabs, shown)
		return
	}
	// The keyboard may have been in the tab closed, and goes to the one that comes to the front.
	a.refocus = true
	// The tab after it in its area comes to the front, or the one before it.
	same := func(tb *tab) bool { return tb.area == closed.area }
	if next := slices.IndexFunc(a.tabs[i:], same); next >= 0 {
		a.active = i + next
		return
	}
	for at := i - 1; at >= 0; at-- {
		if same(a.tabs[at]) {
			a.active = at
			return
		}
	}
	// Its area closes with it, and the focus goes to the area that takes its room.
	for _, root := range a.layouts {
		if near := root.beside(closed.area); near != nil {
			if at := a.tabIndex(near.front); at >= 0 {
				a.active = at
				return
			}
		}
	}
	// Alone in its space: arrange chooses a tab of the space that comes into view.
	a.active = min(i, max(len(a.tabs)-1, 0))
}

// sweeps reports whether sweep closes tb: a tab with edits not yet committed stays, as closing it would lose them without a word.
func (a *App) sweeps(tb *tab) bool { return !tb.pane.unsaved() }

// sweep closes the tabs of the space in view, which are those the bar shows.
func (a *App) sweep() {
	for _, tb := range slices.Clone(a.bar) {
		if i := slices.Index(a.tabs, tb); i >= 0 && a.sweeps(tb) {
			a.closeTab(i)
		}
	}
}

// disconnected closes the sessions of the tabs on the connection named conn.
// The tabs stay, with their text, and connect again when they next run.
func (a *App) disconnected(conn string) {
	// The next completion reads the tables again, as they may be what changed.
	delete(a.catalogs, conn)
	for _, tb := range a.tabs {
		if tb.conn == conn {
			tb.pane.Close()
		}
	}
}
