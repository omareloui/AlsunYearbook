// Package images stores the users' pictures in IMAGES_DIR: each upload is saved as a JPEG
// (at most MaxSide pixels on its longest side) and a thumbnail (at most ThumbSide).
package images

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	MaxUpload = 15 << 20
	MaxSide   = 1600
	ThumbSide = 500
	// maxPixels guards against decompression bombs (and the small memory limit).
	maxPixels = 40_000_000
)

var ErrInvalid = errors.New("the image must be a JPEG, PNG, WebP or GIF file")

type Dir struct{ path string }

func New(path string) (*Dir, error) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, err
	}
	return &Dir{path: path}, nil
}

func (d *Dir) Path() string { return d.path }

// Save decodes r and writes the image and its thumbnail. It returns their file names.
func (d *Dir) Save(r io.Reader) (image, thumb string, err error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxUpload+1))
	if err != nil {
		return "", "", err
	}
	if len(data) > MaxUpload {
		return "", "", fmt.Errorf("the image is over %d MB", MaxUpload>>20)
	}
	cfg, _, err := imageDecodeConfig(data)
	if err != nil {
		return "", "", ErrInvalid
	}
	if cfg.Width*cfg.Height > maxPixels {
		return "", "", errors.New("the image is too large")
	}
	img, _, err := imageDecode(data)
	if err != nil {
		return "", "", ErrInvalid
	}
	img = orient(img, exifOrientation(data))

	var b [8]byte
	rand.Read(b[:])
	base := hex.EncodeToString(b[:])
	image, thumb = base+".jpg", base+"_thumb.jpg"
	if err := d.write(image, fit(img, MaxSide), 80); err != nil {
		return "", "", err
	}
	if err := d.write(thumb, fit(img, ThumbSide), 85); err != nil {
		d.Remove(image)
		return "", "", err
	}
	return image, thumb, nil
}

func imageDecodeConfig(data []byte) (image.Config, string, error) {
	return image.DecodeConfig(bytes.NewReader(data))
}

func imageDecode(data []byte) (image.Image, string, error) {
	return image.Decode(bytes.NewReader(data))
}

func (d *Dir) write(name string, img image.Image, quality int) error {
	tmp := filepath.Join(d.path, name+".part")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = jpeg.Encode(f, img, &jpeg.Options{Quality: quality})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(d.path, name))
}

// Remove deletes files by name, ignoring missing ones and anything that isn't a plain name.
func (d *Dir) Remove(names ...string) {
	for _, n := range names {
		if Valid(n) {
			os.Remove(filepath.Join(d.path, n))
		}
	}
}

// Valid reports whether name is a plain file name (no path parts).
func Valid(name string) bool {
	return name != "" && !strings.ContainsAny(name, `/\`) && !strings.HasPrefix(name, ".") &&
		filepath.Base(name) == name
}

// fit scales img down (never up) to fit in side×side, on a white background (for
// transparent PNGs, as JPEG has no alpha).
func fit(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > side || h > side {
		if w >= h {
			h = max(1, h*side/w)
			w = side
		} else {
			w = max(1, w*side/h)
			h = side
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}
