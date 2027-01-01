// Package app holds the screens of the app.
package app

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/migrate"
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
	importer     *importer
	fileRunner   *fileRunner
	jobs         *jobs
	sidebarWidth float32

	notifier *notifier
	// started is when the app started, which tells its notifications from those of an earlier run.
	started time.Time

	// histories holds the queries run by hand since the app started, by connection.
	histories map[string]*history
	// catalogs holds the tables known for completion, by connection and by database of it.
	catalogs map[source]*catalog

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
	// lifted is the id of the tab the pointer holds, dragged by its place in a bar, or 0. lifting is where the bars write it as they are built, for the frame after.
	lifted, lifting int
	// liftedWidth is how wide the place of the held tab was in its bar, which is the room that opens for it in a bar.
	liftedWidth float32
	// sheets is where the sheets of the tabs lie in the room of the areas, as the last build placed them, for their shadows.
	sheets []placed
	// inset is how far past its left edge the bar of the area at the top left of the sheets starts, to keep clear of the window's buttons and of the button that hides the sidebar, as View last found it.
	inset float32
	// resizing is set while the pointer drags the line between two areas.
	resizing bool
	// front is the id of the tab last in front in each space, to come back to.
	front map[string]int
	// coming is the id of a tab shown while its space slid into view, to bring to the front there, or 0.
	// Without it a tab that shows in every space, in front while the other space still showed, would stay in front.
	coming int
	// ids counts the tabs opened, and queries those opened as blank queries, to tell them apart.
	ids     int
	queries int
	// tabsPath is the file the tabs are kept in from one run to the next, and "" keeps none.
	tabsPath string
	// foldsPath is the file the folded groups of the sidebar are kept in from one run to the next, and "" keeps none.
	foldsPath string
	// unread holds the tabs of the last run that this one could not open because its connections could not be read, to keep for the next.
	unread []config.Tab
	// closed holds the tabs closed in this run, the last closed last, for reopen to bring back.
	// It is kept in memory alone, so that a query the user closed is not written to disk.
	closed []closedTab
}

// source is a database of a connection.
type source struct {
	conn string
	// database is "" for the connection's own, or the name of another of its server.
	database string
}

// tab is one query pane, with a database session of its own on one connection.
type tab struct {
	id   int
	conn string
	// database is "" for the database of the connection, or the name of another of its server that the tab is on.
	database string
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
	// activity is set for the tab of the sessions of a server, which shows nothing else.
	activity *activity
	// locks is set for the tab of the lock waits of a server, which shows nothing else.
	locks *locks
	// view is 0 for the rows, 1 for the structure and 2 for the relations.
	view int
	// asleep is set for a tab kept from the last run, or closed and opened again, that reads from its database to show anything, until the user connects it.
	// Showing it would otherwise connect to a database the user did not open.
	asleep bool
	// pinned keeps the tab before those of its bar that are not, and out of what sweep closes.
	pinned bool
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
	// FoldsPath is the file the folded groups of the sidebar are kept in from one run to the next, and "" keeps none.
	FoldsPath string
	// Secrets keeps the secrets of the connections made in the app, and nil keeps them in the file of DataPath.
	Secrets Secrets
	// Update runs a function on the UI thread and redraws, as Window.Update does.
	Update   func(fn func())
	OpenFile func(path string) error
	// SaveFile asks where to save a file named name, and returns "" when the user cancels.
	SaveFile func(name string) (string, error)
	// ChooseFile asks for a file to open, and returns "" when the user cancels.
	ChooseFile func() (string, error)
	// ImportHome is the user's home folder, where the connections other database clients saved are looked for, and "" offers no import.
	ImportHome string
	// ImportApps are the folders of applications the icons of those clients are read from.
	ImportApps []string
	// SetLanguage, if not nil, makes the app show the language tag, one of its catalogs', or the system's for "", as App.SetLocale does.
	SetLanguage func(tag string)
	// SetTheme, if not nil, makes the app light for "light", dark for "dark", and as the system is for "".
	SetTheme func(theme string)
	// Askpass is the path of a program that calls tools.Askpass, for ssh to get passphrases from: the app's own executable.
	Askpass string
	// Notify asks the system to show a notification, and nil shows none. It is called on the UI thread, which it must not keep waiting.
	Notify func(n Notification)
	// InFront tells whether the app is the one in front, whose user sees work end without a notification, and nil notifies as if it never were.
	InFront func() bool
	// Now is the clock that work is timed by, and nil is time.Now.
	Now func() time.Time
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
	a := &App{drivers: o.Drivers, update: o.Update, saveFile: o.SaveFile, sidebarWidth: 260, tabsPath: o.TabsPath, foldsPath: o.FoldsPath}
	a.connections = &connections{
		path:         o.ConfigPath,
		drivers:      o.Drivers,
		update:       o.Update,
		openFile:     o.OpenFile,
		askpass:      o.Askpass,
		dataPath:     o.DataPath,
		secrets:      o.Secrets,
		onQuery:      a.queryOn,
		onTable:      func(conn, database, schema, table string) { a.openRows(conn, database, schema, table, "") },
		onDisconnect: a.disconnected,
		onLanguage:   o.SetLanguage,
		onTheme:      o.SetTheme,
		// A config file that cannot be read leaves no spaces, and the sidebar still has a page to say so on.
		spaces:      spacesOf(nil),
		notifyAfter: notifyAfter,
	}
	a.notifier = &notifier{send: o.Notify, front: o.InFront, now: o.Now, after: &a.connections.notifyAfter}
	if a.notifier.now == nil {
		a.notifier.now = time.Now
	}
	a.started = a.notifier.now()
	a.jobs = &jobs{update: o.Update}
	a.editor = &connEditor{connections: a.connections, update: o.Update, jobs: a.jobs, chooseFile: o.ChooseFile}
	a.connections.onAdd, a.connections.onEdit, a.connections.onDelete = a.editor.add, a.editor.edit, a.editor.remove
	a.connections.onDuplicate = a.editor.duplicate
	a.importer = &importer{editor: a.editor, home: o.ImportHome, apps: o.ImportApps, sources: migrate.Sources()}
	if o.ImportHome != "" {
		a.connections.onImport = a.importer.ask
	}
	a.dumper = &dumper{connections: a.connections, update: o.Update, jobs: a.jobs, saveFile: o.SaveFile, run: (*tools.Dumper).Run, notifier: a.notifier}
	a.fileRunner = &fileRunner{connections: a.connections, jobs: a.jobs, chooseFile: o.ChooseFile, run: (*tools.Client).Run, notifier: a.notifier}
	a.connections.onDump = a.dumper.ask
	a.connections.onDiagram = a.openDiagram
	a.connections.onRoutine = a.openRoutine
	a.connections.onSequence = a.openSequence
	a.connections.onTrigger = a.openTrigger
	a.connections.onRole = a.openRole
	a.connections.onActivity = a.openActivity
	a.connections.onLocks = a.openLocks
	a.connections.onRefresh = a.forget
	a.connections.onRunFile = a.fileRunner.ask
	a.connections.footer = a.jobs.view
	a.connections.onSweep, a.connections.canSweep = a.sweep, func() bool { return slices.ContainsFunc(a.bar, a.sweeps) }
	// Read here and not by the sidebar as it is drawn: a view reads no file, and the first frame is already in the language the file names.
	a.connections.reload()
	a.restore()
	a.refold()
	return a
}

