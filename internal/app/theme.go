package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// The look is quiet on purpose: neutral grays, hairline borders and small type, so that the data is what stands out.
// The shell of the window, which the sidebar lies on, is Surface, a shade off the Background of the sheet that holds the tabs.
var (
	lightTheme = themed(ui.LightTheme(), palette{
		background: "#fcfcfc", surface: "#f1f1f2", hover: "#e6e6e8", pressed: "#dcdcdf",
		border: "#dedee1", text: "#2b2d31", muted: "#7b7e86",
		accent: "#4a6fe3", accentHover: "#3f61cc", accentPressed: "#3654b5",
		danger: "#d1453b", warning: "#b7791f", success: "#2f9461",
	})
	darkTheme = themed(ui.DarkTheme(), palette{
		background: "#1e2024", surface: "#25272c", hover: "#2f3238", pressed: "#383b43",
		border: "#32353c", text: "#d6d9df", muted: "#8a8f99",
		accent: "#6d8ef2", accentHover: "#84a0f5", accentPressed: "#5b7bdb",
		danger: "#e5645a", warning: "#d9a441", success: "#55b987",
	})
)

type palette struct {
	background, surface, hover, pressed string
	border, text, muted                 string
	accent, accentHover, accentPressed  string
	danger, warning, success            string
}

func themed(t *ui.Theme, p palette) *ui.Theme {
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = ui.Hex(p.background), ui.Hex(p.surface), ui.Hex(p.hover), ui.Hex(p.pressed)
	t.Border, t.Text, t.TextMuted = ui.Hex(p.border), ui.Hex(p.text), ui.Hex(p.muted)
	t.Accent, t.AccentHover, t.AccentPressed = ui.Hex(p.accent), ui.Hex(p.accentHover), ui.Hex(p.accentPressed)
	t.Danger, t.Warning, t.Success = ui.Hex(p.danger), ui.Hex(p.warning), ui.Hex(p.success)
	t.Selection, t.Focus = t.Accent.Alpha(0.28), t.Accent.Alpha(0.6)
	t.Radius, t.FontSize = 4, 13
	return t
}

// The panels a space colors use these in place of the themes: the same, but for what marks an item under the pointer or chosen.
var lightGlass, darkGlass = glassOf(lightTheme), glassOf(darkTheme)

// glassOf returns t with shades of its text for its hover and pressed colors, which show the color under them where the theme's own would cover it in gray.
// They are as strong as makes them the theme's own colors on a panel without a color.
func glassOf(t *ui.Theme) *ui.Theme {
	g := *t
	g.SurfaceHover, g.SurfacePressed = t.Text.Alpha(0.056), t.Text.Alpha(0.107)
	return &g
}

// glass returns the theme for what is built on a panel that a space colors, light or dark as the frame's is.
func glass(c *ui.Context) *ui.Theme {
	if c.Theme().Dark {
		return darkGlass
	}
	return lightGlass
}

// The sidebar is built with these in place of the themes: the same, but for the line the toolkit draws between the panes of a split, which would cut the shell in two.
var lightBare, darkBare = bareOf(lightTheme), bareOf(darkTheme)

// The split of the shell is built with these: bare, but for the accent, in which the toolkit draws the line of a split under the pointer and while it is dragged.
// The shell shows no line there either: the sheet moving with the pointer says what is dragged, and its edge is where the pointer takes it.
var lightRail, darkRail = railOf(lightBare), railOf(darkBare)

// railShade is how much of the text shows around the line of the split when the keyboard has it, which nothing else would tell.
const railShade = 0.3

func railOf(t *ui.Theme) *ui.Theme {
	r := *t
	r.Accent, r.Focus = ui.Transparent, t.Text.Alpha(railShade)
	return &r
}

// steady holds, for each theme a split is built in, the same with its border for its accent.
// The views are built on the UI thread alone, which is what reads and writes it.
var steady = map[*ui.Theme]*ui.Theme{}

// split builds the split that build makes of first and second, with a line that stays as it is under the pointer and while it is dragged.
// The toolkit draws that line in the accent of the theme the split is built in, so it is built in one whose accent is its border, and its panes in the theme of c.
func split(c *ui.Context, build func(first, second func()) ui.Element, first, second func()) ui.Element {
	t := c.Theme()
	line := steady[t]
	if line == nil {
		same := *t
		same.Accent = t.Border
		line, steady[t] = &same, &same
	}
	// Without the background a Themed has of its own, which would cover what the split lies on.
	pane := func(fn func()) func() {
		return func() { ui.Themed(c, t).Fill().Background(ui.Transparent).Children(fn) }
	}
	around := ui.Themed(c, line).Background(ui.Transparent)
	around.Children(func() { build(pane(first), pane(second)).Fill() })
	return around
}

func rail(c *ui.Context) *ui.Theme {
	if c.Theme().Dark {
		return darkRail
	}
	return lightRail
}

func bareOf(t *ui.Theme) *ui.Theme {
	b := *t
	b.Border = ui.Transparent
	return &b
}

func bare(c *ui.Context) *ui.Theme {
	if c.Theme().Dark {
		return darkBare
	}
	return lightBare
}

