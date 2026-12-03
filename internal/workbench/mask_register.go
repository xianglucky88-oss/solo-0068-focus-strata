package workbench

import "math"

// registerValid 在配准搜索中只使用两侧遮罩都标记为有效的采样点。
// 无效亮边、孔洞像素及其任何取值都不进入代价，因此改动缺测区域
// 不会改变平移结果。代价按有效点取均值，避免不同候选平移因
// 落入孔洞的点数不同而产生系统性偏差。
func registerValid(stack []frame, masks []*validityMask, radius int) {
	if radius == 0 {
		return
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	for i := 1; i < len(stack); i++ {
		ref, src := stack[0].light, stack[i].light
		refMask, movMask := masks[0], masks[i]
		best := offset{}
		bestCost := maskedCost(ref, src, refMask, movMask, w, h, radius, best)
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				candidate := offset{dx, dy}
				c := maskedCost(ref, src, refMask, movMask, w, h, radius, candidate)
				if c < bestCost-1e-12 || (c <= bestCost+1e-12 && magnitude(candidate) < magnitude(best)) {
					best, bestCost = candidate, c
				}
			}
		}
		stack[i].shift = best
	}
}

func maskedCost(ref, moving []float64, refMask, movMask *validityMask, w, h, margin int, s offset) float64 {
	diff := 0.0
	count := 0
	for y := margin; y < h-margin; y += 3 {
		for x := margin; x < w-margin; x += 3 {
			if !refMask.validAt(x, y) {
				continue
			}
			mx, my := x+s.X, y+s.Y
			if !movMask.validAt(mx, my) {
				continue
			}
			a := ref[y*w+x]
			b := moving[my*w+mx]
			diff += min(.09, math.Abs(a-b))
			count++
		}
	}
	if count == 0 {
		return math.MaxFloat64
	}
	return diff / float64(count)
}
