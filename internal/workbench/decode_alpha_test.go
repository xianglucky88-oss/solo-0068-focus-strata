package workbench

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"testing"
)

func TestDecodeRequiresFullOpacity(t *testing.T) {
	cases := []struct {
		name   string
		sample color.Color
		opaque bool
	}{
		{"opaque 8-bit", color.NRGBA{R: 100, A: 255}, true},
		{"translucent 8-bit", color.NRGBA{R: 100, A: 254}, false},
		{"opaque 16-bit", color.NRGBA64{R: 25700, A: 65535}, true},
		{"translucent 16-bit rounds to opaque", color.NRGBA64{R: 25700, A: 65534}, false},
		{"translucent 16-bit visible at 8-bit depth", color.NRGBA64{R: 25700, A: 65279}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bounds := image.Rect(0, 0, 24, 24)
			src := image.NewNRGBA64(bounds)
			for y := 0; y < bounds.Dy(); y++ {
				for x := 0; x < bounds.Dx(); x++ {
					src.SetNRGBA64(x, y, color.NRGBA64{A: 65535})
				}
			}
			src.Set(23, 23, tc.sample)
			var input image.Image = src
			if _, ok := tc.sample.(color.NRGBA); ok {
				src8 := image.NewNRGBA(bounds)
				draw.Draw(src8, bounds, src, image.Point{}, draw.Src)
				input = src8
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, input); err != nil {
				t.Fatal(err)
			}
			got, err := decode(buf.Bytes())
			if !tc.opaque {
				if err == nil || !strings.Contains(err.Error(), "焦层输入必须不透明") {
					t.Fatalf("expected opacity error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.NRGBAAt(23, 23) != (color.NRGBA{R: 100, A: 255}) {
				t.Fatalf("unexpected decoded pixel: %v", got.NRGBAAt(23, 23))
			}
		})
	}
}