func useTheme(c *ui.Context) {
	if c.Theme().Dark {
		c.SetTheme(darkTheme)
	} else {
		c.SetTheme(lightTheme)
	}
}

// Sizes shared by the panels, so their edges line up across the window.
const (
	barHeight = 36
	rowHeight = 26
	// tabHeight leaves the bar a little around a tab.
	tabHeight = 30
	// tabsGap is what lies between two tabs of a bar.
	tabsGap   = 2
	smallText = 12
	tinyText  = 11
	// findField is the most a field of the find bar of an editor is wide.
	findField = 300
	// findCount keeps the buttons of the find bar in place as the count of matches changes.
	findCount = 72
	// findCounted is the least width of an editor whose find bar shows the count of matches,
	// and findWhole of one whose bar shows more than its fields.
	findCounted = 560
	findWhole   = 360
	// itemRadius rounds what a panel fills: the search field, the items of the tree and the buttons under the pointer or chosen, and the tabs.
	itemRadius = 7
	// searchHeight is how tall the search field of the sidebar is.
	// inputHeight is shared by every field of a dialog, typed in or chosen from, and is taller: a form is filled in where the sidebar is glanced at.
	searchHeight = 28
	inputHeight  = 32
	// fieldHeight and fieldRadius shape the field of a table's condition, a pill as the address of a browser is.
	fieldHeight = 34
	fieldRadius = 11
	// shellGap is how much of the shell shows around the sheet of the tabs and between two of them, and sheetRadius rounds a sheet, as a window is rounded.
	shellGap    = 8
	sheetRadius = 10
	// dialogRadius rounds a dialog, more than what it holds, as a window is rounded more than its panels' items.
	dialogRadius = 14
	// markSize is the side of the box of a check box and of a radio button, which is that of the toolkit's own.
	markSize = 16
	// The shades of the text that fill a control with no color of its own: at rest, lit (typed in, or under the pointer) and pressed.
	shadeRest, shadeLit, shadePressed = 0.07, 0.12, 0.17
)

// sheetShadow lifts the sheet of the tabs off the shell, softly and all around, in place of a line at its edge.
var sheetShadow = ui.RGBA(0, 0, 0, 0.28)

// listShadow is under a list that opens over a dialog, darker than the toolkit's own: the list is the color of the dialog, and is told from it by its edge and this.
var listShadow = ui.RGBA(0, 0, 0, 0.28)

// What lies over the window, a dialog or a list, is told from the panels under it by being lighter than they are.
func lifted(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface.Mix(t.Text, 0.06)
	}
	return t.Background
}

// monospace is the font of data: the cells of a result, and names read as code.
const monospace = "monospace"

func heading(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(tinyText).FontWeight(600).LetterSpacing(0.4).TextColor(c.Theme().TextMuted).SingleLine()
}

func hairline(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
}

// quiet fills a field with a shade of the text rather than the theme's own color: the color of a space shows through it, where a field of its own color would sit on the panel as a slab.
// The toolkit borders a field in the accent while it is typed in, which no color given here replaces: without a border, the deeper shade of lit tells it instead.
func quiet(c *ui.Context, e ui.Element, lit bool) ui.Element {
	shade := float32(shadeRest)
	if lit {
		shade = shadeLit
	}
	return e.Background(c.Theme().Text.Alpha(shade)).BorderWidth(0, 0, 0, 0).Radius(itemRadius)
}

const (
	// tintShare is how much of a color's strength a tint keeps, and tintMost the most it may have (as the chroma of Oklch): enough to tell one tint from another, on a panel that stays quiet.
	tintShare = 0.4
	tintMost  = 0.06
)

// tint returns base in the hue of color: as light as base is, whatever color is, so that what is read on base reads as well on its tint, in the light theme and the dark.
// A color without a hue, as a gray, leaves base as it is.
func tint(base, color ui.Color) ui.Color {
	lightness, _, _ := oklch(base)
	_, chroma, hue := oklch(color)
	if chroma < 0.01 {
		return base
	}
	chroma = min(chroma*tintShare, tintMost)
	for {
		out := ui.Oklch(lightness, chroma, hue).SRGB()
		// Near white and near black a screen has little room for color, and shows what it cannot as lighter or darker: less color it can.
		if l, _, _ := oklch(out); chroma < 0.005 || l-lightness < 0.005 && lightness-l < 0.005 {
			return out
		}
		chroma *= 0.8
	}
}

// oklch returns the lightness, chroma and hue in degrees of an opaque color, as CSS's oklch() has them.
func oklch(c ui.Color) (l, chroma, hue float32) {
	// The channels as light adds up, which the bytes of sRGB do not.
	linear := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	// The matrices are those of Oklab's definition.
	lc := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	mc := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	sc := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	okA := 1.9779984951*lc - 2.4285922050*mc + 0.4505937099*sc
	okB := 0.0259040371*lc + 0.7827717662*mc - 0.8086757660*sc
	return float32(0.2104542553*lc + 0.7936177850*mc - 0.0040720468*sc), float32(math.Hypot(okA, okB)), float32(math.Atan2(okB, okA) * 180 / math.Pi)
}
