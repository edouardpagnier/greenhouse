package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"golang.org/x/image/vector"
)

// The menu bar icon is drawn in code: a small leaf, as a macOS template image
// (black + alpha, recoloured by the system for light/dark menu bars). The
// "bud" variant adds a dot when Claude has finished or is waiting.
//
// macOS sizes tray icons to the menu bar thickness (22pt), so we render at
// 44px for Retina displays.

const trayIconSize = 44

// trayIconPNG renders the menu bar icon.
func trayIconPNG(withBud bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, trayIconSize, trayIconSize))
	ink := image.NewUniform(color.Black)

	// Leaf body: a pointed oval from the base (bottom-left) to the tip
	// (top-right).
	fill(img, ink, func(r *vector.Rasterizer) {
		r.MoveTo(11, 33)
		r.CubeTo(8, 19, 20, 7, 37, 8)
		r.CubeTo(38, 25, 26, 37, 11, 33)
		r.ClosePath()
	})
	// Midrib, cut out of the leaf.
	cut(img, func(r *vector.Rasterizer) { thickLine(r, 13, 31, 31, 14, 1.6) })
	// Stem.
	fill(img, ink, func(r *vector.Rasterizer) { thickLine(r, 12.5, 32, 6, 39, 2.6) })

	if withBud {
		// Transparent ring so the dot stays readable over the leaf.
		cut(img, func(r *vector.Rasterizer) { circle(r, 35, 35, 8.5) })
		fill(img, ink, func(r *vector.Rasterizer) { circle(r, 35, 35, 6) })
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an in-memory RGBA image cannot fail
	}
	return buf.Bytes()
}

// fill paints the path with src over dst.
func fill(dst *image.RGBA, src image.Image, path func(*vector.Rasterizer)) {
	r := vector.NewRasterizer(trayIconSize, trayIconSize)
	path(r)
	r.Draw(dst, dst.Bounds(), src, image.Point{})
}

// cut erases the path from dst ("destination-out"), keeping anti-aliasing.
// draw.Src cannot be used: the rasterizer would clear every pixel outside
// the path too.
func cut(dst *image.RGBA, path func(*vector.Rasterizer)) {
	r := vector.NewRasterizer(trayIconSize, trayIconSize)
	path(r)
	mask := image.NewAlpha(dst.Bounds())
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	for i, m := range mask.Pix {
		keep := 255 - uint32(m)
		for c := 0; c < 4; c++ { // premultiplied RGBA: scale every channel
			p := &dst.Pix[i*4+c]
			*p = uint8(uint32(*p) * keep / 255)
		}
	}
}

// thickLine adds a rectangle of width w around the segment (x0,y0)-(x1,y1).
func thickLine(r *vector.Rasterizer, x0, y0, x1, y1, w float32) {
	dx, dy := x1-x0, y1-y0
	l := float32(math.Hypot(float64(dx), float64(dy)))
	nx, ny := -dy/l*w/2, dx/l*w/2
	r.MoveTo(x0+nx, y0+ny)
	r.LineTo(x1+nx, y1+ny)
	r.LineTo(x1-nx, y1-ny)
	r.LineTo(x0-nx, y0-ny)
	r.ClosePath()
}

// circle adds a circle approximated by four cubic Bézier arcs.
func circle(r *vector.Rasterizer, cx, cy, rad float32) {
	k := float32(0.5523) * rad
	r.MoveTo(cx+rad, cy)
	r.CubeTo(cx+rad, cy+k, cx+k, cy+rad, cx, cy+rad)
	r.CubeTo(cx-k, cy+rad, cx-rad, cy+k, cx-rad, cy)
	r.CubeTo(cx-rad, cy-k, cx-k, cy-rad, cx, cy-rad)
	r.CubeTo(cx+k, cy-rad, cx+rad, cy-k, cx+rad, cy)
	r.ClosePath()
}
