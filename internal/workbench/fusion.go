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
	evidence       []float64
	evidencePix    []int
}

func merge(stack []frame, maps []integral, box image.Rectangle, r request) fused {
	bounds := box.Sub(box.Min)
	out := fused{
		photo:      image.NewNRGBA(bounds),
		sources:    image.NewNRGBA(bounds),
		confidence: image.NewGray(bounds),
		counts:     make([]int, len(stack)),
	}
	scores, w := make([]float64, len(stack)), make([]float64, len(stack))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			readScores(scores, maps, stack, x, y, r.Radius)
			best, certainty := winner(scores)
			p := stack[best].pixel(x, y)
			if r.Mode == "soft" {
				weights(scores, best, r.Sharpness, w)
				p = rgbMix(stack, w, x, y)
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
