package workbench

// run 是处理入口：带复拍组的请求走短时复拍合成；纯 planes 单次采集
// 严格沿用原有流程（frame/load 见 stack.go，融合见 fusion.go），输出与历史一致。
func run(r request) (result, error) {
	if len(r.Groups) > 0 {
		return runGroups(r)
	}
	return runLegacy(r)
}

func runLegacy(r request) (result, error) {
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
	total := box.Dx() * box.Dy()
	stats := make([]PlaneStats, len(stack))
	for i, f := range stack {
		stats[i] = PlaneStats{
			Name:           f.name,
			Shift:          f.shift,
			Pixels:         out.counts[i],
			Shots:          1,
			Repeats:        false,
			Evidence:       1,
			MissingRepeat:  true,
			Note:           "单次采集，按原流程处理",
			Captures:       1,
			Frames:         1,
			RepeatCount:    0,
			HasRepeats:     false,
			NoRepeat:       true,
			RepeatEvidence: 1,
			TotalPixels:    total,
		}
	}
	return result{
		X:                    box.Min.X,
		Y:                    box.Min.Y,
		Width:                box.Dx(),
		Height:               box.Dy(),
		Fused:                photo,
		Sources:              sources,
		Confidence:           confidence,
		Planes:               stats,
		MultiShot:            false,
		RepeatGroups:         0,
		MissingRepeats:       missingRepeatNames(stats),
		MissingRepeatHeights: missingRepeatNames(stats),
	}, nil
}

// missingRepeatNames 列出只有单张原片、缺少复拍依据的焦层高度名。
func missingRepeatNames(stats []PlaneStats) []string {
	var names []string
	for _, p := range stats {
		if p.Shots < 2 || p.MissingRepeat {
			names = append(names, p.Name)
		}
	}
	return names
}
