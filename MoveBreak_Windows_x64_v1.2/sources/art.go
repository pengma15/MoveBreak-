package main

import (
	"golang.org/x/image/vector"
	"image"
	"image/color"
	"image/draw"
	"math"
)

type ink uint32

// The native DIB uses blue first. The vector renderer treats the channels symmetrically.
func (c ink) bgr() color.RGBA { return color.RGBA{byte(c), byte(c >> 8), byte(c >> 16), 255} }
func (c ink) ref() uint32     { return uint32(c&255)<<16 | uint32(c&0xff00) | uint32(c>>16) }

const (
	paper     ink = 0xf4f7f6
	white     ink = 0xffffff
	textColor ink = 0x16322f
	fine      ink = 0x576d69
	border    ink = 0xdce6e3
	mint      ink = 0xe0f4ed
	teal      ink = 0x107662
	hair      ink = 0x173934
	skin      ink = 0xf6b585
	pants     ink = 0x254c4d
	wood      ink = 0xc28c59
)

var accents = [3]ink{teal, 0x315e9d, 0xa5501e}
var tints = [3]ink{mint, 0xe7effe, 0xffeedc}
var shirts = [3]ink{0x19a387, 0x5487d2, 0xed8d49}

type box struct{ x, y, w, h int }

func (b box) contains(x, y int) bool { return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h }

type hit struct {
	box
	id action
}
type label struct {
	box
	value        string
	size, weight int
	fg           ink
	align        int
	digits       bool
}
type canvas struct {
	*image.RGBA
	scale              float64
	ras                vector.Rasterizer
	labels             []label
	hits               []hit
	hover, down, focus action
}

func canvasFor(w, h int, scale float64) *canvas {
	iw, ih := int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale))
	return &canvas{RGBA: image.NewRGBA(image.Rect(0, 0, iw, ih)), scale: scale}
}
func (c *canvas) begin(bg ink) {
	c.labels = c.labels[:0]
	c.hits = c.hits[:0]
	draw.Draw(c.RGBA, c.Bounds(), image.NewUniform(bg.bgr()), image.Point{}, draw.Src)
}
func (c *canvas) px(u int) int           { return int(math.Round(float64(u) * c.scale)) }
func (c *canvas) xy(x, y int) (int, int) { return int(float64(x) / c.scale), int(float64(y) / c.scale) }
func (c *canvas) at(x, y int) action {
	for _, h := range c.hits {
		if h.contains(x, y) {
			return h.id
		}
	}
	return nothing
}
func (c *canvas) area(x, y, w, h float64) image.Rectangle {
	s := c.scale
	r := image.Rect(int(math.Floor(x*s)), int(math.Floor(y*s)), int(math.Ceil((x+w)*s)), int(math.Ceil((y+h)*s)))
	c.ras.Reset(r.Dx(), r.Dy())
	return r
}
func (c *canvas) fill(col ink, r image.Rectangle) {
	c.ras.ClosePath()
	dest := r.Intersect(c.Bounds())
	if !dest.Empty() {
		c.ras.Draw(c.RGBA, dest, image.NewUniform(col.bgr()), dest.Min.Sub(r.Min))
	}
}
func (c *canvas) round(col ink, x, y, w, h, r float64) {
	if w <= 0 || h <= 0 {
		return
	}
	rect := c.area(x, y, w, h)
	z := &c.ras
	l := float32(x*c.scale - float64(rect.Min.X))
	t := float32(y*c.scale - float64(rect.Min.Y))
	b := t + float32(h*c.scale)
	right := l + float32(w*c.scale)
	a := float32(min(r, w/2, h/2) * c.scale)
	k := a * 0.55228475
	z.MoveTo(l+a, t)
	z.LineTo(right-a, t)
	z.CubeTo(right-a+k, t, right, t+a-k, right, t+a)
	z.LineTo(right, b-a)
	z.CubeTo(right, b-a+k, right-a+k, b, right-a, b)
	z.LineTo(l+a, b)
	z.CubeTo(l+a-k, b, l, b-a+k, l, b-a)
	z.LineTo(l, t+a)
	z.CubeTo(l, t+a-k, l+a-k, t, l+a, t)
	c.fill(col, rect)
}
func (c *canvas) rect(col ink, x, y, w, h, r int) {
	c.round(col, float64(x), float64(y), float64(w), float64(h), float64(r))
}
func (c *canvas) dot(col ink, x, y, r float64) { c.round(col, x-r, y-r, 2*r, 2*r, r) }
func (c *canvas) poly(col ink, p ...float64) {
	x, y, u, v := p[0], p[1], p[0], p[1]
	for i := 2; i < len(p); i += 2 {
		x, y, u, v = min(x, p[i]), min(y, p[i+1]), max(u, p[i]), max(v, p[i+1])
	}
	r := c.area(x, y, u-x, v-y)
	z := &c.ras
	for i := 0; i < len(p); i += 2 {
		a, b := float32(p[i]*c.scale-float64(r.Min.X)), float32(p[i+1]*c.scale-float64(r.Min.Y))
		if i == 0 {
			z.MoveTo(a, b)
		} else {
			z.LineTo(a, b)
		}
	}
	c.fill(col, r)
}
func (c *canvas) line(col ink, width float64, p ...float64) {
	rad := width / 2
	x, y := p[0], p[1]
	c.dot(col, x, y, rad)
	for i := 2; i < len(p); i += 2 {
		u, v := p[i], p[i+1]
		l := math.Hypot(u-x, v-y)
		if l == 0 {
			continue
		}
		a, b := (v-y)*rad/l, (x-u)*rad/l
		c.poly(col, x+a, y+b, u+a, v+b, u-a, v-b, x-a, y-b)
		c.dot(col, u, v, rad)
		x, y = u, v
	}
}

