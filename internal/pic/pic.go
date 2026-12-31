// Package pic reads, changes and draws pictures with exact rules. The same input and settings always give the same picture.
package pic

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// Limits protect the server from pictures that are small as a file and huge in memory.
const (
	MaxPixels = 40_000_000 // of a picture that is read
	MaxSide   = 3000       // of a picture that is kept
	MinSide   = 8
	thumbSide = 420
)

// Kept is a picture in the form in which it is stored: decoded, without any metadata, and encoded again.
type Kept struct {
	Data, Thumb        []byte
	Type               string // image/png or image/jpeg
	ThumbType          string
	W, H, FromW, FromH int
	Shrunk, Turned     bool
}

// one limits how many pictures are held in memory at the same time.
var one = make(chan struct{}, 3)

// Guard runs heavy picture work with a bounded number of helpers.
func Guard(fn func() error) error {
	one <- struct{}{}
	defer func() { <-one }()
	return fn()
}

// Kind names the format by its first bytes, never by its name. It is empty for everything this program does not read.
func Kind(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "gif"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

// Decode reads a stored or uploaded picture after checking its size.
func Decode(b []byte) (*image.NRGBA, error) {
	kind := Kind(b)
	var conf image.Config
	var err error
	rd := bytes.NewReader(b)
	switch kind {
	case "png":
		conf, err = png.DecodeConfig(rd)
	case "jpeg":
		conf, err = jpeg.DecodeConfig(rd)
	case "gif":
		conf, err = gif.DecodeConfig(rd)
	case "webp":
		conf, err = webp.DecodeConfig(rd)
	default:
		return nil, errors.New("this is not a PNG, JPEG, GIF or WebP picture; SVG files are not accepted because they can contain programs")
	}
	if err != nil {
		return nil, errors.New("the picture is damaged")
	}
	if conf.Width < MinSide || conf.Height < MinSide {
		return nil, fmt.Errorf("the picture is only %d × %d points; at least %d on each side are needed", conf.Width, conf.Height, MinSide)
	}
	if int64(conf.Width)*int64(conf.Height) > MaxPixels {
		return nil, fmt.Errorf("the picture has %d × %d points; at most %d million are read", conf.Width, conf.Height, MaxPixels/1_000_000)
	}
	_, _ = rd.Seek(0, 0)
	var im image.Image
	switch kind {
	case "png":
		im, err = png.Decode(rd)
	case "jpeg":
		im, err = jpeg.Decode(rd)
	case "gif":
		im, err = gif.Decode(rd) // the first frame only
	case "webp":
		im, err = webp.Decode(rd)
	}
	if err != nil {
		return nil, errors.New("the picture is damaged")
	}
	// a GIF frame may be smaller than the whole picture
	out := image.NewNRGBA(image.Rect(0, 0, conf.Width, conf.Height))
	at := im.Bounds()
	if kind != "gif" {
		at = at.Sub(at.Min)
	}
	draw.Draw(out, at, im, im.Bounds().Min, draw.Src)
	return out, nil
}

// Keep turns an uploaded file or the answer of a model into a stored picture. Place, camera, date and every other
// piece of metadata are gone afterwards. The turning mark of phones is applied before it is dropped.
func Keep(b []byte) (*Kept, error) {
	im, err := Decode(b)
	if err != nil {
		return nil, err
	}
	k := &Kept{FromW: im.Rect.Dx(), FromH: im.Rect.Dy()}
	if o := orientation(b); o > 1 {
		im, k.Turned = turn(im, o), true
	}
	if w, h := im.Rect.Dx(), im.Rect.Dy(); max(w, h) > MaxSide {
		im, k.Shrunk = scale(im, max(MinSide, w*MaxSide/max(w, h)), max(MinSide, h*MaxSide/max(w, h))), true
	}
	e, err := Encode(im)
	if err != nil {
		return nil, err
	}
	e.FromW, e.FromH, e.Shrunk, e.Turned = k.FromW, k.FromH, k.Shrunk, k.Turned
	return e, nil
}

// Encode stores a picture without loss if that stays small, and as a JPEG in high quality otherwise.
func Encode(im *image.NRGBA) (*Kept, error) {
	k := &Kept{W: im.Rect.Dx(), H: im.Rect.Dy(), Type: "image/png"}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, im); err != nil {
		return nil, err
	}
	solid := im.Opaque()
	if solid && b.Len() > 500_000 {
		b.Reset()
		k.Type = "image/jpeg"
		if err := jpeg.Encode(&b, im, &jpeg.Options{Quality: 93}); err != nil {
			return nil, err
		}
	}
	k.Data = bytes.Clone(b.Bytes())
	t, side := im, max(k.W, k.H)
	if side > thumbSide {
		t = scale(im, max(1, k.W*thumbSide/side), max(1, k.H*thumbSide/side))
	}
	b.Reset()
	if solid {
		k.ThumbType = "image/jpeg"
		if err := jpeg.Encode(&b, t, &jpeg.Options{Quality: 84}); err != nil {
			return nil, err
		}
	} else {
		k.ThumbType = "image/png"
		if err := png.Encode(&b, t); err != nil {
			return nil, err
		}
	}
	k.Thumb = b.Bytes()
	return k, nil
}