// A file that cannot be read folds none, as one written by another version of the app may be.
func (a *App) refold() {
	if a.foldsPath == "" {
		return
	}
	folds, err := config.LoadFolds(a.foldsPath)
	if err != nil {
		return
	}
	a.connections.folded = map[config.Fold]bool{}
	for _, fold := range folds {
		a.connections.folded[fold] = true
	}
}

// Close ends what would outlive the app, as it quits.
func (a *App) Close() {
	a.keep()
	// The app is quitting, with no screen left to say on that the file could not be written.
	if a.foldsPath != "" {
		_ = config.SaveFolds(a.foldsPath, a.connections.folds())
	}
	a.connections.Close()
}

func (a *App) View(c *ui.Context) {
	useTheme(c)
	a.shortcuts(c)
	hidden := a.connections.hidden
	// The window is one shell in the colors of the space that shows: the sidebar lies on it, and the tabs are a sheet set into it.
	t := c.Theme()
	shell := ui.Themed(c, rail(c)).Fill().Background(t.Surface).CaretColor(t.Text)
	a.connections.wash(shell, t.Surface, 180)
	// How much of the sidebar is in the window, from 0 to 1: it slides in from the left edge as it shows, and out as it hides.
	var shown float32 = 1
	if hidden {
		shown = 0
	}
	shown = shell.Animate("sidebar", shown, sidebarGlide)
	shell.Children(func() {
		// Past the sidebar and the line of the split, as far as the sidebar is in, and no less than past the shell at the window's edge.
		left := max(shellGap, shown*(a.sidebarWidth+1))
		// The sheets start below the window's buttons where those are on the right, and beside them where they are on the left: the bar of the tabs then starts after them, and after the button that hides the sidebar, when the sidebar does not hold them.
		bar := c.TitleBar()
		top := float32(shellGap)
		toggleX, toggleY := toggleAt(bar)
		a.inset = max(0, toggleX+toggleSize-left)
		if bar.Right > 0 {
			top, a.inset = max(top, bar.Height), 0
		}
		// The shadows of the sheets are painted under the split and not by the sheets: a pane of the split cuts off what is past its edge, and a shadow would end in a line where the sidebar begins.
		// They are painted where the sheets lie, past the sidebar and the line of the split, under them and taking no press, as what is placed by hand would otherwise be over what is not.
		ui.Column(c).Absolute().Left(left).Top(top).Right(shellGap).Bottom(shellGap).
			ZIndex(-1).HitTest(func(float32, float32, ui.Rect) bool { return false }).
			Draw(func(p *ui.Painter, room ui.Rect) {
				for _, s := range a.sheets {
					above, right, bottom, left := s.apart()
					at := ui.Rect{X: room.X + s.x*room.W + left, Y: room.Y + s.y*room.H + above, W: s.w*room.W - left - right, H: s.h*room.H - above - bottom}
					p.Shadow(at, sheetRadius, 0, 2, 12, 0, sheetShadow)
				}
			})
		sidebar := func() {
			// Without the background a Themed has of its own, which would cover the shell's.
			ui.Themed(c, bare(c)).Fill().Background(ui.Transparent).Children(func() { a.connections.view(c) })
		}
		// What shows of the shell around the sheet moves the window, as the title bar the sheet leaves no room for would.
		// It is built beside the sheet and not around it, as a handle around it would take every press the sheet leaves, such as one on a label.
		edge := func() ui.Element { return ui.Column(c).Shrink(0).DragWindow() }
		tabs := func() {
			ui.Column(c).Fill().Children(func() {
				edge().FillWidth().Height(top)
				ui.Row(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					// Beside the sidebar at rest there is no edge, as the split keeps the sidebar's room from the sheet.
					if shown < 1 {
						edge().Width(left)
					}
					a.tabsView(c, t)
					edge().Width(shellGap)
				})
				edge().FillWidth().Height(shellGap)
			})
		}
		// The split is for the sidebar at rest, to be made wider and narrower.
		// On its way it is placed by hand, over the room the tabs leave it, as wide as it is at rest so that what it holds slides and is not laid out anew.
		switch {
		case shown >= 1:
			a.connections.arrive(c)
			ui.Split(c, &a.sidebarWidth, sidebar, tabs).Fill()
		case shown > 0:
			tabs()
			ui.Column(c).Absolute().Left((shown - 1) * a.sidebarWidth).Top(0).Bottom(0).Width(a.sidebarWidth).Children(sidebar)
		default:
			tabs()
		}
		// Built last, to lie over the sidebar and the tabs alike, and placed by the window alone, so that it stays where it is as the sidebar hides and shows.
		label := locales.SidebarHide()
		if hidden {
			label = locales.SidebarShow()
		}
		iconButton(c, iconSidebar, label).OnClick(a.connections.toggle).Absolute().Left(toggleX).Top(toggleY)
	})
	a.dumper.dialog(c)
	a.fileRunner.dialog(c)
	a.editor.dialog(c)
	a.importer.dialog(c)
}

