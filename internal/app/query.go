package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

const (
	// maxRows is how many rows are kept of the result of a query, which is read to its end unless its rows are scanned at a cost.
	// The config file can name another.
	maxRows = 1000
	// tablePage is how many rows of a table are asked for at a time, unless the config file names another.
	tablePage = 100
	// loadAhead is how many rows before the last one read the table shows when the next page is asked for.
	loadAhead = 20
)

// QueryPane is a SQL editor with the result of its last run below it.
type QueryPane struct {
	// drv reads the text of a query as the pane's database does. It is nil for a connection of a kind the app has no driver for, whose queries fail as they connect.
	drv driver.Driver
	// Connection and Address name the database the pane runs on, shown beside the Run button.
	Connection, Address string
	// Color marks the pane as its connection's, when it is not the zero color.
	Color ui.Color
	// ReadOnly says the connection takes no writes, so the rows shown are not offered for editing.
	ReadOnly bool
	// aside is set while the pane shows beside the one in front, which alone takes the shortcuts of the window, and the keyboard as it comes into view.
	aside bool
	// grab is set for the frames in which the editor is to take the keyboard from wherever it is.
	grab bool
	// history, if not nil, is where the queries run by hand are kept, shared by the tabs of the connection.
	history     *history
	historyOpen bool
	// saved, if not nil, is the queries saved by name, of which the pane shows those of its connection, as every tab of it does.
	saved     *savedQueries
	savedOpen bool
	// savedName is the name of the saved query the pane last took its text from, or saved to, which the next save suggests, or "".
	savedName string
	savedAsk  savedAsk
	// gone, if not nil, reports that the pane's connection is no longer in the config file.
	// Such a pane saves no query: it would be kept under a name no connection has.
	gone func() bool
	// Trailing builds what goes at the end of the toolbar, as the switch between the views of a table.
	Trailing func(c *ui.Context)
	// Complete offers completions for the caret at offset of text through show, which it can call later, on the UI thread.
	Complete func(text string, offset int, show func(start int, items []editor.Completion))
	// dotted is set by a dot typed, until the next build offers completions after it.
	dotted bool
	// marked is what the tint of the statement to run was last worked out for, to do it again only when one of them changes.
	marked struct {
		version  uint64
		caret    int
		selected bool
		color    ui.Color
	}
	// failed is the mark in the editor of where the last run went wrong, and the version of the text it was made for.
	failed struct {
		marked  bool
		version uint64
	}

	// open connects to the database. It is called on the first run and after the connection is lost.
	open func(ctx context.Context) (driver.Conn, error)
	// update runs fn on the UI thread and redraws, as Window.Update does.
	update func(fn func())
	// saveFile asks where to save a file named name, and returns "" when the user cancels. Without it the pane offers no export.
	saveFile func(name string) (string, error)
	// jobs runs an export, as the one long task the app runs at a time.
	jobs *jobs
	// notifier is told of the end of a query run by hand, under note, the ID of the pane's notifications.
	notifier *notifier
	note     string

	// table is the table the pane was opened for, whose rows can be edited, or nil for a blank query.
	table *tableRef
	// follow opens the rows of table in schema that cond, a condition of SQL, holds for.
	follow func(schema, table, cond string)

	editor *editor.State
	// wide is the width the editor had in the frame before, which its find bar fits itself to, and 0 before the first.
	wide float32
	// font is the font of the pane's editors, read as each is built, or nil for the toolkit's own.
	font *ui.Font
	// keys are the keys of the pane's actions, read as it is built, or nil for those the actions have by themselves.
	keys *keymap
	// limits are how many rows the pane reads, read as each run starts, so that a result already shown keeps what it has.
	// nil, or a zero field, is maxRows and tablePage.
	limits *config.Results
	split  float32
	// inspector shows the whole value of a cell of the result.
	inspector inspector

	running bool
	cancel  context.CancelFunc
	// result is the one of results that shows, and set its place among them.
	result  *result
	results []*result
	set     int
	runs    int
	sorted  sorted

	// session is held by the goroutine using conn.
	session sync.Mutex
	conn    driver.Conn
	// closing is set when the connection is to be closed once the running query ends.
	closing bool
}

