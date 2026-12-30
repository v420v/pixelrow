package app

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/migrate"
	"github.com/v420v/pixelrow/locales"
)

const (
	// importIcon is the side of the icon of an app, large as the one thing its screen asks to be clicked.
	// importTile is the width of what the icon stands in, its name under it.
	importIcon = 72
	importTile = 152
	// importBadge is the side of the box the mark of a database stands in, before the name of a row.
	importBadge = 30
	// importLine is the least height of a row of the list, which holds a name over where it goes.
	importLine = 46
	// importList is the most the connections of an app take of the height of the dialog before they scroll.
	importList = 380
	// importRadius rounds a tile and a row, between that of an item and that of the dialog they lie in.
	importRadius = 11
)

// importer takes over the connections other database clients have saved: the user picks an app, then which of its connections.
// It saves them as the form saves one, to connections.toml and the keychain, and never connects.
type importer struct {
	editor *connEditor
	// home is the user's home folder, which the files of the other apps are looked for under.
	// apps are the folders their icons are read from.
	home    string
	apps    []string
	sources []migrate.Source

	open bool
	// asked counts the times the dialog opened, so that what was read for an earlier one does not show in this one.
	asked int
	// found holds what each of sources has, in their order, and is nil while they are read.
	found []*importSource
	// picked is the source whose connections show, or nil while the user chooses one.
	picked *importSource
	// space is the space that showed as the dialog opened, which the connections go to.
	space string
	err   string
}

type importSource struct {
	migrate.Source
	// err is why a file of the app could not be read.
	err  error
	rows []*importRow
	// icon is the app's own icon, or nil where the app is not installed.
	icon ui.ImageSource
}

type importRow struct {
	conn config.Connection
	// reason is why the connection cannot be imported, or "".
	reason string
	// on is whether the user wants it.
	on bool
}

// ask opens the dialog and reads what the other apps have saved, off the UI thread.
func (i *importer) ask() {
	// A write still running would save over what another import writes, or be saved over by it.
	if i.editor.busy {
		return
	}
	i.asked++
	i.open, i.found, i.picked, i.err, i.space = true, nil, nil, "", i.editor.connections.space()
	asked, home, apps, sources := i.asked, i.home, i.apps, i.sources
	go func() {
		found := make([]*importSource, len(sources))
		entries := make([][]migrate.Entry, len(sources))
		for n, src := range sources {
			found[n] = &importSource{Source: src}
			entries[n], _, found[n].err = src.Read(home)
			if png := src.Icon(apps...); png != nil {
				// An icon that cannot be decoded leaves the app with the mark of one that is not installed.
				found[n].icon, _ = ui.DecodeImage(png)
			}
		}
		i.editor.update(func() {
			if asked != i.asked {
				return
			}
			for n, src := range found {
				// What can be imported comes first, in the order of the app, and what cannot after it.
				var refused []*importRow
				for _, e := range entries[n] {
					if r := i.row(e); r.reason == "" {
						src.rows = append(src.rows, r)
					} else {
						refused = append(refused, r)
					}
				}
				src.rows = append(src.rows, refused...)
			}
			i.found = found
		})
	}()
}

// row checks a connection as connections.toml is checked, so that what the list offers is what a save takes.
func (i *importer) row(e migrate.Entry) *importRow {
	s := i.editor.connections
	switch {
	case s.drivers[e.Conn.Kind] == nil:
		return &importRow{conn: e.Conn, reason: locales.ImportUnsupported(cmp.Or(e.Database, e.Conn.Kind))}
	case e.NoTunnel:
		return &importRow{conn: e.Conn, reason: locales.ImportNoTunnel()}
	}
	conn, err := config.Check(e.Conn, filepath.Dir(s.dataPath))
	if err != nil {
		return &importRow{conn: e.Conn, reason: err.Error()}
	}
	return &importRow{conn: conn, on: true}
}

// chosen gives the connections the user wants, each under a name no connection has yet and in the space of the dialog.
func (i *importer) chosen() []config.Connection {
	var out []config.Connection
	taken := func(name string) bool {
		return i.editor.taken(name) || slices.ContainsFunc(out, func(c config.Connection) bool { return c.Name == name })
	}
	for _, r := range i.picked.rows {
		if !r.on || r.reason != "" {
			continue
		}
		conn := r.conn
		conn.Space = i.space
		for n := 2; taken(conn.Name); n++ {
			conn.Name = fmt.Sprintf("%s (%d)", r.conn.Name, n)
		}
		out = append(out, conn)
	}
	return out
}

