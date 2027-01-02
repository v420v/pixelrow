package app

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/locales"
)

// savedQueries is the queries saved by name, as queries.json holds them, of every connection.
// A connection is known by its name, so those of a name no connection has stay, and show again for a connection of that name.
type savedQueries struct {
	// path is the file written on every change, and "" keeps the queries in memory alone.
	path string
	// byConn holds the queries of each connection, ordered by name without regard to case.
	byConn map[string][]config.Query
	// err is why the file could not be read, or nil.
	// Nothing is saved while it is set, as a write would leave the file with less than it held.
	err error
}

func loadSaved(path string) *savedQueries {
	s := &savedQueries{path: path, byConn: map[string][]config.Query{}}
	if path == "" {
		return s
	}
	read, err := config.LoadQueries(path)
	if err != nil {
		s.err = err
		return s
	}
	for conn, list := range read {
		if len(list) > 0 {
			s.byConn[conn] = ordered(slices.Clone(list))
		}
	}
	return s
}

func ordered(list []config.Query) []config.Query {
	slices.SortStableFunc(list, func(a, b config.Query) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	return list
}

// change writes the queries as fn leaves them, and keeps them so only once the file holds them.
// fn gets a map of its own, whose lists are still those shown: it sets another list and never writes into one.
// The file is small and written on the UI thread, which waits for the disk as it does for the file of the folded groups.
func (s *savedQueries) change(fn func(all map[string][]config.Query)) error {
	if s.err != nil {
		return s.err
	}
	next := maps.Clone(s.byConn)
	fn(next)
	maps.DeleteFunc(next, func(_ string, list []config.Query) bool { return len(list) == 0 })
	if s.path != "" {
		if err := config.SaveQueries(s.path, next); err != nil {
			return err
		}
	}
	s.byConn = next
	return nil
}

func (s *savedQueries) has(conn, name string) bool {
	return slices.ContainsFunc(s.byConn[conn], func(q config.Query) bool { return q.Name == name })
}

// put replaces the text of the query of that name, if the connection has one.
func (s *savedQueries) put(conn, name, text string) error {
	return s.change(func(all map[string][]config.Query) {
		list := slices.DeleteFunc(slices.Clone(all[conn]), func(q config.Query) bool { return q.Name == name })
		all[conn] = ordered(append(list, config.Query{Name: name, Text: text}))
	})
}

func (s *savedQueries) rename(conn, old, name string) error {
	return s.change(func(all map[string][]config.Query) {
		list := slices.Clone(all[conn])
		for i := range list {
			if list[i].Name == old {
				list[i].Name = name
			}
		}
		all[conn] = ordered(list)
	})
}

func (s *savedQueries) remove(conn, name string) error {
	return s.change(func(all map[string][]config.Query) {
		all[conn] = slices.DeleteFunc(slices.Clone(all[conn]), func(q config.Query) bool { return q.Name == name })
	})
}

// carry gives the queries of the connection old to conn, the name it was renamed to.
// Those left under conn by a connection that had the name before stay, but for one of a name that comes with old.
func (s *savedQueries) carry(old, conn string) error {
	if s.err != nil || len(s.byConn[old]) == 0 {
		return nil
	}
	return s.change(func(all map[string][]config.Query) {
		list := slices.Clone(all[old])
		for _, q := range all[conn] {
			if !slices.ContainsFunc(list, func(mine config.Query) bool { return mine.Name == q.Name }) {
				list = append(list, q)
			}
		}
		all[conn] = ordered(list)
		delete(all, old)
	})
}

// drop deletes the queries of a connection that was deleted.
// A file that could not be read keeps them, as it keeps all it holds.
func (s *savedQueries) drop(conn string) error {
	if s.err != nil || len(s.byConn[conn]) == 0 {
		return nil
	}
	return s.change(func(all map[string][]config.Query) { delete(all, conn) })
}

const (
	askSave = iota
	askReplace
	askRename
	askDelete
)

// savedAsk is the dialog of a pane that asks about a saved query.
type savedAsk struct {
	open bool
	// what is the question: askSave for the name to save under, askReplace, askRename or askDelete.
	what int
	// name is what the field holds, and target the saved query to replace, rename or delete.
	name, target string
	// err is why the answer was refused, or "".
	err string
}

func (p *QueryPane) savedButton(c *ui.Context) {
	if p.saved == nil {
		return
	}
	b := toggleButton(c, iconSaved, locales.SavedTitle(), p.savedOpen).Tooltip(locales.SavedTip()).OnClick(func() { p.savedOpen = !p.savedOpen })
	ui.Popover(c, b, &p.savedOpen, func() { p.savedView(c) })
	p.savedDialog(c)
}

func (p *QueryPane) savedView(c *ui.Context) {
	t := c.Theme()
	ask := func(a savedAsk) {
		a.open = true
		p.savedAsk, p.savedOpen = a, false
	}
	ui.Column(c).Width(440).Padding(t.Space(1)).Gap(t.Space(1)).Children(func() {
		// The whole text is what is saved, so a text of spaces alone has nothing to save.
		empty := strings.TrimSpace(p.editor.Buffer.String()) == ""
		gone := p.gone != nil && p.gone()
		ui.Row(c).Padding(t.Space(1)).Children(func() {
			button(c, locales.SavedSave()).Disabled(empty || gone).OnClick(func() { ask(savedAsk{what: askSave, name: p.savedName}) })
		})
		list := p.saved.byConn[p.Connection]
		switch {
		case p.saved.err != nil:
			ui.Text(c, locales.SavedBroken(p.saved.err.Error())).FontSize(smallText).TextColor(t.Danger).Selectable().Padding(t.Space(2))
		case gone && len(list) == 0:
			ui.Text(c, locales.SavedGone(p.Connection)).FontSize(smallText).TextColor(t.TextMuted).Padding(t.Space(2))
		case len(list) == 0:
			ui.Text(c, locales.SavedEmpty()).FontSize(smallText).TextColor(t.TextMuted).Padding(t.Space(2))
		default:
			ui.Scroll(c).FillWidth().MaxHeight(320).Children(func() {
				for _, q := range list {
					c.Key(q.Name)
					row := ui.ButtonBase(c).Column().FillWidth().Shrink(0).Gap(2).Padding(t.Space(1.5), t.Space(2)).Radius(itemRadius).Label(q.Name)
					if row.Hovered() {
						row.Background(glass(c).SurfaceHover)
					}
					row.Children(func() {
						ui.Text(c, q.Name).FontSize(smallText).FontWeight(600).SingleLine().FillWidth()
						first, _, _ := strings.Cut(strings.TrimSpace(q.Text), "\n")
						ui.Text(c, strings.Join(strings.Fields(first), " ")).Font(monospace).FontSize(tinyText).TextColor(t.TextMuted).SingleLine().FillWidth()
					})
					// The query is put in the editor and not run: running it is for the user to choose.
					row.OnClick(func() {
						p.SetText(q.Text)
						p.savedName, p.savedOpen = q.Name, false
					})
					row.ContextMenu(func(m *ui.Menu) {
						if m.Item(locales.SavedRename()).Chosen() {
							ask(savedAsk{what: askRename, name: q.Name, target: q.Name})
						}
						if m.Item(locales.SavedDelete()).Chosen() {
							ask(savedAsk{what: askDelete, target: q.Name})
						}
					})
				}
			})
		}
	})
}

// An answer that is refused leaves the dialog open, with why.
func (p *QueryPane) answer() {
	a := &p.savedAsk
	name := strings.TrimSpace(a.name)
	var err error
	switch {
	case p.saved.err != nil:
		a.err = locales.SavedBroken(p.saved.err.Error())
		return
	case a.what == askDelete:
		err = p.saved.remove(p.Connection, a.target)
	case a.what == askReplace:
		err = p.saved.put(p.Connection, a.target, p.editor.Buffer.String())
		name = a.target
	case name == "":
		a.err = locales.SavedNeedsName()
		return
	case a.what == askSave && p.saved.has(p.Connection, name):
		a.what, a.target, a.err = askReplace, name, ""
		return
	case a.what == askSave:
		err = p.saved.put(p.Connection, name, p.editor.Buffer.String())
	case name == a.target:
	case p.saved.has(p.Connection, name):
		a.err = locales.SavedNameTaken(name)
		return
	default:
		err = p.saved.rename(p.Connection, a.target, name)
	}
	if err != nil {
		a.err = err.Error()
		return
	}
	switch {
	case a.what == askDelete:
		if p.savedName == a.target {
			p.savedName = ""
		}
	case a.what != askRename || p.savedName == a.target:
		p.savedName = name
	}
	a.open = false
}

func (p *QueryPane) savedDialog(c *ui.Context) {
	a := &p.savedAsk
	t := c.Theme()
	title, body, confirm := locales.SavedSaveTitle(), "", locales.SavedConfirm()
	switch a.what {
	case askReplace:
		title, body, confirm = locales.SavedReplaceTitle(a.target), locales.SavedReplaceBody(), locales.SavedReplace()
	case askRename:
		title, confirm = locales.SavedRenameTitle(a.target), locales.SavedRenameConfirm()
	case askDelete:
		title, body, confirm = locales.SavedDeleteTitle(a.target), locales.SavedDeleteBody(), locales.SavedDeleteConfirm()
	}
	dialog(c, &a.open, 400, func() {
		ui.Text(c, title).FontSize(16).Bold()
		if body != "" {
			ui.Text(c, body).TextColor(t.TextMuted)
		} else {
			labeled(c, locales.SavedName(), func() ui.Element {
				in := input(c, &a.name).AutoFocus()
				if in.Submitted() {
					p.answer()
				}
				return in
			})
		}
		if a.err != "" {
			ui.Text(c, a.err).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { a.open = false })
			primaryButton(c, confirm).OnClick(p.answer)
		})
	})
}
