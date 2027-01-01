package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/locales"
)

// historyMost is how many queries a history keeps, of which the oldest give way.
const historyMost = 200

// history is the queries run by hand on one connection since the app started, the newest first.
// It is kept in memory alone: what a query holds, as the values it looks for, is written nowhere.
type history struct {
	entries []historyEntry
}

type historyEntry struct {
	sql string
	// at is when the query started.
	at time.Time
	// outcome says how it ended, as the status line did: its rows and time, or its error.
	outcome string
	failed  bool
}

func (h *history) add(e historyEntry) {
	h.entries = append([]historyEntry{e}, h.entries...)
	if len(h.entries) > historyMost {
		h.entries = h.entries[:historyMost]
	}
}

// record keeps the query sql, run by hand at at, with what came of it.
// r is the result the run ended at.
// took is the time of the whole run, which is more than r's where the run had several statements.
func (p *QueryPane) record(sql string, at time.Time, r *result, took time.Duration) {
	if p.history == nil {
		return
	}
	e := historyEntry{sql: strings.TrimSpace(sql), at: at, outcome: r.outcome() + " · " + formatElapsed(took)}
	if r.err != nil {
		// An error of several lines says what went wrong in its first.
		e.outcome, _, _ = strings.Cut(errorText(r.err), "\n")
		e.failed = true
	}
	p.history.add(e)
}

// historyButton builds the button of the toolbar that shows the history, and the history under it while it is open.
func (p *QueryPane) historyButton(c *ui.Context) {
	if p.history == nil {
		return
	}
	b := toggleButton(c, iconHistory, locales.HistoryTitle(), p.historyOpen).Tooltip(locales.HistoryTip()).OnClick(p.toggleHistory)
	ui.Popover(c, b, &p.historyOpen, func() { p.historyView(c) })
}

func (p *QueryPane) toggleHistory() {
	// Without a history the pane has no button to open it with either.
	if p.history != nil {
		p.historyOpen = !p.historyOpen
	}
}

func (p *QueryPane) historyView(c *ui.Context) {
	t := c.Theme()
	if len(p.history.entries) == 0 {
		ui.Text(c, locales.HistoryEmpty()).FontSize(smallText).TextColor(t.TextMuted).Width(300).Padding(t.Space(3))
		return
	}
	ui.Scroll(c).Width(440).MaxHeight(360).Padding(t.Space(1)).Children(func() {
		for i, e := range p.history.entries {
			// The newest is first, so that an entry is told from the others by how far it is from the last.
			c.Key(len(p.history.entries) - i)
			row := ui.ButtonBase(c).Column().FillWidth().Shrink(0).Gap(2).Padding(t.Space(1.5), t.Space(2)).Radius(itemRadius).Label(e.sql)
			if row.Hovered() {
				row.Background(glass(c).SurfaceHover)
			}
			row.Children(func() {
				// One line of the query: the whole of it goes to the editor when chosen.
				ui.Text(c, strings.Join(strings.Fields(e.sql), " ")).Font(monospace).FontSize(smallText).SingleLine().FillWidth()
				color := t.TextMuted
				if e.failed {
					color = t.Danger
				}
				ui.Text(c, e.at.Format("15:04:05")+" · "+e.outcome).FontSize(tinyText).TextColor(color).SingleLine().FillWidth()
			})
			// The query is put in the editor and not run: running it again is for the user to choose.
			row.OnClick(func() {
				p.SetText(e.sql)
				p.historyOpen = false
			})
		}
	})
}
