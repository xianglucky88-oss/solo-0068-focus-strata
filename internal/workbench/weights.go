package workbench

import "math"

func weights(values []float64, best int, sharpness float64, out []float64) {
	top := values[best] + .004
	total := 0.0
	for i, value := range values {
		out[i] = math.Pow((value+.004)/top, sharpness)
		total += out[i]
	}
	for i := range out {
		out[i] /= total
	}
}