// Those of a query and of a table are the pane's own, as only the pane with the focus takes them.
// A text field other than an editor takes the arrows with any modifier, and the keys it edits with, before the window sees them: the keys of the spaces and of the history wait for the keyboard to leave it.
func (a *App) shortcuts(c *ui.Context) {
	c.OnWindowShortcut(ui.Cmd, ui.KeyT, func() {
		if a.connections.selected != "" {
			a.newQuery(a.connections.selected)
		}
	})
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyT, a.reopen)
	c.OnWindowShortcut(ui.Cmd, ui.KeyW, a.closeShown)
	next, previous := func() { a.stepTab(1) }, func() { a.stepTab(-1) }
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyBracketRight, next)
	c.OnWindowShortcut(ui.Ctrl, ui.KeyTab, next)
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyBracketLeft, previous)
	c.OnWindowShortcut(ui.Ctrl|ui.Shift, ui.KeyTab, previous)
	c.OnWindowShortcut(ui.Cmd|ui.Alt, ui.KeyRight, func() { a.connections.step(1) })
	c.OnWindowShortcut(ui.Cmd|ui.Alt, ui.KeyLeft, func() { a.connections.step(-1) })
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyF, a.connections.focusSearch)
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyR, a.connections.reloadAsked)
}

// sidebarGlide is how long the sidebar takes to slide in and out, as areaGlide is for the areas.
const sidebarGlide = areaGlide

// toggleSize is the side of the button that hides the sidebar, as iconButton builds it.
const toggleSize = 24

// toggleAt returns where the button that hides the sidebar lies in the window.
// It is in line with the bar of the tabs, after the window's buttons where they are on the left, as those are placed in that line too.
// Where they are on the right it is in their title bar, which the tabs start below.
func toggleAt(bar ui.TitleBar) (x, y float32) {
	if bar.Right > 0 {
		return shellGap, (bar.Height - toggleSize) / 2
	}
	return max(bar.Left, shellGap) + shellGap, shellGap + (barHeight-toggleSize)/2
}

// titleStrip builds the part of the title bar at the top of the sidebar, which holds the window's buttons where they are on the left, and the button that hides the sidebar.
// It moves the window as a title bar does, and is as high as the bar of the tabs beside it and the shell above that, or as the title bar of a window whose buttons are on the right.
func titleStrip(c *ui.Context) ui.Element {
	height := float32(shellGap + barHeight)
	if bar := c.TitleBar(); bar.Right > 0 {
		height = bar.Height
	}
	return ui.Row(c).FillWidth().Height(height).Shrink(0).DragWindow()
}

// t is the theme of the window, which the sheets of the tabs are in, and not that of the shell they are built on.
func (a *App) tabsView(c *ui.Context, t *ui.Theme) {
	root := a.arrange()
	// What the bars found in the frame before, as they are built after the areas are placed.
	a.lifted, a.lifting = a.lifting, 0
	act := tabAction{close: -1, from: -1}
	room := ui.Themed(c, t).Grow(1).MinWidth(0)
	size := room.Bounds()
	var held *heldTab
	tree := root
	if len(a.bar) > 0 {
		if held = a.held(room, root, size); held != nil {
			tree = held.tree
		}
		if id, ok := ui.Drop[draggedTab](room); ok {
			x, y, _ := room.PointerPosition()
			if at, s := root.under(x, y, size.W, size.H); at != nil {
				act.dropped, act.area, act.side = int(id), at.id, s
			}
		}
	}
	var leaves, splits []placed
	if len(a.bar) > 0 {
		leaves, splits = tree.place(frame{w: 1, h: 1})
	}
	several := len(leaves) > 1
	if several {
		// Each area is a sheet of its own, and the shell shows between them.
		room.Background(ui.Transparent)
	} else {
		sheetOf(room, t).Clip()
	}
	// The areas go to where they are placed rather than jump there, but for the line between two that the pointer drags, which they follow.
	glide := areaGlide
	if a.resizing {
		glide = 0
	}
	a.resizing = false
	for i, p := range leaves {
		key := func(part int) [2]int { return [2]int{p.area.id, part} }
		leaves[i].frame = frame{
			x: room.Animate(key(0), p.x, glide), y: room.Animate(key(1), p.y, glide),
			w: room.Animate(key(2), p.w, glide), h: room.Animate(key(3), p.h, glide),
		}
	}
	// A sheet for each area, and one for all the room without several: the room a held tab would take has none.
	a.sheets = a.sheets[:0]
	for _, p := range leaves {
		if several && !held.opens(p.area) {
			a.sheets = append(a.sheets, p)
		}
	}
	if !several {
		a.sheets = append(a.sheets, placed{frame: frame{w: 1, h: 1}})
	}
	room.Children(func() {
		if len(a.bar) == 0 {
			// The space has no bar to open the menu of, and its last tab may be the one to bring back.
			ui.Column(c).Fill().Center().Gap(t.Space(1.5)).ContextMenu(func(m *ui.Menu) { a.reopenItem(m, &act) }).Children(func() {
				ui.Text(c, locales.TabsEmpty()).FontSize(15).FontWeight(600)
				ui.Text(c, locales.TabsEmptyHint()).FontSize(smallText).TextColor(t.TextMuted)
			})
			return
		}
		// The areas are built side by side whatever the tree is, each placed by its frame: one built inside the halves of a split would lose what it holds, as where its editor is scrolled to, whenever an area beside it is split or closed.
		ui.Column(c).Fill().Children(func() {
			if several {
				for _, p := range leaves {
					// The room a tab held over a side of an area would take is left open for it: the shell shows there.
					if !held.opens(p.area) {
						c.Key(sheetKey(p.area.id))
						p.within(ui.Column(c), 0).Children(func() { ui.Column(c).Fill().Radius(sheetRadius).Background(t.Background) })
					}
				}
			}
			for _, p := range leaves {
				a.areaView(c, p, several, held, tree == root, &act)
			}
			if tree == root {
				for _, p := range splits {
					if lineView(c, p, size) {
						a.resizing = true
					}
				}
			}
			if held != nil {
				a.heldView(c, t, held, root, size)
			}
		})
	})
	a.refocus = false
	switch {
	case act.close >= 0:
		a.closeTab(act.close)
	case act.from >= 0:
		a.moveTab(act.from, act.to, act.area)
	case act.dropped != 0:
		a.dropTab(act.dropped, act.area, act.side)
	case act.pin != 0:
		a.pin(act.pin, true)
	case act.unpin != 0:
		a.pin(act.unpin, false)
	case act.reopen:
		a.reopen()
	case act.focus != 0:
		if i := a.tabIndex(act.focus); i >= 0 {
			a.active = i
		}
	}
}

