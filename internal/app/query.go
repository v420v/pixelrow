package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// maxRows is how many rows are kept of a result that is read to its end.
const maxRows = 1000

const (
	// pageSize is how many rows of a streamed result are read at a time.
	pageSize = 500
	// loadAhead is how many rows before the last one loaded the table shows when the next page is read.
	loadAhead = 100
	// idleLimit is how long a streamed result stays open without being read.
	// An open result holds its locks on the server, so it is not left open for good.
	idleLimit = 5 * time.Minute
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
	// history, if not nil, is where the queries run by hand are kept, shared by the tabs of the connection.
	history     *history
	historyOpen bool
	// Wash, if not nil, paints over a bar of the pane, whose color is base, what the app's other panels are painted with.
	Wash func(bar ui.Element, base ui.Color)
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

	// open connects to the database. It is called on the first run and after the connection is lost.
	open func(ctx context.Context) (driver.Conn, error)
	// update runs fn on the UI thread and redraws, as Window.Update does.
	update func(fn func())
	// saveFile asks where to save a file named name, and returns "" when the user cancels. Without it the pane offers no export.
	saveFile func(name string) (string, error)
	// jobs runs an export, as the one long task the app runs at a time.
	jobs *jobs

	// table is the table the pane was opened for, whose rows can be edited, or nil for a blank query.
	table *tableRef
	// follow opens the rows of table in schema that cond, a condition of SQL, holds for.
	follow func(schema, table, cond string)

	editor *editor.State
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

	// session is held by the goroutine using conn or a result's stream.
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
	// total counts the rows of a result read to its end, including those past maxRows that were not kept.
	total   int
	command string
	elapsed time.Duration
	err     error

	// stream is the result still open on the server, while rows remain to read.
	stream driver.Results
	// loading is set while the next page is being read.
	loading bool
	// stopped is set when the stream was closed before its last row.
	stopped bool
	idle    *time.Timer

	table ui.ListState
	// chosen holds the rows chosen by their place among those shown, and row is the one the keys move from.
	chosen ui.Selection[int]
	row    int
	// edits is nil for a result that cannot be edited.
	edits *edits
	// links holds the foreign key of each column that has one, for a result of the pane's table.
	links map[int]*link
	// sort is the order the header shows, and sortWas the one the rows are in.
	sort, sortWas ui.SortOrder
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
			// Cmd+Enter and Cmd+Shift+Enter run the query instead of opening a line below or above.
			Bindings: []editor.Binding{
				{Mods: ui.Cmd, Key: ui.KeyEnter, Command: editor.NoCommand},
				{Mods: ui.Cmd | ui.Shift, Key: ui.KeyEnter, Command: editor.NoCommand},
			},
		},
	}
	p.editor.OnCompletion = func(r editor.CompletionRequest) { p.offer(r.Offset) }
	// The editor asks for completions as a word is typed, and a dot starts no word: it is asked for here, once the dot is in the text.
	p.editor.OnInput = func(ev ui.InputEvent) bool {
		p.dotted = ev.Kind == ui.InputText && ev.Text == "."
		return false
	}
	return p
}