// close drops what was read with the dialog, which holds the passwords the other apps gave.
func (i *importer) close() {
	i.open, i.found, i.picked, i.err = false, nil, nil, ""
}

// save writes the chosen connections off the UI thread: their secrets to the keychain, then connections.toml.
// It shares the editor's busy, so that the form saves nothing over what this writes, nor this over the form.
func (i *importer) save() {
	e := i.editor
	s := e.connections
	if e.busy {
		return
	}
	if s.mineErr != nil {
		i.err = locales.ConnFormFileBroken(s.dataPath, s.mineErr.Error())
		return
	}
	added := i.chosen()
	if len(added) == 0 {
		return
	}
	bare := 0
	for _, conn := range added {
		if conn.Path == "" && conn.Password == "" {
			bare++
		}
	}
	list, store, path := slices.Clone(s.mineList), s.secrets, s.dataPath
	e.busy, i.err = true, ""
	go func() {
		err := func() error {
			for _, conn := range added {
				if store != nil {
					ctx, cancel := context.WithTimeout(context.Background(), storeWait)
					err := keep(ctx, store, &conn)
					cancel()
					if err != nil {
						return err
					}
				}
				list = append(list, conn)
			}
			return config.SaveConnections(path, list)
		}()
		if err != nil && store != nil {
			// What the keychain took would be left with no connection to show or delete it.
			for _, conn := range added {
				ctx, cancel := context.WithTimeout(context.Background(), storeWait)
				store.Delete(ctx, conn.Name)
				cancel()
			}
		}
		e.written(err, "", nil, func(err error) {
			if err != nil {
				i.err = err.Error()
				return
			}
			i.close()
			text := locales.ImportDone(len(added))
			if bare > 0 {
				text += " " + locales.ImportPasswordsMissing(bare)
			}
			e.jobs.last = &jobOutcome{text: text, detail: text}
		})
	}()
}

// keep moves the secrets of conn to the keychain, and leaves conn without them for connections.toml.
func keep(ctx context.Context, store Secrets, conn *config.Connection) error {
	// Set with "" removes what the keychain held for the key, as a connection of this name deleted by hand may have left.
	for key, value := range secretsOf(conn) {
		if err := store.Set(ctx, conn.Name, key, *value); err != nil {
			return err
		}
		*value = ""
	}
	return nil
}

func (i *importer) dialog(c *ui.Context) {
	shown := dialog(c, &i.open, 480, func() {
		if i.picked == nil {
			i.sourcesView(c)
			return
		}
		i.connectionsView(c)
	})
	// Escape and a click outside close the dialog without a button of it being clicked.
	if shown.Dismissed() {
		i.close()
	}
}

// sourcesView asks where to import from, and shows the apps that have a connection to import, side by side.
func (i *importer) sourcesView(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, locales.ImportChoose()).FontSize(16).Bold()
	var usable []*importSource
	for _, src := range i.found {
		if len(src.rows) > 0 {
			usable = append(usable, src)
		}
	}
	switch {
	case i.found == nil:
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Label(locales.ImportReading())
			ui.Text(c, locales.ImportReading()).TextColor(t.TextMuted)
		})
	case len(usable) == 0:
		ui.Text(c, locales.ImportNothing()).TextColor(t.TextMuted)
	default:
		ui.Text(c, locales.ImportHint()).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(2)).Justify(ui.Center).Padding(t.Space(3), 0).Children(func() {
			for _, src := range usable {
				c.Key(src.ID)
				i.tile(c, src)
			}
		})
	}
	for _, src := range i.found {
		if src.err != nil {
			ui.Text(c, locales.ImportReadFailed(src.Name, src.err.Error())).TextColor(t.Danger).Selectable()
		}
	}
	ui.Row(c).Justify(ui.End).Children(func() {
		button(c, locales.CommonCancel()).OnClick(i.close)
	})
}

// tile is an app to import from, as a button: its icon over its name and how many connections it has.
// It has no fill until the pointer is over it, so that the icons are what the screen shows.
func (i *importer) tile(c *ui.Context, src *importSource) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(src.Name).Width(importTile).Padding(t.Space(4), t.Space(2)).Radius(importRadius + 5)
	switch {
	case b.Pressed():
		b.Background(t.Text.Alpha(shadeLit))
	case b.Hovered():
		b.Background(t.Text.Alpha(shadeRest))
	}
	b.OnClick(func() { i.picked, i.err = src, "" })
	b.Children(func() {
		ui.Column(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			sourceIcon(c, src, importIcon).Margin(0, 0, t.Space(2), 0)
			ui.Text(c, src.Name).FontWeight(600).SingleLine()
			ui.Text(c, locales.ImportCount(len(src.rows))).FontSize(smallText).TextColor(t.TextMuted).SingleLine()
		})
	})
}