// areaGlide is how long an area takes to go where a tab held over the areas makes room for it, and back.
const areaGlide = 160 * time.Millisecond

// heldWidth is how wide, in DIPs, what a held tab shows is as it follows the pointer, and heldAway how far from the pointer its corner is, so that what is under the pointer shows.
const heldWidth, heldAway = 260, 14

// heldShape is the most that what a held tab shows is high, as a part of its width.
const heldShape = 0.7

// heldTab is a tab the pointer holds, dragged by its place in a bar, and what letting it go where it is would do.
type heldTab struct {
	tab *tab
	// tree is the areas as they would be were the tab let go: those of the space, unless it would open an area of its own.
	tree *area
	// slot is the area of tree that the tab would be alone in, and nil when it would open none.
	slot *area
	// into is the id of the area the tab would join, or 0.
	into int
	// x and y are where the pointer is in the room of the areas.
	x, y float32
}

// opens reports whether r is the room that letting the tab go would open for it.
func (h *heldTab) opens(r *area) bool { return h != nil && h.slot == r }

// held returns nil when no tab is dragged.
// room is the element the areas are built in, which takes the tabs let go over what the areas show, and size where it lies.
func (a *App) held(room ui.Element, root *area, size ui.Rect) *heldTab {
	x, y, _ := room.PointerPosition()
	id, over := ui.DragOver[draggedTab](room)
	i := a.tabIndex(a.lifted)
	if i < 0 {
		return nil
	}
	h := &heldTab{tab: a.tabs[i], tree: root, x: x, y: y}
	if !over || int(id) != h.tab.id {
		return h
	}
	// The areas are found where they are with no tab held, not where they show: those move as the tab does, and finding them where they went to would move them again.
	at, s := root.under(x, y, size.W, size.H)
	if at == nil || !a.lands(h.tab.id, at, s) {
		return h
	}
	if s == sideMiddle {
		h.into = at.id
		return h
	}
	from := root.find(h.tab.area)
	h.tree = root.copy()
	// An area the tab is alone in goes with it, and one it leaves others in stays.
	h.slot = &area{id: -1}
	if from != nil && len(from.bar) == 1 {
		h.slot, h.tree = from, h.tree.without(from.id)
	}
	h.tree = h.tree.split(at.id, s, h.slot)
	return h
}

// heldView shows what the held tab shows, small, beside the pointer.
func (a *App) heldView(c *ui.Context, t *ui.Theme, h *heldTab, root *area, size ui.Rect) {
	// As large as in its area before it is made small, so that it is laid out as it was there.
	w, high := size.W, size.H
	for _, p := range first(root.place(frame{w: 1, h: 1})) {
		if p.area.id == h.tab.area {
			w, high = p.w*size.W, p.h*size.H-barHeight-1
		}
	}
	if w <= 0 || high <= 0 {
		return
	}
	scale := min(1, heldWidth/w)
	// The top of what the tab shows, as high as a window is to its width, rather than all of an area that is tall.
	high = min(high, w*heldShape)
	// Beside the pointer on the side that has the room for it.
	left, top := h.x+heldAway, h.y+heldAway
	if left+w*scale > size.W {
		left = h.x - heldAway - w*scale
	}
	if top+high*scale > size.H {
		top = h.y - heldAway - high*scale
	}
	c.Key([2]int{h.tab.id, h.tab.view})
	body := ui.Column(c).Absolute().Left(left).Top(top).Width(w).Height(high).
		TransformOrigin(0, 0).Scale(scale, scale).ZIndex(1).
		Radius(sheetRadius/scale).Clip().Background(t.Background).Shadow(0, 2/scale, 12/scale, 0, sheetShadow)
	a.tabBody(c, h.tab, body, false, false, false)
}

// first returns the first of two values, as the areas of tabs that place returns before those that are split.
func first[T, U any](v T, _ U) T { return v }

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
	// pin is the id of a tab to pin, and unpin of one to let go, or 0.
	pin, unpin int
	reopen     bool
}

func (a *App) reopenItem(m *ui.Menu, act *tabAction) {
	if m.Item(locales.TabsReopen()).Shortcut(ui.Cmd|ui.Shift, ui.KeyT).Disabled(!a.reopens()).Chosen() {
		act.reopen = true
	}
}

// draggedTab is the id of the tab a drag carries.
type draggedTab int

type barKey int

type gapKey int

// tabGlide is how long the tabs of a bar take to make room for a held tab, and to close its place.
const tabGlide = 120 * time.Millisecond

// tabGap builds the room that opens beside a tab for a held one, closed.
// Its margin takes back the gap of the bar, so that the tabs lie as they do with no tab held.
func tabGap(c *ui.Context) ui.Element {
	return ui.Column(c).Shrink(0).Height(tabHeight).Width(0).Margin(0, 0, 0, -tabsGap)
}

