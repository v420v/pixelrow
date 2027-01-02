package app

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/locales"
)

// jobs runs the long tasks, dumps, SQL files and exports, each on its own, and shows how they go at the foot of the sidebar.
type jobs struct {
	update func(fn func())

	// rows are the tasks that run, those that ended and the messages, in the order they started, each until dismissed.
	// They are written on the UI thread alone.
	rows []*job
	// stop ends the goroutine that asks for the frames of the progress, which runs while any task does.
	stop   context.CancelFunc
	scroll ui.ScrollState
}

// job is a row of the foot: a task, or a message, which is a row that never ran.
type job struct {
	// label says what runs, such as "Dumping public".
	label  string
	cancel context.CancelFunc
	// progress returns how far the task is, as text and as a fraction, which is negative when the end is not known.
	progress func() (text string, fraction float64)
	// path is the file the task writes, or "" for none.
	path string
	// outcome is nil while the task runs.
	outcome *jobOutcome
}

type jobOutcome struct {
	text string
	// detail shows as the tooltip: the whole of an error, or where a file went.
	detail string
	failed bool
}

// task is what start is asked to run.
type task struct {
	label    string
	progress func() (text string, fraction float64)
	// path is the file the task writes, or "" for none.
	path string
	// canceled is what to show when the user cancels.
	canceled string
	// run returns what to show once it is done, with a detail for the tooltip.
	run func(ctx context.Context) (text, detail string, err error)
	// done, if not nil, follows the end of run on the UI thread.
	done func(err error)
}

func (j *jobs) busy() bool {
	return slices.ContainsFunc(j.rows, func(row *job) bool { return row.outcome == nil })
}

// writes reports whether a running task writes the file at path.
// Two names of one file, as through a link, are taken for two files.
func (j *jobs) writes(path string) bool {
	path = filepath.Clean(path)
	return slices.ContainsFunc(j.rows, func(row *job) bool {
		return row.outcome == nil && row.path != "" && filepath.Clean(row.path) == path
	})
}

// start runs t off the UI thread, and is called on it.
// It starts nothing, which it reports, while a running task writes the file of t: both would write the same file beside it until they are whole.
func (j *jobs) start(t task) bool {
	if t.path != "" && j.writes(t.path) {
		return false
	}
	if !j.busy() {
		j.tick()
	}
	ctx, cancel := context.WithCancel(context.Background())
	row := &job{label: t.label, cancel: cancel, progress: t.progress, path: t.path}
	j.add(row)
	go func() {
		text, detail, err := t.run(ctx)
		cancel()
		j.update(func() {
			switch {
			case errors.Is(err, context.Canceled):
				row.outcome = &jobOutcome{text: t.canceled}
			case err != nil:
				// A tool can print many lines, of which the first says what went wrong.
				msg := errorText(err)
				first, _, _ := strings.Cut(msg, "\n")
				row.outcome = &jobOutcome{text: locales.JobFailed(t.label, first), detail: msg, failed: true}
			default:
				row.outcome = &jobOutcome{text: text, detail: detail}
			}
			if !j.busy() {
				j.stop()
			}
			if t.done != nil {
				t.done(err)
			}
		})
	}()
	return true
}

// tell shows a message as a row of its own, until it is dismissed.
func (j *jobs) tell(text, detail string, failed bool) {
	j.add(&job{outcome: &jobOutcome{text: text, detail: detail, failed: failed}})
}

func (j *jobs) add(row *job) {
	j.rows = append(j.rows, row)
	// A row that starts out of view would say nothing of what was just asked for.
	j.scroll.Y = math.MaxFloat32
}

// The progress is read as the view builds, and this only asks for the frames that show it moving.
func (j *jobs) tick() {
	ctx, stop := context.WithCancel(context.Background())
	j.stop = stop
	go func() {
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				j.update(func() {})
			}
		}
	}()
}

// view builds the rows in no more than height, and scrolls those beyond it.
// A height of 0 is one not known yet, which bounds nothing.
func (j *jobs) view(c *ui.Context, height float32) {
	if len(j.rows) == 0 {
		return
	}
	t := c.Theme()
	hairline(c)
	box := ui.Scroll(c).FillWidth().Shrink(0).TrackScroll(&j.scroll)
	if height > 0 {
		box.MaxHeight(height)
	}
	box.Children(func() {
		ui.Column(c).FillWidth().Padding(t.Space(2), t.Space(2), t.Space(2), t.Space(3)).Gap(t.Space(2)).Children(func() {
			for _, row := range j.rows {
				c.Key(row)
				ui.Column(c).FillWidth().Gap(t.Space(1)).Children(func() { j.row(c, row) })
			}
		})
	})
}

func (j *jobs) row(c *ui.Context, row *job) {
	t := c.Theme()
	if out := row.outcome; out != nil {
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			color := t.TextMuted
			if out.failed {
				color = t.Danger
			}
			ui.Text(c, out.text).FontSize(12).TextColor(color).Grow(1).Tooltip(out.detail).Selectable()
			iconButton(c, iconClose, locales.JobDismiss()).OnClick(func() {
				j.rows = slices.DeleteFunc(j.rows, func(other *job) bool { return other == row })
			})
		})
		return
	}
	text, fraction := row.progress()
	ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
		if fraction < 0 {
			ui.Spinner(c)
		}
		ui.Text(c, row.label+" · "+text).FontSize(12).TextColor(t.TextMuted).Grow(1)
		iconButton(c, iconStop, locales.CommonCancel()).OnClick(row.cancel)
	})
	if fraction >= 0 {
		ui.Progress(c, fraction).FillWidth().Label(row.label)
	}
}