func scale(im *image.NRGBA, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Rect, im, im.Rect, xdraw.Src, nil)
	return out
}

// orientation reads the turning mark that cameras write into a JPEG file.
func orientation(b []byte) int {
	if Kind(b) != "jpeg" {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		m, n := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if m == 0xda || n < 2 || i+2+n > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+n]
		if m == 0xe1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			t := seg[6:]
			if len(t) < 8 {
				return 1
			}
			var o binary.ByteOrder = binary.LittleEndian
			if string(t[:2]) == "MM" {
				o = binary.BigEndian
			}
			at := int64(o.Uint32(t[4:]))
			if at+2 > int64(len(t)) {
				return 1
			}
			for j, c := at+2, int(o.Uint16(t[at:])); c > 0 && j+12 <= int64(len(t)); j, c = j+12, c-1 {
				if o.Uint16(t[j:]) == 0x0112 {
					if v := int(o.Uint16(t[j+8:])); v >= 1 && v <= 8 {
						return v
					}
					return 1
				}
			}
			return 1
		}
		i += 2 + n
	}
	return 1
}

func turn(im *image.NRGBA, o int) *image.NRGBA {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	nw, nh := w, h
	if o >= 5 {
		nw, nh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := range h {
		for x := range w {
			nx, ny := x, y
			switch o {
			case 2:
				nx = w - 1 - x
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				ny = h - 1 - y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(nx, ny):][:4], im.Pix[im.PixOffset(x, y):][:4])
		}
	}
	return out
}

// Places are the nine positions for cutting and for text.
var Places = []string{"top left", "top", "top right", "left", "middle", "right", "bottom left", "bottom", "bottom right"}

func place(p string) (fx, fy float64) {
	i := slices.Index(Places, p)
	if i < 0 {
		i = 4
	}
	return float64(i%3) / 2, float64(i/3) / 2
}

var ratioForm = regexp.MustCompile(`^(\d{1,4}(?:\.\d{1,3})?)\s*[:x×/]\s*(\d{1,4}(?:\.\d{1,3})?)$`)

// Crop cuts a picture to a proportion such as 4:5 around one of the nine places.
func Crop(im *image.NRGBA, ratio, at string) (*image.NRGBA, error) {
	m := ratioForm.FindStringSubmatch(strings.TrimSpace(ratio))
	if m == nil {
		return nil, fmt.Errorf("the proportion “%s” is not written like 4:5", clip(ratio))
	}
	a, _ := strconv.ParseFloat(m[1], 64)
	b, _ := strconv.ParseFloat(m[2], 64)
	if a <= 0 || b <= 0 || a/b > 20 || b/a > 20 {
		return nil, errors.New("the proportion must lie between 1:20 and 20:1")
	}
	w, h := im.Rect.Dx(), im.Rect.Dy()
	nw, nh := w, int(math.Round(float64(w)*b/a))
	if nh > h {
		nw, nh = int(math.Round(float64(h)*a/b)), h
	}
	nw, nh = min(max(nw, 1), w), min(max(nh, 1), h)
	fx, fy := place(at)
	x, y := int(float64(w-nw)*fx), int(float64(h-nh)*fy)
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	draw.Draw(out, out.Rect, im, image.Pt(x, y), draw.Src)
	return out, nil
}

