package workbench

func run(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return result{}, err
	}
	if r.Measurement != nil {
		return runMeasurement(r, stack)
	}
	return runFusion(r, stack)
}

func runFusion(r request, stack []frame) (result, error) {
	if err := requireSameSize(stack); err != nil {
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
		stats[i] = planeStat(f, out.counts[i])
	}
	return result{
		X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy(),
		Fused: photo, Sources: sources, Confidence: confidence, Planes: stats,
	}, nil
}

func runMeasurement(r request, stack []frame) (result, error) {
	rep, err := measure(r, stack)
	if err != nil {
		return result{}, err
	}
	// 测量模式仍提供原有焦层合成与来源信息：
	// 先按标记变换把反转/裁切片重建到统一标本画布，再走标准融合。
	forms, err := registerByMarks(stack, r.Measurement.Marks, r.Measurement.ReferenceID)
	if err != nil {
		return result{}, err
	}
	bounds := specimenBounds(stack, forms)
	norm := normalizeToSpecimen(stack, forms, bounds)
	box := norm[0].rgb.Rect
	out := merge(norm, focusMaps(norm), box, r)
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
	stats := make([]PlaneStats, len(norm))
	for i := range norm {
		stats[i] = planeStat(stack[i], out.counts[i])
		stats[i].Shift = stack[i].shift
	}
	return result{
		X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy(),
		Fused: photo, Sources: sources, Confidence: confidence, Planes: stats,
		Measurement: rep,
	}, nil
}

func planeStat(f frame, count int) PlaneStats {
	st := PlaneStats{Name: f.name, ID: f.id, Shift: f.shift, Pixels: count}
	if f.hasZ {
		z := f.z
		st.Z = &z
	}
	return st
}
