package app

import "github.com/egoist/mygo/ui"

// The icons are drawn on a 24 by 24 grid and take the color of the text around them.
var (
	iconRun      = filled(`<path d="M7 4.5v15l12-7.5z"/>`)
	iconRunAll   = filled(`<path d="M3 5v14l9.5-7z"/><path d="M12.5 5v14L22 12z"/>`)
	iconStop     = filled(`<rect x="6" y="6" width="12" height="12" rx="1.5"/>`)
	iconReload   = stroked(`<path d="M20 12a8 8 0 1 1-2.6-5.9"/><path d="M20 4v5h-5"/>`)
	iconClose    = stroked(`<path d="M6 6l12 12M18 6L6 18"/>`)
	iconPin      = stroked(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`)
	iconFile     = stroked(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h6"/>`)
	iconRows     = stroked(`<rect x="4" y="5" width="16" height="14" rx="2"/><path d="M4 10h16M4 14.5h16M10 10v9"/>`)
	iconFields   = stroked(`<path d="M9 7h11M9 12h11M9 17h11"/><path d="M4.5 7h.01M4.5 12h.01M4.5 17h.01"/>`)
	iconLinks    = stroked(`<rect x="3" y="4" width="7" height="6" rx="1.5"/><rect x="14" y="14" width="7" height="6" rx="1.5"/><path d="M10 7h3a2 2 0 0 1 2 2v5"/>`)
	iconPlus     = stroked(`<path d="M12 5v14M5 12h14"/>`)
	iconMinus    = stroked(`<path d="M5 12h14"/>`)
	iconCheck    = stroked(`<path d="M5 12.5l4.5 4.5L19 7.5"/>`)
	iconChevron  = stroked(`<path d="M6 9l6 6 6-6"/>`)
	iconUp       = stroked(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	iconDown     = stroked(`<path d="M12 5v14M6 13l6 6 6-6"/>`)
	iconSwap     = stroked(`<path d="M4 8h15M15 4l4 4-4 4"/><path d="M20 16H5M9 12l-4 4 4 4"/>`)
	iconFolder   = stroked(`<path d="M3.5 7a2 2 0 0 1 2-2h4l2 2.5h7a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>`)
	iconTrash    = stroked(`<path d="M4.5 7h15"/><path d="M9.5 7V5a1 1 0 0 1 1-1h3a1 1 0 0 1 1 1v2"/><path d="M6.5 7l.8 11.2a2 2 0 0 0 2 1.8h5.4a2 2 0 0 0 2-1.8L17.5 7"/><path d="M10 11v5M14 11v5"/>`)
	iconImport   = stroked(`<path d="M12 3v10.5M8 9.5l4 4 4-4"/><path d="M4.5 14.5v3a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-3"/>`)
	iconExport   = stroked(`<path d="M12 4v11M7.5 10.5L12 15l4.5-4.5"/><path d="M5 19.5h14"/>`)
	iconCopy     = stroked(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V6a2 2 0 0 1 2-2h9"/>`)
	iconPanel    = stroked(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M14.5 4.5v15"/>`)
	iconSidebar  = stroked(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M9.5 4.5v15"/>`)
	iconFollow   = stroked(`<path d="M19 13.5V19a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5.5"/><path d="M14.5 3.5h6v6M20.5 3.5L11 13"/>`)
	iconFit      = stroked(`<path d="M4 9V5h4M20 9V5h-4M4 15v4h4M20 15v4h-4"/>`)
	iconCalendar = stroked(`<rect x="4" y="5.5" width="16" height="14" rx="2"/><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4"/>`)
	iconCode     = stroked(`<path d="M8.5 7L3.5 12l5 5M15.5 7l5 5-5 5"/>`)
	// A step with the two it reads from under it.
	iconPlan    = stroked(`<rect x="3.5" y="3.5" width="8" height="5" rx="1.5"/><rect x="12.5" y="9.5" width="8" height="5" rx="1.5"/><rect x="12.5" y="15.5" width="8" height="5" rx="1.5"/><path d="M7.5 8.5V18h5M7.5 12h5"/>`)
	iconHistory = stroked(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`)
	iconSaved   = stroked(`<path d="M7 4h10a1 1 0 0 1 1 1v15l-6-4.5L6 20V5a1 1 0 0 1 1-1z"/>`)
	// A broom: its handle, the band that holds the bristles, and the bristles fanning out below it.
	iconSweep = stroked(`<path d="M20 4l-6.5 6.5"/><path d="M10.5 8l5.5 5.5"/><path d="M10.5 8C7 8.5 4.5 11.5 4 16l4 4c4.5-.5 7.5-3 8-6.5"/><path d="M7.5 14.5l2 2"/>`)

	iconDatabase = stroked(`<ellipse cx="12" cy="6" rx="7.5" ry="3"/><path d="M4.5 6v12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3V6"/><path d="M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3"/>`)
	iconSequence = stroked(`<path d="M4 9h16M4 15h16M10 3L8 21M16 3l-2 18"/>`)
	iconTrigger  = stroked(`<path d="M13 3L5.5 13.5H12l-1 7.5 7.5-10.5H12z"/>`)
	iconRoutine  = stroked(`<path d="M16.5 4.5c-2.6-.6-4.2.6-4.7 3.2L9.6 19.5c-.4 1.9-1.6 2.6-3.6 2"/><path d="M7.5 10.5h8"/>`)
	iconRole     = stroked(`<circle cx="12" cy="8" r="3.5"/><path d="M5 20c.6-3.8 3.3-6 7-6s6.4 2.2 7 6"/>`)
	iconTable    = stroked(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M3.5 9.5h17M3.5 14.5h17M9.5 9.5v10M15 9.5v10"/>`)
)

func filled(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">` + shapes + `</svg>`))
}

func stroked(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

func iconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return ghost(c, icon, label, false)
}

// primaryIconButton is iconButton for the one action a bar is for, drawn in the accent color.
func primaryIconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return ghost(c, icon, label, true)
}

func ghost(c *ui.Context, icon *ui.SVG, label string, accent bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Size(24, 24).Radius(itemRadius).Shrink(0)
	color := t.TextMuted
	switch {
	case accent:
		color = t.Accent
	case b.Hovered():
		color = t.Text
	}
	switch {
	case b.Pressed():
		b.Background(glass(c).SurfacePressed)
	case b.Hovered():
		b.Background(glass(c).SurfaceHover)
	}
	return b.TextColor(color).Children(func() {
		ui.Icon(c, icon).Size(14, 14)
	})
}

// toggleButton is iconButton held down while on, which it also tells assistive technology.
func toggleButton(c *ui.Context, icon *ui.SVG, label string, on bool) ui.Element {
	t := c.Theme()
	b := ghost(c, icon, label, false)
	if on {
		b.Background(glass(c).SurfacePressed).TextColor(t.Text)
	}
	return b.Checked(on)
}

// treeIcon builds the mark that goes before a name in the connection tree, the size of a connection's logo.
func treeIcon(c *ui.Context, icon *ui.SVG, color ui.Color) {
	ui.Icon(c, icon).Size(logoSize, logoSize).Shrink(0).TextColor(color)
	ui.Column(c).Width(c.Theme().Space(1))
}