type sheetKey int

// sheetOf makes e a sheet: one color to its edges, its bars too, so that it is told from the shell all the way around without a line.
func sheetOf(e ui.Element, t *ui.Theme) ui.Element {
	return e.Radius(sheetRadius).Background(t.Background)
}

// apart returns the room p leaves on each side for the shell to show between it and the area beyond: half of shellGap, and none on a side at the edge of the room.
func (p placed) apart() (top, right, bottom, left float32) {
	// The shares are parts of 1, which a sum of them misses by less than this.
	const near = 1e-4
	half := func(beside bool) float32 {
		if beside {
			return shellGap / 2
		}
		return 0
	}
	return half(p.y > near), half(p.x+p.w < 1-near), half(p.y+p.h < 1-near), half(p.x > near)
}

// within places e where p lies, with top DIPs more room above it.
func (p placed) within(e ui.Element, top float32) ui.Element {
	above, right, bottom, left := p.apart()
	return e.Absolute().LeftPercent(p.x*100).TopPercent(p.y*100).WidthPercent(p.w*100).HeightPercent(p.h*100).Padding(top+above, right, bottom, left)
}

// several is set when the space has other areas, and the one with the focus is to be told from them.
// held is the tab the pointer holds, or nil, and still is set while the areas are where they are with no tab held: only then do their bars take a tab let go on them.
func (a *App) areaView(c *ui.Context, p placed, several bool, held *heldTab, still bool, act *tabAction) {
	r := p.area
	if len(r.bar) == 0 {
		// The room open for a held tab, which is no area yet.
		return
	}
	tb := r.bar[r.chosen]
	// Read each time, so a color or readonly changed in the config file shows after a reload.
	if conf, ok := a.connections.conf(tb.conn); ok {
		a.mark(tb.pane, conf, tb.database)
	}
	// One tab at a time, as it comes to the front, so that opening a connection does not open a session for each of its tabs at once.
	if tb.asleep && a.connections.opened(tb.conn) {
		a.wake(tb)
	}
	tb.pane.aside = r.id != a.focus
	// The editor of a query takes the keyboard, to be typed in. A tab without one takes it from the editor that has it, which would otherwise go on being typed in.
	refocus := a.refocus && r.id == a.focus
	typed := !tb.asleep && tb.diagram == nil && tb.monitor() == nil && tb.view == 0 && tb.pane.table == nil
	tb.pane.grab = refocus && typed
	var body ui.Element
	// What a held tab shows is beside the pointer, and not in its area.
	if held == nil || held.tab != tb {
		// The key gives each tab its own editor and table state, which it keeps as it goes from one area to another.
		c.Key([2]int{tb.id, tb.view})
		// The room of the bar is left above it, which is built after it to lie over it.
		body = p.within(ui.Column(c), barHeight+1)
		a.tabBody(c, tb, body, several, several && refocus && !typed, held != nil && held.into == r.id)
	}
	c.Key(barKey(r.id))
	above, _, _, _ := p.apart()
	top := p.within(ui.Column(c), 0).Height(barHeight + 1 + above)
	if held.opens(r) {
		// The bar of an area that goes with its only tab is built for the tab to stay held by, and does not show in the room open for it.
		top.Opacity(0)
	}
	top.Children(func() {
		strip := ui.Column(c).FillWidth().Height(barHeight + 1).Shrink(0)
		if several {
			strip.Radius(sheetRadius, sheetRadius, 0, 0).Clip()
		}
		strip.Children(func() {
			// No scroll bar, which would lie over the tabs and take the clicks meant for them: the bar scrolls by wheel and by swipe.
			ui.Row(c).FillWidth().Shrink(0).Children(func() {
				// The shares are parts of 1, which an area at the left and the top misses by less than this.
				const near = 1e-4
				if a.inset > 0 && p.x < near && p.y < near {
					// What is over this room, the window's buttons and the one that hides the sidebar, is not the bar's, and the rest of it moves the window.
					ui.Column(c).Width(a.inset).Height(barHeight).Shrink(0).DragWindow()
				}
				bar := ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Scrollbars(false)
				bar.ContextMenu(func(m *ui.Menu) { a.reopenItem(m, act) })
				bar.Children(func() {
					a.tabBar(c, r, still, act)
				})
				// Let go past the last tab, a dragged tab goes to the end.
				if still {
					if id, ok := ui.Drop[draggedTab](bar); ok {
						act.from, act.to, act.area = a.tabIndex(int(id)), len(a.tabs)-1, r.id
					}
				}
			})
			hairline(c)
		})
	})
	if several && r.id != a.focus && held == nil && (body.PressedInside() || top.PressedInside()) {
		act.focus = tb.id
	}
}

// tabBody builds what the tab tb shows in body.
// round is set in an area that is a sheet of its own, focus when it is to take the keyboard, and shade when a held tab would join the area.
func (a *App) tabBody(c *ui.Context, tb *tab, body ui.Element, round, focus, shade bool) {
	body.Children(func() {
		shown := ui.Column(c).Fill()
		if round {
			shown.Radius(0, 0, sheetRadius, sheetRadius).Clip()
		}
		if focus {
			shown.Focus()
		}
		shown.Children(func() {
			switch {
			case tb.asleep:
				a.asleepView(c, tb)
			case tb.diagram != nil:
				tb.diagram.view(c)
			case tb.activity != nil:
				tb.activity.view(c)
			case tb.locks != nil:
				tb.locks.view(c)
			case tb.structure != nil && tb.view == 1:
				tb.structure.view(c)
			case tb.relations != nil && tb.view == 2:
				tb.relations.view(c)
			default:
				tb.pane.View(c)
			}
			if shade {
				landingView(c)
			}
		})
	})
}

// The shade is over what an area shows when a held tab would join the area: that of a control under the pointer, as no room opens there to tell where the tab goes.
func landingView(c *ui.Context) {
	ui.Column(c).Absolute().LeftPercent(0).TopPercent(0).WidthPercent(100).HeightPercent(100).
		Background(c.Theme().Text.Alpha(shadeRest))
}

