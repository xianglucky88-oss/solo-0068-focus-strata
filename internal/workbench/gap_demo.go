package workbench

import (
	"image"
)

// gapDemo 构造与题目示例同构的合成案例：
// 原扫缺口 2–4 格，复扫缺口 4–6 格；格距即最短可报告缺口。
// 因此第 2–3 格恢复、第 5–6 格新增、第 4 格持续缺口。
func gapDemo() gapRequest {
	const (
		w, h        = 220, 120
		scale       = 1.0
		markerW     = 10
		markerH     = 10
		cell        = 10.0
		axisY       = 52.0
		markerAX    = 24
		markerBX    = 196
		spacing     = float64(markerBX - markerAX) // 172
		minContrast = 0.25
	)
	sceneBase := func() gapScene {
		return gapScene{
			width: w, height: h, scale: scale, axisY: axisY, refOffset: 11,
			markerA: image.Pt(markerAX, int(axisY)), markerB: image.Pt(markerBX, int(axisY)),
			markerW: markerW, markerH: markerH,
		}
	}
	markerImg := image.NewNRGBA(image.Rect(0, 0, markerW, markerH))
	tpl := sceneBase().render()
	for y := 0; y < markerH; y++ {
		for x := 0; x < markerW; x++ {
			markerImg.SetNRGBA(x, y, tpl.NRGBAAt(markerAX-markerW/2+x, int(axisY)-markerH/2+y))
		}
	}
	mkPNG := func(img *image.NRGBA) []byte {
		b, err := pngBytes(img)
		if err != nil {
			panic(err)
		}
		return b
	}
	winA := gapWindow{X: 4, Y: int(axisY) - 22, Width: 64, Height: 44}
	winB := gapWindow{X: markerBX - 30, Y: int(axisY) - 22, Width: 50, Height: 44}

	frame := func(name string, sc gapScene) inspectFrame {
		return inspectFrame{Name: name, PNG: mkPNG(sc.render())}
	}
	base1 := sceneBase()
	base1.gaps = [][2]float64{{cell, 4 * cell}} // 第 2–4 格
	base2 := sceneBase()
	base2.gaps = base1.gaps
	base2.seed = 7
	base3 := sceneBase()
	base3.gaps = base1.gaps
	base3.dim = 0.55 // 整体变暗：相对对比度保持，结论不变

	res1 := sceneBase()
	res1.gaps = [][2]float64{{3 * cell, 6 * cell}} // 第 4–6 格
	res2 := sceneBase()
	res2.gaps = res1.gaps
	res2.hotspot = true // 孤立亮点不得切开缺口
	res2.seed = 11
	res3 := sceneBase()
	res3.gaps = res1.gaps
	res3.seed = 13

	req := gapRequest{
		LineID:      "groove-H-017",
		Spacing:     spacing,
		MinGap:      cell,
		MinContrast: minContrast,
		Tolerance:   0.08,
		MatchScore:  0.7,
		Markers: [2]gapMarkerIn{
			{Identity: "A", PNG: mkPNG(markerImg)},
			{Identity: "B", PNG: mkPNG(markerImg)},
		},
		Line:      gapStrip{From: 8, To: spacing - 8, Offset: -0.5, Width: 1},
		Bottom:    gapStrip{From: 8, To: spacing - 8, Offset: 6.5, Width: 1},
		Reference: gapStrip{From: 8, To: spacing - 8, Offset: 10.5, Width: 1},
		Baseline: gapSessionIn{
			Name:  "before-polish",
			Scale: scale,
			Frames: []inspectFrame{
				frame("before-01.png", base1),
				frame("before-02.png", base2),
				frame("before-03-dim.png", base3),
			},
			Windows: [2]gapWindow{winA, winB},
		},
		Rescan: gapSessionIn{
			Name:  "after-polish",
			Scale: scale,
			Frames: []inspectFrame{
				frame("after-01.png", res1),
				frame("after-02-hot.png", res2),
				frame("after-03.png", res3),
			},
			Windows: [2]gapWindow{winA, winB},
		},
	}
	return req
}
