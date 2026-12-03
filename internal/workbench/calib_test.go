package workbench

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// 题面例子：亮层红码 = 2*参考码 + 5；反演后参考红码 125 的观测 255 应折算为 60。
func TestSpecExampleInversion(t *testing.T) {
	// 反演 r = 0.5x - 2.5
	line := affineLine{gain: 0.5, bias: -2.5}
	got := line.predict(125)
	if math.Abs(got-60) > 2 {
		t.Fatalf("holdout 125 should map to 60 within 2 codes, got %.2f", got)
	}
	// 观测码 255 对应参考 125（题设等式 2*125+5=255）。
	if math.Abs(line.predict(255)-125) > 1e-9 {
		t.Fatalf("255 should invert to 125, got %.2f", line.predict(255))
	}
}

// 三个支持阶即可在两码误差内恢复仿射参数。
func TestFitChannelRecoversAffine(t *testing.T) {
	// 正向 x = 1.6r + 7（增益为正），反演 r = 0.625x - 4.375。
	refs := []float64{40, 90, 150}
	points := make([]fitPoint, len(refs))
	for i, r := range refs {
		x := 1.6*r + 7
		points[i] = fitPoint{step: i, x: x, y: r}
	}
	cands := fitChannel(points)
	if len(cands) == 0 {
		t.Fatal("expected at least one candidate")
	}
	best := cands[0]
	if len(best.inliers) != 3 {
		t.Fatalf("expected 3 inliers, got %d", len(best.inliers))
	}
	if math.Abs(best.line.gain-0.625) > 1e-6 || math.Abs(best.line.bias+4.375) > 1e-6 {
		t.Fatalf("recovered line wrong: gain %.5f bias %.5f", best.line.gain, best.line.bias)
	}
}

// 整阶错标：一个偏离的卡阶必须被排除，其余四个仍互相支持。
func TestFitChannelRejectsMislabeledStep(t *testing.T) {
	refs := []float64{30, 70, 110, 150, 190}
	points := make([]fitPoint, len(refs))
	for i, r := range refs {
		x := 1.2*r + 4
		if i == 4 {
			x = 1.2*70 + 4 // 错标：实际内容是 70 阶
		}
		points[i] = fitPoint{step: i, x: x, y: r}
	}
	cands := fitChannel(points)
	if len(cands) == 0 {
		t.Fatal("expected candidates")
	}
	best := cands[0]
	if len(best.inliers) != 4 {
		t.Fatalf("mislabeled step must be excluded, inliers=%d", len(best.inliers))
	}
	for _, idx := range best.inliers {
		if idx == 4 {
			t.Fatal("mislabeled step 4 must not be an inlier")
		}
	}
}

// 框内局部反光：中位数保持稳健，反光点不影响标定。
func TestBoxStatsIgnoresGlints(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{90, 90, 90, 255})
		}
	}
	for i := 0; i < 12; i++ { // 不到一半的反光像素
		img.SetNRGBA(i%8, i/8, color.NRGBA{255, 255, 255, 255})
	}
	stat := boxStats(img, img.Rect)
	for c := 0; c < 3; c++ {
		if stat[c].median != 90 || stat[c].clipped {
			t.Fatalf("channel %d median corrupted by glints: %+v", c, stat[c])
		}
	}
}

// 不足三个未触顶支持阶时拟合必须失败。
func TestFitChannelRequiresThreeSupports(t *testing.T) {
	points := []fitPoint{
		{step: 0, x: 10, y: 8, clipped: true},
		{step: 1, x: 40, y: 30},
		{step: 2, x: 80, y: 60},
	}
	if cands := fitChannel(points); len(cands) != 0 {
		t.Fatalf("two unclipped points cannot calibrate, got %d candidates", len(cands))
	}
}

// 非正增益被拒绝。
func TestLeastSquaresRejectsNonPositiveGain(t *testing.T) {
	if _, ok := leastSquares([]fitPoint{{x: 1, y: 10}, {x: 2, y: 10}, {x: 3, y: 10}}); ok {
		t.Fatal("zero gain must be rejected")
	}
	if _, ok := leastSquares([]fitPoint{{x: 1, y: 30}, {x: 2, y: 20}, {x: 3, y: 10}}); ok {
		t.Fatal("negative gain must be rejected")
	}
}

