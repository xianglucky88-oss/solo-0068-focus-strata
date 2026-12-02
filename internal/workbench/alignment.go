package workbench

// bestShift 在 [-radius,radius] 内用带截断的稳健亮度差寻找整数平移。
// 截断误差使局部移动目标（如复拍中的微粒）不会主导配准；
// 固定标记与静止纹理提供主要证据。平局时取位移更小的候选，保证确定性。
func bestShift(ref, moving []float64, w, h, radius int) offset {
	best := offset{}
	bestCost := cost(ref, moving, w, h, radius, best)
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			candidate := offset{dx, dy}
			c := cost(ref, moving, w, h, radius, candidate)
			if c < bestCost-1e-12 || (c <= bestCost+1e-12 && magnitude(candidate) < magnitude(best)) {
				best, bestCost = candidate, c
			}
		}
	}
	return best
}

func register(stack []frame, radius int) {
	if radius == 0 {
		return
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	for i := 1; i < len(stack); i++ {
		stack[i].shift = bestShift(stack[0].light, stack[i].light, w, h, radius)
	}
}
