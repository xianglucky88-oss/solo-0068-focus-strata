package workbench

import "image"

func run(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return result{}, err
	}
	if r.Fineline != nil {
		w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
		if err := checkRegions(r.Fineline.Regions, w, h); err != nil {
			return result{}, err
		}
	}
	register(stack, r.Shift)
	box := overlap(stack)
	var overlays []overlay
	var report *finelineRunReport
	if r.Fineline != nil {
		overlays, report = finelineOverlays(stack, box, *r.Fineline)
	}
	out := merge(stack, focusMaps(stack), box, r, overlays)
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

// 普通合成启用细线设置：逐区核验整段主层，已核验的区用恒定比例合成，未核验的区沿用普通合成。
func finelineOverlays(stack []frame, box image.Rectangle, in finelineInput) ([]overlay, *finelineRunReport) {
	report := &finelineRunReport{Setting: in.Setting}
	var overlays []overlay
	for i, g := range in.Regions {
		rect := regionRect(g)
		rr := runRegionReport{Index: i, X: rect.Min.X, Y: rect.Min.Y, Width: rect.Dx(), Height: rect.Dy()}
		ev := evalRegion(stack, box, g, in.Setting.Radius)
		if !ev.ok {
			rr.Status = "unverified"
			rr.Reason = ev.reason
			report.Regions = append(report.Regions, rr)
			continue
		}
		weights := lineWeights(ev.evidence, ev.main, in.Setting.Strength)
		if weights == nil {
			rr.Status = "unverified"
			rr.Reason = "证据不足"
			report.Regions = append(report.Regions, rr)
			continue
		}
		rr.Status = "verified"
		rr.Main = stack[ev.main].name
		rr.MainWeight = weights[ev.main]
		rr.Weights = weightReports(stack, weights)
		report.Regions = append(report.Regions, rr)
		overlays = append(overlays, overlay{rect, weights, ev.main})
	}
	return overlays, report
}
