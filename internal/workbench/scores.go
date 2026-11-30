package workbench

func focusMaps(stack []frame) []integral {
	out := make([]integral, len(stack))
	for i, f := range stack {
		w, h := f.rgb.Rect.Dx(), f.rgb.Rect.Dy()
		out[i] = summed(detail(f.light, w, h), w, h)
	}
	return out
}
func readScores(out []float64, maps []integral, stack []frame, x, y, r int) {
	for i, f := range stack {
		out[i] = maps[i].mean(x+f.shift.X, y+f.shift.Y, r)
	}
}
