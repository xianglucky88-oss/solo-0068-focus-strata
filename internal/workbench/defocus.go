package workbench

import (
	"image"
	"image/color"
	"math"
)

func expose(source *image.NRGBA, band int, shift intOffset) *image.NRGBA {
	out := image.NewNRGBA(source.Rect)
	w, h := source.Rect.Dx(), source.Rect.Dy()
	centers := [3]float64{.19, .50, .81}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := max(0, min(w-1, x-shift.X)), max(0, min(h-1, y-shift.Y))
			axis := float64(u)/float64(w) + .07*math.Sin(float64(v)*.065)
			r := min(4, int(10*math.Abs(axis-centers[band])))
			if u < 18 || u >= w-18 || v < 18 || v >= h-18 {
				r = 0
			}
			sums := [3]int{}
			n := 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					p := source.NRGBAAt(max(0, min(w-1, u+dx)), max(0, min(h-1, v+dy)))
					sums[0] += int(p.R)
					sums[1] += int(p.G)
					sums[2] += int(p.B)
					n++
				}
			}
			out.SetNRGBA(x, y, color.NRGBA{uint8(sums[0] / n), uint8(sums[1] / n), uint8(sums[2] / n), 255})
		}
	}
	return out
}
