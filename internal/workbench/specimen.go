package workbench

import (
	"image"
	"image/color"
	"math"
)

func specimen(w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a, b := float64(x), float64(y)
			relief := math.Sin(a*.34+1.9*math.Sin(b*.18))*math.Cos(b*.29) + .55*math.Sin(.11*a-.16*b)
			base := 104 + 46*relief
			if (x/9+y/9)%2 == 0 && (x < 18 || x >= w-18 || y < 18 || y >= h-18) {
				base = 42
			}
			f := func(v float64) uint8 { return uint8(max(0, min(255, v))) }
			out.SetNRGBA(x, y, color.NRGBA{f(base + 22), f(base + 25 + 16*math.Sin(a*.045)), f(base - 11 + 22*math.Cos(b*.12)), 255})
		}
	}
	return out
}
