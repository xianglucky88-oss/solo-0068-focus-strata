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
func (s integral) mean(x, y, r int) float64 {
	x0, y0, x1, y1 := max(0, x-r), max(0, y-r), min(s.width, x+r+1), min(s.height, y+r+1)
	d := s.width + 1
	return max(0, (s.sum[y1*d+x1]-s.sum[y1*d+x0]-s.sum[y0*d+x1]+s.sum[y0*d+x0])/float64((x1-x0)*(y1-y0)))
}
