package app

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// browser loads the schemas and tables of one connection and builds their tree items.
// It has a connection of its own, so the tree can load while queries run.
type browser struct {
	open   func(ctx context.Context) (driver.Conn, error)
	update func(fn func())

	loading bool
	// loaded is set once the schemas have been read, which also means the connection works.
	loaded  bool
	err     error
	schemas []*schemaNode
	// roles are the roles and users of the server, which show in a folder after the schemas that rolesOpen opens.
	roles     []driver.Role
	rolesOpen bool
	// rolesErr is why the roles could not be read, which leaves the schemas to show.
	rolesErr error
	// others are the other databases of the server, sorted by name, which show in a folder after the schemas that othersOpen opens.
	others     []*otherDatabase
	othersOpen bool
	// othersErr is why their names could not be read, which leaves the schemas to show.
	othersErr error
	// other makes the browser of another database of the server, and is nil in a browser that is nested.
	other func(database string) *browser
	// nested is set in the browser of another database, which reads neither the roles of the server nor its databases: the tree of the connection shows them once.
	nested bool
	// activity is set once the session of the tree is known to be a driver.Activity.
	activity bool
	// locks is set once the session of the tree is known to be a driver.Locks.
	locks bool
	// refreshes is set once the session is known to be of a database that refreshes its materialized views.
	refreshes bool
	// ctx ends once the browser is closed, which stop does: what waits for the session then opens none.
	// Both are nil in a browser that was not made to connect, which never ends.
	ctx  context.Context
	stop context.CancelFunc

	mu     sync.Mutex
	conn   driver.Conn
	closed bool
}

// treeActions is what the items of one connection do.
type treeActions struct {
	openTable func(schema, table string)
	// read reads how r is created off the UI thread, and hands it to done on it.
	openRoutine func(schema string, r driver.Routine, read func(done func(ddl string, err error)))
	// read reads how the sequence name is created, and where it stands, off the UI thread, and hands it to done on it.
	openSequence func(schema, name string, read func(done func(ddl string, err error)))
	// read reads how t is created off the UI thread, and hands it to done on it.
	openTrigger func(schema string, t driver.Trigger, read func(done func(ddl string, err error)))
	// read reads what r is and may do off the UI thread, and hands it to done on it.
	openRole func(r driver.Role, read func(done func(grants string, err error)))
	// dump asks to dump table of schema, or the whole schema when table is "". It is nil where no program dumps the database.
	dump    func(schema, table string)
	diagram func(schema string)
	// runFile asks to run a SQL file in schema. It is nil where a schema is not something a file can be aimed at.
	runFile func(schema string)
	// within returns what the items of another database of the server do.
	// It and the three after it are nil in what it returns: a database of the folder has no folder of its own.
	within func(database string) treeActions
	// newQuery opens a query on another database.
	newQuery func(database string)
	// runFileOn asks to run a SQL file on another database. It is nil where no program runs one, or the connection takes no writes.
	runFileOn func(database string)
	// reread is called after the user asked to read the schemas of another database again.
	reread func()
	// readOnly is set for a connection that takes no writes, which leaves what writes in the menus disabled.
	readOnly bool
}

// otherDatabase is a database of the server that is not the connection's own.
type otherDatabase struct {
	name string
	open bool
	// browser is nil until the user opens the database, and nothing connects to it before.
	browser *browser
}

func (d *otherDatabase) found(query string) bool {
	return hasText(d.name, query) || d.browser != nil && d.browser.found(query)
}

type schemaNode struct {
	name         string
	open         bool
	loading      bool
	loaded       bool
	err          error
	tables       []driver.Table
	routines     []driver.Routine
	routinesOpen bool
	// routinesErr is why the routines could not be read, which leaves the tables to show.
	routinesErr   error
	sequences     []string
	sequencesOpen bool
	// sequencesErr is why the sequences could not be read, which leaves the tables to show.
	sequencesErr error
	// triggers are sorted by name, which is what puts those of one name next to each other for their labels.
	triggers     []driver.Trigger
	triggersOpen bool
	// triggersErr is why the triggers could not be read, which leaves the tables to show.
	triggersErr error
	// refreshing and refreshErrs are by the name of a materialized view.
	refreshing map[string]bool
	// refreshErrs is why the last refresh of a view failed, until another of it starts or the view is gone from the tables.
	refreshErrs map[string]error
}

