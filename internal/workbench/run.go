package workbench

func run(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	if r.Channel == "gray16" {
		return runGray(r)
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
	return result{box.Min.X, box.Min.Y, box.Dx(), box.Dy(), photo, sources, confidence, stats}, nil
}