// The pointer drags the line between the halves of an area that is split, to give one more of the room and the other less.
// room is where the sheet of the areas lies, to know how far a drag goes in the shares of the halves.
// It reports whether the pointer holds the line.
func lineView(c *ui.Context, p placed, room ui.Rect) bool {
	r := p.area
	// As wide as the shell that shows between the areas, which is what the pointer takes. No line shows there: the shell tells two sheets apart, and their edges moving with the pointer say what is dragged.
	const grip = shellGap
	c.Key(r)
	handle := ui.Column(c).Absolute().Center()
	if r.down {
		handle.LeftPercent(p.x*100).WidthPercent(p.w*100).TopPercent((p.y+p.h*r.share)*100).Height(grip).Translate(0, -grip/2).Cursor(ui.CursorResizeNS)
	} else {
		handle.TopPercent(p.y*100).HeightPercent(p.h*100).LeftPercent((p.x+p.w*r.share)*100).Width(grip).Translate(-grip/2, 0).Cursor(ui.CursorResizeEW)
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
	return held
}

// still is set while the areas are where they are with no tab held: only then do the tabs take one let go on them.
func (a *App) tabBar(c *ui.Context, r *area, still bool, act *tabAction) {
	t := c.Theme()
	tabs := ui.TabsBase(c, &r.chosen, len(r.bar))
	// The tabs lie on the bar as the items of the tree lie on the sidebar: rounded, and apart.
	tabs.List.Height(barHeight).AlignItems(ui.Center).Gap(tabsGap).Padding(0, t.Space(2)).Children(func() {
		for at, tb := range r.bar {
			// The index among all the tabs, which is what closing and moving go by.
			i := slices.Index(a.tabs, tb)
			// Room opens beside a tab that a held one is over, on the side the held one would land: it takes this tab's place, pushing it the other way.
			from := a.tabIndex(a.lifted)
			// None beside a tab that the held one cannot lie beside: a pinned tab stays before those that are not.
			gap := still && from >= 0 && from != i && a.tabs[from].pinned == tb.pinned
			var before ui.Element
			if gap && from > i {
				c.Key(gapKey(tb.id))
				before = tabGap(c)
			}
			c.Key(tb.id)
			// The tabs keep their width and the bar scrolls, rather than squeeze them until none can be read.
			item := tabs.Tab(at).Row().Shrink(0).Height(tabHeight).Gap(t.Space(1.5)).AlignItems(ui.Center).Padding(0, t.Space(1.5), 0, t.Space(3)).
				BorderWidth(0, 0, 0, 0).Radius(itemRadius)
			// The tab shown is marked as the item chosen in the tree is, and the others stay back.
			// Among several areas, only the one with the focus marks its tab so, which is what tells it from the others: they mark theirs as a tab under the pointer, its name as far back as those of the tabs not shown.
			name, title := t.TextMuted, t.TextMuted
			item.Drag(draggedTab(tb.id))
			// A held tab leaves its place in the bar empty, and nothing of it follows the pointer but what it shows: the copy of the place that the toolkit draws there is of nothing.
			lifted := item.Dragging()
			// Its place closes, as the room for it opens where it is held.
			place := item.Animate("place", map[bool]float32{false: 1, true: 0}[lifted], tabGlide)
			if lifted {
				if a.lifted != tb.id {
					a.liftedWidth = item.LayoutBounds().W
				}
				a.lifting = tb.id
				item.Width(a.liftedWidth * place).Padding(0)
			}
			switch {
			case lifted:
			case tb.id == r.front && r.id == a.focus:
				name, title = t.Text, t.Text
				item.Background(glass(c).SurfacePressed)
			case tb.id == r.front:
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
				if tb.pinned {
					if m.Item(locales.TabsUnpin()).Chosen() {
						act.unpin = tb.id
					}
				} else if m.Item(locales.TabsPin()).Chosen() {
					act.pin = tb.id
				}
				if m.Item(locales.TabsClose()).Chosen() {
					act.close = i
				}
				a.reopenItem(m, act)
			})
			over := false
			if still {
				id, held := ui.DragOver[draggedTab](item)
				over = held && int(id) != tb.id
				if id, ok := ui.Drop[draggedTab](item); ok {
					act.from, act.to, act.area = a.tabIndex(int(id)), i, r.id
				}
			}
			// The room is the tab's own for a held tab: over either, the held tab lands here, so that the room opening under the pointer does not send it elsewhere.
			open := func(room ui.Element) {
				if _, held := ui.DragOver[draggedTab](room); held || over {
					room.Width(room.Animate("open", a.liftedWidth, tabGlide)).Margin(0)
				} else {
					room.Width(room.Animate("open", 0, tabGlide))
				}
				if id, ok := ui.Drop[draggedTab](room); ok {
					act.from, act.to, act.area = a.tabIndex(int(id)), i, r.id
				}
			}
			if gap && from > i {
				open(before)
			}
			if lifted {
				continue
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
				// A pinned tab has its pin where the others have what closes them, so that a click meant for the tab does not close it. The menu still does.
				if tb.pinned {
					if iconButton(c, iconPin, locales.TabsUnpinNamed(tb.conn, tb.title)).Size(18, 18).Clicked() {
						act.unpin = tb.id
					}
				} else if iconButton(c, iconClose, locales.TabsCloseNamed(tb.conn, tb.title)).Size(18, 18).Clicked() {
					act.close = i
				}
			})
			if gap && from < i {
				c.Key(gapKey(tb.id))
				open(tabGap(c))
			}
		}
	})
}

func (a *App) newQuery(conn string) { a.queryOn(conn, "") }

// queryOn opens a blank query on database of conn, which is "" for the connection's own.
func (a *App) queryOn(conn, database string) {
	a.queries++
	a.addTab(conn, database, "", locales.TabsQuery(a.queries))
}

