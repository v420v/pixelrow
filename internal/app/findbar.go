package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/locales"
)

// findBar draws the find bar of an editor, which the editor opens with its own keys and places over its top right corner.
// The editor's own bar says its words in English alone, and its buttons that replace take the focus from the fields,
// after which Escape does not close the bar and no key reaches the editor.
// Here every button keeps the focus where it is.
// An editor too narrow for the whole bar leaves out the count, and a narrower one all but the fields and the buttons that show the replacement and close.
func (p *QueryPane) findBar(c *ui.Context, bar ui.Element, f *editor.FindBar) {
	t := c.Theme()
	counted := p.wide == 0 || p.wide >= findCounted
	whole := p.wide == 0 || p.wide >= findWhole
	bar.Gap(t.Space(1)).Padding(t.Space(1.5)).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).
		Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.18))
	field := func(value *string, label string, invalid bool, input func(ui.Element) ui.Element, inside func()) {
		box := ui.Row(c).AlignItems(ui.Center).MaxWidth(findField).
			Padding(0, t.Space(0.5), 0, 0).Background(t.Background).Radius(itemRadius)
		var in ui.Element
		box.Children(func() {
			in = input(ui.TextInputBase(c, value).Grow(1).Placeholder(label).Padding(t.Space(1), t.Space(2)).
				FontSize(smallText + 1).Label(label).FocusRing(false).Invalid(invalid))
			if whole && inside != nil {
				inside()
			}
		})
		border := t.Border
		switch {
		case invalid:
			border = t.Danger
		case in.Focused():
			border = t.Accent
		}
		box.Border(1, border)
	}
	toggle := func(on *bool, mark, label string) {
		b := ui.ToggleBase(c, on).Padding(t.Space(0.5), t.Space(1)).Radius(itemRadius).Label(label).Tooltip(label).KeepFocus()
		switch {
		case *on:
			b.Background(t.Accent.Alpha(0.2)).TextColor(t.Accent)
		case b.Hovered():
			b.Background(glass(c).SurfaceHover)
		}
		b.Children(func() { ui.Text(c, mark).FontSize(smallText - 1) })
	}
	row := func(children func()) {
		ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).KeepFocus().Children(children)
	}
	bar.Grid().ColumnTracks(ui.Fr(1), ui.FitContent()).Children(func() {
		// A press on the bar beside its fields would give the focus to the editor, where the next key replaces the match selected.
		ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(-1).KeepFocus()
		field(f.Query(), locales.FindQuery(), f.Err() != nil, f.QueryInput, func() {
			toggle(f.CaseSensitive(), "Aa", locales.FindMatchCase())
			toggle(f.WholeWord(), "ab", locales.FindWholeWord())
			toggle(f.Regexp(), ".*", locales.FindRegexp())
			toggle(f.InSelection(), "[ ]", locales.FindInSelection())
		})
		row(func() {
			count, current := f.Matches()
			status := locales.FindCount(current+1, count)
			switch {
			case f.Err() != nil:
				status = locales.FindInvalid()
			case *f.Query() == "":
				status = ""
			case count == 0:
				status = locales.FindNone()
			}
			if counted {
				ui.Text(c, status).FontSize(smallText).TextColor(t.TextMuted).FontFeatures("tnum").MinWidth(findCount).Role(ui.RoleStatus)
			}
			if whole && iconButton(c, iconUp, locales.FindPrevious()).KeepFocus().Clicked() {
				f.Previous()
			}
			if whole && iconButton(c, iconDown, locales.FindNext()).KeepFocus().Clicked() {
				f.Next()
			}
			if f.CanReplace() && toggleButton(c, iconSwap, locales.FindToggleReplace(), f.Replacing()).KeepFocus().Clicked() {
				f.SetReplacing(!f.Replacing())
			}
			if iconButton(c, iconClose, locales.FindClose()).KeepFocus().Clicked() {
				f.Close()
			}
		})
		if f.Replacing() {
			field(f.Replacement(), locales.FindReplacement(), false, f.ReplacementInput, nil)
			row(func() {
				if !whole {
					return
				}
				if ui.Button(c, locales.FindReplace()).Padding(t.Space(0.5), t.Space(2)).FontSize(smallText).KeepFocus().Clicked() {
					f.Replace()
				}
				if ui.Button(c, locales.FindReplaceAll()).Padding(t.Space(0.5), t.Space(2)).FontSize(smallText).KeepFocus().Clicked() {
					f.ReplaceAll()
				}
			})
		}
	})
}
