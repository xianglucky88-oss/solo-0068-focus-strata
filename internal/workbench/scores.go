package workbench

func focusMaps(stack []frame) []integral {
	out := make([]integral, len(stack))
	for i, f := range stack {
		w, h := f.rgb.Rect.Dx(), f.rgb.Rect.Dy()
		out[i] = summed(detail(f.light, w, h), w, h)
	}
	return out
}

// readScores 在输出坐标 (x,y) 处读取各层局部清晰度。各层统一在
// (x+shift.x, y+shift.y) 浮点位置采样，保证小数位移下对准同一物理位置。
// 调用方须保证该点在共同视野内，所有评分窗都有界内像素支撑。
func readScores(out []float64, maps []integral, stack []frame, x, y, r int) {
	fx, fy := float64(x), float64(y)
	for i, f := range stack {
		v, ok := maps[i].sampleMean(fx+f.shift.X, fy+f.shift.V, r)
		if !ok {
			// 理论上不会发生：overlap 已把无界点排除在共同视野外。
			panic("score window outside image bounds")
		}
		out[i] = v
	}
}
