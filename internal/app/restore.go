package app

import (
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/locales"
)

// Edits not yet committed are not kept, nor are the rows: the next run reads them again.
func (a *App) keep() {
	if a.tabsPath == "" {
		return
	}
	// The config file is read here, as the user may have changed it since the app last read it.
	// One that cannot be read does not say whether the tabs may be kept, so the file stays as the last run that knew left it.
	file, err := config.Load(a.connections.path)
	if err != nil {
		return
	}
	// The app is quitting, with no screen left to say on that the file could not be written or removed.
	if file.ForgetTabs {
		_ = config.DeleteTabs(a.tabsPath)
		return
	}
	kept := config.Tabs{Front: a.active, Queries: a.queries}
	// held holds the ids of the areas that have a tab, which alone are kept: a layout stays in the file no longer than its tabs do.
	held := map[int]bool{}
	for _, tb := range a.tabs {
		if tb.monitor() == nil {
			held[tb.area] = true
		}
	}
	for _, k := range a.unread {
		held[k.Area] = true
	}
	// tops holds the id of the tab each area kept shows, and areas the ids of those areas.
	tops, areas := map[int]bool{}, map[int]bool{}
	for space, root := range a.layouts {
		k := root.kept(held)
		// One area is what a space has without a layout.
		if k == nil || k.First == nil {
			continue
		}
		if kept.Areas == nil {
			kept.Areas = map[string]*config.Area{}
		}
		kept.Areas[space] = k
		for _, leaf := range root.leaves() {
			if held[leaf.id] {
				tops[leaf.front], areas[leaf.id] = true, true
			}
		}
	}
	for i, tb := range a.tabs {
		// What a server does is of the moment it was read at, and the next run would open the tab as a query without a word in it.
		if tb.monitor() != nil {
			// The tab in front is counted among those kept.
			if i < a.active {
				kept.Front--
			}
			continue
		}
		k := tb.kept()
		k.Top = tops[tb.id]
		if areas[tb.area] {
			k.Area = tb.area
		}
		if conf, ok := a.connections.conf(tb.conn); ok {
			k.Shown = a.front[conf.Space] == tb.id
		}
		kept.Tabs = append(kept.Tabs, k)
	}
	kept.Tabs = append(kept.Tabs, a.unread...)
	_ = config.SaveTabs(a.tabsPath, kept)
}

// kept is what comes back of the tab, for the next run or when it is opened again after it was closed: nothing of where it was.
func (tb *tab) kept() config.Tab {
	k := config.Tab{Connection: tb.conn, Database: tb.database, Title: tb.title, Text: tb.pane.editor.Buffer.String(), View: tb.view, Pinned: tb.pinned}
	switch {
	case tb.diagram != nil:
		k.Schema, k.Diagram, k.Text = tb.diagram.schema, true, ""
	case tb.pane.table != nil:
		k.Schema, k.Table = tb.pane.table.schema, tb.pane.table.table
	}
	return k
}

// restore opens the tabs the last run kept, without connecting to anything.
// A file that cannot be read gives none, as one written by another version of the app may be.
func (a *App) restore() {
	if a.tabsPath == "" {
		return
	}
	// Removed now and not as the app quits, so that the queries of the last run leave the disk as soon as the user asks.
	if file, err := config.Load(a.connections.path); err == nil && file.ForgetTabs {
		_ = config.DeleteTabs(a.tabsPath)
		return
	}
	kept, err := config.LoadTabs(a.tabsPath)
	if err != nil {
		return
	}
	// An area takes the id it had, which its tabs were kept with, and the areas made from here on are numbered after them.
	seen := map[int]bool{}
	for space, k := range kept.Areas {
		if root := restoredArea(k, seen); root != nil {
			if a.layouts == nil {
				a.layouts = map[string]*area{}
			}
			a.layouts[space] = root
		}
	}
	for id := range seen {
		a.areas = max(a.areas, id)
	}
	// front is the tab to show, the one kept as in front or the last before it that came back, and shown the tab in front of each space.
	front, shown := -1, map[string]int{}
	for i, k := range kept.Tabs {
		tb := a.restored(k)
		if tb == nil {
			// A connection missing from files that were read is gone, and its tabs with it.
			if a.connections.loadErr != nil || a.connections.mineErr != nil {
				a.unread = append(a.unread, k)
			}
			continue
		}
		tb.pinned = k.Pinned
		if i <= kept.Front {
			front = len(a.tabs) - 1
		}
		if conf, ok := a.connections.conf(tb.conn); ok && k.Shown {
			shown[conf.Space] = tb.id
		}
		for _, root := range a.layouts {
			if leaf := root.find(k.Area); leaf != nil {
				tb.area = leaf.id
				if k.Top {
					leaf.front = tb.id
				}
			}
		}
	}
	if len(a.tabs) == 0 {
		return
	}
	a.queries = kept.Queries
	// Adding each tab brought it to the front of its space.
	maps.Copy(a.front, shown)
	// The file may not have the pinned tabs first: it is the user's to write, and a tab before them may not have come back.
	a.active = max(front, 0)
	a.order()
	a.show(a.active)
}

