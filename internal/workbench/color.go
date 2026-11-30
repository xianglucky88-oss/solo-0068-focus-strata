package workbench

import (
	"image/color"
	"math"
)

func (f frame) pixel(x, y int) color.NRGBA { return f.rgb.NRGBAAt(x+f.shift.X, y+f.shift.Y) }
func rgbMix(stack []frame, w []float64, x, y int) color.NRGBA {
	r, g, b := 0.0, 0.0, 0.0
	for i, f := range stack {
		c := f.pixel(x, y)
		r += w[i] * float64(c.R)
		g += w[i] * float64(c.G)
		b += w[i] * float64(c.B)
	}
	return color.NRGBA{uint8(math.Round(r)), uint8(math.Round(g)), uint8(math.Round(b)), 255}
}
