package workbench

import "image"

// demoMarks 是两个身份固定、横坐标不同的台阶同侧标记（标本坐标）。
var demoMarks = [2]image.Point{{X: 26, Y: 30}, {X: 226, Y: 96}}

func demo() request {
	w, h := 256, 160
	// 高度场（微米）：一个斜置高台阶 + 一处双峰地形。
	height := func(x, y int) float64 {
		base := 0.2
		edgeLeft := 70 + int(0.35*float64(y))
		edgeRight := 190 + int(0.35*float64(y))
		plateau := 0.0
		if x >= edgeLeft && x <= edgeRight {
			plateau = 1.5
		}
		// 双峰：两块相邻平坦台地，高度分别落在观测档两端 -0.30 与 1.80 附近，
		// 取样窗同时覆盖两者，在 Z 序列两端各形成一个对比峰（竞争峰）。
		twin := 0.0
		switch {
		case x >= 20 && x <= 42:
			twin = -0.5 // 台地高度 ≈ -0.30
		case x >= 48 && x <= 70:
			twin = 1.6 // 台地高度 ≈ 1.80
		}
		return base + plateau + twin
	}
	scene := newStripeScene(w, h, height)
	zs := []float64{-0.3, 0.05, 0.4, 0.75, 1.1, 1.45, 1.8}
	type layout struct {
		name string
		id   string
		flip bool
		crop image.Rectangle
	}
	layouts := []layout{
		{"01-front.png", "plane-A", false, image.Rect(0, 0, w, h)},
		{"02-mid.png", "plane-B", true, image.Rect(4, 2, w-4, h-2)},
		{"03-mid.png", "plane-C", false, image.Rect(6, 0, w-6, h)},
		{"04-mid.png", "plane-D", true, image.Rect(2, 4, w-2, h-4)},
		{"05-back.png", "plane-E", false, image.Rect(0, 3, w, h-3)},
		{"06-back.png", "plane-F", true, image.Rect(5, 1, w-5, h-1)},
		{"07-back.png", "plane-G", false, image.Rect(3, 2, w-3, h-2)},
	}
	planes := make([]Plane, 0, len(zs))
	for i, z := range zs {
		L := layouts[i]
		img, obs := scene.renderPlane(z, L.flip, L.crop, demoMarks)
		b, err := pngBytes(img)
		if err != nil {
			panic(err)
		}
		zz := z
		planes = append(planes, Plane{
			Name: L.name, ID: L.id, Z: &zz,
			Marks: [2]markObs{
				{ID: "mark-1", X: obs[0].X, Y: obs[0].Y},
				{ID: "mark-2", X: obs[1].X, Y: obs[1].Y},
			},
			PNG: b,
		})
	}
	// 用参考条纹区经验标定：离峰 0..0.8 μm，峰两侧取对称偏移、半码内相符。
	calLight, calDark := alignedBlocks(15, 40, 1, 4)
	offsets := []float64{0, 0.2, 0.4, 0.6, 0.8}
	sides := [2][]calibPoint{}
	for side := 0; side < 2; side++ {
		pts := make([]calibPoint, len(offsets))
		sign := 1.0
		if side == 1 {
			sign = -1
		}
		for i, off := range offsets {
			pts[i] = calibPoint{Offset: sign * off, Contrast: round1(scene.patchContrast(off, calLight, calDark))}
		}
		sides[side] = pts
	}
	// 明暗取样块（标本坐标，对齐条纹相位），覆盖斜台阶与双峰区。
	light1, dark1 := alignedBlocks(96, 64, 1, 4)
	light2, dark2 := alignedBlocks(156, 96, 1, 4)
	// 双峰窗：两条窄条纹对分别落在 0.40 与 1.10 两块台地，
	// 帧对比取最合焦者，故两个高度在 Z 序列上各形成一个对比峰（竞争峰）。
	lp1, dp1 := alignedBlocks(33, 64, 1, 4)
	lp2, dp2 := alignedBlocks(51, 64, 1, 4)
	// 缺证窗：峰位 3.4 远在观测档之外，无法覆盖峰两侧。
	lightLack, darkLack := alignedBlocks(132, 130, 1, 4)
	windows := []windowSpec{
		{
			ID: "win-known", PeakZ: 1.7, Light: light1, Dark: dark1,
			// 覆盖整个斜台阶台面，使高度图与超阈区间沿测线连续。
			Cover: &sampleBlock{X: 72, Y: 30, W: 140, H: 100},
			// 独立实测边界取测线 y=64 处的台阶边缘，与 Cover 起止对齐到一个像素步距内。
			IndepBoundary: &boundarySpec{
				From: linePoint{X: 72, Y: 64},
				To:   linePoint{X: 212, Y: 64},
			},
		},
		{ID: "win-known-2", PeakZ: 1.7, Light: light2, Dark: dark2},
		{
			ID: "win-multipeak", PeakZ: 0.75,
			Light: lp1, Dark: dp1,
			Pairs: []stripePair{{Light: lp1, Dark: dp1}, {Light: lp2, Dark: dp2}},
		},
		{ID: "win-lack", PeakZ: 3.4, Light: lightLack, Dark: darkLack},
	}
	line := lineSpec{
		From: linePoint{X: 30, Y: 64},
		To:   linePoint{X: 240, Y: 64},
	}
	m := &measurement{
		Unit: "µm", ReferenceID: "plane-A",
		Marks: [2]markSpec{
			{ID: "mark-1", X: demoMarks[0].X, Y: demoMarks[0].Y},
			{ID: "mark-2", X: demoMarks[1].X, Y: demoMarks[1].Y},
		},
		Calibration: calibration{Unit: "µm", Samples: sides},
		Windows:     windows, Line: line, ThresholdZ: 1.0,
		StepX: 0.05, StepY: 0.05,
	}
	return request{planes, 4, 3, "soft", 4.5, m}
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
