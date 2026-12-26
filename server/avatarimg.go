package main

// Avatar pictures: any size comes in (up to maxAvatarIn); the server cuts
// out the square the member chose (crop, in the picture's own pixels) and
// makes it small. A still picture becomes a 256-pixel PNG; an animated GIF
// stays animated (every frame cut the same, 160 pixels, on its own colours): DESIGN.md 15.

import (
	"bytes"
	"errors"
	"image"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	maxAvatarIn  = 100 << 20 // a safety cap on what's read, not a limit people meet
	avatarSize   = 256
	avatarGIF    = 160
	maxGIFFrames = 400
)

// Crop is the square to keep: its top-left corner and side, in the
// picture's pixels. Zero side means the middle square.
type Crop struct{ X, Y, Side int }

func (c Crop) rect(b image.Rectangle) image.Rectangle {
	full := min(b.Dx(), b.Dy())
	side := c.Side
	if side <= 0 || side > full {
		side = full
	}
	if c.Side <= 0 { // the middle square
		x := b.Min.X + (b.Dx()-side)/2
		y := b.Min.Y + (b.Dy()-side)/2
		return image.Rect(x, y, x+side, y+side)
	}
	x := min(max(b.Min.X+c.X, b.Min.X), b.Max.X-side)
	y := min(max(b.Min.Y+c.Y, b.Min.Y), b.Max.Y-side)
	return image.Rect(x, y, x+side, y+side)
}

// makeAvatar turns an upload into the stored picture and its kind.
func makeAvatar(body []byte, c Crop) ([]byte, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, "", errors.New("that isn't a picture Eris can read (PNG, JPEG, GIF or WebP)")
	}
	if cfg.Width*cfg.Height > 80_000_000 {
		return nil, "", errors.New("that picture is too big to work with")
	}
	if format == "gif" {
		if g, err := gif.DecodeAll(bytes.NewReader(body)); err == nil && len(g.Image) > 1 {
			return animated(g, c)
		}
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, "", errors.New("that picture couldn't be read")
	}
	r := c.rect(img.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, avatarSize, avatarSize))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, r, draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "png", nil
}

// animated cuts every frame of a GIF the same way. Frames are drawn onto the
// whole picture first (a GIF's frames can be patches), as a viewer would.
func animated(g *gif.GIF, c Crop) ([]byte, string, error) {
	bounds := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	if bounds.Empty() {
		bounds = g.Image[0].Bounds()
	}
	r := c.rect(bounds)
	canvas := image.NewRGBA(bounds)
	pal := palette.Plan9
	if len(g.Image[0].Palette) > 1 {
		pal = g.Image[0].Palette
	}
	out := &gif.GIF{LoopCount: g.LoopCount}
	n := min(len(g.Image), maxGIFFrames)
	for i := 0; i < n; i++ {
		f := g.Image[i]
		var before *image.RGBA
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			before = image.NewRGBA(bounds)
			draw.Draw(before, bounds, canvas, bounds.Min, draw.Src)
		}
		draw.Draw(canvas, f.Bounds(), f, f.Bounds().Min, draw.Over)
		small := image.NewRGBA(image.Rect(0, 0, avatarGIF, avatarGIF))
		xdraw.ApproxBiLinear.Scale(small, small.Bounds(), canvas, r, draw.Src, nil)
		frame := image.NewPaletted(small.Bounds(), pal)
		draw.Draw(frame, frame.Bounds(), small, image.Point{}, draw.Src)
		out.Image = append(out.Image, frame)
		delay := 10
		if i < len(g.Delay) {
			delay = g.Delay[i]
		}
		out.Delay = append(out.Delay, delay)
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, f.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, out); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "gif", nil
}

// JPEG and WebP readers, registered for image.Decode.
var (
	_ = jpeg.Decode
	_ = webp.Decode
)
