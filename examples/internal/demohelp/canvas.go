// Copyright (c) 2026 Neomantra Corp.

package demohelp

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Canvas draws antialiased vector shapes and bitmap labels onto an RGBA image.
// Each shape is rasterized inside its own tight bounding box.
type Canvas struct {
	Img *image.RGBA
	ras *vector.Rasterizer
}

// NewCanvas allocates a w×h RGBA canvas filled with bg.
func NewCanvas(w, h int, bg color.RGBA) Canvas {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	return Canvas{Img: img, ras: &vector.Rasterizer{}}
}

func (c Canvas) fillBox(x0, y0, x1, y1 float64, col color.Color, path func(r *vector.Rasterizer, ox, oy float64)) {
	b := c.Img.Bounds()
	ix0 := max(b.Min.X, int(math.Floor(x0))-1)
	iy0 := max(b.Min.Y, int(math.Floor(y0))-1)
	ix1 := min(b.Max.X, int(math.Ceil(x1))+1)
	iy1 := min(b.Max.Y, int(math.Ceil(y1))+1)
	if ix0 >= ix1 || iy0 >= iy1 {
		return
	}
	c.ras.Reset(ix1-ix0, iy1-iy0)
	c.ras.DrawOp = draw.Over
	path(c.ras, float64(ix0), float64(iy0))
	c.ras.Draw(c.Img, image.Rect(ix0, iy0, ix1, iy1), &image.Uniform{C: col}, image.Point{})
}

// Rect fills a solid axis-aligned rectangle.
func (c Canvas) Rect(x0, y0, x1, y1 int, col color.Color) {
	r := image.Rect(x0, y0, x1, y1).Intersect(c.Img.Bounds())
	if !r.Empty() {
		draw.Draw(c.Img, r, &image.Uniform{C: col}, image.Point{}, draw.Over)
	}
}

// RoundedRect fills a rectangle with rounded corners.
func (c Canvas) RoundedRect(x0, y0, x1, y1, radius float64, col color.Color) {
	c.fillBox(x0, y0, x1, y1, col, func(r *vector.Rasterizer, ox, oy float64) {
		const n = 8
		corner := func(cx, cy, from float64) {
			for i := 0; i <= n; i++ {
				a := from + (math.Pi/2)*float64(i)/n
				r.LineTo(float32(cx-ox+radius*math.Cos(a)), float32(cy-oy+radius*math.Sin(a)))
			}
		}
		r.MoveTo(float32(x0-ox+radius), float32(y0-oy))
		corner(x1-radius, y0+radius, -math.Pi/2)
		corner(x1-radius, y1-radius, 0)
		corner(x0+radius, y1-radius, math.Pi/2)
		corner(x0+radius, y0+radius, math.Pi)
		r.ClosePath()
	})
}

