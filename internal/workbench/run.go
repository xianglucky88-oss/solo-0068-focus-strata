package workbench

func run(r request) (result, error) {
	if r.maskEnabled() {
		return runMasked(r)
	}
	return runClassic(r)
}

// runClassic 是未启用像素有效标注时的原有管线：
// 只输出所有焦层平移后的共同视野，行为与历史版本保持一致。
func runClassic(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return result{}, err
	}
	register(stack, r.Shift)
	box := overlap(stack)
	out := merge(stack, focusMaps(stack), box, r)
	photo, err := pngBytes(out.photo)
	if err != nil {
		return result{}, err
	}
	sources, err := pngBytes(out.sources)
	if err != nil {
		return result{}, err
	}
	confidence, err := pngBytes(out.confidence)
	if err != nil {
		return result{}, err
	}
	stats := make([]PlaneStats, len(stack))
	for i, f := range stack {
		stats[i] = PlaneStats{f.name, f.shift, out.counts[i]}
	}
	return result{
		X:          box.Min.X,
		Y:          box.Min.Y,
		Width:      box.Dx(),
		Height:     box.Dy(),
		Fused:      photo,
		Sources:    sources,
		Confidence: confidence,
		Planes:     stats,
	}, nil
}
