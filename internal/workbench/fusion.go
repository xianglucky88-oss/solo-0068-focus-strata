package workbench

import (
	"image"
	"image/color"
	"math"
)

type fused struct {
	photo, sources *image.NRGBA
	confidence     *image.Gray
	counts         []int
}

// 已核验细线区的覆盖层：参考坐标矩形内使用恒定的混合比例。
type overlay struct {
	rect    image.Rectangle
	weights []float64
	main    int
}

func findOverlay(overlays []overlay, x, y int) *overlay {
	for i := range overlays {
		if image.Pt(x, y).In(overlays[i].rect) {
			return &overlays[i]
		}
	}
	return nil
}

func merge(stack []frame, maps []integral, box image.Rectangle, r request, overlays []overlay) fused {
	bounds := box.Sub(box.Min)
	out := fused{image.NewNRGBA(bounds), image.NewNRGBA(bounds), image.NewGray(bounds), make([]int, len(stack))}
	scores, w := make([]float64, len(stack)), make([]float64, len(stack))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			var p color.NRGBA
			var best int
			var certainty float64
			if ov := findOverlay(overlays, x, y); ov != nil {
				p = rgbMix(stack, ov.weights, x, y)
				best = ov.main
				certainty = ov.weights[ov.main]
			} else {
				readScores(scores, maps, stack, x, y, r.Radius)
				best, certainty = winner(scores)
				p = stack[best].pixel(x, y)
				if r.Mode == "soft" {
					weights(scores, best, r.Sharpness, w)
					p = rgbMix(stack, w, x, y)
				}
			}
			dx, dy := x-box.Min.X, y-box.Min.Y
			out.photo.SetNRGBA(dx, dy, p)
			out.sources.SetNRGBA(dx, dy, planeColors[best])
			out.confidence.SetGray(dx, dy, color.Gray{uint8(math.Round(255 * certainty))})
			out.counts[best]++
		}
	}
	return out
}
