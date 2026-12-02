package workbench

func register(stack []frame, radius int) {
	lights := make([][]float64, len(stack))
	for i, f := range stack {
		lights[i] = f.light
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	shifts := alignLights(lights, w, h, radius)
	for i := range stack {
		stack[i].shift = shifts[i]
	}
}

// alignLights picks the lowest-cost integer shift for every light field after
// the first one. A zero shift wins exact ties so identical planes stay put.
func alignLights(lights [][]float64, w, h, radius int) []offset {
	shifts := make([]offset, len(lights))
	if radius == 0 {
		return shifts
	}
	for i := 1; i < len(lights); i++ {
		ref, src := lights[0], lights[i]
		best := offset{}
		bestCost := cost(ref, src, w, h, radius, best)
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				candidate := offset{dx, dy}
				c := cost(ref, src, w, h, radius, candidate)
				if c < bestCost-1e-12 || (c <= bestCost+1e-12 && magnitude(candidate) < magnitude(best)) {
					best, bestCost = candidate, c
				}
			}
		}
		shifts[i] = best
	}
	return shifts
}
