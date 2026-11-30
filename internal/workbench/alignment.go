package workbench

func register(stack []frame, radius int) {
	if radius == 0 {
		return
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	for i := 1; i < len(stack); i++ {
		ref, src := stack[0].light, stack[i].light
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
		stack[i].shift = best
	}
}