// A desk that rises with the user, and an active break away from the keyboard.
func (c *canvas) scene(x, y float64, phase int) {
	dot := func(col ink, a, b, r float64) { c.dot(col, x+a, y+b, r) }
	rect := func(col ink, a, b, w, h, r float64) { c.round(col, x+a, y+b, w, h, r) }
	line := func(col ink, w float64, pts ...float64) {
		for i := 0; i < len(pts); i += 2 {
			pts[i] += x
			pts[i+1] += y
		}
		c.line(col, w, pts...)
	}
	poly := func(col ink, pts ...float64) {
		for i := 0; i < len(pts); i += 2 {
			pts[i] += x
			pts[i+1] += y
		}
		c.poly(col, pts...)
	}
	shade, shirt, light := accents[phase], shirts[phase], tints[phase]
	dot(light, 77, 67, 63)
	line(0xcbded8, 2, 6, 127, 152, 127)
	// A small potted plant.
	plant := 135.
	if phase == 2 {
		plant = 19
	}
	line(teal, 2, plant, 112, plant-2, 94)
	line(0x60b89a, 6, plant-2, 102, plant-10, 97)
	line(0x329679, 7, plant-1, 106, plant+6, 98)
	line(0x168467, 5, plant-1, 98, plant-3, 90)
	poly(0xd99061, plant-8, 110, plant+8, 110, plant+6, 126, plant-6, 126)
	rect(0xf2ad73, plant-9, 109, 18, 4, 1.5)
	// Feet and chair behind the torso.
	hx, hy := 43., 33.
	if phase == 0 {
		rect(0x749681, 32, 87, 5, 35, 2)
		line(0x446461, 3, 19, 123, 35, 118, 51, 123)
		dot(hair, 19, 124, 2.6)
		dot(hair, 51, 124, 2.6)
		line(0x77a694, 4, 20, 60, 25, 87, 57, 87)
		line(0x437e6b, 10, 19, 58, 22, 74)
		rect(0x437e6b, 24, 84, 37, 6, 3)
		line(hair, 10, 45, 77, 76, 80, 82, 119)
		line(hair, 6, 81, 123, 92, 123)
		line(pants, 13, 41, 78, 69, 81, 65, 117)
		line(white, 7, 65, 117, 65, 121)
		line(hair, 6, 65, 123, 76, 123)
	} else if phase == 1 {
		hx, hy = 50, 22
		line(hair, 11, 49, 68, 56, 91, 62, 118)
		line(hair, 6, 61, 123, 73, 123)
		line(pants, 13, 43, 69, 42, 93, 40, 118)
		line(white, 6, 40, 117, 40, 121)
		line(hair, 6, 40, 123, 52, 123)
	} else {
		hx, hy = 74, 21
		line(hair, 11, 68, 65, 66, 94, 59, 118)
		line(white, 7, 59, 117, 59, 121)
		line(hair, 6, 59, 123, 70, 123)
		line(pants, 13, 72, 66, 100, 75, 93, 100)
		line(white, 7, 93, 98, 92, 102)
		line(hair, 6, 92, 104, 103, 107)
		line(shade, 9, 67, 36, 48, 55, 37, 43)
		line(skin, 6, 38, 44, 34, 40)
		line(shirt, 2, 112, 76, 119, 73)
		line(shirt, 2, 111, 83, 118, 85)
	}
	// Face, hair and collar.
	line(skin, 11, hx-2, hy+5, hx-3, hy+18)
	rect(skin, hx-8, hy-9, 18, 22, 8)
	dot(hair, hx-3, hy-4, 10.5)
	dot(hair, hx+5, hy-9, 6)
	dot(hair, hx+10, hy-11, 3)
	rect(skin, hx+1, hy-4, 9, 12, 4)
	dot(skin, hx, hy+2, 2.8)
	dot(hair, hx+7, hy+1, 1)
	poly(skin, hx+9, hy, hx+12, hy+5, hx+8, hy+6)
	ty := hy + 14
	rect(shirt, hx-14, ty, 22, 34, 9)
	poly(shirt, hx-14, ty+10, hx+6, ty+10, hx+8, ty+34, hx-16, ty+34)
	line(shade, 2, hx-14, ty+34, hx+7, ty+34)
	if phase == 2 {
		line(skin, 6, 89, 51, 101, 35)
		dot(skin, 102, 34, 4)
		line(shade, 10, 75, 38, 89, 52, 95, 45)
	} else {
		dy := ty + 21
		line(skin, 6, hx+14, dy-4, hx+36, dy-4)
		line(shade, 10, hx-2, ty+7, hx+7, dy-4, hx+17, dy-4)
		// Work surface and open notebook computer.
		rect(0x456963, 103, dy+2, 6, 126-dy-2, 2)
		rect(0x456963, 92, 123, 28, 4, 2)
		rect(wood, 61, dy, 66, 5, 2)
		rect(0x42615c, 77, dy-3, 32, 3, 1)
		poly(0x658480, 87, dy-2, 94, dy-23, 121, dy-23, 114, dy-2)
		dot(white, 104, dy-13, 2)
		line(0x456963, 2, 87, dy-2, 94, dy-23)
	}
	// Small sun and glint.
	dot(0xf3c568, 121, 18, 7)
	line(0x60ae96, 2, 21, 18, 21, 26)
	line(0x60ae96, 2, 17, 22, 25, 22)
}
