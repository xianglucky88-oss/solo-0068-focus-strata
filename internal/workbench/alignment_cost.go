package workbench

import "math"

func cost(ref, moving []float64, w, h, margin int, s intOffset) float64 {
	diff := 0.0
	for y := margin; y < h-margin; y += 3 {
		for x := margin; x < w-margin; x += 3 {
			a := ref[y*w+x]
			b := moving[(y+s.Y)*w+x+s.X]
			diff += min(.09, math.Abs(a-b))
		}
	}
	return diff
}
