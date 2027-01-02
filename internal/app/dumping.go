package app

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// dumper asks what to dump, runs each dump with the database's own tool, and shows how it goes at the foot of the sidebar.
type dumper struct {
	connections *connections
	update      func(fn func())
	jobs        *jobs
	// saveFile asks where to save a file named name, and returns "" when the user cancels.
	saveFile func(name string) (string, error)
	// run is (*tools.Dumper).Run, which a test replaces so as to start no program.
	run      func(tool *tools.Dumper, ctx context.Context, program, path string, o tools.DumpOptions, written *atomic.Int64) (int64, error)
	notifier *notifier

	// asking is set while the dialog shows, and form holds what it edits.
	asking bool
	form   *dumpForm
	// programs keeps the path typed for each tool, for the next dump of this run of the app.
	programs map[string]string
}

type dumpForm struct {
	conf config.Connection
	// database is the one of the server that holds what to dump.
	database string
	tool     *tools.Dumper
	// schema is what to dump, and table narrows it to one table when not "".
	schema string
	table  string

	program string
	content tools.Content
	// custom is set for an archive in the tool's own format, which takes neither drop, the extras of SQL alone nor gzip: they keep what they were set to, for a change back to SQL.
	custom bool
	drop   bool
	extras []bool
	// gzip is set when the file is to be compressed, which a name ending in .gz does.
	gzip bool

	// tables are those of the schema, to choose from, and checked says which are chosen.
	tables  []driver.Table
	checked []bool
	loading bool
	// err is why the dump cannot start, or why the tables could not be listed.
	err string
}

// ask asks how to dump table of schema, or the whole schema when table is "", in database of conn, which is "" for the connection's own.
func (d *dumper) ask(conn, database, schema, table string) {
	conf, ok := d.connections.conf(conn)
	tool := tools.Dumpers[conf.Kind]
	if !ok || tool == nil {
		return
	}
	f := &dumpForm{conf: conf, database: cmp.Or(database, conf.Database), tool: tool, schema: schema, table: table, extras: make([]bool, len(tool.Extras))}
	for i, extra := range tool.Extras {
		f.extras[i] = extra.Default
	}
	f.program = d.programs[tool.Name]
	if f.program == "" {
		program, err := tools.Find(tool.Name, d.connections.tools[tool.Name])
		if err != nil {
			f.err = locales.ToolEnterPath(err.Error())
		}
		f.program = program
	}
	d.form, d.asking = f, true

	if table != "" {
		return
	}
	f.loading = true
	go func() {
		tables, err := d.listTables(conn, database, schema)
		d.update(func() {
			f.loading = false
			if err != nil {
				f.err = locales.DumpListFailed(errorText(err))
				return
			}
			f.tables, f.checked = tables, make([]bool, len(tables))
			for i := range f.checked {
				f.checked[i] = true
			}
		})
	}()
}

func (d *dumper) listTables(conn, database, schema string) ([]driver.Table, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := d.connections.dial(ctx, conn, database)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return dumped(ctx, c, schema)
}

// dumped returns what a dump of some of schema chooses from.
// Not the tables of the tree where the database's program takes more by name: what is left out of the list is left out of such a dump.
func dumped(ctx context.Context, c driver.Conn, schema string) ([]driver.Table, error) {
	if d, ok := c.(driver.Dumping); ok {
		return d.Dumped(ctx, schema)
	}
	return c.Tables(ctx, schema)
}

func (d *dumper) dialog(c *ui.Context) {
	f := d.form
	if f == nil {
		return
	}
	t := c.Theme()
	dialog(c, &d.asking, 480, func() {
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, locales.DumpTitle(f.target())).FontSize(16).Bold()
			ui.Text(c, f.conf.Name+" · "+f.address()).TextColor(t.TextMuted).FontSize(12)
		})

		programField(c, f.tool.Name, &f.program)

		ui.RadioGroup(c, func() {
			radio(c, &f.content, tools.StructureAndData, locales.DumpStructureAndData())
			radio(c, &f.content, tools.StructureOnly, locales.DumpStructureOnly())
			radio(c, &f.content, tools.DataOnly, locales.DumpDataOnly())
		}).Label(locales.DumpContent())

		if f.tool.Custom {
			ui.RadioGroup(c, func() {
				radio(c, &f.custom, false, locales.DumpFormatSQL())
				radio(c, &f.custom, true, locales.DumpFormatCustom())
			}).Label(locales.DumpFormat())
		}

		ui.Column(c).Gap(t.Space(1)).Children(func() {
			if !f.tool.NoDrop && !f.custom {
				check(c, &f.drop, locales.DumpDrop())
			}
			for i, extra := range f.tool.Extras {
				if extra.WholeSchema && f.table != "" || extra.SQLOnly && f.custom {
					continue
				}
				check(c, &f.extras[i], extra.Label)
			}
			// The tool compresses an archive itself.
			if !f.custom {
				check(c, &f.gzip, locales.DumpGzip())
			}
		})

		if f.table == "" {
			f.tablesView(c)
		}
		if f.err != "" {
			ui.Text(c, f.err).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { d.asking = false })
			primaryButton(c, locales.DumpStart()).Disabled(f.loading).OnClick(d.start)
		})
	})
}