// result represents the last result set produced by a single execution, or an error.
type result struct {
	// sql is the query that produced the result.
	sql     string
	cols    []driver.Column
	columns []ui.TableColumn
	rows    [][]driver.Value
	// total counts the rows read of a result, including those that were not kept.
	total   int
	command string
	// elapsed is what reading the result took.
	// In a run of several, it starts where the result before it ended, unless the server held the results back: it is then the time of the run.
	elapsed time.Duration
	// run is the time of the whole run that gave the result.
	run time.Duration
	err error
	// several is set on the result a run of several statements ended at, whose error shows with its time.
	several bool

	// query is what was asked of the pane's table to get the rows, with its keys, or nil for the result of a query written by hand.
	query *driver.Query
	// into is the table of SQL the rows are of, or nil where they are of none: the result of a query, or rows that are no table's.
	into *into
	// more is set while the table may have rows after these, which the next page asks for.
	more bool
	// pageErr is what stopped a page after the first, whose rows stay as they are.
	pageErr error
	// loading is set while the next page is being read.
	loading bool
	// stopped is set when rows were left unread: the pages of a table given up before the last, or more than a result keeps.
	stopped bool

	table ui.ListState
	// chosen holds the rows chosen by their place among those shown, and row is the one the keys move from.
	chosen ui.Selection[int]
	row    int
	// edits is nil for a result that cannot be edited.
	edits *edits
	// links holds the foreign key of each column that has one, for a result of the pane's table.
	links map[int]*link
	// plan is the tree the rows tell, for a result that is the plan of a query, or nil for any other.
	plan *plan
	// sort is the order the header shows, the first column sorted by first, and sortWas the one the rows are in.
	sort, sortWas []ui.SortOrder
	// id keys the table so that each result starts with fresh scroll and column state.
	id int
}

func NewQueryPane(drv driver.Driver, open func(ctx context.Context) (driver.Conn, error), update func(fn func())) *QueryPane {
	buf := editor.NewBuffer("")
	buf.SetLanguage(editor.LanguageNamed("SQL"))
	p := &QueryPane{
		drv:       drv,
		open:      open,
		update:    update,
		split:     40,
		inspector: inspector{split: 68},
		editor: &editor.State{
			Buffer:      buf,
			Label:       "SQL",
			Placeholder: "SELECT …",
		},
	}
	p.editor.OnCompletion = func(r editor.CompletionRequest) { p.offer(r.Offset) }
	// The editor asks for completions as a word is typed, and a dot starts no word: it is asked for here, once the dot is in the text.
	p.editor.OnInput = func(ev ui.InputEvent) bool {
		p.dotted = ev.Kind == ui.InputText && ev.Text == "."
		return false
	}
	p.editor.RenderFindBar = p.findBar
	return p
}

// The zero fields of font, as a nil font, leave the toolkit's own.
// bindings are given on every build, as the keys a keymap takes from the editors change when the config file is read again.
func code(c *ui.Context, st *editor.State, font *ui.Font, bindings []editor.Binding) ui.Element {
	st.Bindings = bindings
	if font != nil {
		st.Font = *font
	}
	// The caret is the color of the text it writes, where the toolkit's is the accent.
	if st.Theme == nil {
		st.Theme = &editor.Theme{}
	}
	st.Theme.Cursor = c.Theme().Text
	return editor.View(c, st)
}

// noBars turns off the bars of an editor that find a text or go to a line, for one too small to hold them.
var noBars = []editor.Binding{
	{Mods: ui.Cmd, Key: ui.KeyF, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Alt, Key: ui.KeyF, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyH, Command: editor.NoCommand},
	{Mods: ui.Ctrl, Key: ui.KeyG, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Alt, Key: ui.KeyL, Command: editor.NoCommand},
	// Ctrl+H finds and replaces on Windows and Linux, where Cmd is Ctrl.
	{Mods: ui.Cmd, Key: ui.KeyH, Command: editor.NoCommand},
}

// SetTable makes p the pane of the table t, read under cond, and its editor the field of the condition.
func (p *QueryPane) SetTable(t *tableRef, cond string) {
	p.table = t
	e := p.editor
	e.Label, e.Placeholder = locales.TableFilter(), locales.TableFilter()
	e.LineNumbers, e.NoFolding, e.NoActiveLine, e.NoScrollbars, e.FitContent = editor.LineNumbersOff, true, true, true, true
	// Enter reads the rows, unless it chooses a completion. Shift+Enter still opens a line, for a long condition.
	dot := e.OnInput
	e.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 && !t.suggesting {
			p.Reload()
			return true
		}
		return dot(ev)
	}
	e.RenderCompletions = func(c *ui.Context, panel ui.Element, m *editor.CompletionMenu) {
		t.suggesting = true
		editor.DefaultCompletions(c, panel, m)
	}
	p.setCondition(cond)
}

// setCondition puts cond in the field as the user would write it, and reads the rows under it from the next time on.
func (p *QueryPane) setCondition(cond string) {
	p.table.where = cond
	if cond != "" {
		cond = "WHERE " + cond
	}
	p.editor.Buffer.Set(cond)
}

// condition returns the condition text holds, which is written after the word WHERE as in a query.
// The word may be left out.
func condition(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 5 && strings.EqualFold(text[:5], "WHERE") && (len(text) == 5 || !isWordByte(text[5])) {
		text = strings.TrimSpace(text[5:])
	}
	return text
}