// items builds the tree items of the schemas, inside the item of their connection.
// selected is the key of the table chosen in the whole tree, and prefix what the keys of this connection start with.
// A query that is not "" leaves only what holds it.
func (b *browser) items(c *ui.Context, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	switch {
	case query != "":
		// Only what was found shows.
	case b.err != nil:
		ui.Text(c, errorText(b.err)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
	case len(b.schemas) > 0:
		// Keep displaying known schemas while refreshing.
	case !b.loaded:
		ui.TreeItem(c, locales.SidebarConnectingItem(), nil, nil).Disabled(true)
	default:
		ui.TreeItem(c, locales.SidebarNoSchemas(), nil, nil).Disabled(true)
	}
	for _, n := range b.schemas {
		if n.found(query) {
			b.schemaItem(c, n, selected, prefix, query, actions)
		}
	}
	b.databaseItems(c, selected, prefix, query, actions)
	b.roleItems(c, selected, prefix, query, actions)
}

func (b *browser) databaseItems(c *ui.Context, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// A server without any has no folder, unless it is there to say why they could not be read.
	failed := b.othersErr != nil && query == ""
	if !failed && !slices.ContainsFunc(b.others, func(d *otherDatabase) bool { return d.found(query) }) {
		return
	}
	open, searching := &b.othersOpen, query != ""
	if searching {
		open = new(true)
	}
	folder := ui.TreeItem(c, "", open, func() {
		if failed {
			ui.Text(c, errorText(b.othersErr)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		}
		for _, d := range b.others {
			if d.found(query) {
				b.databaseItem(c, d, selected, prefix, query, actions)
			}
		}
	}).Label(locales.SidebarOtherDatabases())
	chosenLook(c, folder, false)
	folder.Children(func() {
		treeIcon(c, iconFolder, t.TextMuted)
		ui.Text(c, locales.SidebarOtherDatabases()).SingleLine()
	})
	if folder.Clicked() && !searching {
		b.othersOpen = !b.othersOpen
	}
}

func (b *browser) databaseItem(c *ui.Context, d *otherDatabase, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// Opening the item connects, and closing one that failed lets the next opening try again.
	// A search opens the item to show what it found without setting open, so it connects to nothing.
	if d.open && d.browser == nil {
		d.browser = b.other(d.name)
		d.browser.load()
	}
	if !d.open && d.browser != nil && d.browser.err != nil {
		d.browser.close()
		d.browser = nil
	}
	// A database found by its own name shows everything it holds.
	if hasText(d.name, query) {
		query = ""
	}
	open, searching := &d.open, query != ""
	if searching {
		open = new(true)
	}
	item := ui.TreeItem(c, "", open, func() {
		if d.browser != nil {
			// No schema has an empty name and the key of a role has two of these bytes before its name, so the keys of what the database holds cannot be those of what the connection's own does.
			d.browser.items(c, selected, prefix+"\x00\x00\x00"+d.name, query, actions.within(d.name))
		}
	}).Label(d.name)
	chosenLook(c, item, false)
	item.Children(func() {
		treeIcon(c, iconDatabase, t.TextMuted)
		ui.Text(c, d.name).SingleLine()
	})
	refresh := false
	item.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.SidebarNewQuery()).Chosen() {
			actions.newQuery(d.name)
		}
		if m.Item(locales.SidebarRunFile()).Disabled(actions.runFileOn == nil).Chosen() {
			actions.runFileOn(d.name)
		}
		m.Separator()
		if m.Item(locales.SidebarRefresh()).Disabled(d.browser == nil).Chosen() {
			refresh = true
		}
	})
	switch {
	case refresh:
		d.browser.load()
		actions.reread()
	case item.Clicked() && !searching:
		// A click on the name opens the database, not only its arrow.
		d.open = !d.open
	}
}

