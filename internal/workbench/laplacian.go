package workbench

import "math"

func detail(data []float64, w, h int) []float64 {
	measures := make([]float64, len(data))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			measures[i] = math.Abs(4*data[i] - data[y*w+max(0, x-1)] - data[y*w+min(w-1, x+1)] - data[max(0, y-1)*w+x] - data[min(h-1, y+1)*w+x])
		}
	}
	return measures
}
