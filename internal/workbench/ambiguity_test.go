package workbench

import (
	"image"
	"image/color"
	"testing"
)

// 构造两层：亮层卡面同时支持两条等内点仿射线，二者对留出中灰折算相差超过两码，应判不合格。
func TestAmbiguousCalibrationDisqualified(t *testing.T) {
	const w, h = 90, 90
	ref := image.NewNRGBA(image.Rect(0, 0, w, h))
	bright := image.NewNRGBA(image.Rect(0, 0, w, h))
	for k := range ref.Pix {
		if k%4 == 3 {
			ref.Pix[k] = 255
		}
	}
	for k := range bright.Pix {
		bright.Pix[k] = 255
		if k%4 == 3 {
			bright.Pix[k] = 255
		}
	}
	// 线 A：x = r + 30（参考 20/40/60 → 观测 50/70/90）
	// 线 B：x = 1.5r - 30（参考 160/180/200 → 观测 210/240/270→255 避免，改用小增益）
	type card struct {
		ref, bright uint8
		holdout     bool
	}
	cards := []card{
		{20, 50, false},
		{40, 70, false},
		{60, 90, false}, // 线 A
		{160, 130, false},
		{180, 150, false},
		{200, 170, false}, // 线 B：x = r - 30
		{110, 0, true},    // 留出中灰，观测单独给
	}
	// 留出点观测：两条线在 r=110 处分别预测 140 与 80，取中间 110，两预测对其折算分叉。
	holdoutObs := uint8(110)
	cardW, cardH := 8, 8
	stepRects := make([]image.Rectangle, len(cards))
	for s, c := range cards {
		rect := image.Rect(2+s*11, 2, 2+s*11+cardW, 2+cardH)
		stepRects[s] = rect
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				ref.SetNRGBA(x, y, color.NRGBA{c.ref, c.ref, c.ref, 255})
				obs := c.bright
				if c.holdout {
					obs = holdoutObs
				}
				bright.SetNRGBA(x, y, color.NRGBA{obs, obs, obs, 255})
			}
		}
	}
	refBytes, _ := pngBytes(ref)
	brightBytes, _ := pngBytes(bright)
	req := calibRequest{
		Planes: []calibPlane{
			{Name: "ref.png", PNG: refBytes},
			{Name: "bright.png", PNG: brightBytes},
		},
		Radius: 2,
	}
	for s := range cards {
		r0 := stepRects[s]
		req.Cards = append(req.Cards, calibStep{
			Name: cardName(s), Holdout: cards[s].holdout,
			Boxes: []calibBox{
				{Plane: "ref.png", X: r0.Min.X, Y: r0.Min.Y, Width: r0.Dx(), Height: r0.Dy()},
				{Plane: "bright.png", X: r0.Min.X, Y: r0.Min.Y, Width: r0.Dx(), Height: r0.Dy()},
			},
		})
	}
	stack := mustLoadStack(t, req)
	layers, _ := calibrateStack(req, stack)
	if layers[1].qualified {
		t.Fatalf("ambiguous calibration must be disqualified, reason=%q", layers[1].reason)
	}
}

func mustLoadStack(t *testing.T, r calibRequest) []frame {
	t.Helper()
	planes := make([]Plane, len(r.Planes))
	for i, p := range r.Planes {
		planes[i] = Plane{Name: p.Name, PNG: p.PNG}
	}
	stack, err := load(planes)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}
