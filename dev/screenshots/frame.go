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

	// The Dock lies below the window. The icon of the app is the one the pointer is on, so it is drawn larger than the Dock is tall, as the Dock magnifies, and reaches over the foot of the window.
	// iconShape is the side of the shape in the icon's picture, which has iconEmpty of every 1024 on each side empty, and iconOverlap how much of the shape covers the window.
	iconShape   = 340
	iconEmpty   = 100
	iconOverlap = 90
	iconDrop    = 12
	iconBlur    = 16
	iconAlpha   = 0.4

	// The other apps of the Dock are tiles of no app at all, the nearest ones magnified a little too.
	tile       = 170
	tileNear   = 205
	tileGap    = 26
	tileRadius = 0.225
	tileAlpha  = 0.2

	dockPadX    = 30
	dockPadTop  = 22
	dockPadFoot = 30
	dockRadius  = 62
	dockAlpha   = 0.18
	dockEdge    = 0.28
	// A dot under an icon tells that its app is running.
	dotRadius = 7
	dotAlpha  = 0.6
)

var white = color.NRGBA{0xff, 0xff, 0xff, 0xff}

var lights = []color.NRGBA{{0xff, 0x5f, 0x57, 0xff}, {0xfe, 0xbc, 0x2e, 0xff}, {0x28, 0xc8, 0x40, 0xff}}

// frame puts content into the window of a Mac, on a background that runs from one color at the top left to another at the bottom right.
// icon, if not nil, is drawn in a Dock below the window, as the app that was started from it, and the picture is as much taller as the Dock needs.
func frame(content image.Image, from, to color.NRGBA, icon image.Image) image.Image {
	size := content.Bounds().Size()
	w, h := size.X+2*margin, size.Y+titleBar+2*margin
	// The window, in the picture.
	x0, y0 := float64(margin), float64(margin-lift)
	x1, y1 := x0+float64(size.X), y0+float64(titleBar+size.Y)
	// The bar continues what the content has at its top left corner, so that it follows the theme.
	bar := color.NRGBAModel.Convert(content.At(content.Bounds().Min.X+2, content.Bounds().Min.Y+2)).(color.NRGBA)

	// The shape of the icon, in the picture, and its picture around it. All icons of the Dock stand on ground.
	middle := (x0 + x1) / 2
	ground := y1 - iconOverlap + iconShape
	sx0, sy0, sx1, sy1 := middle-iconShape/2, ground-iconShape, middle+iconShape/2, ground
	scale := float64(iconShape) / (1024 - 2*iconEmpty)
	ix0, iy0, iconSize := sx0-iconEmpty*scale, sy0-iconEmpty*scale, 1024*scale
	// The tiles, by their left edges and sizes, out from the icon on both sides.
	var tiles [][2]float64
	left, right := sx0, sx1
	for _, side := range []float64{tileNear, tile} {
		tiles = append(tiles, [2]float64{left - tileGap - side, side}, [2]float64{right + tileGap, side})
		left, right = left-tileGap-side, right+tileGap+side
	}
	dx0, dy0, dx1, dy1 := left-dockPadX, ground-tile-dockPadTop, right+dockPadX, ground+dockPadFoot
	if icon != nil {
		h = int(dy1) + margin - lift
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// The colors change along the diagonal, as a CSS gradient of 135 degrees does.
			c := mix(from, to, (float64(x)+float64(y))/float64(w+h-2))
			px, py := float64(x)+0.5, float64(y)+0.5
			shade := shadowAlpha * (normal((px-x0)/shadowBlur) - normal((px-x1)/shadowBlur)) *
				(normal((py-y0-shadowDrop)/shadowBlur) - normal((py-y1-shadowDrop)/shadowBlur))
			c = mix(c, color.NRGBA{A: 0xff}, shade)

			if icon != nil {
				// The Dock is glass: it lightens what is behind it, and its edge catches more light.
				dock := roundedRect(px, py, dx0, dy0, dx1, dy1, dockRadius)
				edge := dock - roundedRect(px, py, dx0+2, dy0+2, dx1-2, dy1-2, dockRadius-2)
				c = mix(c, white, dockAlpha*dock+(dockEdge-dockAlpha)*edge)
				for _, t := range tiles {
					c = mix(c, white, tileAlpha*roundedRect(px, py, t[0], ground-t[1], t[0]+t[1], ground, tileRadius*t[1]))
				}
			}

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
			if icon != nil {
				shade := iconAlpha * (normal((px-sx0)/iconBlur) - normal((px-sx1)/iconBlur)) *
					(normal((py-sy0-iconDrop)/iconBlur) - normal((py-sy1-iconDrop)/iconBlur))
				c = mix(c, color.NRGBA{A: 0xff}, shade)
				if px > ix0 && px < ix0+iconSize && py > iy0 && py < iy0+iconSize {
					over, alpha := sample(icon, (px-ix0)/iconSize, (py-iy0)/iconSize, 1/iconSize)
					c = mix(c, over, alpha)
				}
				c = mix(c, color.NRGBA{A: 0xff}, dotAlpha*coverage(dotRadius-math.Hypot(px-middle, py-(ground+dockPadFoot/2))))
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

// sample returns the color of img around the point x, y, both from 0 to 1, and how much it covers there.
// It averages a square of the side given, as one pixel of a smaller picture stands for many of img.
func sample(img image.Image, x, y, side float64) (color.NRGBA, float64) {
	const n = 4
	b := img.Bounds()
	var r, g, bl, a float64
	for i := range n {
		for j := range n {
			sx := b.Min.X + int((x+side*((float64(i)+0.5)/n-0.5))*float64(b.Dx()))
			sy := b.Min.Y + int((y+side*((float64(j)+0.5)/n-0.5))*float64(b.Dy()))
			if !image.Pt(sx, sy).In(b) {
				continue
			}
			// The colors are weighed by how much they cover, so that the empty pixels at an edge do not darken it.
			pr, pg, pb, pa := img.At(sx, sy).RGBA()
			r, g, bl, a = r+float64(pr), g+float64(pg), bl+float64(pb), a+float64(pa)
		}
	}
	if a == 0 {
		return color.NRGBA{}, 0
	}
	return color.NRGBA{uint8(r / a * 255), uint8(g / a * 255), uint8(bl / a * 255), 0xff}, a / (n * n * 0xffff)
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
