package workbench

import (
	"fmt"
	"image"
)

const (
	peakTolerance = 0.10 // 微米：实测峰位与独立峰位允许误差
	gapLimit      = 1.1  // 微米：相邻有效观测最大可跨间隔
)

func measure(r request, stack []frame) (*report, error) {
	m := r.Measurement
	if err := validateMeasurement(m, stack); err != nil {
		return nil, err
	}
	forms, err := registerByMarks(stack, m.Marks, m.ReferenceID)
	if err != nil {
		return nil, err
	}
	curve, _, err := buildCurves(m.Calibration)
	if err != nil {
		return nil, err
	}
	// 标本视野：所有片变换后可见区域的交集。
	bounds := specimenBounds(stack, forms)
	if bounds.Empty() {
		return nil, fmt.Errorf("配准后没有共同视野")
	}
	winByName := map[string]windowSpec{}
	for _, w := range m.Windows {
		winByName[w.ID] = w
	}
	// 逐窗在每片上读数。
	cells := map[string]cellInfo{}
	winResults := make([]windowResult, 0, len(m.Windows))
	for _, win := range m.Windows {
		obs := make([]obsPoint, 0, len(stack))
		traces := []sampleTrace{}
		for i, f := range stack {
			lt, dt, contrast, ok := frameContrast(f.rgb, forms[i], win)
			lt.PlaneID, dt.PlaneID = f.identity(), f.identity()
			traces = append(traces, lt, dt)
			o := obsPoint{planeID: f.identity(), z: f.z, contrast: contrast, side: sideOf(f.z, win.PeakZ)}
			if !ok {
				o.valid, o.reason = false, "取样块越界"
			} else {
				o.valid = true
			}
			obs = append(obs, o)
		}
		res, focus := evaluateWindow(win, obs, curve, peakTolerance, gapLimit)
		res.Sources = traces
		winResults = append(winResults, res)
		// 覆盖窗实体范围（含所有条纹对）。
		rect := windowCoverRect(win)
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				ci := cellInfo{status: res.Status, winID: win.ID}
				if focus != nil {
					v := *focus
					ci.height = &v
				}
				cells[cellKey(x, y)] = ci
			}
		}
	}
	// 沿测线采样。
	profile := lineProfile(*m, cells, bounds)
	ivs := buildIntervals(profile, *m, winByName)
	// 长度统计：已知超阈长度仅计入边界校验通过的区间；未知段单列。
	knownLen, unknownLen := 0.0, 0.0
	for _, iv := range ivs {
		if iv.BoundaryOK {
			knownLen += iv.Length
		}
	}
	totalLen := physicalLength(m.Line.To.X-m.Line.From.X, m.Line.To.Y-m.Line.From.Y, m.StepX, m.StepY)
	// 未知段长度：剖面中状态非 known 的部分。
	for i := 1; i < len(profile); i++ {
		if profile[i].Status != "known" || profile[i-1].Status != "known" {
			unknownLen += physicalLength(profile[i].X-profile[i-1].X, profile[i].Y-profile[i-1].Y, m.StepX, m.StepY)
		}
	}
	heightImg := renderHeightMap(bounds, *m, cells, profile, ivs)
	png, err := pngBytes(heightImg)
	if err != nil {
		return nil, err
	}
	transforms := make([]transformInfo, len(stack))
	for i, f := range stack {
		transforms[i] = transformInfo{
			PlaneID: f.identity(), Flipped: f.flipX,
			CropX: f.crop.X, CropY: f.crop.Y, ShiftX: f.shift.X, ShiftY: f.shift.Y,
			Width: f.rgb.Rect.Dx(), Height: f.rgb.Rect.Dy(),
		}
	}
	return &report{
		Unit: m.Unit, HeightMap: png, MapWidth: bounds.Dx(), MapHeight: bounds.Dy(),
		ThresholdZ: m.ThresholdZ, OverIntervals: ivs, KnownLength: knownLen,
		UnknownLength: unknownLen, TotalLength: totalLen, Windows: winResults,
		Profile: profile, Transforms: transforms,
	}, nil
}