func (b *browser) roleItems(c *ui.Context, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// A server without any has no folder, unless it is there to say why they could not be read.
	failed := b.rolesErr != nil && query == ""
	if !failed && !slices.ContainsFunc(b.roles, func(r driver.Role) bool { return hasText(roleName(r), query) }) {
		return
	}
	open, searching := &b.rolesOpen, query != ""
	if searching {
		open = new(true)
	}
	folder := ui.TreeItem(c, "", open, func() {
		if failed {
			ui.Text(c, errorText(b.rolesErr)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		}
		for _, r := range b.roles {
			name := roleName(r)
			if !hasText(name, query) {
				continue
			}
			// No schema has an empty name, so the key cannot be that of a table.
			key := prefix + "\x00\x00" + r.Name + "\x00" + r.Host
			item := ui.TreeItem(c, "", nil, nil).Label(name)
			chosenLook(c, item, *selected == key)
			item.Children(func() {
				treeIcon(c, iconRole, t.TextMuted)
				ui.Text(c, r.Name).SingleLine().Shrink(0)
				if r.Host != "" {
					ui.Text(c, "@"+r.Host).SingleLine().TextColor(t.TextMuted)
				}
			})
			open := item.Clicked()
			item.ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.SidebarOpen()).Chosen() {
					open = true
				}
			})
			if open {
				*selected = key
				actions.openRole(r, func(done func(grants string, err error)) { b.grants(r, done) })
			}
		}
	}).Label(locales.SidebarRoles())
	chosenLook(c, folder, false)
	folder.Children(func() {
		treeIcon(c, iconFolder, t.TextMuted)
		ui.Text(c, locales.SidebarRoles()).SingleLine()
	})
	if folder.Clicked() && !searching {
		b.rolesOpen = !b.rolesOpen
	}
}

// roleName is what the tree and a tab call r: its name, and where it connects from in a database that tells users apart by it.
func roleName(r driver.Role) string {
	if r.Host == "" {
		return r.Name
	}
	return r.Name + "@" + r.Host
}

// found reports whether the search finds a schema or a table among those read so far.
// It reads the tables of every schema, so that a table is found wherever it is.
func (b *browser) found(query string) bool {
	found := false
	for _, n := range b.schemas {
		if query != "" && !n.loaded && !n.loading && n.err == nil {
			b.loadTables(n)
		}
		found = found || n.found(query)
	}
	return found || slices.ContainsFunc(b.roles, func(r driver.Role) bool { return hasText(roleName(r), query) }) ||
		slices.ContainsFunc(b.others, func(d *otherDatabase) bool { return d.found(query) })
}

func (n *schemaNode) found(query string) bool {
	if hasText(n.name, query) {
		return true
	}
	for _, table := range n.tables {
		if hasText(table.Name, query) {
			return true
		}
	}
	return slices.ContainsFunc(n.routines, func(r driver.Routine) bool { return hasText(r.Name, query) }) ||
		slices.ContainsFunc(n.sequences, func(name string) bool { return hasText(name, query) }) ||
		slices.ContainsFunc(n.triggers, func(t driver.Trigger) bool { return hasText(t.Name, query) })
}