// sourceIcon is the app's own icon where it is installed, else its mark of the logos, else the first letter of its name, size wide and high.
func sourceIcon(c *ui.Context, src *importSource, size float32) ui.Element {
	t := c.Theme()
	if src.icon != nil {
		return ui.Image(c, src.icon).Size(size, size).Shrink(0)
	}
	// The icon of an app of macOS leaves a margin inside its picture, and has these corners: a letter stands among such icons as one of them.
	side := size * 0.82
	frame := ui.Column(c).Size(size, size).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
	return frame.Children(func() {
		box := ui.Column(c).Size(side, side).Radius(side * 0.225).Background(t.Accent.Alpha(0.14)).AlignItems(ui.Center).Justify(ui.Center)
		box.Children(func() {
			if svg := logos[src.ID]; svg != nil {
				ui.Icon(c, svg).Size(side/2, side/2).TextColor(t.Accent)
				return
			}
			ui.Text(c, src.Name[:1]).FontSize(side * 0.42).FontWeight(600).TextColor(t.Accent)
		})
	})
}

// connectionsView lists the connections of the app that was clicked.
func (i *importer) connectionsView(c *ui.Context) {
	t := c.Theme()
	src := i.picked
	busy := i.editor.busy
	ui.Text(c, locales.ImportFromTitle(src.Name)).FontSize(16).Bold()
	// The list gives way to a low window, so that the buttons under it stay in it.
	// It builds every row, which a list of saved connections is short enough for.
	ui.Scroll(c).FillWidth().MaxHeight(importList).Shrink(1).MinHeight(0).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			for n, r := range src.rows {
				c.Key(n)
				importRowView(c, r)
			}
		})
	})
	if i.err != "" {
		ui.Text(c, i.err).TextColor(t.Danger).Selectable()
	}
	wanted := 0
	for _, r := range src.rows {
		if r.on && r.reason == "" {
			wanted++
		}
	}
	ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
		button(c, locales.ImportBack()).Disabled(busy).OnClick(func() { i.picked, i.err = nil, "" })
		ui.Spacer(c)
		button(c, locales.CommonCancel()).OnClick(i.close)
		primaryButton(c, locales.ImportConfirm(wanted)).Disabled(busy || wanted == 0).OnClick(i.save)
	})
}

// importRowView is a connection of the list: the whole row is its check box, with the box at its end.
func importRowView(c *ui.Context, r *importRow) {
	t := c.Theme()
	off := r.reason != ""
	row := ui.CheckboxBase(c, &r.on).FillWidth().MinHeight(importLine).Gap(t.Space(3)).AlignItems(ui.Center).Padding(t.Space(1.5), t.Space(3)).Radius(importRadius).Disabled(off)
	if !off && row.Hovered() {
		row.Background(t.Text.Alpha(shadeRest))
	}
	on := r.on && !off
	row.Children(func() {
		badge := ui.Row(c).Size(importBadge, importBadge).Shrink(0).Radius(importBadge * 0.3).Background(t.Text.Alpha(shadeRest)).Justify(ui.Center).AlignItems(ui.Center)
		badge.Children(func() { logo(c, r.conn.Kind) })
		words := ui.Column(c).Gap(1).MinWidth(0).Grow(1).Children(func() {
			ui.Text(c, r.conn.Name).FontWeight(500).SingleLine()
			if off {
				ui.Text(c, r.reason).FontSize(smallText).TextColor(t.TextMuted)
				return
			}
			ui.Text(c, reached(r.conn)).FontSize(smallText).TextColor(t.TextMuted).SingleLine()
		})
		if off {
			badge.Opacity(0.5)
			words.Opacity(0.6)
			return
		}
		if r.conn.Path == "" && r.conn.Password == "" {
			note := ui.Text(c, locales.ImportNoPassword()).FontSize(tinyText).TextColor(t.TextMuted).SingleLine().Shrink(0)
			note.Padding(2, t.Space(2)).Radius(importRadius).Background(t.Text.Alpha(shadeRest))
		}
		mark(c, on, 5).Children(func() {
			if on {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(t.AccentText)
			}
		})
	})
}

// reached is where conn goes, as the list tells one connection from another: its file, or its host and the port it names.
func reached(conn config.Connection) string {
	switch {
	case conn.Path != "":
		return strings.TrimSpace(conn.Path)
	case conn.Port != 0:
		return conn.Host + ":" + strconv.Itoa(conn.Port)
	}
	return conn.Host
}