// offer shows the completions for the caret at offset, when they come, unless the text has changed by then.
func (p *QueryPane) offer(offset int) {
	if p.Complete == nil {
		return
	}
	version := p.editor.Buffer.Version()
	p.Complete(p.editor.Buffer.String(), offset, func(start int, items []editor.Completion) {
		if p.editor.Buffer.Version() == version {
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
	p.markTarget(t.Accent.Alpha(0.09))
	c.OnWindowShortcut(ui.Cmd, ui.KeyEnter, p.run)
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyEnter, p.runAll)
	c.OnWindowShortcut(ui.Cmd, ui.KeyS, p.commit)

	ui.Column(c).Fill().Children(func() {
		bar := ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2)).Gap(t.Space(2)).AlignItems(ui.Center)
		// A faint wash of the connection's color over the whole bar tells where the query runs without shouting it.
		if p.Color != (ui.Color{}) {
			bar.Background(p.Color.Alpha(0.08))
		}
		bar.Children(func() {
			primaryIconButton(c, iconRun, locales.QueryRun()).Tooltip(locales.QueryRunTip()).Disabled(p.busy() || p.unsaved()).OnClick(p.run)
			iconButton(c, iconRunAll, locales.QueryRunAll()).Tooltip(locales.QueryRunAllTip()).Disabled(p.busy() || p.unsaved()).OnClick(p.runAll)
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
			p.historyButton(c)
			if p.Trailing != nil {
				p.Trailing(c)
			}
		})
		hairline(c)
		ui.SplitVerticalPercent(c, &p.split, func() {
			editor.View(c, p.editor).Fill().AutoFocus()
		}, func() {
			p.resultView(c)
		}).Grow(1).FillWidth()
		hairline(c)
		p.statusView(c)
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
	case p.inspector.open:
		ui.SplitPercent(c, &p.inspector.split, func() { p.rowsView(c, r) }, func() { p.inspectorView(c, r) }).Fill()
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
	r.table.Sort = &r.sort
	// The rows stay as they are while a commit runs, which ends by reading them again.
	editing := r.edits != nil && !p.running
	r.table.CellMenu = p.cellMenu(c, r, editing)
	table := ui.Table(c, &r.table, r.columns, r.shown(), func(row, col int) {
		// The table builds only the rows in view, so building one near the end means the user scrolled there.
		if col == 0 && row >= r.shown()-loadAhead {
			p.loadMore()
		}
		p.cellView(c, r, cell{row, col})
	}).Fill()
	if r.table.Shortcut(c, ui.Cmd, ui.KeyC) && (r.edits == nil || !r.edits.editing) {
		if rows, cols := r.chosenCells(cell{}, false); len(rows) > 0 && len(cols) > 0 {
			c.WriteClipboard(r.clip(rows, cols, formatTSV, false))
		}
	}
	if r.sort != r.sortWas {
		p.sortBy(c, r)
	}
	// A double click or Enter edits the cell the keys are on.
	if col, err := strconv.Atoi(r.table.Cells.Cursor); editing && err == nil && table.Submitted() {
		r.beginEdit(cell{r.row, col})
	}
}

// unsaved reports whether the result shown has edits, which another run would lose.
func (p *QueryPane) unsaved() bool {
	return p.result != nil && p.result.edits.count() > 0
}

func (p *QueryPane) statusView(c *ui.Context) {
	t := c.Theme()
	bar := ui.Row(c).FillWidth().MinHeight(rowHeight).Shrink(0).Padding(t.Space(0.5), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface)
	if p.Wash != nil {
		p.Wash(bar, t.Surface)
	}
	bar.FontSize(smallText).Children(func() {
		switch r := p.result; {
		case p.running:
			ui.Spinner(c)
			ui.Text(c, locales.QueryRunning()).TextColor(t.TextMuted)
		case r == nil:
			ui.Text(c, locales.QueryReady()).TextColor(t.TextMuted)
		case r.err != nil:
			ui.Text(c, errorText(r.err)).TextColor(t.Danger).Selectable()
		default:
			if r.loading {
				ui.Spinner(c)
			}
			switch {
			case r.edits != nil && r.edits.err != nil:
				ui.Text(c, errorText(r.edits.err)).TextColor(t.Danger).Selectable().Grow(1).MinWidth(0)
			case p.table != nil && r.edits == nil && len(r.columns) > 0:
				ui.Text(c, r.summary()+" · "+locales.QueryReadOnly()).TextColor(t.TextMuted).Grow(1)
			default:
				ui.Text(c, r.summary()).TextColor(t.TextMuted).Grow(1)
			}
			if len(r.columns) > 0 {
				toggleButton(c, iconPanel, locales.ResultValue(), p.inspector.open).Tooltip(locales.ResultValueTip()).OnClick(func() { p.inspector.open = !p.inspector.open })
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
		p.start(p.editor.Buffer.Slice(sel.Start(), sel.End()), true)
		return
	}
	sql := p.editor.Buffer.String()
	if at, ok := statementAt(p.statements(sql), sql, p.editor.Cursor()); ok {
		p.start(sql[at.Start:at.End], true)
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

// reads reports whether the rows of sql can be read a page at a time. It is safe from any goroutine.
func (p *QueryPane) reads(sql string) bool {
	return p.drv != nil && p.drv.Reads(sql)
}

func (p *QueryPane) runAll() {
	p.start(p.editor.Buffer.String(), true)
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

// Run executes sql and shows its result, leaving the editor's text as it is.
// It is for what the app runs itself, as the rows of a table opened from the tree, which the history leaves out.
func (p *QueryPane) Run(sql string) { p.start(sql, false) }

// start runs sql as Run does, and keeps it in the history when byHand, as what the user ran from the editor is.
func (p *QueryPane) start(sql string, byHand bool) {
	if p.busy() || p.unsaved() || strings.TrimSpace(sql) == "" {
		return
	}

	// The rows left unread of the result shown are given up.
	old, oldCancel := p.detachStream()
	ctx, cancel := context.WithCancel(context.Background())
	p.running, p.cancel = true, cancel
	// Taken here, as the pane's fields belong to the UI thread.
	editable := !p.ReadOnly
	at := time.Now()
	go func() {
		p.session.Lock()
		if old != nil {
			oldCancel()
			old.Close()
		}
		rs := p.execute(ctx, sql, editable)
		p.session.Unlock()
		p.update(func() {
			for _, r := range rs {
				p.runs++
				r.id = p.runs
			}
			// The last shows first: it is where the run ended, and so where what went wrong is said.
			r := rs[len(rs)-1]
			p.running, p.results, p.set, p.result = false, rs, len(rs)-1, r
			if byHand {
				p.record(sql, at, r)
			}
			p.settle(r)
		})
	}()
}

func (p *QueryPane) busy() bool {
	return p.running || p.result != nil && p.result.loading
}

// settle follows a run or a page read: an open stream waits for the next read, and anything else ends the query.
func (p *QueryPane) settle(r *result) {
	switch {
	case p.closing:
		p.closing = false
		p.closeConn()
	case r.stream != nil:
		r.idle = time.AfterFunc(idleLimit, func() {
			p.update(func() {
				if p.result == r && !p.busy() {
					p.stopStream()
				}
			})
		})
	default:
		p.cancelRun()
		p.cancel = nil
	}
}

func (p *QueryPane) loadMore() {
	r := p.result
	if p.running || r == nil || r.stream == nil || r.loading {
		return
	}
	r.loading = true
	r.idle.Stop()
	res := r.stream
	go func() {
		p.session.Lock()
		var page [][]driver.Value
		var command string
		var err error
		done := readPage(res, &page)
		if done {
			command, err = finish(res)
			p.dropDeadConn(err)
		}
		p.session.Unlock()
		p.update(func() {
			r.rows = append(r.rows, page...)
			r.loading = false
			if done {
				r.stream, r.command, r.err = nil, command, err
			}
			p.settle(r)
		})
	}()
}

// detachStream takes the open stream of the result shown, with the cancel of its query, for the caller to close.
func (p *QueryPane) detachStream() (driver.Results, context.CancelFunc) {
	r := p.result
	if r == nil || r.stream == nil {
		return nil, nil
	}
	res, cancel := r.stream, p.cancel
	r.stream, r.stopped, p.cancel = nil, true, nil
	r.idle.Stop()
	return res, cancel
}

func (p *QueryPane) stopStream() {
	res, cancel := p.detachStream()
	if res == nil {
		return
	}
	go func() {
		p.session.Lock()
		defer p.session.Unlock()
		cancel()
		res.Close()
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
	res, cancel := p.detachStream()
	conn := p.conn
	p.conn = nil
	if res == nil && conn == nil {
		return
	}
	go func() {
		p.session.Lock()
		defer p.session.Unlock()
		if res != nil {
			cancel()
			res.Close()
		}
		if conn != nil {
			conn.Close()
		}
	}()
}

func (p *QueryPane) cancelRun() {
	if p.cancel != nil {
		p.cancel()
	}
}

// execute returns the result of each statement of sql, and at least one.
// The error of a run that failed is in the last, and the time of the whole run in each.
func (p *QueryPane) execute(ctx context.Context, sql string, editable bool) []*result {
	start := time.Now()
	rs, err := p.read(ctx, sql, editable)
	r := rs[len(rs)-1]
	r.err = err
	for _, r := range rs {
		r.elapsed = time.Since(start)
	}
	if r.stream == nil {
		p.dropDeadConn(err)
	}
	return rs
}

// dropDeadConn closes the connection if err came from losing it, so that the next run connects again.
func (p *QueryPane) dropDeadConn(err error) {
	if err != nil && p.conn != nil && !p.alive() {
		p.conn.Close()
		p.conn = nil
	}
}

func (p *QueryPane) read(ctx context.Context, sql string, editable bool) ([]*result, error) {
	r := &result{sql: sql, row: -1}
	if p.conn == nil {
		conn, err := p.open(ctx)
		if err != nil {
			return []*result{r}, err
		}
		p.conn = conn
	}
	// The table's keys are read before the query, whose open result keeps the session busy.
	// Without them the result still shows, read-only and with no key to follow.
	var info *driver.TableInfo
	if p.table != nil && p.table.selects(sql) {
		info, _ = p.conn.Describe(ctx, p.table.schema, p.table.table)
	}
	res, err := p.conn.Query(ctx, sql)
	if err != nil {
		return []*result{r}, err
	}
	if p.reads(sql) {
		err := readFirst(res, r)
		if err == nil && info != nil {
			r.links = newLinks(info, r.cols)
			if editable {
				r.edits = newEdits(p.table, info, r.cols)
			}
		}
		return []*result{r}, err
	}
	var rs []*result
	for res.NextResultSet() {
		r := &result{sql: sql, row: -1}
		r.setColumns(res.Columns())
		for res.Next() {
			if r.total < maxRows {
				r.rows = append(r.rows, res.Row())
			}
			r.total++
		}
		r.command = res.Command()
		rs = append(rs, r)
	}
	err = res.Close()
	// The statement that failed has a result of its own, to say so without taking the place of the last that ran.
	if err != nil || len(rs) == 0 {
		rs = append(rs, r)
	}
	return rs, err
}

// readFirst reads the first page of a streamable query, and leaves the result open in r.stream when rows remain.
func readFirst(res driver.Results, r *result) error {
	if !res.NextResultSet() {
		return res.Close()
	}
	r.setColumns(res.Columns())
	if !readPage(res, &r.rows) {
		r.stream = res
		return nil
	}
	var err error
	r.command, err = finish(res)
	return err
}

// readPage appends the next rows of res to rows, and reports whether they were its last.
func readPage(res driver.Results, rows *[][]driver.Value) (done bool) {
	for range pageSize {
		if !res.Next() {
			return true
		}
		*rows = append(*rows, res.Row())
	}
	return false
}

func finish(res driver.Results) (command string, err error) {
	command = res.Command()
	for res.NextResultSet() {
	}
	return command, res.Close()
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
	var s string
	switch {
	case len(r.columns) == 0:
		s = r.command
		if s == "" {
			s = locales.ResultDone()
		}
	case r.total > len(r.rows):
		s = locales.ResultShowingFirst(len(r.rows), r.total)
	case r.stream != nil:
		s = locales.ResultRowsOrMore(len(r.rows))
	case r.stopped:
		s = locales.ResultStopped(len(r.rows))
	default:
		s = locales.ResultRows(len(r.rows))
	}
	return s + " · " + formatElapsed(r.elapsed)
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
