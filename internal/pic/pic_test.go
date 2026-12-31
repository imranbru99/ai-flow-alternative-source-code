package pic

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"runtime"
	"strings"
	"testing"
)

func sample(w, h int) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			im.SetNRGBA(x, y, color.NRGBA{uint8(255 * x / w), uint8(255 * y / h), 90, 255})
		}
	}
	return im
}

func asPNG(t *testing.T, im image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func chunk(kind string, data []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(append(b, kind...), data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func TestOnlyPictures(t *testing.T) {
	for name, s := range map[string]string{
		"svg": `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`, "svg with head": "<?xml version=\"1.0\"?>\n<svg/>", "page": "<html><script>1</script>", "text": "hello", "nothing": "", "pdf": "%PDF-1.7", "bmp": "BM1234567890",
		"cut png": "\x89PNG\r\n\x1a\n", "cut jpeg": "\xff\xd8\xff\xe0", "cut gif": "GIF89a", "cut webp": "RIFF\x00\x00\x00\x00WEBPVP8 ",
	} {
		if k, err := Keep([]byte(s)); err == nil || k != nil {
			t.Errorf("%s was accepted", name)
		}
	}
	whole := asPNG(t, sample(60, 60))
	for n := range len(whole) - 12 { // a picture that breaks off anywhere never crashes
		_, _ = Keep(whole[:n])
	}
	if _, err := Keep(whole); err != nil {
		t.Fatal(err)
	}
	if _, err := Keep(asPNG(t, sample(4, 4))); err == nil {
		t.Error("four dots are not a picture")
	}
}

func TestBombIsRefusedBeforeItIsUnpacked(t *testing.T) {
	head := func(w, h uint32) []byte {
		d := binary.BigEndian.AppendUint32(nil, w)
		d = append(binary.BigEndian.AppendUint32(d, h), 8, 6, 0, 0, 0)
		return append(append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", d)...), chunk("IDAT", []byte{0x78, 0x9c, 3, 0, 0, 0, 0, 1})...)
	}
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	for _, s := range [][2]uint32{{30000, 30000}, {2147483647, 2147483647}, {1, 2000000000}, {60000, 700}} {
		if _, err := Keep(head(s[0], s[1])); err == nil {
			t.Errorf("%v was accepted", s)
		}
	}
	runtime.ReadMemStats(&b)
	if got := b.TotalAlloc - a.TotalAlloc; got > 20<<20 {
		t.Errorf("refusing took %d MB", got>>20)
	}
}

// exif builds a JPEG that says how the camera was held and where it was.
func exif(t *testing.T, im image.Image, turn byte) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, im, nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte("II*\x00\x08\x00\x00\x00\x02\x00")
	tiff = append(tiff, 0x12, 1, 3, 0, 1, 0, 0, 0, turn, 0, 0, 0)
	tiff = append(tiff, 0x25, 0x88, 4, 0, 1, 0, 0, 0, 38, 0, 0, 0, 0, 0, 0, 0)
	tiff = append(tiff, "GPSLatitude 52.5200 SECRETCAMERA"...)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(seg)+2))...)
	return append(append(out, seg...), b.Bytes()[2:]...)
}

func TestPlaceAndCameraAreRemoved(t *testing.T) {
	raw := exif(t, sample(300, 200), 6)
	if !bytes.Contains(raw, []byte("SECRETCAMERA")) {
		t.Fatal("the sample is wrong")
	}
	k, err := Keep(raw)
	if err != nil {
		t.Fatal(err)
	}
	if k.W != 200 || k.H != 300 {
		t.Errorf("a picture of a camera held upright is %dx%d", k.W, k.H)
	}
	for _, b := range [][]byte{k.Data, k.Thumb} {
		if bytes.Contains(b, []byte("Exif")) || bytes.Contains(b, []byte("SECRET")) || bytes.Contains(b, []byte("GPS")) {
			t.Error("hidden data is still there")
		}
	}
	// text inside a PNG file and a page behind it
	p := asPNG(t, sample(50, 50))
	p = append(append(append([]byte{}, p[:33]...), chunk("tEXt", []byte("Comment\x00<script>alert(1)</script>"))...), p[33:]...)
	p = append(p, "<script>alert(2)</script>"...)
	if k, err = Keep(p); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(k.Data, []byte("script")) || bytes.Contains(k.Thumb, []byte("script")) {
		t.Error("a program is still in the picture")
	}
	for turn := byte(0); turn < 12; turn++ {
		if _, err := Keep(exif(t, sample(40, 30), turn)); err != nil {
			t.Error(turn, err)
		}
	}
}

