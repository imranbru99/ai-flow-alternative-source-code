package pic

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var fonts map[string]*sfnt.Font

// Fonts are the typefaces that come with the program.
var Fonts = []string{"bold", "medium", "regular", "typewriter"}

func typeface(name string) *sfnt.Font {
	fontsOnce.Do(func() {
		fonts = map[string]*sfnt.Font{}
		for k, b := range map[string][]byte{"bold": gobold.TTF, "medium": gomedium.TTF, "regular": goregular.TTF, "typewriter": gomonobold.TTF} {
			f, err := opentype.Parse(b)
			if err != nil {
				panic(err)
			}
			fonts[k] = f
		}
	})
	if f := fonts[name]; f != nil {
		return f
	}
	return fonts["bold"]
}

// Lettering says how a text stands on a picture. Sizes are shares of the picture, so that they fit every format.
type Lettering struct {
	Text, Place, Font, Colour, Panel string
	Size                             int // height of the letters in thousandths of the shorter side
	Cover                            int // how solid the panel is, in percent
	Width                            int // widest line in percent of the picture
}

// Letter writes a text on a picture. It never leaves out letters: what the typeface cannot show is an error.
func Letter(im *image.NRGBA, l Lettering) (*image.NRGBA, error) {
	text := strings.TrimSpace(strings.ReplaceAll(l.Text, "\r", ""))
	if text == "" {
		return nil, errors.New("there is no text to write")
	}
	if len([]rune(text)) > 1200 {
		return nil, errors.New("the text has more than 1,200 letters, which is too much for a picture")
	}
	f := typeface(l.Font)
	var buf sfnt.Buffer
	for _, r := range text {
		if r == '\n' || r == '\t' || r == ' ' {
			continue
		}
		if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return nil, errors.New("the text contains an invisible sign that cannot be drawn")
			}
			return nil, fmt.Errorf("the built-in typefaces have no sign for “%c”; they know Latin, Greek and Cyrillic letters", r)
		}
	}
	col, err := Hex(l.Colour)
	if err != nil {
		return nil, err
	}
	w, h := im.Rect.Dx(), im.Rect.Dy()
	short := float64(min(w, h))
	size := math.Max(7, float64(l.Size)/1000*short)
	margin := int(short * 0.055)
	wide := (w - 2*margin) * min(max(l.Width, 20), 100) / 100
	if wide < 10 {
		return nil, errors.New("the picture is too small for text")
	}
	var lines []string
	var face font.Face
	var step, widest int
	for {
		face, err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return nil, err
		}
		lines, widest = wrap(face, text, wide)
		step = int(math.Ceil(size * 1.16))
		if widest <= wide && step*len(lines) <= h-2*margin {
			break
		}
		if size *= 0.92; size < 7 {
			return nil, errors.New("the text does not fit on the picture, even in the smallest letters")
		}
	}
	out := image.NewNRGBA(im.Rect)
	copy(out.Pix, im.Pix)
	fx, fy := place(l.Place)
	tall := step * len(lines)
	pad := int(size * 0.55)
	x0, y0 := margin+int(float64(w-2*margin-widest)*fx), margin+int(float64(h-2*margin-tall)*fy)
	if l.Cover > 0 {
		p, err := Hex(l.Panel)
		if err != nil {
			return nil, err
		}
		p.A = uint8(min(l.Cover, 100) * 255 / 100)
		draw.Draw(out, image.Rect(x0-pad, y0-pad, x0+widest+pad, y0+tall+pad).Intersect(out.Rect), image.NewUniform(p), image.Point{}, draw.Over)
	}
	d := font.Drawer{Dst: out, Src: image.NewUniform(color.NRGBA(col)), Face: face}
	up := face.Metrics().Ascent.Ceil()
	drop := (step - up - face.Metrics().Descent.Ceil()) / 2
	for i, s := range lines {
		lw := font.MeasureString(face, s).Ceil()
		d.Dot = fixed.P(x0+int(float64(widest-lw)*fx), y0+i*step+drop+up)
		d.DrawString(s)
	}
	return out, nil
}

// wrap breaks a text at spaces. A single word that is wider than the line stays whole, so that the caller chooses smaller letters.
func wrap(face font.Face, text string, wide int) (lines []string, widest int) {
	add := func(s string) {
		lines = append(lines, s)
		widest = max(widest, font.MeasureString(face, s).Ceil())
	}
	for _, para := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			next := word
			if line != "" {
				next = line + " " + word
			}
			if line != "" && font.MeasureString(face, next).Ceil() > wide {
				add(line)
				next = word
			}
			line = next
		}
		add(line)
	}
	return lines, widest
}