// isWordByte reports whether c can be part of a name written without quotes, which the word WHERE ends before.
func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// offer shows the completions for the caret at offset, when they come, unless the text has changed by then.
func (p *QueryPane) offer(offset int) {
	if p.Complete == nil {
		return
	}
	// The condition of a table is completed as the end of the query it is of, which names the table its columns are of.
	lead := ""
	if t := p.table; t != nil {
		lead = "SELECT * FROM " + t.drv.QuoteIdent(t.table) + " "
		if t.schema != "" {
			lead = "SELECT * FROM " + t.drv.QuoteIdent(t.schema) + "." + t.drv.QuoteIdent(t.table) + " "
		}
	}
	text := p.editor.Buffer.String()
	// A condition written without its word would have its first name read as another name of the table.
	if p.table != nil && condition(text) == strings.TrimSpace(text) {
		lead += "WHERE "
	}
	version := p.editor.Buffer.Version()
	p.Complete(lead+text, len(lead)+offset, func(start int, items []editor.Completion) {
		if p.editor.Buffer.Version() == version {
			// A start below 0 stands for the word at the caret.
			if start >= 0 {
				start = max(start-len(lead), 0)
			}
			p.editor.ShowCompletions(start, items)
		}
	})
}

func (p *QueryPane) View(c *ui.Context) {
	t := c.Theme()
	if p.dotted {
		p.dotted = false
		if at := p.editor.Cursor(); at > 0 && p.editor.Buffer.Slice(at-1, at) == "." {
			p.offer(at)
		}
	}
	if p.table == nil {
		p.markTarget(t.Accent.Alpha(0.09))
	}
	// The editor would move the mark with an edit, and the place of an error is of the text that ran.
	if p.failed.marked && p.failed.version != p.editor.Buffer.Version() {
		p.clearError()
	}
	keys := p.keys.orDefault()
	for _, act := range actions {
		if p.aside || act.pane == nil {
			continue
		}
		if fn := act.pane(p); fn != nil {
			for _, k := range keys.of[act.name] {
				c.OnWindowShortcut(k.mods, k.key, fn)
			}
		}
	}

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			if p.table != nil {
				primaryIconButton(c, iconReload, locales.TableReload()).Tooltip(locales.TableReloadTip()).Disabled(p.busy() || p.unsaved()).OnClick(p.Reload)
			} else {
				primaryIconButton(c, iconRun, locales.QueryRun()).Tooltip(locales.QueryRunTip()).Disabled(p.busy() || p.unsaved()).OnClick(p.run)
				iconButton(c, iconRunAll, locales.QueryRunAll()).Tooltip(locales.QueryRunAllTip()).Disabled(p.busy() || p.unsaved()).OnClick(p.runAll)
			}
			if p.busy() {
				iconButton(c, iconStop, locales.CommonCancel()).OnClick(p.cancelRun)
			}
			if p.Connection != "" {
				ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center).Shrink(0).Children(func() {
					if p.Color != (ui.Color{}) {
						colorDot(c, p.Color)
					}
					ui.Text(c, p.Connection).FontSize(smallText).FontWeight(600).SingleLine()
				})
				if p.ReadOnly {
					ui.Row(c).Padding(1, t.Space(2)).Radius(999).Shrink(0).Border(1, t.Border).Children(func() {
						ui.Text(c, locales.QueryReadOnly()).FontSize(tinyText).TextColor(t.TextMuted).SingleLine()
					})
				}
				ui.Text(c, p.Address).FontSize(smallText).TextColor(t.TextMuted).SingleLine()
			}
			ui.Spacer(c)
			// The history and the saved queries hold queries written by hand, which the tab of a table has none of.
			if p.table == nil {
				p.savedButton(c)
				p.historyButton(c)
			}
			if p.Trailing != nil {
				p.Trailing(c)
			}
		})
		if p.table != nil {
			if p.table.paged {
				p.filterView(c)
			}
			hairline(c)
			ui.Column(c).Grow(1).FillWidth().Children(func() { p.resultView(c) })
		} else {
			hairline(c)
			split(c, func(first, second func()) ui.Element { return ui.SplitVerticalPercent(c, &p.split, first, second) }, func() {
				ed := code(c, p.editor, p.font, keys.editor).Fill()
				p.wide = ed.Bounds().W
				switch {
				case p.grab:
					ed.Focus()
				case !p.aside:
					ed.AutoFocus()
				}
			}, func() {
				p.resultView(c)
			}).Grow(1).FillWidth()
		}
		hairline(c)
		p.statusView(c)
	})
}

// filterView builds the field of the condition the rows of the pane's table are read under: the pane's editor, so that it colors and completes SQL as the editor of a query does.
// It is a pill as the address of a browser is, apart from the bar above it.
func (p *QueryPane) filterView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Padding(t.Space(1), t.Space(3), t.Space(2.5), t.Space(3)).Children(func() {
		pill := ui.Row(c).Grow(1).MinWidth(0).MinHeight(fieldHeight).Padding(t.Space(1.5), t.Space(3)).AlignItems(ui.Center).Radius(fieldRadius)
		// A shade of the text in place of a border: deeper under the pointer, and deeper still while the field is typed in.
		shade := float32(0.06)
		switch {
		case p.editor.Focused():
			shade = 0.12
		case pill.Hovered():
			shade = 0.09
		}
		// The shade shows through the editor, which would fill itself with the color of the window.
		theme := editor.DefaultTheme(t)
		theme.Background = t.Text.Alpha(0)
		p.editor.Theme = theme
		// The completions say that they show by being built, in the editor below.
		p.table.suggesting = false
		pill.Background(t.Text.Alpha(shade)).Gap(t.Space(2)).Children(func() {
			// A field of one line has no room for the bars that find a text or go to a line.
			code(c, p.editor, p.font, p.keys.orDefault().field).Grow(1).MinWidth(0)
			p.queryButton(c)
		})
	})
}