func (f *dumpForm) tablesView(c *ui.Context) {
	t := c.Theme()
	// The list gives way to a low window, so that the buttons under it stay in it.
	ui.Column(c).Gap(t.Space(1)).Shrink(1).MinHeight(0).Children(func() {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, locales.DumpTables()).Bold()
			ui.Spacer(c)
			button(c, locales.DumpAll()).OnClick(func() { f.checkAll(true) })
			button(c, locales.DumpNone()).OnClick(func() { f.checkAll(false) })
		})
		if f.loading {
			ui.Text(c, locales.CommonLoading()).TextColor(t.TextMuted)
			return
		}
		ui.Scroll(c).FillWidth().Height(160).Shrink(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(t.Space(1)).Children(func() {
				for i, table := range f.tables {
					check(c, &f.checked[i], table.Name)
				}
			})
		})
	})
}

func (f *dumpForm) checkAll(on bool) {
	for i := range f.checked {
		f.checked[i] = on
	}
}

func (f *dumpForm) address() string {
	conf := f.conf
	conf.Database = f.database
	return address(conf)
}

func (f *dumpForm) target() string {
	if f.table != "" {
		return f.schema + "." + f.table
	}
	return f.schema
}

func (f *dumpForm) options() (tools.DumpOptions, bool) {
	o := tools.DumpOptions{
		Target:  target(f.conf, f.database),
		Schema:  f.schema,
		Content: f.content,
		Drop:    f.drop && !f.custom,
		Extras:  map[string]bool{},
		Custom:  f.custom,
	}
	for i, extra := range f.tool.Extras {
		o.Extras[extra.Key] = f.extras[i]
	}
	if f.table != "" {
		o.Tables = []string{f.table}
		return o, true
	}
	// With every table chosen the schema is dumped as a whole, which also takes what belongs to no table.
	all := true
	for i, table := range f.tables {
		if f.checked[i] {
			o.Tables = append(o.Tables, table.Name)
		} else {
			all = false
		}
	}
	switch {
	case all:
		o.Tables = nil
	case len(o.Tables) == 0:
		return o, false
	}
	return o, true
}

func (d *dumper) start() {
	f := d.form
	f.program = strings.TrimSpace(f.program)
	if _, err := tools.Find(f.tool.Name, f.program); err != nil || f.program == "" {
		f.err = locales.ToolEnterPathOf(f.tool.Name)
		if err != nil && f.program != "" {
			f.err = err.Error() + "."
		}
		return
	}
	o, ok := f.options()
	if !ok {
		f.err = locales.DumpChooseTable()
		return
	}
	path, err := d.saveFile(f.fileName())
	if err != nil {
		f.err = err.Error()
		return
	}
	if path == "" {
		return
	}
	path = f.saved(path)
	label := f.target()
	w := work{
		conn:   f.conf.Name,
		began:  d.notifier.clock(),
		done:   func(time.Duration) string { return locales.NotifyDumpDone(filepath.Base(path)) },
		failed: locales.NotifyDumpFailed,
	}
	var written atomic.Int64
	started := d.jobs.start(task{
		label:    locales.DumpRunning(label),
		progress: func() (string, float64) { return formatBytes(written.Load()), -1 },
		path:     path,
		canceled: locales.DumpCanceled(label),
		run: func(ctx context.Context) (string, string, error) {
			if err := d.connections.reach(ctx, f.conf, &o.Target); err != nil {
				return "", "", err
			}
			n, err := d.run(f.tool, ctx, f.program, path, o, &written)
			return locales.DumpDone(label, filepath.Base(path), formatBytes(n)), path, err
		},
		done: func(err error) { d.notifier.ended(w, err) },
	})
	if !started {
		f.err = locales.JobWritesFile(filepath.Base(path))
		return
	}
	if d.programs == nil {
		d.programs = map[string]string{}
	}
	d.programs[f.tool.Name] = f.program
	d.asking = false
}

// fileName is the name the dump is suggested to be saved under.
func (f *dumpForm) fileName() string {
	name := fileName(f.conf.Name + "-" + f.target())
	switch {
	case f.custom:
		return name + ".dump"
	case f.gzip:
		return name + ".sql.gz"
	}
	return name + ".sql"
}

// saved is where the dump goes for the path the user chose: a dump to compress takes the ending that compresses it, if the user took it off.
func (f *dumpForm) saved(path string) string {
	if f.gzip && !f.custom && !strings.HasSuffix(strings.ToLower(path), ".gz") {
		return path + ".gz"
	}
	return path
}

// fileName replaces what a file name cannot hold everywhere.
func fileName(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, s)
}

func formatBytes(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
}