// 合成两层完整流水线：标定、选焦、出图与逐通道来源可查询。
func buildCalibScene(t *testing.T) (calibRequest, image.Rectangle) {
	t.Helper()
	const w, h = 96, 96
	ref := image.NewNRGBA(image.Rect(0, 0, w, h))
	// 有纹理的背景
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(60 + 40*math.Sin(float64(x)*0.9)*math.Cos(float64(y)*0.7))
			ref.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	levels := []uint8{25, 60, 95, 130, 165}
	const holdout = 2
	cardW, cardH := 10, 10
	type cardInfo struct{ rect image.Rectangle }
	cards := make([]cardInfo, len(levels))
	for s, level := range levels {
		rect := image.Rect(4+s*14, 4, 4+s*14+cardW, 4+cardH)
		cards[s] = cardInfo{rect}
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				ref.SetNRGBA(x, y, color.NRGBA{level, level, level, 255})
			}
		}
	}
	// 可跨层补读的平坦红块，参考红码 120，亮层红通道触顶。
	flat := image.Rect(70, 70, 90, 90)
	for y := flat.Min.Y; y < flat.Max.Y; y++ {
		for x := flat.Min.X; x < flat.Max.X; x++ {
			ref.SetNRGBA(x, y, color.NRGBA{120, 120, 120, 255})
		}
	}

	shift := offset{X: 2, Y: 1}
	bright := image.NewNRGBA(ref.Rect)
	for k := range bright.Pix {
		bright.Pix[k] = 0
		if k%4 == 3 {
			bright.Pix[k] = 255
		}
	}
	// 正向曝光：x = 1.1r + 6（三通道一致），红色平坦块强制触顶。
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ux, uy := x-shift.X, y-shift.Y
			if ux < 0 || ux >= w || uy < 0 || uy >= h {
				continue
			}
			p := ref.NRGBAAt(ux, uy)
			conv := func(v uint8) uint8 {
				z := 1.1*float64(v) + 6
				if z > 255 {
					z = 255
				}
				return uint8(z + 0.5)
			}
			bright.SetNRGBA(x, y, color.NRGBA{conv(p.R), conv(p.G), conv(p.B), 255})
		}
	}
	for y := flat.Min.Y + shift.Y; y < flat.Max.Y+shift.Y; y++ {
		for x := flat.Min.X + shift.X; x < flat.Max.X+shift.X; x++ {
			if x >= 0 && x < w && y >= 0 && y < h {
				bright.Pix[4*(y*w+x)] = 255
			}
		}
	}
	refBytes, err := pngBytes(ref)
	if err != nil {
		t.Fatal(err)
	}
	brightBytes, err := pngBytes(bright)
	if err != nil {
		t.Fatal(err)
	}
	req := calibRequest{
		Planes: []calibPlane{
			{Name: "ref.png", PNG: refBytes},
			{Name: "bright.png", PNG: brightBytes, Shift: shift},
		},
		Radius: 2,
		Flats:  []calibRect{{flat.Min.X, flat.Min.Y, flat.Dx(), flat.Dy()}},
	}
	for s := range levels {
		step := calibStep{Name: cardName(s), Holdout: s == holdout}
		r0 := cards[s].rect
		step.Boxes = []calibBox{
			{Plane: "ref.png", X: r0.Min.X, Y: r0.Min.Y, Width: r0.Dx(), Height: r0.Dy()},
			{Plane: "bright.png", X: r0.Min.X + shift.X, Y: r0.Min.Y + shift.Y, Width: r0.Dx(), Height: r0.Dy()},
		}
		req.Cards = append(req.Cards, step)
	}
	return req, flat
}

func TestCalibPipelineQualifiedLayers(t *testing.T) {
	req, _ := buildCalibScene(t)
	out, err := runCalib(req)
	if err != nil {
		t.Fatalf("runCalib: %v", err)
	}
	qualified := 0
	for _, layer := range out.Layers {
		if layer.Qualified {
			qualified++
			for c := 0; c < 3; c++ {
				ch := layer.Channels[c]
				if ch.Gain == nil || math.Abs(*ch.HoldoutError) > 2 {
					t.Fatalf("layer %s channel %d invalid report: %+v", layer.Name, c, ch)
				}
			}
		}
	}
	if qualified != 2 {
		t.Fatalf("expected 2 qualified layers, got %d", qualified)
	}
	// 亮层反演应为 r = (x-6)/1.1。
	bright := out.Layers[1]
	if math.Abs(*bright.Channels[0].Gain-1/1.1) > 0.01 || math.Abs(*bright.Channels[0].Bias+6/1.1) > 0.6 {
		t.Fatalf("bright layer calibration wrong: gain %.4f bias %.4f", *bright.Channels[0].Gain, *bright.Channels[0].Bias)
	}
}

// 合格层不足两层时不生成校准图。
func TestCalibFailsWhenFewerThanTwoQualified(t *testing.T) {
	req, _ := buildCalibScene(t)
	// 破坏亮层所有非留出卡阶框，令其支持阶不足。
	for s := range req.Cards {
		if req.Cards[s].Holdout {
			continue
		}
		req.Cards[s].Boxes[1].X = 0
		req.Cards[s].Boxes[1].Y = 0
		req.Cards[s].Boxes[1].Width = 2
		req.Cards[s].Boxes[1].Height = 2
	}
	if _, err := runCalib(req); err == nil {
		t.Fatal("expected failure when fewer than two layers qualify")
	}
}

// 留出中灰核验失败（人为偏置一个参与拟合之外的留出框）使该层不合格。
func TestHoldoutMismatchDisqualifies(t *testing.T) {
	req, _ := buildCalibScene(t)
	// 把亮层留出框挪到一个明显不同的灰阶区域，核验残差将超过两码。
	req.Cards[2].Boxes[1].X = 40
	req.Cards[2].Boxes[1].Y = 40
	out, err := runCalib(req)
	if err == nil {
		_ = out
		t.Fatal("expected disqualification error")
	}
}