func (b *browser) schemaItem(c *ui.Context, n *schemaNode, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	if n.open && !n.loaded && !n.loading && n.err == nil {
		b.loadTables(n)
	}
	// A schema found by its own name shows all of its tables.
	if hasText(n.name, query) {
		query = ""
	}
	// What the search found inside shows without changing whether the item is open once the search is over.
	open, searching := &n.open, query != ""
	if searching {
		open = new(true)
	}
	// The rows have no label of the tree's own: the icon goes before the name, where a label would come first.
	schema := ui.TreeItem(c, "", open, func() {
		switch {
		case searching:
			// Only what was found shows.
		case n.err != nil:
			ui.Text(c, errorText(n.err)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		case len(n.tables) > 0:
			// Keep displaying known tables while refreshing.
		case !n.loaded:
			ui.TreeItem(c, locales.SidebarLoading(), nil, nil).Disabled(true)
		default:
			ui.TreeItem(c, locales.SidebarNoTables(), nil, nil).Disabled(true)
		}
		for _, table := range n.tables {
			if !hasText(table.Name, query) {
				continue
			}
			key := prefix + "\x00" + n.name + "\x00" + table.Name
			item := ui.TreeItem(c, "", nil, nil).Label(table.Name)
			chosenLook(c, item, *selected == key)
			color := t.Accent
			switch table.Kind {
			case driver.KindView:
				item.Tooltip(locales.SidebarView())
				color = t.Success
			case driver.KindMaterializedView:
				item.Tooltip(locales.SidebarMaterializedView())
				color = t.Success
			}
			busy := n.refreshing[table.Name]
			item.Children(func() {
				if busy {
					// In the room of the icon, so that the name does not move.
					ui.Row(c).Size(logoSize, logoSize).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
						ui.Spinner(c).FontSize(logoSize).Label(locales.SidebarRefreshing(table.Name))
					})
					ui.Column(c).Width(t.Space(1))
				} else {
					treeIcon(c, iconTable, color)
				}
				ui.Text(c, table.Name).SingleLine()
			})
			open := item.Clicked()
			item.ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.SidebarOpen()).Chosen() {
					open = true
				}
				if m.Item(locales.SidebarDumpTable()).Disabled(actions.dump == nil).Chosen() {
					actions.dump(n.name, table.Name)
				}
				if b.refreshes && table.Kind == driver.KindMaterializedView &&
					m.Item(locales.SidebarRefreshMaterializedView()).Disabled(actions.readOnly || busy).Chosen() {
					b.refresh(n, table.Name)
				}
			})
			if open {
				*selected = key
				actions.openTable(n.name, table.Name)
			}
			if err := n.refreshErrs[table.Name]; err != nil {
				ui.Text(c, errorText(err)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
			}
		}
		b.routineItems(c, n, selected, prefix, query, actions)
		b.sequenceItems(c, n, selected, prefix, query, actions)
		b.triggerItems(c, n, selected, prefix, query, actions)
	}).Label(n.name)
	chosenLook(c, schema, false)
	schema.Children(func() {
		treeIcon(c, iconDatabase, t.Warning)
		ui.Text(c, n.name).SingleLine()
	})
	schema.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.SidebarDiagram()).Chosen() {
			actions.diagram(n.name)
		}
		if m.Item(locales.SidebarDumpSchema()).Disabled(actions.dump == nil).Chosen() {
			actions.dump(n.name, "")
		}
		if actions.runFile != nil && m.Item(locales.SidebarRunFile()).Chosen() {
			actions.runFile(n.name)
		}
	})
	// A click on the name opens the schema, not only its arrow.
	if schema.Clicked() && !searching {
		n.open = !n.open
	}
}

func (b *browser) routineItems(c *ui.Context, n *schemaNode, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// A schema without any has no folder, unless it is there to say why they could not be read.
	failed := n.routinesErr != nil && query == ""
	if !failed && !slices.ContainsFunc(n.routines, func(r driver.Routine) bool { return hasText(r.Name, query) }) {
		return
	}
	open, searching := &n.routinesOpen, query != ""
	if searching {
		open = new(true)
	}
	folder := ui.TreeItem(c, "", open, func() {
		if failed {
			ui.Text(c, errorText(n.routinesErr)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		}
		for _, r := range n.routines {
			if !hasText(r.Name, query) {
				continue
			}
			// No table has a name with this byte, so the key cannot be that of a table.
			key := prefix + "\x00" + n.name + "\x00\x00" + routineKey(r)
			label := r.Name
			if r.Args != "" {
				label += "(" + r.Args + ")"
			}
			item := ui.TreeItem(c, "", nil, nil).Label(label).Tooltip(locales.SidebarFunction())
			if r.Kind == driver.KindProcedure {
				item.Tooltip(locales.SidebarProcedure())
			}
			chosenLook(c, item, *selected == key)
			item.Children(func() {
				treeIcon(c, iconRoutine, t.TextMuted)
				ui.Text(c, r.Name).SingleLine().Shrink(0)
				if r.Args != "" {
					ui.Text(c, "("+r.Args+")").SingleLine().TextColor(t.TextMuted)
				}
			})
			open := item.Clicked()
			item.ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.SidebarOpen()).Chosen() {
					open = true
				}
			})
			if open {
				*selected = key
				actions.openRoutine(n.name, r, func(done func(ddl string, err error)) { b.definition(n.name, r, done) })
			}
		}
	}).Label(locales.SidebarRoutines())
	chosenLook(c, folder, false)
	folder.Children(func() {
		treeIcon(c, iconFolder, t.TextMuted)
		ui.Text(c, locales.SidebarRoutines()).SingleLine()
	})
	if folder.Clicked() && !searching {
		n.routinesOpen = !n.routinesOpen
	}
}

