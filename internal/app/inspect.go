package app

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// inspector is the panel beside a result that shows the whole value of the cell the keys are on, which the grid cuts to one line.
type inspector struct {
	open  bool
	split float32

	// text holds the value shown, and is made again for each value, so that none starts where another was scrolled to.
	text *editor.State
	// of is what text was made for.
	of struct {
		value driver.Value
		kind  driver.ColumnKind
	}
	// formatted says the value shown is JSON laid out to be read, not the text the database gave.
	formatted bool
	// left is set as an edit in the panel ends, for the next build of the rows to take the keyboard back.
	left bool
}

// inspected returns the cell of the rows shown that the keys are on.
func (r *result) inspected() (cell, bool) {
	col, err := strconv.Atoi(r.table.Cells.Cursor)
	if err != nil || col < 0 || col >= len(r.cols) || r.row < 0 || r.row >= r.shown() {
		return cell{}, false
	}
	return cell{r.row, col}, true
}

// layout returns v's text as the panel shows it: JSON over several lines, and anything else as it is.
func layout(v driver.Value, kind driver.ColumnKind) (text string, formatted bool) {
	s := strings.TrimSpace(v.Text)
	// JSON is often kept in columns of text too, where only an object or an array is taken for it: a number is not laid out.
	if s == "" || kind != driver.KindJSON && s[0] != '{' && s[0] != '[' {
		return v.Text, false
	}
	var out bytes.Buffer
	if json.Indent(&out, []byte(s), "", "  ") != nil {
		return v.Text, false
	}
	return out.String(), out.String() != v.Text
}

func (p *QueryPane) inspectorView(c *ui.Context, r *result) {
	t := c.Theme()
	in := &p.inspector
	at, ok := r.inspected()
	// The panel stays on the cell it edits, wherever the keys go in the rows meanwhile.
	var doc *docEdit
	if r.edits != nil && r.edits.doc != nil {
		doc, at, ok = r.edits.doc, r.edits.at, true
	}
	ui.Column(c).Fill().Background(t.Surface).Children(func() {
		if !ok {
			ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
				ui.Text(c, locales.ValueChoose()).FontSize(smallText).TextColor(t.TextMuted)
			})
			return
		}
		v, col := r.valueAt(at), r.cols[at.col]
		if in.text == nil || in.of.value != v || in.of.kind != col.Kind {
			text, formatted := layout(v, col.Kind)
			buf := editor.NewBuffer(text)
			if formatted || col.Kind == driver.KindJSON {
				buf.SetLanguage(editor.LanguageNamed("JSON"))
			}
			in.text = &editor.State{Buffer: buf, Label: locales.ResultValue(), ReadOnly: true, SoftWrap: true, LineNumbers: editor.LineNumbersOff, NoFolding: true, NoScrollPastEnd: true}
			in.of.value, in.of.kind, in.formatted = v, col.Kind, formatted
		}

		ui.Row(c).FillWidth().Height(barHeight).Shrink(0).Padding(0, t.Space(2), 0, t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, col.Name).FontSize(smallText).FontWeight(600).Font(monospace).SingleLine().Shrink(1).MinWidth(0)
			ui.Text(c, col.Type).FontSize(tinyText).TextColor(t.TextMuted).SingleLine().Shrink(2).MinWidth(0)
			ui.Spacer(c)
			iconButton(c, iconCopy, locales.ValueCopy()).Disabled(v.Null).OnClick(func() { c.WriteClipboard(v.Text) })
			iconButton(c, iconClose, locales.ValueClose()).OnClick(func() { p.closeValue(r) })
		})
		hairline(c)
		if doc != nil {
			p.docView(c, r, doc)
			return
		}
		if v.Null {
			ui.Column(c).Fill().Padding(t.Space(3)).Children(func() {
				ui.Text(c, "NULL").Italic().TextColor(t.TextMuted).Font(monospace).FontSize(smallText)
			})
		} else {
			// The key gives each value an editor of its own, with its own scroll and selection.
			c.Key(in.text)
			code(c, in.text, p.font).Fill()
		}
		hairline(c)
		ui.Row(c).FillWidth().MinHeight(rowHeight).Shrink(0).Padding(t.Space(0.5), t.Space(3)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, size(v, in.formatted)).FontSize(smallText).TextColor(t.TextMuted).SingleLine()
		})
	})
}

func (p *QueryPane) docView(c *ui.Context, r *result, d *docEdit) {
	t := c.Theme()
	// Rows being read take the place of those the cell is of, and of the text with them.
	d.text.ReadOnly = p.running
	// The key gives each edit an editor of its own, which takes the keyboard as it opens.
	c.Key(d.text)
	text := code(c, d.text, p.font).Fill().AutoFocus()
	if d.focus {
		d.focus = false
		text.Focus()
	}
	hairline(c)
	// The message has lines of its own, and the buttons go one under the other in a panel too narrow for both, so that neither is cut.
	ui.Column(c).FillWidth().Shrink(0).Padding(t.Space(1), t.Space(2), t.Space(1), t.Space(3)).Gap(t.Space(1)).Children(func() {
		if d.err != "" {
			ui.Text(c, d.err).FontSize(smallText).TextColor(t.Danger).Selectable().FillWidth().MaxLines(2).Tooltip(d.err)
		}
		ui.Row(c).FillWidth().Gap(t.Space(2)).Justify(ui.End).Wrap().Children(func() {
			ui.Button(c, locales.CommonCancel()).Height(24).Shrink(0).OnClick(func() { p.cancelDoc(r) })
			ui.PrimaryButton(c, locales.ValueApply()).Height(24).Shrink(0).Tooltip(locales.ValueApplyTip()).OnClick(func() { p.applyDoc(r) })
		})
	})
}

// size says how much v holds, and that it is shown laid out when it is.
func size(v driver.Value, formatted bool) string {
	if v.Null {
		return locales.ValueNone()
	}
	s := locales.ValueCharacters(utf8.RuneCountInString(v.Text))
	if lines := strings.Count(v.Text, "\n") + 1; lines > 1 {
		s += " · " + locales.ValueLines(lines)
	}
	if formatted {
		s += " · " + locales.ValueFormatted()
	}
	return s
}
