package workbench

import (
	"image"
	"image/color"
	"math"
)

type finelineDemoBundle struct {
	Train trainRequest `json:"train"`
	Run   request      `json:"run"`
}

var finelineDemoPlanes = []string{"01-front.png", "02-middle.png", "03-back.png"}

// 演示场景：低频灰度背景加确定性细纹理（供整像素配准锁定），三条亮纹分别落在三个焦带。
func lineScene(seed int, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	s := float64(seed)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a, b := float64(x), float64(y)
			v := 112 + 16*math.Sin(a*.045+s)*math.Cos(b*.06+s*.7) + 9*math.Sin(a*.11-b*.13+s*1.3)
			noise := math.Sin(a*12.9898+b*78.233+s*31.7) * 43758.5453
			v += 5 * (noise - math.Floor(noise) - .5) * 2
			g := uint8(max(0, min(255, math.Round(v))))
			out.SetNRGBA(x, y, color.NRGBA{g, g, g, 255})
		}
	}
	bump := func(x0, y0, x1, y1 int) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				p := out.NRGBAAt(x, y)
				g := uint8(min(255, int(p.R)+94))
				out.SetNRGBA(x, y, color.NRGBA{g, g, g, 255})
			}
		}
	}
	bump(22, 43, 82, 45)    // 水平亮纹 A：中心段 30–70 @ y=44，焦带 0
	bump(96, 95, 164, 97)   // 水平亮纹 B：中心段 108–152 @ y=96，焦带 1
	bump(195, 88, 197, 146) // 垂直亮纹 C：中心段 96–136 @ x=196，焦带 2
	return out
}

func finelineDemo() finelineDemoBundle {
	base := baseParams{Shift: 6, Radius: 3, Mode: "soft", Sharpness: 4.5}
	candidates := lineCandidates{Radius: []int{2, 3}, Strength: []float64{3, 5}}
	geometry := []lineRegion{
		{Axis: "h", X: 30, Y: 44, Length: 40, Width: 3, Range: 6},
		{Axis: "h", X: 108, Y: 96, Length: 44, Width: 3, Range: 6},
		{Axis: "v", X: 196, Y: 96, Length: 40, Width: 3, Range: 6},
	}
	expects := []string{finelineDemoPlanes[0], finelineDemoPlanes[1], finelineDemoPlanes[2]}
	probes := []probePair{
		{Line: offset{50, 44}, Background: offset{50, 48}},
		{Line: offset{130, 96}, Background: offset{130, 92}},
		{Line: offset{196, 116}, Background: offset{192, 116}},
	}
	// 同名点：三处线芯加一处线旁背景，期望读数取自该区主层原片。
	witnessPoints := []offset{{50, 44}, {130, 96}, {196, 116}, {50, 48}}
	witnessRegion := []int{0, 1, 2, 0}

	mkPlanes := func(seed int) []Plane {
		scene := lineScene(seed, 240, 160)
		planes := make([]Plane, 0, 3)
		for i, s := range []offset{{0, 0}, {2, -1}, {-1, 2}} {
			b, err := pngBytes(expose(scene, i, s))
			if err != nil {
				panic(err)
			}
			planes = append(planes, Plane{finelineDemoPlanes[i], b})
		}
		return planes
	}

	mkSet := func(seed int, name string) lineSet {
		set := lineSet{Name: name, Planes: mkPlanes(seed)}
		for i, g := range geometry {
			g.Expect = expects[i]
			probe := probes[i]
			g.Probe = &probe
			set.Regions = append(set.Regions, g)
		}
		// 用首对候选参数实测：同名点容差与串纹上限取实测点差加余量。
		radius, strength := candidates.Radius[0], candidates.Strength[0]
		stack, err := loadGray(set.Planes)
		if err != nil {
			panic(err)
		}
		register(stack, base.Shift)
		box := overlap(stack)
		var overlays []overlay
		mains := make([]int, len(set.Regions))
		for i, g := range set.Regions {
			ev := evalRegion(stack, box, g, radius)
			if !ev.ok {
				panic("演示细线区未通过核验")
			}
			mains[i] = ev.main
			overlays = append(overlays, overlay{regionRect(g), lineWeights(ev.evidence, ev.main, strength), ev.main})
		}
		out := merge(stack, focusMaps(stack), box, base.request(), overlays)
		for k, p := range witnessPoints {
			main := stack[mains[witnessRegion[k]]]
			expect := grayAt(main, p.X+main.shift.X, p.Y+main.shift.Y)
			actual := int(out.photo.NRGBAAt(p.X-box.Min.X, p.Y-box.Min.Y).R)
			set.Witnesses = append(set.Witnesses, witness{p.X, p.Y, expect, abs(actual-expect) + 2})
		}
		for i, g := range set.Regions {
			main := stack[mains[i]]
			worst := 0
			for _, p := range []offset{g.Probe.Line, g.Probe.Background} {
				expect := grayAt(main, p.X+main.shift.X, p.Y+main.shift.Y)
				actual := int(out.photo.NRGBAAt(p.X-box.Min.X, p.Y-box.Min.Y).R)
				worst = max(worst, abs(actual-expect))
			}
			g.Probe.Crosstalk = worst + 2
			set.Regions[i] = g
		}
		return set
	}

	runRequest := request{
		Planes:    mkPlanes(4),
		Shift:     base.Shift,
		Radius:    base.Radius,
		Mode:      base.Mode,
		Sharpness: base.Sharpness,
		Fineline: &finelineInput{
			Setting: lineSetting{Radius: candidates.Radius[0], Strength: candidates.Strength[0]},
			Regions: geometry,
		},
	}
	return finelineDemoBundle{
		Train: trainRequest{
			baseParams: base,
			Candidates: candidates,
			Train:      []lineSet{mkSet(1, "train-1"), mkSet(2, "train-2")},
			Holdout:    []lineSet{mkSet(3, "holdout-1")},
		},
		Run: runRequest,
	}
}
