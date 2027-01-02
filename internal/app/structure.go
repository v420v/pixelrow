package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// structure shows the columns, indexes and foreign keys of one table.
type structure struct {
	// dial opens a connection used for one load, so the view never waits for the tab's own session.
	dial   func(ctx context.Context) (driver.Conn, error)
	update func(fn func())
	schema string
	table  string
	// trailing builds what goes at the end of the bar, as the switch between the views of a table.
	trailing func(c *ui.Context)

	started bool
	loading bool
	err     error
	info    *driver.TableInfo
	// size is nil, with no sizeErr, when the database gives no sizes or the table stores nothing: the view then has no section for them.
	size *driver.TableSize
	// sizeErr is why the sizes could not be read, beside a structure that was.
	sizeErr error

	columns ui.ListState
	indexes ui.ListState
	keys    ui.ListState
	ddl     *editor.State
	// font is the font of the DDL, read as it is built, or nil for the toolkit's own.
	font *ui.Font
	// keymap has the keys the DDL leaves to the actions of the app, or is nil for those the actions have by themselves.
	keymap *keymap
}

func (s *structure) view(c *ui.Context) {
	t := c.Theme()
	if !s.started {
		s.started = true
		s.load()
	}

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2), 0, t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.schema+"."+s.table).FontSize(smallText).FontWeight(600).Font(monospace).SingleLine()
			iconButton(c, iconReload, locales.StructureReload()).Disabled(s.loading).OnClick(s.load)
			if s.loading {
				ui.Spinner(c)
			}
			ui.Spacer(c)
			if s.trailing != nil {
				s.trailing(c)
			}
		})
		hairline(c)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(t.Space(4), t.Space(3)).Gap(t.Space(2)).Children(func() {
				switch {
				case s.err != nil:
					ui.Text(c, errorText(s.err)).TextColor(t.Danger).Selectable()
				case s.info != nil:
					s.infoView(c)
				}
			})
		})
	})
}

func (s *structure) infoView(c *ui.Context) {
	t := c.Theme()
	info := s.info
	text := func(v string) { ui.Text(c, v).Font(monospace).FontSize(smallText).SingleLine().Selectable() }
	first := true
	section := func(title string, n int) bool {
		// Room above each section but the first sets them apart, where a line between them would add weight.
		label := heading(c, title)
		if !first {
			label.Margin(t.Space(4), 0, 0, 0)
		}
		first = false
		if n == 0 {
			ui.Text(c, locales.StructureNone()).FontSize(smallText).TextColor(t.TextMuted)
		}
		return n > 0
	}
	for _, state := range []*ui.ListState{&s.columns, &s.indexes, &s.keys} {
		state.RowHeight = rowHeight
	}

	sized := s.size != nil || s.sizeErr != nil
	if sized {
		section(strings.ToUpper(locales.StructureSize()), 1)
		s.sizeView(c)
	}

	if section(strings.ToUpper(locales.StructureColumns()), len(info.Columns)) {
		cols := []ui.TableColumn{{Title: locales.StructureName(), Width: 220}, {Title: locales.StructureType(), Width: 200}, {Title: locales.StructureNullable(), Width: 90}, {Title: locales.StructureDefault(), Width: 280}, {Title: locales.StructureKey(), Width: 80}}
		ui.Table(c, &s.columns, cols, len(info.Columns), func(row, col int) {
			column := info.Columns[row]
			switch col {
			case 0:
				text(column.Name)
			case 1:
				text(column.Type)
			case 2:
				text(yesNo(column.Nullable))
			case 3:
				if !column.Default.Null {
					text(column.Default.Text)
				}
			case 4:
				if column.PrimaryKey {
					text(locales.StructurePrimary())
				}
			}
		}).FillWidth()
	}

	if section(strings.ToUpper(locales.StructureIndexes()), len(info.Indexes)) {
		cols := []ui.TableColumn{{Title: locales.StructureName(), Width: 280}, {Title: locales.StructureColumns(), Width: 320}, {Title: locales.StructureKind(), Width: 100}}
		if sized {
			cols = append(cols, ui.TableColumn{Title: locales.StructureSize(), Width: 100})
		}
		ui.Table(c, &s.indexes, cols, len(info.Indexes), func(row, col int) {
			index := info.Indexes[row]
			switch col {
			case 0:
				text(index.Name)
			case 1:
				text(index.Columns)
			case 2:
				switch {
				case index.Primary:
					text(locales.StructurePrimary())
				case index.Unique:
					text(locales.StructureUnique())
				}
			case 3:
				text(s.indexSize(index.Name))
			}
		}).FillWidth()
	}

	if section(strings.ToUpper(locales.StructureForeignKeys()), len(info.ForeignKeys)) {
		cols := []ui.TableColumn{{Title: locales.StructureName(), Width: 280}, {Title: locales.StructureColumns(), Width: 220}, {Title: locales.StructureReferences(), Width: 360}}
		ui.Table(c, &s.keys, cols, len(info.ForeignKeys), func(row, col int) {
			key := info.ForeignKeys[row]
			switch col {
			case 0:
				text(key.Name)
			case 1:
				text(key.Columns)
			case 2:
				text(key.RefSchema + "." + key.RefTable + " (" + key.RefColumns + ")")
			}
		}).FillWidth()
	}

	if s.ddl != nil {
		heading(c, "DDL").Margin(t.Space(4), 0, 0, 0)
		code(c, s.ddl, s.font, s.keymap.orDefault().editor).FillWidth()
	}
}