// queryButton builds the button that shows the whole query of the rows on screen, of which the field holds only the condition.
// It is the query that reads them all at once, in the order they are in, whatever pages they came in.
func (p *QueryPane) queryButton(c *ui.Context) {
	t := c.Theme()
	tr := p.table
	// Nothing was asked where the session could not be opened.
	shown := p.result != nil && p.result.query != nil && p.result.sql != ""
	b := toggleButton(c, iconCode, locales.TableQuery(), tr.queryOpen).Tooltip(locales.TableQueryTip()).Disabled(!shown).OnClick(func() {
		if tr.queryOpen = !tr.queryOpen; tr.queryOpen {
			all := *p.result.query
			all.Limit, all.Offset = max(len(p.result.rows), p.pageRows()), 0
			sql, paged := p.drv.Select(all)
			if !paged {
				sql = p.result.sql
			}
			buf := editor.NewBuffer(sql)
			buf.SetLanguage(editor.LanguageNamed("SQL"))
			tr.query = &editor.State{Buffer: buf, Label: locales.TableQuery(), ReadOnly: true, FitContent: true, SoftWrap: true, NoActiveLine: true, NoFolding: true, LineNumbers: editor.LineNumbersOff}
		}
	})
	ui.Popover(c, b, &tr.queryOpen, func() {
		ui.Row(c).Width(520).Padding(t.Space(2)).Gap(t.Space(2)).AlignItems(ui.Start).Children(func() {
			ui.Scroll(c).Grow(1).MinWidth(0).MaxHeight(320).Children(func() {
				code(c, tr.query, p.font, p.keys.orDefault().field).FillWidth()
			})
			iconButton(c, iconCopy, locales.TableQueryCopy()).OnClick(func() { c.WriteClipboard(tr.query.Buffer.String()) })
		})
	})
}

func (p *QueryPane) resultView(c *ui.Context) {
	if len(p.results) < 2 {
		p.setView(c)
		return
	}
	// A run of several statements shows the result of each behind a tab, numbered as the statements came.
	ui.Column(c).Fill().Children(func() {
		labels := make([]string, len(p.results))
		for i := range labels {
			labels[i] = locales.ResultSet(i + 1)
		}
		ui.Tabs(c, &p.set, labels...).FontSize(smallText).Shrink(0)
		p.result = p.results[p.set]
		p.setView(c)
	})
}

// setView builds the rows of the result that shows.
func (p *QueryPane) setView(c *ui.Context) {
	r := p.result
	switch {
	case r == nil || len(r.columns) == 0:
		ui.Column(c).Fill()
	case r.planned():
		p.planView(c, r)
	case p.inspector.open || r.edits != nil && r.edits.doc != nil:
		split(c, func(first, second func()) ui.Element { return ui.SplitPercent(c, &p.inspector.split, first, second) }, func() { p.rowsView(c, r) }, func() { p.inspectorView(c, r) }).Fill()
	default:
		p.rowsView(c, r)
	}
}