func (b *browser) sequenceItems(c *ui.Context, n *schemaNode, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// A schema without any has no folder, unless it is there to say why they could not be read.
	failed := n.sequencesErr != nil && query == ""
	if !failed && !slices.ContainsFunc(n.sequences, func(name string) bool { return hasText(name, query) }) {
		return
	}
	open, searching := &n.sequencesOpen, query != ""
	if searching {
		open = new(true)
	}
	folder := ui.TreeItem(c, "", open, func() {
		if failed {
			ui.Text(c, errorText(n.sequencesErr)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		}
		for _, name := range n.sequences {
			if !hasText(name, query) {
				continue
			}
			// No table has a name with this byte, and the key of a routine has the digit of its kind after two of them, where this has a third, so the key cannot be that of either.
			key := prefix + "\x00" + n.name + "\x00\x00\x00" + name
			item := ui.TreeItem(c, "", nil, nil).Label(name).Tooltip(locales.SidebarSequence())
			chosenLook(c, item, *selected == key)
			item.Children(func() {
				treeIcon(c, iconSequence, t.TextMuted)
				ui.Text(c, name).SingleLine()
			})
			open := item.Clicked()
			item.ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.SidebarOpen()).Chosen() {
					open = true
				}
			})
			if open {
				*selected = key
				actions.openSequence(n.name, name, func(done func(ddl string, err error)) { b.sequence(n.name, name, done) })
			}
		}
	}).Label(locales.SidebarSequences())
	chosenLook(c, folder, false)
	folder.Children(func() {
		treeIcon(c, iconFolder, t.TextMuted)
		ui.Text(c, locales.SidebarSequences()).SingleLine()
	})
	if folder.Clicked() && !searching {
		n.sequencesOpen = !n.sequencesOpen
	}
}

func (b *browser) triggerItems(c *ui.Context, n *schemaNode, selected *string, prefix, query string, actions treeActions) {
	t := c.Theme()
	// A schema without any has no folder, unless it is there to say why they could not be read.
	failed := n.triggersErr != nil && query == ""
	if !failed && !slices.ContainsFunc(n.triggers, func(tr driver.Trigger) bool { return hasText(tr.Name, query) }) {
		return
	}
	open, searching := &n.triggersOpen, query != ""
	if searching {
		open = new(true)
	}
	folder := ui.TreeItem(c, "", open, func() {
		if failed {
			ui.Text(c, errorText(n.triggersErr)).TextColor(t.Danger).Padding(t.Space(1), t.Space(2)).Selectable()
		}
		for i, tr := range n.triggers {
			if !hasText(tr.Name, query) {
				continue
			}
			// No table has a name with this byte, and the keys of a routine and of a sequence have fewer of them after the schema, so the key cannot be that of any.
			key := prefix + "\x00" + n.name + "\x00\x00\x00\x00" + triggerKey(tr)
			label := triggerLabel(n.triggers, i)
			item := ui.TreeItem(c, "", nil, nil).Label(label).Tooltip(locales.SidebarTriggerTable(tr.Table))
			chosenLook(c, item, *selected == key)
			item.Children(func() {
				treeIcon(c, iconTrigger, t.TextMuted)
				ui.Text(c, label).SingleLine()
			})
			open := item.Clicked()
			item.ContextMenu(func(m *ui.Menu) {
				if m.Item(locales.SidebarOpen()).Chosen() {
					open = true
				}
			})
			if open {
				*selected = key
				actions.openTrigger(n.name, tr, func(done func(ddl string, err error)) { b.trigger(n.name, tr, done) })
			}
		}
	}).Label(locales.SidebarTriggers())
	chosenLook(c, folder, false)
	folder.Children(func() {
		treeIcon(c, iconFolder, t.TextMuted)
		ui.Text(c, locales.SidebarTriggers()).SingleLine()
	})
	if folder.Clicked() && !searching {
		n.triggersOpen = !n.triggersOpen
	}
}