// unknown stands for a figure the database does not give.
const unknown = "—"

func (s *structure) sizeView(c *ui.Context) {
	t := c.Theme()
	if s.sizeErr != nil {
		ui.Text(c, errorText(s.sizeErr)).FontSize(smallText).TextColor(t.Danger).Selectable()
		return
	}
	bytes := func(f driver.Figure) string {
		if !f.Known {
			return unknown
		}
		return formatBytes(f.N)
	}
	ui.Row(c).Gap(t.Space(8)).Children(func() {
		for _, f := range []struct{ label, value string }{
			{locales.StructureRows(), estimate(s.size.Rows)},
			{locales.StructureData(), bytes(s.size.Data)},
			{locales.StructureIndexes(), bytes(s.size.Indexes)},
			{locales.StructureTotal(), bytes(s.size.Total)},
		} {
			ui.Column(c).Gap(t.Space(1)).Children(func() {
				ui.Text(c, f.label).FontSize(smallText).TextColor(t.TextMuted).SingleLine()
				ui.Text(c, f.value).Font(monospace).FontSize(smallText).SingleLine().Selectable()
			})
		}
	})
}

// estimate writes a number of rows the database did not count, which the ~ says.
func estimate(rows driver.Figure) string {
	if !rows.Known {
		return unknown
	}
	return "~" + group(int(rows.N))
}

func (s *structure) indexSize(name string) string {
	if s.size == nil {
		return unknown
	}
	n, ok := s.size.Index[name]
	if !ok {
		return unknown
	}
	return formatBytes(n)
}

func (s *structure) load() {
	if s.loading {
		return
	}
	s.loading = true
	go func() {
		info, size, sizeErr, err := s.describe()
		s.update(func() {
			s.loading, s.err = false, err
			if err != nil {
				return
			}
			s.info, s.ddl = info, nil
			s.size, s.sizeErr = size, sizeErr
			if info.DDL != "" {
				buf := editor.NewBuffer(info.DDL)
				buf.SetLanguage(editor.LanguageNamed("SQL"))
				s.ddl = &editor.State{Buffer: buf, Label: "DDL", ReadOnly: true, FitContent: true, SoftWrap: true, NoActiveLine: true}
			}
		})
	}()
}

// sizeErr is apart from err, so that a table whose sizes cannot be read still shows its structure.
func (s *structure) describe() (info *driver.TableInfo, size *driver.TableSize, sizeErr, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := s.dial(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	defer conn.Close()
	info, err = conn.Describe(ctx, s.schema, s.table)
	if err != nil {
		return nil, nil, nil, err
	}
	if sizes, ok := conn.(driver.Sizes); ok {
		size, sizeErr = sizes.Size(ctx, s.schema, s.table)
	}
	return info, size, sizeErr, nil
}

func yesNo(b bool) string {
	if b {
		return locales.StructureYes()
	}
	return locales.StructureNo()
}