// rowsView builds the table of the rows of r.
func (p *QueryPane) rowsView(c *ui.Context, r *result) {
	p.inherit(r)
	c.Key(r.id)
	r.table.Selection, r.table.Selected, r.table.CellSelect = &r.chosen, &r.row, true
	// A wash of the accent rather than a solid block: the cells keep their own text colors,
	// which also tell NULLs and pending edits apart, and the cursor's border stays visible on it.
	t := c.Theme()
	r.table.CellsStyle = ui.CellsStyle{
		Cell:     t.Accent.Alpha(0.16),
		CellText: t.Accent,
		Row:      t.Accent.Alpha(0.05),
	}
	r.table.RowHeight = rowHeight
	r.table.SortBy = &r.sort
	// The rows stay as they are while a commit runs, which ends by reading them again.
	editing := r.edits != nil && !p.running
	r.table.CellMenu = p.cellMenu(c, r, editing)
	// The numbers of the rows come before the columns of the result, so the table counts each of those one further than the result does.
	columns := append([]ui.TableColumn{numbers(r.shown())}, r.columns...)
	// onNumber is set when a number was double clicked, which the table reports as it does one on a cell.
	onNumber := false
	table := ui.Table(c, &r.table, columns, r.shown(), func(row, col int) {
		if col == 0 {
			// The table builds only the rows in view, so building one near the end means the user scrolled there.
			if row >= r.shown()-loadAhead {
				p.loadMore()
			}
			// Over the room the table leaves on the two sides of the cell too, so that the whole of the cell is the number's.
			number := ui.Row(c).Grow(1).Height(rowHeight).Margin(0, -numberPad/2).Padding(0, numberPad/2).Justify(ui.End).AlignItems(ui.Center)
			number.Children(func() {
				ui.Text(c, strconv.Itoa(row+1)).TextColor(t.TextMuted).Font(monospace).FontSize(smallText).SingleLine()
			})
			if number.RowDoubleClicked() {
				onNumber = true
			}
			return
		}
		p.cellView(c, r, cell{row, col - 1})
	}).Fill()
	// A cell edited in the grid has the keys, and copies its own text. One edited in the value panel leaves the rows theirs.
	if r.table.Shortcut(c, ui.Cmd, ui.KeyC) && (r.edits == nil || !r.edits.editing || r.edits.doc != nil) {
		if rows, cols := r.chosenCells(cell{}, false); len(rows) > 0 && len(cols) > 0 {
			c.WriteClipboard(r.clip(rows, cols, formatTSV, false))
		}
	}
	if !slices.Equal(r.sort, r.sortWas) {
		p.sortBy(c, r)
	}
	if r.edits != nil && r.edits.back {
		r.edits.back = false
		r.table.Focus(c)
	}
	// A double click or Enter edits the cell the keys are on. A double click on a number is on no cell.
	if col, err := strconv.Atoi(r.table.Cells.Cursor); editing && err == nil && table.Submitted() && !onNumber {
		p.beginEdit(r, cell{r.row, col})
	}
}

// unsaved reports whether the result shown has edits, or a text typed in the value panel and not applied, which another run would lose.
func (p *QueryPane) unsaved() bool {
	if p.result == nil || p.result.edits == nil {
		return false
	}
	e := p.result.edits
	return e.count() > 0 || e.doc != nil && e.doc.typed()
}

func (p *QueryPane) statusView(c *ui.Context) {
	t := c.Theme()
	bar := ui.Row(c).FillWidth().MinHeight(rowHeight).Shrink(0).Padding(t.Space(0.5), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center)
	bar.FontSize(smallText).Children(func() {
		switch r := p.result; {
		case p.running:
			ui.Spinner(c)
			ui.Text(c, locales.QueryRunning()).TextColor(t.TextMuted)
		case r == nil:
			ui.Text(c, locales.QueryReady()).TextColor(t.TextMuted)
		case r.err != nil:
			text := ui.Text(c, errorText(r.err)).TextColor(t.Danger).Selectable()
			if r.several {
				// A long error gives way, so that the time stays in the window.
				text.MinWidth(0)
				ui.Text(c, formatElapsed(r.elapsed)).TextColor(t.TextMuted).Shrink(0)
			}
		default:
			if r.loading {
				ui.Spinner(c)
			}
			switch {
			case r.pageErr != nil:
				ui.Text(c, errorText(r.pageErr)).TextColor(t.Danger).Selectable().Grow(1).MinWidth(0)
			case r.edits != nil && r.edits.err != nil:
				ui.Text(c, errorText(r.edits.err)).TextColor(t.Danger).Selectable().Grow(1).MinWidth(0)
			case p.table != nil && r.edits == nil && len(r.columns) > 0:
				ui.Text(c, r.summary()+" · "+locales.QueryReadOnly()).TextColor(t.TextMuted).Grow(1)
			default:
				ui.Text(c, r.summary()).TextColor(t.TextMuted).Grow(1)
			}
			if r.plan != nil {
				toggleButton(c, iconPlan, locales.PlanTree(), r.planned()).Tooltip(locales.PlanTreeTip()).OnClick(func() { r.plan.rows = !r.plan.rows })
			}
			// The value panel is of a cell of the rows, which a tree has none of.
			if len(r.columns) > 0 && !r.planned() {
				toggleButton(c, iconPanel, locales.ResultValue(), p.inspector.open).Tooltip(locales.ResultValueTip()).OnClick(func() {
					if p.inspector.open {
						p.closeValue(r)
					} else {
						p.inspector.open = true
					}
				})
			}
			if len(r.columns) > 0 && p.saveFile != nil {
				p.exportButton(c)
			}
			if r.edits != nil {
				p.editBar(c, r)
			}
		}
	})
}

// run executes the selected text, or the statement the caret is in when nothing is selected.
func (p *QueryPane) run() {
	if sel := p.editor.Selection(); sel.Start() != sel.End() {
		p.start(p.editor.Buffer.Slice(sel.Start(), sel.End()), sel.Start())
		return
	}
	sql := p.editor.Buffer.String()
	if at, ok := statementAt(p.statements(sql), sql, p.editor.Cursor()); ok {
		p.start(sql[at.Start:at.End], at.Start)
	}
}

// statements returns where each statement of sql is.
// Without a driver to tell, the whole text is one, so that running it says what is wrong with the connection.
func (p *QueryPane) statements(sql string) []driver.Span {
	if p.drv == nil {
		return []driver.Span{{Start: 0, End: len(sql)}}
	}
	return p.drv.Statements(sql)
}