func TestSizes(t *testing.T) {
	k, err := Keep(asPNG(t, sample(4000, 1000)))
	if err != nil || k.W != 3000 || k.H != 750 || !k.Shrunk {
		t.Fatalf("%v %+v", err, k)
	}
	im := sample(1000, 500)
	for r, want := range map[string]image.Point{"1:1": {500, 500}, "4:5": {400, 500}, "16:9": {889, 500}, "4:1": {1000, 250}} {
		c, err := Crop(im, r, "middle")
		if err != nil || math.Abs(float64(c.Rect.Dx()-want.X)) > 1 || math.Abs(float64(c.Rect.Dy()-want.Y)) > 1 {
			t.Errorf("%s: %v %v", r, c.Rect, err)
		}
	}
	for _, r := range []string{"", "0:1", "1:0", "a:b", "-1:2", "1:99999", "NaN:1", "Inf:1"} {
		if _, err := Crop(im, r, "middle"); err == nil {
			t.Errorf("the proportion %q was accepted", r)
		}
	}
	for _, how := range []string{"fill", "pad"} {
		c, err := Resize(im, 300, 300, how, "#ff0000")
		if err != nil || c.Rect.Dx() != 300 || c.Rect.Dy() != 300 {
			t.Errorf("%s: %v", how, err)
		}
	}
	if c, err := Resize(im, 300, 0, "fit", ""); err != nil || c.Rect.Dy() != 150 {
		t.Error("the other side does not follow", err)
	}
	for _, s := range [][2]int{{0, 0}, {-5, 10}, {100000, 100000}, {9000, 9000}} {
		if _, err := Resize(im, s[0], s[1], "pad", "#fff"); err == nil {
			t.Errorf("the size %v was accepted", s)
		}
	}
	if _, err := Keep([]byte("GIF")); err == nil {
		t.Error("GIF")
	}
	var g bytes.Buffer
	p := image.NewPaletted(image.Rect(0, 0, 20, 20), color.Palette{color.White, color.Black})
	if err := gif.EncodeAll(&g, &gif.GIF{Image: []*image.Paletted{p, p}, Delay: []int{5, 5}}); err != nil {
		t.Fatal(err)
	}
	if k, err := Keep(g.Bytes()); err != nil || k.Type != "image/png" {
		t.Errorf("a moving GIF: %v", err)
	}
}

func TestDrawingIsAlwaysTheSame(t *testing.T) {
	for _, m := range Motifs {
		a, err := Draw(m, "#f6e7c8 #f2a65a #7fb7a3 #2f7f79", 3, 200, 250)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Draw(m, "#f6e7c8 #f2a65a #7fb7a3 #2f7f79", 3, 200, 250)
		c, _ := Draw(m, "#f6e7c8 #f2a65a #7fb7a3 #2f7f79", 4, 200, 250)
		if !bytes.Equal(a.Pix, b.Pix) || bytes.Equal(a.Pix, c.Pix) {
			t.Error(m, "does not follow its number")
		}
	}
	for _, c := range []string{"", "#fff", "red blue", "#ggg000 #000000", strings.Repeat("#ffffff ", 9)} {
		if _, err := Draw("hills", c, 1, 200, 200); err == nil {
			t.Errorf("the colours %q were accepted", c)
		}
	}
	if _, err := Draw("hills", "#ffffff #000000", 1, 90000, 90000); err == nil {
		t.Error("a drawing of any size was accepted")
	}
}

func TestLettering(t *testing.T) {
	im := sample(400, 300)
	before := bytes.Clone(im.Pix)
	out, err := Letter(im, Lettering{Text: "Grüße, naïve café № 5 €", Place: "middle", Font: "bold", Colour: "#ffffff", Panel: "#000000", Size: 90, Width: 80})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(im.Pix, before) || bytes.Equal(out.Pix, before) {
		t.Error("the picture before has to stay as it was, and the new one has to be different")
	}
	if _, err := Letter(im, Lettering{Text: "Καλημέρα Добрый день", Place: "middle", Font: "medium", Colour: "#ffffff", Size: 90, Width: 80}); err != nil {
		t.Error("Greek and Cyrillic letters", err)
	}
	if _, err := Letter(im, Lettering{Text: "مرحبا", Place: "middle", Font: "bold", Colour: "#ffffff", Size: 90, Width: 80}); err == nil {
		t.Error("letters that the typeface does not have must be named and not left out")
	}
	if _, err := Letter(im, Lettering{Text: strings.Repeat("very long words here ", 200), Place: "top", Font: "regular", Colour: "#ffffff", Size: 90, Width: 80}); err == nil {
		t.Error("a text that can never fit was accepted")
	}
	w, b := color.NRGBA{255, 255, 255, 255}, color.NRGBA{0, 0, 0, 255}
	if c := Contrast(w, b); math.Abs(c-21) > .01 {
		t.Error("white on black", c)
	}
	if c := Contrast(color.NRGBA{0x77, 0x77, 0x77, 255}, w); math.Abs(c-4.48) > .01 {
		t.Error("the known grey", c)
	}
}

func TestPalette(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			c := color.NRGBA{200, 30, 40, 255}
			if x >= 75 {
				c = color.NRGBA{10, 40, 200, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	p := Palette(im, 5)
	if len(p) != 2 || p[0].Share != 75 {
		t.Errorf("%+v", p)
	}
}
