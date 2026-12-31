package sheet

import (
	"errors"
	"image"
	"strconv"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
)

// Work makes the pictures of the exact nodes. load reads a stored picture, save stores one and returns its number.
func (j *Job) Work(load func(string) (*image.NRGBA, error), save func(*image.NRGBA) (string, error)) (v *Value, err error) {
	n := func(key string) int { x, _ := strconv.Atoi(j.Set[key]); return x }
	var im *image.NRGBA
	if j.Kind.Port("picture") != nil {
		if im, err = load(j.Pics[0]); err != nil {
			return nil, err
		}
	}
	switch j.Kind.Key {
	case "drawing":
		no, e := strconv.Atoi(j.Set["number"])
		if e != nil {
			return nil, errors.New("the number of the drawing is not a whole number")
		}
		im, err = pic.Draw(j.Set["motif"], j.Set["colours"], no, n("width"), n("height"))
	case "crop":
		im, err = pic.Crop(im, j.Set["ratio"], j.Set["place"])
	case "resize":
		im, err = pic.Resize(im, n("width"), n("height"), j.Set["how"], j.Set["edge"])
	case "letter":
		im, err = pic.Letter(im, pic.Lettering{Text: j.Set["text"], Place: j.Set["place"], Font: j.Set["font"], Colour: j.Set["colour"], Panel: j.Set["panel"], Size: min(max(n("size"), 5), 900), Cover: n("cover"), Width: n("width")})
	case "palette":
		v := &Value{Kind: "table", Cols: []string{"colour", "percent"}}
		for _, s := range pic.Palette(im, min(max(n("count"), 1), 12)) {
			v.Rows = append(v.Rows, []Cell{{T: s.Hex}, {T: strconv.Itoa(s.Share)}})
		}
		return v, nil
	case "grid":
		cell := n("cell")
		if cell < 16 || cell > 1000 || n("cols") < 1 || n("cols") > 40 || n("gap") < 0 || n("gap") > 200 {
			return nil, errors.New("the contact sheet needs 1 to 40 columns, pictures 16 to 1,000 wide and a gap up to 200")
		}
		var ims []*image.NRGBA
		for _, h := range j.Pics {
			p, err := load(h)
			if err != nil {
				return nil, err
			}
			small, err := pic.Resize(p, min(cell, p.Rect.Dx()), 0, "fit", "")
			if err != nil {
				return nil, err
			}
			ims = append(ims, small)
		}
		im, err = pic.Grid(ims, n("cols"), cell, n("gap"), j.Set["edge"])
	default:
		return nil, errors.New("this kind of node cannot be made here")
	}
	if err != nil {
		return nil, err
	}
	h, err := save(im)
	if err != nil {
		return nil, err
	}
	return Picture(h), nil
}