func (p *QueryPane) runAll() {
	p.start(p.editor.Buffer.String(), 0)
}

// markTarget tints the statement that run would execute, where the text holds several and it is not plain which.
func (p *QueryPane) markTarget(color ui.Color) {
	version, caret := p.editor.Buffer.Version(), p.editor.Cursor()
	sel := p.editor.Selection()
	selected := sel.Start() != sel.End()
	if p.marked.version == version && p.marked.caret == caret && p.marked.selected == selected && p.marked.color == color {
		return
	}
	p.marked.version, p.marked.caret, p.marked.selected, p.marked.color = version, caret, selected, color
	p.editor.TextBackgrounds = nil
	sql := p.editor.Buffer.String()
	all := p.statements(sql)
	if at, ok := statementAt(all, sql, caret); ok && !selected && len(all) > 1 {
		p.editor.TextBackgrounds = []editor.TextBackground{{Start: at.Start, End: at.End, Color: color}}
	}
}

// start runs sql, which the user wrote in the editor from the byte from on, shows its results and keeps it in the history.
func (p *QueryPane) start(sql string, from int) {
	if p.busy() || p.unsaved() || strings.TrimSpace(sql) == "" {
		return
	}
	p.clearError()
	version := p.editor.Buffer.Version()

	at := time.Now()
	several := len(p.statements(sql)) > 1
	// Taken here, as the limits belong to the UI thread.
	keep := p.rowLimit()
	w := work{conn: p.Connection, began: p.notifier.clock(), id: p.note, done: queryDone, failed: locales.NotifyQueryFailed}
	p.begin(func(ctx context.Context) []*result { return p.execute(ctx, sql, keep) }, func(r *result) {
		r.several = several
		p.record(sql, at, r, r.run)
		p.markError(r.err, sql, from, version)
		// A pane that is closing belongs to a tab that is gone, which a click on a notification could not show.
		if !p.closing {
			p.notifier.ended(w, r.err)
		}
	})
}

// Reload reads the rows of the pane's table again from the first, under the condition its field holds and in the order it has.
// Edits not yet committed would be lost to them, so it waits for those.
func (p *QueryPane) Reload() {
	if p.table == nil || p.busy() || p.unsaved() {
		return
	}
	p.table.where = condition(p.editor.Buffer.String())
	p.loadTable(p.pageRows(), false)
}

// loadTable reads the first limit rows of the pane's table, in place of those shown, whose columns keep their widths.
// stay leaves the rows where the user scrolled them to, and they start at the first otherwise.
func (p *QueryPane) loadTable(limit int, stay bool) {
	if p.table == nil || p.busy() || p.unsaved() {
		return
	}
	p.sorted.from, p.sorted.stay = p.result, stay
	t := p.table
	q := driver.Query{Schema: t.schema, Table: t.table, Where: t.where, Order: t.order, Limit: limit}
	// Taken here, as the pane's fields belong to the UI thread.
	editable, keep := !p.ReadOnly, p.rowLimit()
	p.begin(func(ctx context.Context) []*result {
		start := time.Now()
		r, err := p.readTable(ctx, q, editable, keep)
		r.err, r.elapsed = err, time.Since(start)
		p.dropDeadConn(err)
		return []*result{r}
	}, func(*result) {})
}

// begin runs run off the UI thread, holding the session, and shows the results it returns, of which there is at least one.
// done is then called on the UI thread with the one that shows.
func (p *QueryPane) begin(run func(ctx context.Context) []*result, done func(r *result)) {
	ctx, cancel := context.WithCancel(context.Background())
	p.running, p.cancel = true, cancel
	// The rows the value panel edits a cell of are about to be replaced. Nothing was typed in it, as a text typed holds a read back.
	// The keyboard stays where it is, as in the field of the condition that asked for the read.
	if r := p.result; r != nil && r.edits != nil && r.edits.doc != nil {
		r.endEdit(false)
	}
	// The query it shows is of rows about to be replaced.
	if p.table != nil {
		p.table.queryOpen = false
	}
	go func() {
		p.session.Lock()
		rs := run(ctx)
		p.session.Unlock()
		p.update(func() {
			for _, r := range rs {
				p.runs++
				r.id = p.runs
			}
			// The last shows first: it is where the run ended, and so where what went wrong is said.
			r := rs[len(rs)-1]
			p.running, p.results, p.set, p.result = false, rs, len(rs)-1, r
			done(r)
			p.settle()
		})
	}()
}

func (p *QueryPane) rowLimit() int {
	if p.limits != nil && p.limits.MaxRows > 0 {
		return p.limits.MaxRows
	}
	return maxRows
}

func (p *QueryPane) pageRows() int {
	if p.limits != nil && p.limits.PageRows > 0 {
		return p.limits.PageRows
	}
	return tablePage
}

func (p *QueryPane) busy() bool {
	return p.running || p.result != nil && p.result.loading
}