func (a *App) openTable(conn, schema, table string) {
	a.openRows(conn, "", schema, table, "")
}

// openRows opens the table of database, which is "" for the connection's own, on the rows that cond holds for unless it is "".
func (a *App) openRows(conn, database, schema, table, cond string) {
	conf, ok := a.connections.conf(conn)
	if !ok {
		return
	}
	drv := a.drivers[conf.Kind]
	if drv == nil {
		return
	}
	if i := a.find(conn, database, schema+"\x00"+table); i >= 0 {
		tb := a.tabs[i]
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
	a.tableTab(conn, database, schema, table, cond, drv).pane.Reload()
}

// find returns the place among the tabs of the one that key names on database of conn, or -1.
// A table of one name in two databases of a connection has a tab for each.
func (a *App) find(conn, database, key string) int {
	return slices.IndexFunc(a.tabs, func(tb *tab) bool {
		return tb.conn == conn && tb.database == database && tb.table == key
	})
}

// tableTab adds the tab of the table, under cond, and reads nothing yet.
func (a *App) tableTab(conn, database, schema, table, cond string, drv driver.Driver) *tab {
	tb := a.addTab(conn, database, schema+"\x00"+table, table)
	tb.structure = &structure{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn, database) },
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
			a.openRows(conn, database, schema, table, "")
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

func (a *App) openDiagram(conn, database, schema string) {
	// No table has a name with this byte, so the key cannot be that of a table's tab.
	if i := a.find(conn, database, "\x00diagram\x00"+schema); i >= 0 {
		a.show(i)
		a.wake(a.tabs[i])
		return
	}
	a.diagramTab(conn, database, schema)
}

// The tab is a query like any other, for the user to change what it holds and run it.
func (a *App) openRoutine(conn, database, schema string, r driver.Routine, read func(done func(ddl string, err error))) {
	a.openText(conn, database, "\x00routine\x00"+schema+"\x00"+routineKey(r), r.Name, read)
}

func (a *App) openSequence(conn, database, schema, name string, read func(done func(ddl string, err error))) {
	a.openText(conn, database, "\x00sequence\x00"+schema+"\x00"+name, name, read)
}

func (a *App) openTrigger(conn, database, schema string, t driver.Trigger, read func(done func(ddl string, err error))) {
	a.openText(conn, database, "\x00trigger\x00"+schema+"\x00"+triggerKey(t), t.Name, read)
}

// The roles are of the server, so the tab of one is on the connection's own database.
func (a *App) openRole(conn string, r driver.Role, read func(done func(grants string, err error))) {
	a.openText(conn, "", "\x00role\x00"+r.Name+"\x00"+r.Host, roleName(r), read)
}

// A click on Activity with the tab open already reads the list again, as one on a table reads its rows again.
func (a *App) openActivity(conn string) {
	// No table has a name with this byte, so the key cannot be that of a table's tab.
	const key = "\x00activity"
	if i := a.find(conn, "", key); i >= 0 {
		a.show(i)
		a.tabs[i].activity.reload()
		return
	}
	tb := a.addTab(conn, "", key, locales.ActivityTitle())
	tb.activity = &activity{monitor: a.newMonitor(conn), row: -1}
	tb.activity.after = tb.activity.load
	tb.activity.load()
}

// A click on Locks with the tab open already reads the list again, as one on Activity does.
func (a *App) openLocks(conn string) {
	// No table has a name with this byte, so the key cannot be that of a table's tab.
	const key = "\x00locks"
	if i := a.find(conn, "", key); i >= 0 {
		a.show(i)
		a.tabs[i].locks.reload()
		return
	}
	tb := a.addTab(conn, "", key, locales.LocksTitle())
	tb.locks = &locks{monitor: a.newMonitor(conn), row: -1}
	tb.locks.after = tb.locks.load
	tb.locks.load()
}

// The tab sets after, which reads its own list.
// What a server does is the same seen from any of its databases, so the list is read on the connection's own.
func (a *App) newMonitor(conn string) *monitor {
	return &monitor{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn, "") },
		update: a.update,
		readOnly: func() bool {
			conf, _ := a.connections.conf(conn)
			return conf.ReadOnly
		},
	}
}

// monitor is the tab's when it lists what the server of its connection does at the moment, as Activity and Locks do, or nil.
func (tb *tab) monitor() *monitor {
	switch {
	case tb.activity != nil:
		return tb.activity.monitor
	case tb.locks != nil:
		return tb.locks.monitor
	}
	return nil
}

// read reads the text of the query off the UI thread, and hands it to done on it.
// key tells the tab from the others on database of conn, and starts with a byte no table has in its name, so that it cannot be that of a table's tab.
func (a *App) openText(conn, database, key, title string, read func(done func(text string, err error))) {
	if i := a.find(conn, database, key); i >= 0 {
		a.show(i)
		return
	}
	tb := a.addTab(conn, database, key, title)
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

func (a *App) diagramTab(conn, database, schema string) *tab {
	tb := a.addTab(conn, database, "\x00diagram\x00"+schema, schema)
	tb.diagram = &erDiagram{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn, database) },
		update: a.update,
		schema: schema,
		open:   func(table string) { a.openRows(conn, database, schema, table, "") },
	}
	return tb
}