// Resize gives a picture a new size. "fit" keeps everything, "fill" cuts what does not fit, "pad" adds an edge.
func Resize(im *image.NRGBA, w, h int, how, edge string) (*image.NRGBA, error) {
	if w == 0 && h == 0 {
		return nil, errors.New("give a width or a height")
	}
	iw, ih := im.Rect.Dx(), im.Rect.Dy()
	if w == 0 {
		w = max(1, iw*h/ih)
	}
	if h == 0 {
		h = max(1, ih*w/iw)
	}
	if w < MinSide || h < MinSide || w > MaxSide || h > MaxSide {
		return nil, fmt.Errorf("the new size would be %d × %d; each side must lie between %d and %d", w, h, MinSide, MaxSide)
	}
	switch how {
	case "fill":
		c, err := Crop(im, fmt.Sprintf("%d:%d", w, h), "middle")
		if err != nil {
			return nil, err
		}
		return scale(c, w, h), nil
	case "pad", "fit":
		f := math.Min(float64(w)/float64(iw), float64(h)/float64(ih))
		nw, nh := max(1, int(math.Round(float64(iw)*f))), max(1, int(math.Round(float64(ih)*f)))
		s := scale(im, min(nw, w), min(nh, h))
		if how == "fit" {
			if min(nw, nh) < MinSide {
				return nil, fmt.Errorf("the picture would become only %d × %d", nw, nh)
			}
			return s, nil
		}
		c, err := Hex(edge)
		if err != nil {
			return nil, err
		}
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(out, out.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		draw.Draw(out, s.Rect.Add(image.Pt((w-s.Rect.Dx())/2, (h-s.Rect.Dy())/2)), s, image.Point{}, draw.Over)
		return out, nil
	}
	return nil, errors.New("choose how the picture is fitted")
}

// Grid lays many pictures out on one sheet.
func Grid(ims []*image.NRGBA, cols, cell, gap int, edge string) (*image.NRGBA, error) {
	if len(ims) == 0 {
		return nil, errors.New("there are no pictures to lay out")
	}
	c, err := Hex(edge)
	if err != nil {
		return nil, err
	}
	cols = min(cols, len(ims))
	rows := (len(ims) + cols - 1) / cols
	tall := 0.0
	for _, im := range ims {
		tall = max(tall, float64(im.Rect.Dy())/float64(im.Rect.Dx()))
	}
	ch := max(1, int(float64(cell)*math.Min(tall, 3)))
	w, h := cols*cell+(cols+1)*gap, rows*ch+(rows+1)*gap
	if w > MaxSide || h > MaxSide {
		return nil, fmt.Errorf("the sheet would be %d × %d; at most %d on each side. Make the pictures smaller or use more columns", w, h, MaxSide)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	for i, im := range ims {
		f := math.Min(float64(cell)/float64(im.Rect.Dx()), float64(ch)/float64(im.Rect.Dy()))
		s := scale(im, max(1, int(float64(im.Rect.Dx())*f)), max(1, int(float64(im.Rect.Dy())*f)))
		x, y := gap+(i%cols)*(cell+gap)+(cell-s.Rect.Dx())/2, gap+(i/cols)*(ch+gap)+(ch-s.Rect.Dy())/2
		draw.Draw(out, s.Rect.Add(image.Pt(x, y)), s, image.Point{}, draw.Over)
	}
	return out, nil
}

// Shade is one main colour of a picture.
type Shade struct {
	Hex   string
	Share int // percent, rounded
}

// Palette finds the main colours by counting, without chance.
func Palette(im *image.NRGBA, n int) []Shade {
	s := im
	if m := max(im.Rect.Dx(), im.Rect.Dy()); m > 160 {
		s = image.NewNRGBA(image.Rect(0, 0, max(1, im.Rect.Dx()*160/m), max(1, im.Rect.Dy()*160/m)))
		xdraw.ApproxBiLinear.Scale(s, s.Rect, im, im.Rect, xdraw.Src, nil)
	}
	type box struct{ r, g, b, n float64 }
	count := map[int]*box{}
	total := 0.0
	for i := 0; i+3 < len(s.Pix); i += 4 {
		p := s.Pix[i:]
		if p[3] < 128 {
			continue
		}
		k := int(p[0]>>4)<<8 | int(p[1]>>4)<<4 | int(p[2]>>4)
		if count[k] == nil {
			count[k] = &box{}
		}
		q := count[k]
		q.r, q.g, q.b, q.n = q.r+float64(p[0]), q.g+float64(p[1]), q.b+float64(p[2]), q.n+1
		total++
	}
	keys := make([]int, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b int) int {
		if d := count[b].n - count[a].n; d != 0 {
			return int(math.Copysign(1, d))
		}
		return a - b
	})
	var main []*box
	for _, k := range keys {
		q := count[k]
		var near *box
		best := 46.0
		for _, m := range main {
			if d := math.Sqrt(sq(m.r/m.n-q.r/q.n) + sq(m.g/m.n-q.g/q.n) + sq(m.b/m.n-q.b/q.n)); d < best {
				near, best = m, d
			}
		}
		if near != nil {
			near.r, near.g, near.b, near.n = near.r+q.r, near.g+q.g, near.b+q.b, near.n+q.n
		} else {
			main = append(main, q)
		}
	}
	slices.SortStableFunc(main, func(a, b *box) int { return int(math.Copysign(1, b.n-a.n)) * btoi(a.n != b.n) })
	var out []Shade
	for _, m := range main[:min(n, len(main))] {
		out = append(out, Shade{fmt.Sprintf("#%02x%02x%02x", int(m.r/m.n+.5), int(m.g/m.n+.5), int(m.b/m.n+.5)), int(m.n*100/total + .5)})
	}
	return out
}

func sq(x float64) float64 { return x * x }
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

var hexForm = regexp.MustCompile(`^#?([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// Hex reads a colour such as #1b6ea8.
func Hex(s string) (color.NRGBA, error) {
	m := hexForm.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return color.NRGBA{}, fmt.Errorf("“%s” is not a colour like #1b6ea8", clip(s))
	}
	h := m[1]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	n, _ := strconv.ParseUint(h, 16, 32)
	return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, nil
}

// Contrast is the ratio of two colours after the rules of WCAG 2, from 1 to 21.
func Contrast(a, b color.NRGBA) float64 {
	lum := func(c color.NRGBA) float64 {
		f := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

func clip(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

var fontsOnce sync.Once