// settle follows a run or a page read, which ends the query.
func (p *QueryPane) settle() {
	if p.closing {
		p.closing = false
		p.closeConn()
		return
	}
	p.cancelRun()
	p.cancel = nil
}

// loadMore asks for the next rows of the table shown, when it may have more.
func (p *QueryPane) loadMore() {
	if r := p.result; !p.running && r != nil && !r.loading && r.query != nil && r.more {
		p.nextPage(r)
	}
}

// nextPage reads the rows of the table that come after those of r, and puts them at its end.
func (p *QueryPane) nextPage(r *result) {
	q := *r.query
	q.Limit, q.Offset = p.pageRows(), len(r.rows)
	sql, _ := p.drv.Select(q)
	ctx, cancel := context.WithCancel(context.Background())
	r.loading, p.cancel = true, cancel
	go func() {
		p.session.Lock()
		err := p.connect(ctx)
		var rows [][]driver.Value
		if err == nil {
			_, rows, _, err = p.page(ctx, sql, 0)
		}
		p.dropDeadConn(err)
		p.session.Unlock()
		p.update(func() {
			r.loading = false
			r.rows = append(r.rows, rows...)
			r.more = err == nil && len(rows) == q.Limit
			// A page that failed says why in place of the count of the rows read so far, which stay, and no other is asked for.
			if err != nil {
				r.pageErr, r.stopped = err, true
			}
			p.settle()
		})
	}()
}

func (p *QueryPane) SetText(sql string) {
	p.editor.Buffer.Set(sql)
}

// Close cancels the running query and closes the connection.
// The pane connects again if it runs another query.
func (p *QueryPane) Close() {
	if p.busy() {
		p.closing = true
		p.cancelRun()
		return
	}
	p.closeConn()
}

func (p *QueryPane) closeConn() {
	conn := p.conn
	p.conn = nil
	if conn == nil {
		return
	}
	go func() {
		p.session.Lock()
		defer p.session.Unlock()
		conn.Close()
	}()
}

func (p *QueryPane) cancelRun() {
	if p.cancel != nil {
		p.cancel()
	}
}

// execute returns the result of each statement of sql, and at least one.
// The error of a run that failed is in the last.
func (p *QueryPane) execute(ctx context.Context, sql string, keep int) []*result {
	rs, batched, err := p.read(ctx, sql, keep)
	rs[len(rs)-1].err = err
	var run time.Duration
	for _, r := range rs {
		run += r.elapsed
	}
	for _, r := range rs {
		r.run = run
		// When a result arrived says nothing of its statement where the server held them back, so each shows the time of the run.
		if batched {
			r.elapsed = run
		}
	}
	p.dropDeadConn(err)
	return rs
}

// dropDeadConn closes the connection if err came from losing it, so that the next run connects again.
func (p *QueryPane) dropDeadConn(err error) {
	if err != nil && p.conn != nil && !p.alive() {
		p.conn.Close()
		p.conn = nil
	}
}

// connect opens the pane's connection where it has none. It runs off the UI thread, holding the session.
func (p *QueryPane) connect(ctx context.Context) error {
	if p.conn != nil {
		return nil
	}
	conn, err := p.open(ctx)
	p.conn = conn
	return err
}

// page runs sql, which the app wrote to read rows of a table, and returns them: all of them, or the first limit unless it is 0.
// more is set where rows were left unread.
func (p *QueryPane) page(ctx context.Context, sql string, limit int) (cols []driver.Column, rows [][]driver.Value, more bool, err error) {
	res, err := p.conn.Query(ctx, sql)
	if err != nil {
		return nil, nil, false, err
	}
	if res.NextResultSet() {
		cols = res.Columns()
		for res.Next() {
			if limit > 0 && len(rows) == limit {
				more = true
				break
			}
			rows = append(rows, res.Row())
		}
	}
	_, err = finish(res)
	return cols, rows, more, err
}

// readTable reads the rows q asks for of the pane's table. It runs off the UI thread, holding the session.
func (p *QueryPane) readTable(ctx context.Context, q driver.Query, editable bool, keep int) (*result, error) {
	r := &result{row: -1}
	if err := p.connect(ctx); err != nil {
		return r, err
	}
	// Without the table's keys the rows still show, read-only, with no key to follow and in no order that is settled.
	info, _ := p.conn.Describe(ctx, q.Schema, q.Table)
	if info != nil {
		for _, col := range info.Columns {
			if col.PrimaryKey {
				q.Keys = append(q.Keys, col.Name)
			}
		}
	}
	var paged bool
	r.sql, paged = p.drv.Select(q)
	r.query = &q
	// A database that takes no page is not one of SQL, whose rows no INSERT puts back.
	if paged {
		r.into = &into{drv: p.drv, table: p.drv.QuoteIdent(q.Schema) + "." + p.drv.QuoteIdent(q.Table)}
	}
	// A database that takes no page is not read past what a result keeps.
	limit := 0
	if !paged {
		limit = keep
	}
	cols, rows, stopped, err := p.page(ctx, r.sql, limit)
	if err != nil {
		return r, err
	}
	r.setColumns(cols)
	r.rows, r.stopped = rows, stopped
	r.more = paged && len(rows) == q.Limit
	if info != nil {
		r.links = newLinks(info, r.cols)
		if editable {
			r.edits = newEdits(p.table, info, r.cols)
		}
	}
	return r, nil
}

