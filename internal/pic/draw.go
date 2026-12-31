package pic

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/vector"
)

// Motifs are the drawings that the program makes by itself.
var Motifs = []string{"hills", "leaves", "waves", "rays", "blooms", "tiles"}

type rnd uint64

func (r *rnd) next() uint64 {
	*r += 0x9e3779b97f4a7c15
	z := uint64(*r)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}
func (r *rnd) f(a, b float64) float64 { return a + (b-a)*float64(r.next()>>11)/(1<<53) }
func (r *rnd) n(n int) int            { return int(r.next() % uint64(n)) }

type pt struct{ x, y float64 }

type canvas struct {
	im   *image.NRGBA
	w, h float64
}

// path fills a closed line of points and curves with smooth edges.
type path struct {
	op [][]pt // one point: line, two: quadratic, three: cubic; the first entry is the start
}

func (p *path) to(q ...pt) *path { p.op = append(p.op, q); return p }

func (c *canvas) fill(p *path, col color.NRGBA) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, o := range p.op {
		for _, q := range o {
			x0, y0, x1, y1 = min(x0, q.x), min(y0, q.y), max(x1, q.x), max(y1, q.y)
		}
	}
	x0, y0, x1, y1 = max(0, math.Floor(x0)), max(0, math.Floor(y0)), min(c.w, math.Ceil(x1)), min(c.h, math.Ceil(y1))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	z := vector.NewRasterizer(int(x1-x0), int(y1-y0))
	f := func(q pt) (float32, float32) { return float32(q.x - x0), float32(q.y - y0) }
	for i, o := range p.op {
		switch {
		case i == 0:
			z.MoveTo(f(o[0]))
		case len(o) == 1:
			z.LineTo(f(o[0]))
		case len(o) == 2:
			a, b := f(o[0])
			e, g := f(o[1])
			z.QuadTo(a, b, e, g)
		default:
			a, b := f(o[0])
			d, e := f(o[1])
			g, h := f(o[2])
			z.CubeTo(a, b, d, e, g, h)
		}
	}
	z.ClosePath()
	z.Draw(c.im, image.Rect(int(x0), int(y0), int(x1), int(y1)), image.NewUniform(col), image.Point{})
}

func (c *canvas) disc(x, y, r float64, col color.NRGBA) {
	const k = 0.5522847
	c.fill((&path{}).to(pt{x + r, y}).to(pt{x + r, y + k*r}, pt{x + k*r, y + r}, pt{x, y + r}).to(pt{x - k*r, y + r}, pt{x - r, y + k*r}, pt{x - r, y}).to(pt{x - r, y - k*r}, pt{x - k*r, y - r}, pt{x, y - r}).to(pt{x + k*r, y - r}, pt{x + r, y - k*r}, pt{x + r, y}), col)
}

