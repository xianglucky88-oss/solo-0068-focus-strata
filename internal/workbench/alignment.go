package workbench

// register 用于无标记输入：对每个非参考原片在 [-radius,radius] 内做
// 整像素平移搜索，结果写入浮点位移（小数部分为 0）。
func register(stack []frame, radius int) {
	if radius == 0 {
		for i := range stack {
			stack[i].shift = shift{}
		}
		return
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	for i := 1; i < len(stack); i++ {
		ref, src := stack[0].light, stack[i].light
		best := intOffset{}
		bestCost := cost(ref, src, w, h, radius, best)
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				candidate := intOffset{dx, dy}
				c := cost(ref, src, w, h, radius, candidate)
				if c < bestCost-1e-12 || (c <= bestCost+1e-12 && magnitude(candidate) < magnitude(best)) {
					best, bestCost = candidate, c
				}
			}
		}
		stack[i].shift = shift{float64(best.X), float64(best.Y)}
	}
}
