package workbench

// runDual 执行带校准的双通道定量合成。校准不成立时返回错误，不发布成品；
// 无校准的普通 RGB 合成继续走 run()。
func runDual(r request) (DualResult, error) {
	if err := validate(r); err != nil {
		return DualResult{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return DualResult{}, err
	}
	register(stack, r.Shift)
	box := overlap(stack)

	model, err := fitCalibration(stack[0], *r.Calibration)
	if err != nil {
		return DualResult{}, err
	}
	dual := unmixStack(stack, model)
	redOut := mergeChannel(dual.red, stack, box, r.Radius, r.Mode, r.Sharpness)
	greenOut := mergeChannel(dual.green, stack, box, r.Radius, r.Mode, r.Sharpness)
	photo := composite(redOut.intensity, greenOut.intensity, box)

	compositePNG, err := pngBytes(photo)
	if err != nil {
		return DualResult{}, err
	}
	redPNG, err := pngBytes(redOut.intensity)
	if err != nil {
		return DualResult{}, err
	}
	greenPNG, err := pngBytes(greenOut.intensity)
	if err != nil {
		return DualResult{}, err
	}
	redSources, err := pngBytes(redOut.sources)
	if err != nil {
		return DualResult{}, err
	}
	greenSources, err := pngBytes(greenOut.sources)
	if err != nil {
		return DualResult{}, err
	}
	redConf, err := pngBytes(redOut.confidence)
	if err != nil {
		return DualResult{}, err
	}
	greenConf, err := pngBytes(greenOut.confidence)
	if err != nil {
		return DualResult{}, err
	}

	stats := func(counts []int) []PlaneStats {
		out := make([]PlaneStats, len(stack))
		for i, f := range stack {
			out[i] = PlaneStats{f.name, f.shift, counts[i]}
		}
		return out
	}
	return DualResult{
		X:               box.Min.X,
		Y:               box.Min.Y,
		Width:           box.Dx(),
		Height:          box.Dy(),
		Composite:       compositePNG,
		Red:             redPNG,
		Green:           greenPNG,
		RedSources:      redSources,
		GreenSources:    greenSources,
		RedConfidence:   redConf,
		GreenConfidence: greenConf,
		RedPlanes:       stats(redOut.counts),
		GreenPlanes:     stats(greenOut.counts),
		Calib:           model.report,
	}, nil
}