func (c *canvas) all(col color.NRGBA) {
	draw.Draw(c.im, c.im.Rect, image.NewUniform(col), image.Point{}, draw.Src)
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + .5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

// Draw makes a picture from a motif, a list of colours and a number. The same number gives the same drawing.
func Draw(motif, colours string, number, w, h int) (*image.NRGBA, error) {
	if w < 64 || h < 64 || w > MaxSide || h > MaxSide {
		return nil, fmt.Errorf("a drawing needs a size between 64 and %d on each side", MaxSide)
	}
	var cs []color.NRGBA
	for _, s := range strings.FieldsFunc(colours, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t' || r == '\r' }) {
		c, err := Hex(s)
		if err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	if len(cs) < 2 || len(cs) > 8 {
		return nil, errors.New("give two to eight colours, for example #0f3d3e #e9c46a #f4a261")
	}
	r := rnd(uint64(number)*7919 + 17)
	c := &canvas{image.NewNRGBA(image.Rect(0, 0, w, h)), float64(w), float64(h)}
	switch motif {
	case "hills":
		hills(c, cs, &r)
	case "leaves":
		leaves(c, cs, &r)
	case "waves":
		waves(c, cs, &r)
	case "rays":
		rays(c, cs, &r)
	case "blooms":
		blooms(c, cs, &r)
	case "tiles":
		tiles(c, cs, &r)
	default:
		return nil, errors.New("choose one of the motifs")
	}
	return c.im, nil
}

// hills: the first colour is the sky, the second the sun, the others the land from far to near.
func hills(c *canvas, cs []color.NRGBA, r *rnd) {
	sky, sun, land := cs[0], cs[1], cs[1:]
	for y := range int(c.h) {
		draw.Draw(c.im, image.Rect(0, y, int(c.w), y+1), image.NewUniform(mix(sky, sun, 0.42*math.Pow(float64(y)/c.h/0.62, 2)*b2f(float64(y) < c.h*0.62)+0.42*b2f(float64(y) >= c.h*0.62))), image.Point{}, draw.Src)
	}
	s := min(c.w, c.h)
	sx, sy, sr := c.w*r.f(.22, .78), c.h*r.f(.27, .4), s*r.f(.13, .19)
	for i := 3; i > 0; i-- {
		c.disc(sx, sy, sr*(1+0.34*float64(i)), alpha(sun, 34))
	}
	c.disc(sx, sy, sr, sun)
	if len(land) > 1 {
		land = land[1:]
	}
	const ridges = 6
	for i := range ridges {
		t := float64(i) / (ridges - 1)
		k := t * float64(len(land)-1)
		j := int(k)
		col := land[j]
		if j+1 < len(land) {
			col = mix(land[j], land[j+1], k-float64(j))
		}
		base, amp := c.h*(.5+.42*t), s*(.085-.028*t)
		a, b, f1, f2 := r.f(0, 6.3), r.f(0, 6.3), r.f(1.1, 2.2)+t, r.f(3, 5.2)
		line := func(x float64) float64 {
			u := x / c.w * 6.283
			return base + amp*math.Sin(u*f1/2+a) + amp*.42*math.Sin(u*f2/2+b)
		}
		p := (&path{}).to(pt{0, c.h}).to(pt{0, line(0)})
		for x := 0.0; x <= c.w; x += c.w / 90 {
			p.to(pt{x, line(x)})
		}
		c.fill(p.to(pt{c.w, line(c.w)}).to(pt{c.w, c.h}), col)
		if i == 2 || i == 4 { // a few trees give the land a size
			for range 5 + r.n(5) {
				x, q := r.f(0, c.w), s*(.018+.03*t)*r.f(.8, 1.4)
				y := line(x) + 2
				c.fill((&path{}).to(pt{x - q*.38, y}).to(pt{x, y - q*2.3}).to(pt{x + q*.38, y}), mix(col, land[len(land)-1], .5))
			}
		}
	}
}

func b2f(b bool) float64 { return float64(btoi(b)) }

func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

func leaf(c *canvas, x, y, ang, l float64, col, vein color.NRGBA) {
	d, n := pt{math.Cos(ang), math.Sin(ang)}, pt{-math.Sin(ang), math.Cos(ang)}
	at := func(a, b float64) pt { return pt{x + d.x*l*a + n.x*l*b, y + d.y*l*a + n.y*l*b} }
	c.fill((&path{}).to(at(0, 0)).to(at(.22, .34), at(.72, .3), at(1, 0)).to(at(.72, -.3), at(.22, -.34), at(0, 0)), col)
	c.fill((&path{}).to(at(0, .012)).to(at(.9, .003)).to(at(.9, -.003)).to(at(0, -.012)), vein)
}

// leaves: stems with pairs of leaves from the first colour as ground.
func leaves(c *canvas, cs []color.NRGBA, r *rnd) {
	c.all(cs[0])
	s := min(c.w, c.h)
	rest := cs[1:]
	stems := int(5 + c.w/c.h*4)
	for i := range stems {
		col := rest[i%len(rest)]
		x := c.w * (float64(i) + r.f(.2, .8)) / float64(stems)
		y, ang, l := c.h*1.03, -math.Pi/2+r.f(-.16, .16), s*r.f(.15, .22)
		bend, steps := r.f(-.05, .05), 5+r.n(5)
		for k := range steps {
			nx, ny := x+math.Cos(ang)*l*.62, y+math.Sin(ang)*l*.62
			th := s * .0055 * (1.2 - float64(k)/float64(steps))
			n := pt{-math.Sin(ang) * th, math.Cos(ang) * th}
			c.fill((&path{}).to(pt{x + n.x, y + n.y}).to(pt{nx + n.x, ny + n.y}).to(pt{nx - n.x, ny - n.y}).to(pt{x - n.x, y - n.y}), col)
			f := 1.05 - .55*float64(k)/float64(steps)
			vein := mix(col, cs[0], .45)
			leaf(c, nx, ny, ang-.85+r.f(-.1, .1), l*f, col, vein)
			leaf(c, nx, ny, ang+.85+r.f(-.1, .1), l*f, mix(col, cs[0], .16), vein)
			x, y, ang = nx, ny, ang+bend
			if k == steps-1 {
				leaf(c, x, y, ang, l*f, col, vein)
			}
		}
	}
}

// waves: overlapping rings in rows, an old pattern for water.
func waves(c *canvas, cs []color.NRGBA, r *rnd) {
	c.all(cs[0])
	rad := c.w / float64(5+r.n(4))
	rings := len(cs) + 2
	row := 0
	for y := -rad * .2; y < c.h+rad*2; y += rad * .5 {
		off := b2f(row%2 == 1) * rad
		for x := off - rad; x < c.w+rad*2; x += rad * 2 {
			for k := range rings {
				col := cs[k%len(cs)]
				if k%2 == 1 {
					col = cs[(k/2+row/3+1)%len(cs)]
				}
				c.disc(x, y+rad*.5, rad*(1-float64(k)/float64(rings)), col)
			}
		}
		row++
	}
}

func rays(c *canvas, cs []color.NRGBA, r *rnd) {
	c.all(cs[0])
	cx, cy := c.w*r.f(.25, .75), c.h*r.f(.55, .9)
	n, far := (9+r.n(7))*2, c.w+c.h
	for i := range n {
		if i%2 == 1 {
			continue
		}
		a, b := float64(i)/float64(n)*2*math.Pi, float64(i+1)/float64(n)*2*math.Pi
		c.fill((&path{}).to(pt{cx, cy}).to(pt{cx + math.Cos(a)*far, cy + math.Sin(a)*far}).to(pt{cx + math.Cos(b)*far, cy + math.Sin(b)*far}), cs[1])
	}
	s := min(c.w, c.h) * r.f(.3, .4)
	for i := range len(cs)*2 - 1 {
		c.disc(cx, cy, s*(1-float64(i)/float64(len(cs)*2)), cs[(len(cs)-1-i%len(cs))])
	}
}

// blooms: flowers of simple petals in several sizes.
func blooms(c *canvas, cs []color.NRGBA, r *rnd) {
	c.all(cs[0])
	s := min(c.w, c.h)
	var put []struct{ x, y, r float64 }
	rest := cs[1:]
	for try := 0; try < 900 && len(put) < 70; try++ {
		x, y, q := r.f(0, c.w), r.f(0, c.h), s*r.f(.045, .17)*(1-float64(try)/1400)
		free := true
		for _, o := range put {
			if math.Hypot(o.x-x, o.y-y) < (o.r+q)*.98 {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		put = append(put, struct{ x, y, r float64 }{x, y, q})
		col, in := rest[r.n(len(rest))], rest[r.n(len(rest))]
		if in == col {
			in = cs[0]
		}
		petals, a0 := 6+r.n(5), r.f(0, 6)
		for i := range petals {
			a := a0 + float64(i)/float64(petals)*2*math.Pi
			d, n := pt{math.Cos(a), math.Sin(a)}, pt{-math.Sin(a), math.Cos(a)}
			at := func(u, v float64) pt { return pt{x + d.x*q*u + n.x*q*v, y + d.y*q*u + n.y*q*v} }
			wd := 2.1 / float64(petals)
			c.fill((&path{}).to(at(.1, 0)).to(at(.4, wd), at(1, wd*1.3), at(1, 0)).to(at(1, -wd*1.3), at(.4, -wd), at(.1, 0)), mix(col, cs[0], .13*float64(i%2)))
		}
		c.disc(x, y, q*.26, in)
		c.disc(x, y, q*.12, col)
	}
}

// tiles: squares with quarter circles, turned by the number.
func tiles(c *canvas, cs []color.NRGBA, r *rnd) {
	c.all(cs[0])
	n := 4 + r.n(3)
	q := c.w / float64(n)
	for y := 0.0; y < c.h; y += q {
		for x := 0.0; x < c.w-1; x += q {
			a, b := cs[r.n(len(cs))], cs[r.n(len(cs))]
			if a == b {
				b = cs[(r.n(len(cs)-1)+1)%len(cs)]
			}
			draw.Draw(c.im, image.Rect(int(x), int(y), int(math.Ceil(x+q)), int(math.Ceil(y+q))), image.NewUniform(a), image.Point{}, draw.Src)
			const k = 0.5522847
			cx, cy, sx, sy := x, y, 1.0, 1.0
			if r.n(2) == 1 {
				cx, sx = x+q, -1
			}
			if r.n(2) == 1 {
				cy, sy = y+q, -1
			}
			quarter := func(z float64, col color.NRGBA) {
				c.fill((&path{}).to(pt{cx, cy}).to(pt{cx + sx*z, cy}).to(pt{cx + sx*z, cy + sy*z*k}, pt{cx + sx*z*k, cy + sy*z}, pt{cx, cy + sy*z}), col)
			}
			switch r.n(4) {
			case 0:
				quarter(q, b)
				quarter(q*.5, a)
			case 1:
				quarter(q, b)
			case 2:
				c.disc(x+q/2, y+q/2, q*.36, b)
			default:
				c.fill((&path{}).to(pt{cx, cy}).to(pt{cx + sx*q, cy}).to(pt{cx, cy + sy*q}), b)
			}
		}
	}
}
