package workbench

import (
	"image"
	"image/color"
	"math"
)

// flatLaplacianQuanta is the largest Laplacian magnitude reachable when every
// sample independently stays within one native code of the true tone:
// L = 4·e_center - Σ e_neighbors with |e| <= 1, so |L| <= 4+4 = 8. Any
// window made solely of the manufacturer allowed ±1-code dark-field jitter
// therefore scores zero on every pixel and is treated as a flat field.
const flatLaplacianQuanta = 8

// grayDetail measures local Laplacian energy on the shared ruler. The dead
// zone is expressed in the source's native quantum so an 8-bit plate and a
// 16-bit plate are each judged against their own ±1-code jitter band.
func grayDetail(f grayFrame) []float64 {
	w, h := f.width, f.height
	floor := float64(flatLaplacianQuanta * int(f.quantum))
	measures := make([]float64, len(f.codes))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			c := float64(f.codes[i])
			lap := 4*c - float64(f.codes[y*w+max(0, x-1)]) - float64(f.codes[y*w+min(w-1, x+1)]) -
				float64(f.codes[max(0, y-1)*w+x]) - float64(f.codes[min(h-1, y+1)*w+x])
			energy := math.Abs(lap)
			if energy <= floor {
				energy = 0
			}
			measures[i] = energy
		}
	}
	return measures
}

func grayFocusMaps(stack []grayFrame) []integral {
	out := make([]integral, len(stack))
	for i, f := range stack {
		out[i] = summed(grayDetail(f), f.width, f.height)
	}
	return out
}

func readGrayScores(out []float64, maps []integral, stack []grayFrame, x, y, r int) {
	for i, f := range stack {
		// Normalize code-unit energy onto the 0..1 detail scale used by the
		// color pipeline and the shared winner/weights helpers.
		out[i] = min(1, maps[i].mean(x+f.shift.X, y+f.shift.Y, r)/65535)
	}
}

type grayFused struct {
	photo      *image.Gray16
	sources    *image.NRGBA
	confidence *image.Gray
	counts     []int
}

func mergeGray(stack []grayFrame, maps []integral, box image.Rectangle, r request) grayFused {
	bounds := box.Sub(box.Min)
	out := grayFused{
		photo:      image.NewGray16(bounds),
		sources:    image.NewNRGBA(bounds),
		confidence: image.NewGray(bounds),
		counts:     make([]int, len(stack)),
	}
	scores, w := make([]float64, len(stack)), make([]float64, len(stack))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			readGrayScores(scores, maps, stack, x, y, r.Radius)
			best, certainty := winner(scores)
			value := stack[best].code(x, y)
			if r.Mode == "soft" {
				weights(scores, best, r.Sharpness, w)
				value = grayMix(stack, w, x, y)
			}
			dx, dy := x-box.Min.X, y-box.Min.Y
			out.photo.SetGray16(dx, dy, color.Gray16{value})
			out.sources.SetNRGBA(dx, dy, planeColors[best])
			out.confidence.SetGray(dx, dy, color.Gray{uint8(math.Round(255 * certainty))})
			out.counts[best]++
		}
	}
	return out
}

// grayMix takes a weighted mean of the ruler codes. Rounding could otherwise
// push a result past an extremum, so the value is clamped to the codes of the
// layers participating in the blend; low-bit contrast inside the range is
// retained instead of being requantized to the 8-bit high byte.
func grayMix(stack []grayFrame, weights []float64, x, y int) uint16 {
	lo, hi := uint16(65535), uint16(0)
	mean := 0.0
	for i, f := range stack {
		if weights[i] == 0 {
			continue
		}
		v := f.code(x, y)
		mean += weights[i] * float64(v)
		lo = min(lo, v)
		hi = max(hi, v)
	}
	value := uint16(math.Round(mean))
	return max(lo, min(hi, value))
}

func runGray(r request) (result, error) {
	stack, err := loadGray(r.Planes)
	if err != nil {
		return result{}, err
	}
	lights := make([][]float64, len(stack))
	for i, f := range stack {
		lights[i] = make([]float64, len(f.codes))
		for j, v := range f.codes {
			lights[i][j] = float64(v) / 65535
		}
	}
	shifts := alignLights(lights, stack[0].width, stack[0].height, r.Shift)
	for i := range stack {
		stack[i].shift = shifts[i]
	}
	box := grayOverlap(stack)
	out := mergeGray(stack, grayFocusMaps(stack), box, r)
	photo, err := pngBytes(out.photo)
	if err != nil {
		return result{}, err
	}
	sources, err := pngBytes(out.sources)
	if err != nil {
		return result{}, err
	}
	confidence, err := pngBytes(out.confidence)
	if err != nil {
		return result{}, err
	}
	stats := make([]PlaneStats, len(stack))
	for i, f := range stack {
		stats[i] = PlaneStats{f.name, f.shift, out.counts[i]}
	}
	return result{box.Min.X, box.Min.Y, box.Dx(), box.Dy(), photo, sources, confidence, stats}, nil
}