func windowCoverRect(win windowSpec) image.Rectangle {
	if win.Cover != nil {
		c := win.Cover
		return image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H)
	}
	pairs := win.Pairs
	if len(pairs) == 0 {
		pairs = []stripePair{{Light: win.Light, Dark: win.Dark}}
	}
	var rect image.Rectangle
	for i, pr := range pairs {
		r := image.Rect(pr.Light.X, pr.Light.Y, pr.Light.X+pr.Light.W, pr.Light.Y+pr.Light.H).Union(
			image.Rect(pr.Dark.X, pr.Dark.Y, pr.Dark.X+pr.Dark.W, pr.Dark.Y+pr.Dark.H))
		if i == 0 {
			rect = r
		} else {
			rect = rect.Union(r)
		}
	}
	return rect
}

func sideOf(z, peak float64) string {
	switch {
	case z < peak:
		return "near"
	case z > peak:
		return "far"
	default:
		return "peak"
	}
}

func specimenBounds(stack []frame, forms []xform) image.Rectangle {
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	var joint image.Rectangle
	for i, t := range forms {
		// 片内四角反演到标本坐标。
		corners := [4]image.Point{
			inverse(t, image.Pt(0, 0), w, h),
			inverse(t, image.Pt(w-1, 0), w, h),
			inverse(t, image.Pt(0, h-1), w, h),
			inverse(t, image.Pt(w-1, h-1), w, h),
		}
		r := image.Rectangle{Min: corners[0], Max: corners[0]}
		for _, c := range corners[1:] {
			r = r.Union(image.Rect(c.X, c.Y, c.X+1, c.Y+1))
		}
		if i == 0 {
			joint = r
		} else {
			joint = joint.Intersect(r)
		}
	}
	return joint
}

func inverse(t xform, p image.Point, w, h int) image.Point {
	return image.Point{
		X: t.crop.X + t.flip*(p.X-t.shift.X),
		Y: t.crop.Y + (p.Y - t.shift.Y),
	}
}

func validateMeasurement(m *measurement, stack []frame) error {
	if m == nil {
		return fmt.Errorf("缺少测量配置")
	}
	if m.Unit == "" || m.Calibration.Unit == "" {
		return fmt.Errorf("必须给出实物单位")
	}
	if m.StepX <= 0 || m.StepY <= 0 {
		return fmt.Errorf("横纵像素步距必须为正")
	}
	if len(m.Windows) == 0 {
		return fmt.Errorf("至少需要一个条纹窗")
	}
	hasZ, noZ := 0, 0
	for _, f := range stack {
		if f.hasZ {
			hasZ++
		} else {
			noZ++
		}
	}
	if hasZ == 0 {
		return fmt.Errorf("测量请求要求每片带实际 Z")
	}
	if noZ > 0 {
		return fmt.Errorf("测量请求中所有原片都必须带实际 Z")
	}
	seen := map[string]bool{}
	for _, f := range stack {
		id := f.identity()
		if seen[id] {
			return fmt.Errorf("原片身份重复：%s", id)
		}
		seen[id] = true
		if len(f.markPts) != 2 || (f.markPts[0] == image.Point{} && f.markPts[1] == image.Point{}) {
			return fmt.Errorf("%s 必须给出两个标记的片内坐标", f.name)
		}
	}
	winSeen := map[string]bool{}
	for _, w := range m.Windows {
		if w.ID == "" || winSeen[w.ID] {
			return fmt.Errorf("条纹窗 ID 不能为空或重复")
		}
		winSeen[w.ID] = true
		if w.Light.W <= 0 || w.Light.H <= 0 || w.Dark.W <= 0 || w.Dark.H <= 0 {
			return fmt.Errorf("明暗取样块尺寸必须为正")
		}
	}
	return nil
}