// triggers are sorted by name, as Conn.Triggers promises, so those of one name are next to each other.
func triggerLabel(triggers []driver.Trigger, i int) string {
	tr := triggers[i]
	if i > 0 && triggers[i-1].Name == tr.Name || i+1 < len(triggers) && triggers[i+1].Name == tr.Name {
		return locales.SidebarTriggerOn(tr.Name, tr.Table)
	}
	return tr.Name
}

// load reads the schema list, connecting first if needed, while preserving which schemas are open.
func (b *browser) load() {
	if b.loading {
		return
	}
	b.loading = true
	go func() {
		var names []string
		var roles []driver.Role
		var rolesErr error
		var others []string
		var othersErr error
		var activity, locks bool
		var refreshes bool
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			_, activity = conn.(driver.Activity)
			_, locks = conn.(driver.Locks)
			_, refreshes = conn.(driver.Refreshing)
			names, err = conn.Schemas(ctx)
			return err
		})
		// A server that lists its schemas and not its roles or its databases still shows its schemas.
		if err == nil && !b.nested {
			rolesErr = b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
				roles, err = conn.Roles(ctx)
				return err
			})
			othersErr = b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
				if reaching, ok := conn.(driver.Reaching); ok {
					others, err = reaching.OtherDatabases(ctx)
				}
				return err
			})
		}
		b.update(func() {
			b.loading, b.err = false, err
			if err == nil {
				b.setSchemas(names)
				b.roles, b.rolesErr = roles, rolesErr
				b.setOthers(others)
				b.othersErr = othersErr
				b.activity, b.locks, b.refreshes = activity, locks, refreshes
			}
		})
	}()
}

func (b *browser) setSchemas(names []string) {
	first := !b.loaded
	b.loaded = true
	old := map[string]*schemaNode{}
	for _, n := range b.schemas {
		old[n.name] = n
	}
	b.schemas = make([]*schemaNode, len(names))
	for i, name := range names {
		n := old[name]
		if n == nil {
			n = &schemaNode{name: name}
		}
		n.loaded, n.err = false, nil
		b.schemas[i] = n
	}
	if first && len(b.schemas) > 0 {
		b.schemas[0].open = true
	}
}

// setOthers keeps the databases that are open as they are, and closes those the server no longer has.
func (b *browser) setOthers(names []string) {
	old := map[string]*otherDatabase{}
	for _, d := range b.others {
		old[d.name] = d
	}
	b.others = make([]*otherDatabase, len(names))
	for i, name := range names {
		d := old[name]
		if d == nil {
			d = &otherDatabase{name: name}
		}
		delete(old, name)
		b.others[i] = d
	}
	for _, d := range old {
		if d.browser != nil {
			d.browser.close()
		}
	}
}

func (b *browser) loadTables(n *schemaNode) {
	n.loading = true
	go func() {
		var tables []driver.Table
		var routines []driver.Routine
		var routinesErr error
		var sequences []string
		var sequencesErr error
		var triggers []driver.Trigger
		var triggersErr error
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			if tables, err = conn.Tables(ctx, n.name); err != nil {
				return err
			}
			// A server that lists its tables and not its routines, its sequences or its triggers, as one too old for the query, still shows its tables.
			routines, routinesErr = conn.Routines(ctx, n.name)
			sequences, sequencesErr = conn.Sequences(ctx, n.name)
			triggers, triggersErr = conn.Triggers(ctx, n.name)
			return nil
		})
		b.update(func() {
			n.loading, n.loaded, n.err, n.tables, n.routines, n.routinesErr = false, err == nil, err, tables, routines, routinesErr
			n.sequences, n.sequencesErr = sequences, sequencesErr
			n.triggers, n.triggersErr = triggers, triggersErr
			maps.DeleteFunc(n.refreshErrs, func(name string, _ error) bool {
				return !slices.ContainsFunc(tables, func(t driver.Table) bool { return t.Name == name })
			})
		})
	}()
}