// read times each result as it reads it, from the end of the one before it, or from the start of the run for the first.
// Where the text goes to the server in one piece, that is when a statement's result arrived, not how long the server took over it.
// batched is set where even that says nothing, as the server held the results back to the end of the run.
func (p *QueryPane) read(ctx context.Context, sql string, keep int) (rs []*result, batched bool, err error) {
	mark := time.Now()
	lap := func() time.Duration {
		was := mark
		mark = time.Now()
		return mark.Sub(was)
	}
	r := &result{sql: sql, row: -1}
	if err := p.connect(ctx); err != nil {
		r.elapsed = lap()
		return []*result{r}, false, err
	}
	res, err := p.conn.Query(ctx, sql)
	if err != nil {
		r.elapsed = lap()
		return []*result{r}, false, err
	}
	// Rows scanned out of a database at a cost each are not read on to be counted: reading stops at what a result keeps.
	scan, _ := res.(driver.Scanning)
	if b, ok := res.(driver.Batched); ok {
		batched = b.Batched()
	}
	for res.NextResultSet() {
		r := &result{sql: sql, row: -1}
		r.setColumns(res.Columns())
		for res.Next() {
			if r.total == keep && scan != nil && scan.Scanning() {
				r.stopped = true
				break
			}
			if r.total < keep {
				r.rows = append(r.rows, res.Row())
			}
			r.total++
		}
		r.command = res.Command()
		r.plan = planOf(p.drv, r)
		r.elapsed = lap()
		rs = append(rs, r)
	}
	err = res.Close()
	// The statement that failed has a result of its own, to say so without taking the place of the last that ran.
	if err != nil || len(rs) == 0 {
		rs = append(rs, r)
	}
	// What ending the run took goes to its last result, so that the times add up to that of the run.
	rs[len(rs)-1].elapsed += lap()
	return rs, batched, err
}

func finish(res driver.Results) (command string, err error) {
	command = res.Command()
	for res.NextResultSet() {
	}
	return command, res.Close()
}

// numberDigit is the width of a digit of the number of a row, in the font and the size the cells are drawn in, rounded up.
// numberPad is what the table leaves on the two sides of a cell together, which is the toolkit's to decide: a toolkit that leaves more cuts the numbers short.
// numbersID is the ID of the column, which no column of a result has, as theirs are numbers.
const (
	numberDigit = 8
	numberPad   = 20
	numbersID   = "#"
)

// numbers is the column that numbers the rows shown from 1, as wide as the number of the last of them.
// It is a column of row headers: a click on a number chooses its whole row, and no sort, move or resize is its to take.
func numbers(rows int) ui.TableColumn {
	// Never narrower than two digits, so that a result of a few rows has a column to click.
	digits := max(len(strconv.Itoa(rows)), 2)
	return ui.TableColumn{ID: numbersID, Width: float32(digits*numberDigit + numberPad), Align: ui.End, Fixed: true, RowHeader: true}
}

func (r *result) setColumns(cols []driver.Column) {
	r.cols = cols
	r.columns = make([]ui.TableColumn, len(cols))
	for i, col := range cols {
		r.columns[i] = ui.TableColumn{Title: col.Name, ID: strconv.Itoa(i), Width: 160, MinWidth: 40, Sortable: true}
		if col.Kind == driver.KindNumber {
			r.columns[i].Align = ui.End
		}
	}
}

func (p *QueryPane) alive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return p.conn.Ping(ctx) == nil
}

func (r *result) summary() string {
	return r.outcome() + " · " + formatElapsed(r.elapsed)
}

func (r *result) outcome() string {
	switch {
	case len(r.columns) == 0:
		return cmp.Or(r.command, locales.ResultDone())
	case r.planned():
		return locales.PlanSteps(r.plan.steps)
	case r.total > len(r.rows):
		return locales.ResultShowingFirst(len(r.rows), r.total)
	case r.more:
		return locales.ResultRowsOrMore(len(r.rows))
	case r.stopped:
		return locales.ResultStopped(len(r.rows))
	default:
		return locales.ResultRows(len(r.rows))
	}
}

func errorText(err error) string {
	if errors.Is(err, context.Canceled) {
		return locales.QueryCanceled()
	}
	var de *driver.Error
	if !errors.As(err, &de) {
		return err.Error()
	}
	s := locales.QueryError(de.Message)
	if de.Detail != "" {
		s += " · " + de.Detail
	}
	if de.Hint != "" {
		s += " · " + locales.QueryHint(de.Hint)
	}
	return s
}

// group formats n with thousands separators.
func group(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func formatElapsed(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}