// Circle fills an antialiased disc centered at (cx, cy).
func (c Canvas) Circle(cx, cy, radius float64, col color.Color) {
	if radius <= 0 {
		return
	}
	steps := max(16, min(96, int(radius*2.5)))
	c.fillBox(cx-radius, cy-radius, cx+radius, cy+radius, col, func(r *vector.Rasterizer, ox, oy float64) {
		for i := 0; i <= steps; i++ {
			a := 2 * math.Pi * float64(i) / float64(steps)
			x := float32(cx - ox + radius*math.Cos(a))
			y := float32(cy - oy + radius*math.Sin(a))
			if i == 0 {
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
		r.ClosePath()
	})
}

// Ring strokes an antialiased ring centered at (cx, cy).
func (c Canvas) Ring(cx, cy, radius, thickness float64, col color.Color) {
	rOut := radius + thickness/2
	rIn := max(0, radius-thickness/2)
	steps := max(32, min(144, int(rOut*2)))
	c.fillBox(cx-rOut, cy-rOut, cx+rOut, cy+rOut, col, func(r *vector.Rasterizer, ox, oy float64) {
		for i := 0; i <= steps; i++ {
			a := 2 * math.Pi * float64(i) / float64(steps)
			x := float32(cx - ox + rOut*math.Cos(a))
			y := float32(cy - oy + rOut*math.Sin(a))
			if i == 0 {
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
		r.ClosePath()
		if rIn > 0 {
			for i := steps; i >= 0; i-- {
				a := 2 * math.Pi * float64(i) / float64(steps)
				x := float32(cx - ox + rIn*math.Cos(a))
				y := float32(cy - oy + rIn*math.Sin(a))
				if i == steps {
					r.MoveTo(x, y)
				} else {
					r.LineTo(x, y)
				}
			}
			r.ClosePath()
		}
	})
}

// Line strokes a thick antialiased segment from (x0, y0) to (x1, y1).
func (c Canvas) Line(x0, y0, x1, y1, width float64, col color.Color) {
	dx, dy := x1-x0, y1-y0
	length := math.Hypot(dx, dy)
	if length < 1e-6 || width <= 0 {
		return
	}
	nx := -dy / length * (width / 2)
	ny := dx / length * (width / 2)
	minX := min(min(x0+nx, x0-nx), min(x1+nx, x1-nx))
	maxX := max(max(x0+nx, x0-nx), max(x1+nx, x1-nx))
	minY := min(min(y0+ny, y0-ny), min(y1+ny, y1-ny))
	maxY := max(max(y0+ny, y0-ny), max(y1+ny, y1-ny))
	c.fillBox(minX, minY, maxX, maxY, col, func(r *vector.Rasterizer, ox, oy float64) {
		r.MoveTo(float32(x0+nx-ox), float32(y0+ny-oy))
		r.LineTo(float32(x1+nx-ox), float32(y1+ny-oy))
		r.LineTo(float32(x1-nx-ox), float32(y1-ny-oy))
		r.LineTo(float32(x0-nx-ox), float32(y0-ny-oy))
		r.ClosePath()
	})
}

// MoonDisc draws a shaded lunar phase disc of radius r at (cx, cy).
// illum is in [0, 1]; waxing lights the right limb (northern-hemisphere view).
func (c Canvas) MoonDisc(cx, cy, radius, illum float64, waxing bool, lit, dark color.RGBA) {
	b := c.Img.Bounds()
	ix0 := max(b.Min.X, int(math.Floor(cx-radius))-1)
	iy0 := max(b.Min.Y, int(math.Floor(cy-radius))-1)
	ix1 := min(b.Max.X, int(math.Ceil(cx+radius))+1)
	iy1 := min(b.Max.Y, int(math.Ceil(cy+radius))+1)

	cosI := 2*max(0, min(1, illum)) - 1
	sinI := math.Sqrt(max(0, 1-cosI*cosI))
	if !waxing {
		sinI = -sinI
	}
	// Light vector in disc space (+X right, +Y down, +Z toward viewer).
	lx, lz := sinI, cosI

	for py := iy0; py < iy1; py++ {
		for px := ix0; px < ix1; px++ {
			nx := (float64(px) + 0.5 - cx) / radius
			ny := (float64(py) + 0.5 - cy) / radius
			r2 := nx*nx + ny*ny
			if r2 > 1 {
				continue
			}
			nz := math.Sqrt(max(0, 1-r2))
			ndotl := nx*lx + nz*lz
			// Soft terminator + subtle limb darkening.
			w := max(0, min(1, (ndotl+0.08)/0.16))
			limb := 0.82 + 0.18*nz
			rr := uint8((float64(dark.R)*(1-w) + float64(lit.R)*w) * limb)
			gg := uint8((float64(dark.G)*(1-w) + float64(lit.G)*w) * limb)
			bb := uint8((float64(dark.B)*(1-w) + float64(lit.B)*w) * limb)
			c.Img.SetRGBA(px, py, color.RGBA{R: rr, G: gg, B: bb, A: 255})
		}
	}
}

// drawSpecialGlyph renders crisp 7×13 pixel glyphs for common almanac symbols
// outside basicfont.Face7x13's ASCII range ('°', '·', '–', 'ø').
func drawSpecialGlyph(dst draw.Image, ox, oy int, r rune, src *image.Uniform) bool {
	set := func(dx, dy int) {
		draw.Draw(dst, image.Rect(ox+dx, oy+dy, ox+dx+1, oy+dy+1), src, image.Point{}, draw.Over)
	}
	switch r {
	case '°':
		for _, p := range [][2]int{{2, 1}, {3, 1}, {1, 2}, {4, 2}, {1, 3}, {4, 3}, {2, 4}, {3, 4}} {
			set(p[0], p[1])
		}
		return true
	case '·':
		for _, p := range [][2]int{{3, 5}, {4, 5}, {3, 6}, {4, 6}} {
			set(p[0], p[1])
		}
		return true
	case '–':
		for dx := 1; dx <= 5; dx++ {
			set(dx, 6)
		}
		return true
	case 'ø':
		d := font.Drawer{Dst: dst, Src: src, Face: basicfont.Face7x13, Dot: fixed.P(ox, oy+basicfont.Face7x13.Metrics().Ascent.Ceil())}
		d.DrawString("o")
		for i := 0; i < 6; i++ {
			set(1+i, 9-i)
		}
		return true
	}
	return false
}

// Text draws 7×13 monospace text at (x, y) (top-left of glyph box when align == -1,
// horizontally centered on x when align == 0, right-aligned to x when align == 1).
func (c Canvas) Text(x, y, scale, align int, text string, col color.Color) {
	if text == "" || scale < 1 {
		return
	}
	runes := []rune(text)
	const adv = 7
	face := basicfont.Face7x13
	w := len(runes) * adv
	ascent := face.Metrics().Ascent.Ceil()
	totalH := ascent + face.Metrics().Descent.Ceil()

	drawRunes := func(dst draw.Image, baseX, baseY int, src *image.Uniform) {
		for i, r := range runes {
			gx := baseX + i*adv
			if drawSpecialGlyph(dst, gx, baseY, r, src) {
				continue
			}
			d := font.Drawer{Dst: dst, Src: src, Face: face, Dot: fixed.P(gx, baseY+ascent)}
			d.DrawString(string(r))
		}
	}

	if scale == 1 {
		ox := x
		if align == 0 {
			ox -= w / 2
		} else if align > 0 {
			ox -= w
		}
		drawRunes(c.Img, ox, y, &image.Uniform{C: col})
		return
	}

	small := image.NewAlpha(image.Rect(0, 0, max(1, w), totalH))
	drawRunes(small, 0, 0, image.Opaque)
	ox := x
	if align == 0 {
		ox -= w * scale / 2
	} else if align > 0 {
		ox -= w * scale
	}
	src := &image.Uniform{C: col}
	for sy := 0; sy < totalH; sy++ {
		for sx := 0; sx < w; sx++ {
			if small.AlphaAt(sx, sy).A == 0 {
				continue
			}
			cell := image.Rect(ox+sx*scale, y+sy*scale, ox+(sx+1)*scale, y+(sy+1)*scale)
			draw.Draw(c.Img, cell, src, image.Point{}, draw.Over)
		}
	}
}

func containDims(sw, sh, tw, th int) (iw, ih, ox, oy int) {
	w, h, cw, ch := int64(sw), int64(sh), int64(tw), int64(th)
	var iw64, ih64 int64
	if w*ch >= h*cw {
		iw64, ih64 = cw, h*cw/w
	} else {
		iw64, ih64 = w*ch/h, ch
	}
	iw, ih = int(max(iw64, 1)), int(max(ih64, 1))
	return iw, ih, (tw - iw) / 2, (th - ih) / 2
}

// ContainPoint maps a 0-based terminal cell (relCellX, relCellY) inside a
// cols×rows FitContain picture region to source-image pixel coordinates.
func ContainPoint(cols, rows, cellW, cellH, srcW, srcH, relCellX, relCellY int) (imgX, imgY float64, inside bool) {
	if cols <= 0 || rows <= 0 || srcW <= 0 || srcH <= 0 || relCellX < 0 || relCellX >= cols || relCellY < 0 || relCellY >= rows {
		return 0, 0, false
	}
	if cellW <= 0 {
		cellW = 8
	}
	if cellH <= 0 {
		cellH = 16
	}
	tw, th := cols*cellW, rows*cellH
	iw, ih, ox, oy := containDims(srcW, srcH, tw, th)
	px := (float64(relCellX) + 0.5) * float64(cellW)
	py := (float64(relCellY) + 0.5) * float64(cellH)
	imgX = (px - float64(ox)) / float64(iw) * float64(srcW)
	imgY = (py - float64(oy)) / float64(ih) * float64(srcH)
	return imgX, imgY, imgX >= 0 && imgX < float64(srcW) && imgY >= 0 && imgY < float64(srcH)
}

// ContainPixelsPerCellX returns source-image horizontal pixels per terminal cell
// inside a cols×rows FitContain picture region.
func ContainPixelsPerCellX(cols, rows, cellW, cellH, srcW, srcH int) float64 {
	if cols <= 0 || rows <= 0 || srcW <= 0 || srcH <= 0 {
		return 8
	}
	if cellW <= 0 {
		cellW = 8
	}
	if cellH <= 0 {
		cellH = 16
	}
	iw, _, _, _ := containDims(srcW, srcH, cols*cellW, rows*cellH)
	return float64(srcW) * float64(cellW) / float64(iw)
}