// returns reports whether restored adds a tab for k: a table or a diagram needs its connection, and a query keeps its text without one.
func (a *App) returns(k config.Tab) bool {
	if k.Table == "" && !k.Diagram {
		return true
	}
	conf, ok := a.connections.conf(k.Connection)
	return ok && (k.Diagram || a.drivers[conf.Kind] != nil)
}

// restored adds the tab k was kept of, in front, and asleep when it is a table or a diagram, or returns nil when returns says it cannot.
func (a *App) restored(k config.Tab) *tab {
	if !a.returns(k) {
		return nil
	}
	if k.Table == "" && !k.Diagram {
		tb := a.addTab(k.Connection, k.Database, "", k.Title)
		tb.pane.SetText(k.Text)
		return tb
	}
	var tb *tab
	if k.Diagram {
		tb = a.diagramTab(k.Connection, k.Database, k.Schema)
	} else {
		conf, _ := a.connections.conf(k.Connection)
		tb = a.tableTab(k.Connection, k.Database, k.Schema, k.Table, condition(k.Text), a.drivers[conf.Kind])
		// The field shows the condition as it was written, which may not be one yet.
		tb.pane.SetText(k.Text)
		tb.view = min(max(k.View, 0), 2)
	}
	tb.asleep = true
	return tb
}

// wake lets a tab that restored left asleep read from its database, as the user asked it to.
func (a *App) wake(tb *tab) {
	if !tb.asleep {
		return
	}
	tb.asleep = false
	tb.pane.Reload()
}

func (a *App) asleepView(c *ui.Context, tb *tab) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(t.Space(1.5)).Children(func() {
		ui.Text(c, locales.TabsAsleep()).FontSize(15).FontWeight(600)
		ui.Text(c, locales.TabsAsleepHint(tb.conn)).FontSize(smallText).TextColor(t.TextMuted)
		primaryButton(c, locales.TabsAsleepConnect()).OnClick(func() { a.wake(tb) })
	})
}

// closedLimit is how many closed tabs the app remembers: few enough that the text of old queries does not stay in memory for the whole run.
const closedLimit = 20

type closedTab struct {
	config.Tab
	// area is the id of the area the tab was closed from, and at its place among the tabs of that area.
	area, at int
}

func (a *App) remember(i int) {
	tb := a.tabs[i]
	// A list of what a server does would come back as a query without a word in it, as it would for the next run.
	if tb.monitor() != nil {
		return
	}
	k := closedTab{Tab: tb.kept(), area: tb.area}
	for _, before := range a.tabs[:i] {
		if before.area == tb.area {
			k.at++
		}
	}
	a.closed = append(a.closed, k)
	if len(a.closed) > closedLimit {
		a.closed = slices.Delete(a.closed, 0, len(a.closed)-closedLimit)
	}
}

func (a *App) reopens() bool {
	return slices.ContainsFunc(a.closed, func(k closedTab) bool { return a.returns(k.Tab) })
}

// reopen brings back the tab closed last, as restore does the tabs of the last run: it connects to nothing.
// A tab that cannot come back, as a table whose connection left the config file, is passed over for the one closed before it.
func (a *App) reopen() {
	for len(a.closed) > 0 {
		k := a.closed[len(a.closed)-1]
		a.closed = a.closed[:len(a.closed)-1]
		tb := a.restored(k.Tab)
		if tb == nil {
			continue
		}
		tb.pinned = k.Pinned
		a.seat(tb, k.area, k.at)
		a.active = a.tabIndex(tb.id)
		a.order()
		a.show(a.active)
		return
	}
}

// seat puts tb, the last of the tabs, in the area it was closed from, at its place among the tabs there.
// An area that closed since leaves it where it was opened: in the area with the focus.
func (a *App) seat(tb *tab, area, at int) {
	held := false
	for _, root := range a.layouts {
		held = held || root.find(area) != nil
	}
	if !held {
		return
	}
	tb.area = area
	last := len(a.tabs) - 1
	for i, other := range a.tabs[:last] {
		if other.area != area {
			continue
		}
		if at == 0 {
			a.tabs = slices.Insert(a.tabs[:last], i, tb)
			return
		}
		at--
	}
}
