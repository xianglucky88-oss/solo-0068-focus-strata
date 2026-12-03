package workbench

type integral struct {
	width, height int
	sum           []float64
}

func summed(values []float64, w, h int) integral {
	s := integral{w, h, make([]float64, (w+1)*(h+1))}
	pitch := w + 1
	for y := 1; y <= h; y++ {
		row := 0.0
		for x := 1; x <= w; x++ {
			row += values[(y-1)*w+x-1]
			s.sum[y*pitch+x] = row + s.sum[(y-1)*pitch+x]
		}
	}
	return s
}