// addTab adds a tab on database of conn, which is "" for the connection's own, and brings it to the front.
func (a *App) addTab(conn, database, table, title string) *tab {
	a.ids++
	conf, _ := a.connections.conf(conn)
	pane := NewQueryPane(a.drivers[conf.Kind], func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn, database) }, a.update)
	pane.Connection = conn
	pane.font = &a.connections.font
	pane.limits = &a.connections.limits
	pane.saveFile, pane.jobs = a.saveFile, a.jobs
	pane.notifier, pane.note = a.notifier, a.noteID(a.ids)
	if a.histories == nil {
		a.histories = map[string]*history{}
	}
	if a.histories[conn] == nil {
		a.histories[conn] = &history{}
	}
	pane.history = a.histories[conn]
	pane.follow = func(schema, table, cond string) { a.openRows(conn, database, schema, table, cond) }
	a.mark(pane, conf, database)
	pane.Complete = func(text string, offset int, show func(start int, items []editor.Completion)) {
		a.catalog(conn, database).complete(text, offset, show)
	}
	tb := &tab{id: a.ids, conn: conn, database: database, table: table, title: title, pane: pane}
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
	a.active, a.coming = i, 0
	if conf, ok := a.connections.conf(a.tabs[i].conn); ok {
		if conf.Space != a.connections.space() {
			a.coming = a.tabs[i].id
		}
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

	if i := a.tabIndex(a.coming); i < 0 {
		a.coming = 0
	} else if conf, ok := a.connections.conf(a.tabs[i].conn); ok && conf.Space == space {
		a.active, a.coming = i, 0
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

// mark writes on pane what conf says of its connection, for a tab on database, which is "" for the connection's own.
func (a *App) mark(pane *QueryPane, conf config.Connection, database string) {
	pane.ReadOnly = conf.ReadOnly
	conf.Database = cmp.Or(database, conf.Database)
	pane.Address = address(conf)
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
	// A place among the tabs of the other kind is none it can take, so it keeps its own, and still comes to the area.
	if a.tabs[to].pinned != moved.pinned {
		to = from
	}
	a.tabs = slices.Delete(a.tabs, from, from+1)
	a.tabs = slices.Insert(a.tabs, to, moved)
	if moved.area != area {
		moved.area, shown, a.refocus = area, moved, true
	}
	a.active = slices.Index(a.tabs, shown)
	a.order()
}

// The pinned tabs come before all the others and not only those of their own bar, which is the same in every bar: a bar shows its tabs in the order they are in among all.
func (a *App) order() {
	if len(a.tabs) == 0 {
		return
	}
	shown := a.tabs[min(a.active, len(a.tabs)-1)]
	slices.SortStableFunc(a.tabs, func(x, y *tab) int {
		switch {
		case x.pinned == y.pinned:
			return 0
		case x.pinned:
			return -1
		}
		return 1
	})
	a.active = slices.Index(a.tabs, shown)
}

func (a *App) pin(id int, pinned bool) {
	if i := a.tabIndex(id); i >= 0 {
		a.tabs[i].pinned = pinned
		a.order()
	}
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
		a.layouts[space] = root.split(at, s, &area{id: a.areas})
		at = a.areas
	}
	a.moveTab(i, i, at)
}

// catalog returns what is known of the tables of database of the connection named conn, shared by the tabs on it.
// database is "" for the connection's own.
func (a *App) catalog(conn, database string) *catalog {
	at := source{conn: conn, database: database}
	if cat := a.catalogs[at]; cat != nil {
		return cat
	}
	conf, _ := a.connections.conf(conn)
	cat := &catalog{
		dial:   func(ctx context.Context) (driver.Conn, error) { return a.connections.dial(ctx, conn, database) },
		update: a.update,
		drv:    a.drivers[conf.Kind],
	}
	if cat.drv != nil {
		cat.defaultSchema = cat.drv.DefaultSchema(cmp.Or(database, conf.Database))
	}
	if a.catalogs == nil {
		a.catalogs = map[source]*catalog{}
	}
	a.catalogs[at] = cat
	return cat
}

// forget drops what completion knows of every database of conn, so that the next completion reads the tables again.
func (a *App) forget(conn string) {
	maps.DeleteFunc(a.catalogs, func(at source, _ *catalog) bool { return at.conn == conn })
}

func (a *App) closeTab(i int) {
	closed, shown := a.tabs[i], a.tabs[a.active]
	a.remember(i)
	closed.pane.Close()
	if m := closed.monitor(); m != nil {
		m.close()
	}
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

// shown returns the tab in front, or nil when the space in view has none.
// It is asked between two builds, when the tab in front can be one of a space that left the view.
func (a *App) shown() *tab {
	if a.active >= len(a.tabs) || !slices.Contains(a.bar, a.tabs[a.active]) {
		return nil
	}
	return a.tabs[a.active]
}

// A pinned tab has no button that closes it in the bar, and stays open under the key too.
func (a *App) closeShown() {
	if tb := a.shown(); tb != nil && !tb.pinned {
		a.closeTab(a.active)
	}
}

// stepTab brings to the front the tab n places after the one in front in the bar of its area, which goes around at its ends.
func (a *App) stepTab(n int) {
	tb := a.shown()
	if tb == nil {
		return
	}
	// No two areas share an id, whatever their spaces.
	var bar []int
	for i, other := range a.tabs {
		if other.area == tb.area {
			bar = append(bar, i)
		}
	}
	at := (slices.Index(bar, a.active) + n) % len(bar)
	if at < 0 {
		at += len(bar)
	}
	if bar[at] != a.active {
		// The keyboard was in the tab that leaves the front, and goes to the one that comes there.
		a.active, a.refocus = bar[at], true
	}
}

// sweeps reports whether sweep closes tb: a tab with edits not yet committed stays, as closing it would lose them without a word, and so does one the user pinned, to keep.
func (a *App) sweeps(tb *tab) bool { return !tb.pinned && !tb.pane.unsaved() }

// sweep closes the tabs of the space in view, which are those the bar shows.
func (a *App) sweep() {
	for _, tb := range slices.Clone(a.bar) {
		if i := slices.Index(a.tabs, tb); i >= 0 && a.sweeps(tb) {
			a.closeTab(i)
		}
	}
}

// disconnected closes the sessions of the tabs on the connection named conn, whichever of its databases they are on.
// The tabs stay, with their text, and connect again when they next run.
func (a *App) disconnected(conn string) {
	// The tables may be what changed.
	a.forget(conn)
	for _, tb := range a.tabs {
		if tb.conn == conn {
			tb.pane.Close()
			if m := tb.monitor(); m != nil {
				m.drop()
			}
		}
	}
}
