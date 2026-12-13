package app

import (
	"maps"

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
		held[tb.area] = true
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
	for _, tb := range a.tabs {
		k := config.Tab{Connection: tb.conn, Title: tb.title, Text: tb.pane.editor.Buffer.String(), View: tb.view, Top: tops[tb.id], Pinned: tb.pinned}
		if areas[tb.area] {
			k.Area = tb.area
		}
		if conf, ok := a.connections.conf(tb.conn); ok {
			k.Shown = a.front[conf.Space] == tb.id
		}
		switch {
		case tb.diagram != nil:
			k.Schema, k.Diagram, k.Text = tb.diagram.schema, true, ""
		case tb.pane.table != nil:
			k.Schema, k.Table = tb.pane.table.schema, tb.pane.table.table
		}
		kept.Tabs = append(kept.Tabs, k)
	}
	kept.Tabs = append(kept.Tabs, a.unread...)
	_ = config.SaveTabs(a.tabsPath, kept)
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

// restored adds the tab k was kept of, or returns nil when it cannot be: a table or a diagram needs its connection, and a query keeps its text without one.
func (a *App) restored(k config.Tab) *tab {
	if k.Table == "" && !k.Diagram {
		tb := a.addTab(k.Connection, "", k.Title)
		tb.pane.SetText(k.Text)
		return tb
	}
	conf, ok := a.connections.conf(k.Connection)
	if !ok {
		return nil
	}
	var tb *tab
	if k.Diagram {
		tb = a.diagramTab(k.Connection, k.Schema)
	} else {
		drv := a.drivers[conf.Kind]
		if drv == nil {
			return nil
		}
		tb = a.tableTab(k.Connection, k.Schema, k.Table, condition(k.Text), drv)
		// The field shows the condition as it was written, which may not be one yet.
		tb.pane.SetText(k.Text)
		tb.view = min(max(k.View, 0), 2)
	}
	tb.asleep = true
	return tb
}

// wake lets a tab kept from the last run read from its database, as the user asked it to.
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