// It is called on the UI thread, and takes as long as the database does: closing the browser is what stops it.
func (b *browser) refresh(n *schemaNode, name string) {
	if n.refreshing == nil {
		n.refreshing = map[string]bool{}
	}
	n.refreshing[name] = true
	delete(n.refreshErrs, name)
	go func() {
		err := b.session(0, func(ctx context.Context, conn driver.Conn) error {
			return conn.(driver.Refreshing).Refresh(ctx, n.name, name)
		})
		b.update(func() {
			delete(n.refreshing, name)
			if err != nil {
				if n.refreshErrs == nil {
					n.refreshErrs = map[string]error{}
				}
				n.refreshErrs[name] = err
			}
		})
	}()
}

// done is called on the UI thread.
func (b *browser) grants(r driver.Role, done func(grants string, err error)) {
	go func() {
		var grants string
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			grants, err = conn.Grants(ctx, r)
			return err
		})
		b.update(func() { done(grants, err) })
	}()
}

// routineKey tells r from the other routines of its schema, of which a function and a procedure can have one name.
func routineKey(r driver.Routine) string {
	return strconv.Itoa(int(r.Kind)) + "\x00" + r.Name + "\x00" + r.Args
}

// done is called on the UI thread.
func (b *browser) definition(schema string, r driver.Routine, done func(ddl string, err error)) {
	go func() {
		var ddl string
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			ddl, err = conn.Definition(ctx, schema, r)
			return err
		})
		b.update(func() { done(ddl, err) })
	}()
}

// done is called on the UI thread.
func (b *browser) sequence(schema, name string, done func(ddl string, err error)) {
	go func() {
		var ddl string
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			ddl, err = conn.Sequence(ctx, schema, name)
			return err
		})
		b.update(func() { done(ddl, err) })
	}()
}

// triggerKey tells t from the other triggers of its schema, of which two on different tables can have one name.
func triggerKey(t driver.Trigger) string {
	return t.Name + "\x00" + t.Table
}

// done is called on the UI thread.
func (b *browser) trigger(schema string, t driver.Trigger, done func(ddl string, err error)) {
	go func() {
		var ddl string
		err := b.withConn(func(ctx context.Context, conn driver.Conn) (err error) {
			ddl, err = conn.Trigger(ctx, schema, t)
			return err
		})
		b.update(func() { done(ddl, err) })
	}()
}

func (b *browser) withConn(fn func(ctx context.Context, conn driver.Conn) error) error {
	return b.session(treeTimeout, fn)
}

// treeTimeout is how long the tree waits for the database to answer one of its questions, and for a session to open.
const treeTimeout = 15 * time.Second

// session gives fn the session of the tree, opened first if needed, once whatever else uses it is done.
// fn has limit from then on, or until the browser is closed when limit is 0.
func (b *browser) session(limit time.Duration, fn func(ctx context.Context, conn driver.Conn) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	life := cmp.Or(b.ctx, context.Background())
	// Opening and asking whether the session still answers are bounded whatever fn is given.
	bounded, cancel := context.WithTimeout(life, cmp.Or(limit, treeTimeout))
	defer cancel()
	ctx := bounded
	if limit == 0 {
		ctx = life
	}
	// A browser that is closing has canceled what ran, which leaves no session: what waited behind it must not open another.
	if b.closed || life.Err() != nil {
		return context.Canceled
	}
	if b.conn == nil {
		conn, err := b.open(bounded)
		if err != nil {
			return err
		}
		b.conn = conn
	}
	err := fn(ctx, b.conn)
	if err != nil && b.conn.Ping(bounded) != nil {
		b.conn.Close()
		b.conn = nil
	}
	return err
}

// close waits for any ongoing load to finish before closing the connection, and closes the other databases with it.
// The browser is not used again. It is called on the UI thread.
func (b *browser) close() {
	if b.stop != nil {
		b.stop()
	}
	for _, d := range b.others {
		if d.browser != nil {
			d.browser.close()
		}
	}
	go func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.closed = true
		if b.conn != nil {
			b.conn.Close()
			b.conn = nil
		}
	}()
}
