package images

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSave(t *testing.T) {
	d, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, 2000, 1000))
	src.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, src)

	img, thumb, err := d.Save(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]int{img: {MaxSide, MaxSide / 2}, thumb: {ThumbSide, ThumbSide / 2}} {
		f, err := os.Open(filepath.Join(d.Path(), name))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != want[0] || cfg.Height != want[1] {
			t.Errorf("%s: %dx%d, want %dx%d", name, cfg.Width, cfg.Height, want[0], want[1])
		}
	}

	if _, _, err := d.Save(bytes.NewReader([]byte("<svg/>"))); err != ErrInvalid {
		t.Errorf("svg: err = %v", err)
	}
	d.Remove(img, thumb, "../escape")
	if _, err := os.Stat(filepath.Join(d.Path(), img)); !os.IsNotExist(err) {
		t.Error("image not removed")
	}
}

func TestOrient(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	src.Set(0, 0, color.RGBA{255, 0, 0, 255})
	out := orient(src, 6) // rotate 90° clockwise
	if b := out.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Fatalf("bounds %v", b)
	}
	if r, _, _, _ := out.At(1, 0).RGBA(); r>>8 != 255 {
		t.Error("top-left pixel should move to the top-right")
	}
}

func TestValid(t *testing.T) {
	for name, want := range map[string]bool{"a.jpg": true, "../a.jpg": false, "a/b.jpg": false, ".env": false, "": false} {
		if Valid(name) != want {
			t.Errorf("Valid(%q) != %v", name, want)
		}
	}
}
