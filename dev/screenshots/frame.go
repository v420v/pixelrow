package main

import (
	"image"
	"image/color"
	"math"
)

// The sizes of the frame, in pixels of a window drawn 2600 wide.
const (
	// margin is the room around the window, which stands lift above the middle of it so that its shadow has room below.
	margin, lift = 77, 30
	// titleBar is the bar the system would draw above the content, with its three buttons.
	titleBar = 94
	radius   = 34

	lightRadius  = 17.75
	lightX       = 56.5
	lightY       = 50.5
	lightSpacing = 56

	// The shadow is the window's own shape moved down and blurred.
	shadowDrop  = 30
	shadowBlur  = 35
	shadowAlpha = 0.52
)

var lights = []color.NRGBA{{0xff, 0x5f, 0x57, 0xff}, {0xfe, 0xbc, 0x2e, 0xff}, {0x28, 0xc8, 0x40, 0xff}}

// frame puts content into the window of a Mac, on a background that runs from one color at the top left to another at the bottom right.
func frame(content image.Image, from, to color.NRGBA) image.Image {
	size := content.Bounds().Size()
	w, h := size.X+2*margin, size.Y+titleBar+2*margin
	// The window, in the picture.
	x0, y0 := float64(margin), float64(margin-lift)
	x1, y1 := x0+float64(size.X), y0+float64(titleBar+size.Y)
	// The bar continues what the content has at its top left corner, so that it follows the theme.
	bar := color.NRGBAModel.Convert(content.At(content.Bounds().Min.X+2, content.Bounds().Min.Y+2)).(color.NRGBA)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// The colors change along the diagonal, as a CSS gradient of 135 degrees does.
			c := mix(from, to, (float64(x)+float64(y))/float64(w+h-2))
			px, py := float64(x)+0.5, float64(y)+0.5
			shade := shadowAlpha * (normal((px-x0)/shadowBlur) - normal((px-x1)/shadowBlur)) *
				(normal((py-y0-shadowDrop)/shadowBlur) - normal((py-y1-shadowDrop)/shadowBlur))
			c = mix(c, color.NRGBA{A: 0xff}, shade)

			if inside := roundedRect(px, py, x0, y0, x1, y1, radius); inside > 0 {
				window := bar
				if cy := y - int(y0) - titleBar; cy >= 0 && cy < size.Y && x >= margin && x < margin+size.X {
					window = color.NRGBAModel.Convert(content.At(content.Bounds().Min.X+x-margin, content.Bounds().Min.Y+cy)).(color.NRGBA)
				}
				for i, light := range lights {
					cx, cy := x0+lightX+float64(i)*lightSpacing, y0+lightY
					window = mix(window, light, coverage(lightRadius-math.Hypot(px-cx, py-cy)))
				}
				c = mix(c, window, inside)
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

// roundedRect returns how much of the pixel at x, y a rectangle with round corners covers, from 0 to 1.
func roundedRect(x, y, x0, y0, x1, y1, r float64) float64 {
	dx := math.Max(math.Max(x0+r-x, x-(x1-r)), 0)
	dy := math.Max(math.Max(y0+r-y, y-(y1-r)), 0)
	if dx == 0 || dy == 0 {
		return coverage(math.Min(math.Min(x-x0, x1-x), math.Min(y-y0, y1-y)))
	}
	return coverage(r - math.Hypot(dx, dy))
}

// coverage turns how far inside an edge the middle of a pixel is into how much of the pixel is inside.
func coverage(inside float64) float64 { return math.Min(math.Max(inside+0.5, 0), 1) }

// normal is the share of a blurred edge that lies before x, in widths of the blur.
func normal(x float64) float64 { return 0.5 * (1 + math.Erf(x/math.Sqrt2)) }

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = math.Min(math.Max(t, 0), 1)
	channel := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t)) }
	return color.NRGBA{channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B), 0xff}
}
