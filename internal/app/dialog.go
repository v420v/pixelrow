package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/locales"
)

// A dialog has the controls of the sidebar but not the colors of its space: in them it would read as more of the sidebar, not as something over the window.
func dialog(c *ui.Context, open *bool, width float32, fn func()) ui.Element {
	t := c.Theme()
	return ui.Modal(c, open, func() {
		// Without the background a Themed has of its own, which would cover the panel's.
		ui.Themed(c, glass(c)).Background(ui.Transparent).CaretColor(t.Text).Width(width).Gap(t.Space(3)).Shrink(1).MinHeight(0).Children(fn)
	}).Background(lifted(t)).Radius(dialogRadius)
}

// field shapes what is typed in, a text input or one with suggestions, as the fields of a dialog are.
func field(c *ui.Context, in ui.Element) ui.Element {
	return quiet(c, in.Height(inputHeight).Padding(0, c.Theme().Space(2.5)), in.Focused())
}

func input(c *ui.Context, value *string) ui.Element {
	return field(c, ui.TextInput(c, value))
}

func button(c *ui.Context, label string) ui.Element {
	return pressable(c, ui.Button(c, label))
}

func primaryButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, label).Radius(itemRadius)
}

// pressable is quiet for what is clicked rather than typed in: the toolkit shows a button under the pointer or pressed only on the background it gave it.
func pressable(c *ui.Context, b ui.Element) ui.Element {
	quiet(c, b, b.Hovered())
	if b.Pressed() {
		b.Background(c.Theme().Text.Alpha(shadePressed))
	}
	return b
}

// control returns what a click on the name goes to.
func labeled(c *ui.Context, label string, control func() ui.Element) ui.Element {
	t := c.Theme()
	return ui.Column(c).Gap(t.Space(1)).Children(func() {
		name := ui.Text(c, label).FontSize(smallText).TextColor(t.TextMuted)
		control().LabelledBy(name)
	})
}

// icon builds the mark that goes before the name of an option, in the field and in the list.
// The list does not scroll, so it is for a few options, as the kinds of database are.
func choice(c *ui.Context, selected *string, options []string, icon func(c *ui.Context, option string)) ui.Element {
	t := c.Theme()
	sel := ui.SelectBase(c, selected)
	b := pressable(c, sel.Trigger.Height(inputHeight).Padding(0, t.Space(2.5)).Justify(ui.SpaceBetween).AlignItems(ui.Center))
	b.Children(func() {
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).MinWidth(0).Children(func() {
			icon(c, *selected)
			ui.Text(c, *selected).SingleLine()
		})
		ui.Icon(c, iconChevron).Size(12, 12).Shrink(0).TextColor(t.TextMuted)
	})
	sel.Popup(func(panel ui.Element) {
		// The color of the dialog under it, so an edge and a shadow tell the list from it.
		panel.Margin(t.Space(1), 0, 0, 0).Padding(t.Space(1)).Gap(2).Radius(itemRadius+t.Space(1)).Background(lifted(t)).Border(1, t.Text.Alpha(shadeLit))
		panel.Shadow(0, 8, 24, 0, listShadow)
		for _, option := range options {
			item := sel.Item(option).Gap(t.Space(2)).AlignItems(ui.Center).Padding(t.Space(1.5), t.Space(2.5)).Radius(itemRadius)
			// The stronger mark is where the arrows are, which starts on the option chosen.
			switch {
			case item.Highlighted():
				item.Background(glass(c).SurfacePressed)
			case option == *selected:
				item.Background(glass(c).SurfaceHover)
			}
			item.Children(func() {
				icon(c, option)
				ui.Text(c, option).SingleLine()
			})
		}
	})
	return b
}

// section is a part of a form that opens under its name, a row across the form marked under the pointer as an item of the tree is.
func section(c *ui.Context, label string, open *bool, fn func()) {
	t := c.Theme()
	ui.Column(c).Shrink(0).Children(func() {
		p := ui.CollapsibleBase(c, open)
		row := p.Trigger.Height(rowHeight).AlignItems(ui.Center).Gap(t.Space(1.5)).Padding(0, t.Space(1.5)).Radius(itemRadius)
		if row.Hovered() {
			row.Background(glass(c).SurfaceHover)
		}
		row.Children(func() {
			// The arrow points to the name while closed, and turns down as the section opens.
			ui.Icon(c, iconChevron).Size(12, 12).Shrink(0).TextColor(t.TextMuted).Rotate(90*p.Progress() - 90)
			ui.Text(c, label).SingleLine()
		})
		// Under the name, not under the arrow.
		p.Panel(fn).Padding(t.Space(1), 0).PaddingStart(t.Space(1.5) + 12 + t.Space(1.5))
	})
}

func check(c *ui.Context, checked *bool, label string) ui.Element {
	t := c.Theme()
	row := ui.CheckboxBase(c, checked).Gap(t.Space(2)).AlignItems(ui.Center)
	on := *checked
	return row.Children(func() {
		mark(c, on, 5).Children(func() {
			if on {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(t.AccentText)
			}
		})
		ui.Text(c, label)
	})
}

func radio[T comparable](c *ui.Context, selected *T, value T, label string) ui.Element {
	t := c.Theme()
	row := ui.RadioBase(c, selected, value).Gap(t.Space(2)).AlignItems(ui.Center)
	on := *selected == value
	return row.Children(func() {
		mark(c, on, markSize/2).Children(func() {
			if on {
				ui.Column(c).Size(6, 6).Radius(3).Background(t.AccentText)
			}
		})
		ui.Text(c, label)
	})
}

// A mark does not change under the pointer: reading that would build the window again for each of a long list of tables.
func mark(c *ui.Context, on bool, radius float32) ui.Element {
	t := c.Theme()
	box := ui.Row(c).Size(markSize, markSize).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Radius(radius)
	if on {
		return box.Background(t.Accent)
	}
	return box.Background(t.Text.Alpha(shadeLit))
}

func programField(c *ui.Context, name string, program *string) {
	t := c.Theme()
	hint := locales.ToolSetHint(name)
	ui.Column(c).Gap(t.Space(1)).Children(func() {
		labeled(c, name, func() ui.Element {
			// The description is for assistive technology, which does not tie the text under the field to it.
			return input(c, program).Placeholder("/path/to/" + name).Description(hint)
		})
		ui.Text(c, hint).FontSize(smallText).TextColor(t.TextMuted)
	})
}
