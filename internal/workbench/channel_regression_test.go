package workbench

import (
	"image"
	"image/color"
	"testing"
)

// 回归：留出核验必须覆盖全部三通道。只让绿通道的留出折算超两码时，该层必须不合格。
func TestHoldoutCheckCoversAllChannels(t *testing.T) {
	req, _ := buildCalibScene(t)
	// 留出框不参与拟合。把亮层留出框改为：红、蓝保持原中灰，仅绿通道偏差到 200（远超两码）。
	hold := req.Cards[2].Boxes[1]
	stack := mustLoadStack(t, req)
	bright := stack[1].rgb
	rect := image.Rect(hold.X, hold.Y, hold.X+hold.Width, hold.Y+hold.Height)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			idx := 4 * (y*bright.Rect.Dx() + x)
			bright.Pix[idx+1] = 200 // 仅绿通道偏离，红、蓝不动
		}
	}
	req.Planes[1].PNG = encodePNGMust(bright)
	layers, _ := calibrateStack(req, stack)
	if layers[1].qualified {
		t.Fatalf("green-channel holdout failure must disqualify the layer, reason=%q", layers[1].reason)
	}
}

// 确保非中性色（各通道增益不同）也能逐通道独立标定。
func TestPerChannelIndependentGains(t *testing.T) {
	const w, h = 80, 80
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
	// 三通道使用不同正向参数：R x=r+10，G x=1.2r，B x=0.9r+5。
	refs := []uint8{30, 60, 90, 120, 150}
	cardW := 8
	rects := make([]image.Rectangle, len(refs))
	for s, r := range refs {
		rect := image.Rect(2+s*11, 2, 2+s*11+cardW, 10)
		rects[s] = rect
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				ref.SetNRGBA(x, y, color.NRGBA{r, r, r, 255})
				conv := func(v float64) uint8 {
					z := v
					if z < 0 {
						z = 0
					} else if z > 255 {
						z = 255
					}
					return uint8(z + 0.5)
				}
				bright.SetNRGBA(x, y, color.NRGBA{
					conv(float64(r) + 10),
					conv(1.2 * float64(r)),
					conv(0.9*float64(r) + 5),
					255,
				})
			}
		}
	}
	req := calibRequest{
		Planes: []calibPlane{
			{Name: "ref.png", PNG: encodePNGMust(ref)},
			{Name: "bright.png", PNG: encodePNGMust(bright)},
		},
		Radius: 2,
	}
	for s := range refs {
		r0 := rects[s]
		req.Cards = append(req.Cards, calibStep{
			Name:    cardName(s),
			Holdout: s == 2,
			Boxes: []calibBox{
				{Plane: "ref.png", X: r0.Min.X, Y: r0.Min.Y, Width: r0.Dx(), Height: r0.Dy()},
				{Plane: "bright.png", X: r0.Min.X, Y: r0.Min.Y, Width: r0.Dx(), Height: r0.Dy()},
			},
		})
	}
	layers, _ := calibrateStack(req, mustLoadStack(t, req))
	if !layers[1].qualified {
		t.Fatalf("per-channel calibration should qualify, reason=%q", layers[1].reason)
	}
	want := []affineLine{{1, -10}, {1 / 1.2, 0}, {1 / 0.9, -5 / 0.9}}
	for c, line := range want {
		got := layers[1].lines[c]
		if abs(got.gain-line.gain) > 0.02 || abs(got.bias-line.bias) > 1.0 {
			t.Fatalf("channel %d expected g=%.4f b=%.3f, got g=%.4f b=%.3f", c, line.gain, line.bias, got.gain, got.bias)
		}
	}
}
