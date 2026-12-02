package workbench

import (
	"image"
	"math"
	"testing"
)

// TestGapVerticalLineGeometry 验证竖直亮刻线：沿轴 s 向下、横向 t 向右，
// 采样框必须垂直于刻线，且格号仍从起点标记量起。
func TestGapVerticalLineGeometry(t *testing.T) {
	// 手工构造一条竖直场景：宽 120、高 220，标记在 x=60，y=24 与 y=196。
	const (
		w, h     = 120, 220
		axisX    = 60
		markerAY = 24
		markerBY = 196
		cell     = 10.0
	)
	baseImg := renderVertical(w, h, axisX, markerAY, markerBY, [][2]float64{{cell, 3 * cell}})
	rescanImg := renderVertical(w, h, axisX, markerAY, markerBY, [][2]float64{{3 * cell, 5 * cell}})
	tpl := cropVertical(baseImg, axisX, markerAY)
	png0 := mustPNG(t, baseImg)
	png1 := mustPNG(t, rescanImg)
	tplPNG := mustPNG(t, tpl)
	winA := gapWindow{X: axisX - 30, Y: markerAY - 22, Width: 60, Height: 44}
	winB := gapWindow{X: axisX - 30, Y: markerBY - 22, Width: 60, Height: 44}
	req := gapRequest{
		LineID: "groove-V-vertical", Spacing: markerBY - markerAY, MinGap: cell,
		MinContrast: 0.25, Tolerance: 0.08, MatchScore: 0.7,
		Markers: [2]gapMarkerIn{
			{Identity: "top", PNG: tplPNG}, {Identity: "bottom", PNG: tplPNG},
		},
		Line:      gapStrip{From: 8, To: markerBY - markerAY - 8, Offset: -0.5, Width: 1},
		Bottom:    gapStrip{From: 8, To: markerBY - markerAY - 8, Offset: 6.5, Width: 1},
		Reference: gapStrip{From: 8, To: markerBY - markerAY - 8, Offset: 10.5, Width: 1},
		Baseline: gapSessionIn{Name: "before", Scale: 1,
			Frames: []inspectFrame{{Name: "b.png", PNG: png0}}, Windows: [2]gapWindow{winA, winB}},
		Rescan: gapSessionIn{Name: "after", Scale: 1,
			Frames: []inspectFrame{{Name: "a.png", PNG: png1}}, Windows: [2]gapWindow{winA, winB}},
	}
	report, err := inspectGaps(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" {
		t.Fatalf("vertical line: %s %s", report.Status, report.Reason)
	}
	if len(report.NewGaps) != 1 || report.NewGaps[0].FromCell != 4 || report.NewGaps[0].ToCell != 5 {
		t.Fatalf("vertical new gaps = %+v", report.NewGaps)
	}
	if len(report.RecoveredGaps) != 1 || report.RecoveredGaps[0].FromCell != 2 || report.RecoveredGaps[0].ToCell != 3 {
		t.Fatalf("vertical recovered = %+v", report.RecoveredGaps)
	}
	// 证据框必须沿竖刻线方向（高而窄），说明 s/t 坐标随刻线方向正确旋转。
	box := report.Baseline.Cells[0].Evidence.LineBox
	if box.Width >= box.Height {
		t.Fatalf("vertical line strip should be taller than wide, got %+v", box)
	}
}

type imageNRGBAImage = image.NRGBA

func mustPNG(t *testing.T, img *image.NRGBA) []byte {
	t.Helper()
	b, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func renderVertical(w, h, axisX, ay, by int, gaps [][2]float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			level := gapBottomLevel + 0.02*math.Sin(float64(y)*0.6)
			img.SetNRGBA(x, y, grayLevel(level))
		}
	}
	// 参考细纹在刻线的 +t 方向（竖直线 u 向下时 +t 朝左）11 像素。
	for y := 0; y < h; y++ {
		img.SetNRGBA(axisX-11, y, grayLevel(gapRefLevel))
	}
	// 竖直主刻线。
	for y := ay; y <= by; y++ {
		s := float64(y - ay)
		skip := false
		for _, g := range gaps {
			if s >= g[0] && s < g[1] {
				skip = true
			}
		}
		if !skip {
			img.SetNRGBA(axisX, y, grayLevel(gapLineLevel))
		}
	}
	for _, p := range []image.Point{{axisX, ay}, {axisX, by}} {
		for dy := -5; dy <= 4; dy++ {
			for dx := -5; dx <= 4; dx++ {
				img.SetNRGBA(p.X+dx, p.Y+dy, grayLevel(gapMarkerLevel))
			}
		}
	}
	return img
}

func cropVertical(src *image.NRGBA, x, y int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for dy := 0; dy < 10; dy++ {
		for dx := 0; dx < 10; dx++ {
			out.SetNRGBA(dx, dy, src.NRGBAAt(x-5+dx, y-5+dy))
		}
	}
	return out
}
