package workbench

func run(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return result{}, err
	}
	var report *RegistrationReport
	if len(r.Markers) > 0 {
		edges, points, err := buildMarkerEdges(stack, r.Markers)
		if err != nil {
			return result{}, err
		}
		rep, err := solveRegistration(stack, edges, points)
		if err != nil {
			return result{}, err
		}
		report = &rep
	} else {
		// 无标记输入继续使用整像素平移搜索。
		register(stack, r.Shift)
	}
	box, err := overlap(stack, r.Radius)
	if err != nil {
		return result{}, err
	}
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
	return result{box.Min.X, box.Min.Y, box.Dx(), box.Dy(), photo, sources, confidence, stats, report}, nil
}
