package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// fileRunner asks which SQL file to run on a connection and runs it with the database's own client, or restores an archive with the program that reads it.
type fileRunner struct {
	connections *connections
	jobs        *jobs
	// chooseFile asks for a file to open, and returns "" when the user cancels.
	chooseFile func() (string, error)
	// run is (*tools.Client).Run, which a test replaces so as to start no program.
	run      func(client *tools.Client, ctx context.Context, program, path string, o tools.RunOptions, read *atomic.Int64) error
	notifier *notifier

	// asking is set while the dialog shows, and form holds what it edits.
	asking bool
	form   *fileForm
	// programs keeps the path typed for each client, for the next file of this run of the app.
	programs map[string]string
}

type fileForm struct {
	conf   config.Connection
	client *tools.Client
	// database is where the file runs, or "" for the file to choose.
	database string
	path     string
	size     int64

	program   string
	keepGoing bool
	single    bool
	// drop and owners are asked of an archive alone.
	drop   bool
	owners bool
	err    string
	// refused is set when the file cannot run on this connection at all, so that the dialog only says why.
	refused bool
}

func (r *fileRunner) ask(conn, database string) {
	conf, ok := r.connections.conf(conn)
	client := tools.Clients[conf.Kind]
	if !ok || client == nil || conf.ReadOnly {
		return
	}
	path, err := r.chooseFile()
	if err != nil || path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	if database == "" {
		database = conf.Database
	}
	f := &fileForm{conf: conf, client: client, database: database, path: path, size: info.Size()}
	r.form, r.asking = f, true
	if client, err = client.For(path); err != nil {
		f.err, f.refused = errorText(err), true
		return
	}
	f.client = client
	f.program = r.programs[client.Name]
	if f.program == "" {
		program, err := tools.Find(client.Name, r.connections.tools[client.Name])
		if err != nil {
			f.err = locales.ToolEnterPath(err.Error())
		}
		f.program = program
	}
}

func (r *fileRunner) dialog(c *ui.Context) {
	f := r.form
	if f == nil {
		return
	}
	t := c.Theme()
	dialog(c, &r.asking, 480, func() {
		ui.Text(c, locales.SqlFileTitle()).FontSize(16).Bold()
		ui.Column(c).Gap(t.Space(1)).Children(func() {
			ui.Row(c).Gap(t.Space(3)).Children(func() {
				ui.Text(c, locales.SqlFileFile()).TextColor(t.TextMuted).Width(70)
				ui.Text(c, filepath.Base(f.path)+" · "+formatBytes(f.size)).Tooltip(f.path).Selectable()
			})
			ui.Row(c).Gap(t.Space(3)).Children(func() {
				ui.Text(c, locales.SqlFileRunsOn()).TextColor(t.TextMuted).Width(70)
				if f.conf.Color != "" {
					colorDot(c, ui.Hex(f.conf.Color))
				}
				ui.Text(c, f.target()).Bold().Selectable()
			})
		})
		if !f.refused {
			ui.Text(c, locales.SqlFileWarning()).TextColor(t.TextMuted)

			programField(c, f.client.Name, &f.program)

			ui.Column(c).Gap(t.Space(1)).Children(func() {
				check(c, &f.keepGoing, locales.SqlFileKeepGoing())
				if f.client.SingleTransaction {
					check(c, &f.single, locales.SqlFileSingle())
				}
				if f.client.Archive {
					check(c, &f.drop, locales.DumpDrop())
					check(c, &f.owners, locales.SqlFileOwners())
				}
			})
		}

		if f.err != "" {
			ui.Text(c, f.err).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { r.asking = false })
			primaryButton(c, locales.QueryRun()).Disabled(f.refused).OnClick(r.start)
		})
	})
}

func (f *fileForm) target() string {
	conf := f.conf
	conf.Database = f.database
	return f.conf.Name + " · " + address(conf)
}

func (r *fileRunner) start() {
	f := r.form
	if f.refused {
		return
	}
	// The program knows nothing of a connection that became read-only, or went, while the dialog showed.
	if conf, ok := r.connections.conf(f.conf.Name); !ok || conf.ReadOnly {
		r.asking = false
		return
	}
	f.program = strings.TrimSpace(f.program)
	if _, err := tools.Find(f.client.Name, f.program); err != nil || f.program == "" {
		f.err = locales.ToolEnterPathOf(f.client.Name)
		if err != nil && f.program != "" {
			f.err = err.Error() + "."
		}
		return
	}
	o := tools.RunOptions{
		Target:            target(f.conf, f.database),
		KeepGoing:         f.keepGoing,
		SingleTransaction: f.single && f.client.SingleTransaction,
		Drop:              f.drop && f.client.Archive,
		Owners:            f.owners && f.client.Archive,
	}
	name := filepath.Base(f.path)
	canceled := locales.SqlFileCanceled(name)
	if o.SingleTransaction {
		canceled = locales.SqlFileCanceledUndone(name)
	}
	w := work{
		conn:   f.conf.Name,
		began:  r.notifier.clock(),
		done:   func(time.Duration) string { return locales.NotifySqlFileDone() },
		failed: locales.NotifySqlFileFailed,
	}
	var read atomic.Int64
	started := r.jobs.start(locales.SqlFileRunning(name),
		func() (string, float64) {
			n := read.Load()
			if f.size == 0 {
				return formatBytes(n), -1
			}
			return locales.SqlFileProgress(formatBytes(n), formatBytes(f.size)), float64(n) / float64(f.size)
		},
		canceled,
		func(ctx context.Context) (string, string, error) {
			if err := r.connections.reach(ctx, f.conf, &o.Target); err != nil {
				return "", "", err
			}
			err := r.run(f.client, ctx, f.program, f.path, o, &read)
			return locales.SqlFileDone(name, f.conf.Name), f.path, err
		},
		func(err error) {
			// Whatever the outcome, the file may have created or dropped tables.
			r.connections.refresh(f.conf.Name)
			r.notifier.ended(w, err)
		})
	if !started {
		f.err = locales.JobBusy()
		return
	}
	if r.programs == nil {
		r.programs = map[string]string{}
	}
	r.programs[f.client.Name] = f.program
	r.asking = false
}
