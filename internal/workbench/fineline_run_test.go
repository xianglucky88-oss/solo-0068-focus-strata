package workbench

import (
	"image"
	"image/color"
	"testing"
)

// 构造单层灰度图：背景 100，可按需加亮纹。
func grayStack(names []string, w, h int, lines []func(x, y int) (uint8, bool)) []frame {
	stack := make([]frame, len(names))
	for i, name := range names {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				v := uint8(100)
				if lines[i] != nil {
					if nv, ok := lines[i](x, y); ok {
						v = nv
					}
				}
				img.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
			}
		}
		stack[i] = frame{name: name, rgb: img, light: luminance(img)}
	}
	return stack
}

func vline(x0, x1, y0, y1 int, v uint8) func(x, y int) (uint8, bool) {
	return func(x, y int) (uint8, bool) {
		if x >= x0 && x <= x1 && y >= y0 && y <= y1 {
			return v, true
		}
		return 0, false
	}
}

func TestEvalRegionRules(t *testing.T) {
	names := []string{"a", "b"}
	full := image.Rect(0, 0, 40, 40)
	region := lineRegion{Axis: "v", X: 20, Y: 10, Length: 20, Width: 3, Range: 5}

	// 主层在整段每个位置都清晰领先。
	stack := grayStack(names, 40, 40, []func(x, y int) (uint8, bool){vline(19, 21, 10, 29, 210), vline(19, 21, 10, 29, 140)})
	ev := evalRegion(stack, full, region, 2)
	if !ev.ok || ev.main != 0 {
		t.Fatalf("整段清晰证据应核验主层 0：%+v", ev)
	}

	// 线边超出取样范围：取样范围容不下线芯加任一侧背景。
	narrow := region
	narrow.Range = 1
	if ev := evalRegion(stack, full, narrow, 2); ev.ok || ev.reason != "线边超出取样范围" {
		t.Fatalf("线边超出取样范围：%+v", ev)
	}

	// 证据不足：两层对比相同，没有清晰领先。
	tied := grayStack(names, 40, 40, []func(x, y int) (uint8, bool){vline(19, 21, 10, 29, 180), vline(19, 21, 10, 29, 180)})
	if ev := evalRegion(tied, full, region, 2); ev.ok || ev.reason != "证据不足" {
		t.Fatalf("证据不足：%+v", ev)
	}

	// 没有一层覆盖整段：两段各自由不同层胜出。
	half := grayStack(names, 40, 40, []func(x, y int) (uint8, bool){
		func(x, y int) (uint8, bool) {
			if y < 20 {
				return vline(19, 21, 10, 19, 210)(x, y)
			}
			return vline(19, 21, 20, 29, 130)(x, y)
		},
		func(x, y int) (uint8, bool) {
			if y < 20 {
				return vline(19, 21, 10, 19, 130)(x, y)
			}
			return vline(19, 21, 20, 29, 210)(x, y)
		},
	})
	if ev := evalRegion(half, full, region, 2); ev.ok || ev.reason != "没有一层覆盖整段" {
		t.Fatalf("没有一层覆盖整段：%+v", ev)
	}

	// 对齐后所需的边样本不全：区矩形超出共同视野。
	if ev := evalRegion(stack, image.Rect(0, 0, 24, 40), region, 2); ev.ok || ev.reason != "对齐后所需的边样本不全" {
		t.Fatalf("对齐后所需的边样本不全：%+v", ev)
	}
}

func TestLineWeightsProperties(t *testing.T) {
	evidence := []float64{0.30, 0.12, 0}
	weak := lineWeights(evidence, 0, 2)
	strong := lineWeights(evidence, 0, 6)
	if weak[0] <= 0 || weak[1] <= 0 {
		t.Fatal("两层有效证据时两层的贡献都须大于零")
	}
	if weak[2] != 0 {
		t.Fatal("无有效证据的层不得参与混合")
	}
	if weak[0] <= weak[1] {
		t.Fatal("主层比例必须最大")
	}
	if strong[0] <= weak[0] {
		t.Fatal("清晰证据相同的情况下，加权越强，主层占比越高")
	}
	sum := 0.0
	for _, w := range strong {
		sum += w
	}
	if sum < 0.999 || sum > 1.001 {
		t.Fatalf("混合比例必须归一：%v", sum)
	}
}

func TestRunWithFineline(t *testing.T) {
	bundle := finelineDemo()
	withLine, err := run(bundle.Run)
	if err != nil {
		t.Fatal(err)
	}
	if withLine.Fineline == nil || len(withLine.Fineline.Regions) != 3 {
		t.Fatalf("细线报告缺失：%+v", withLine.Fineline)
	}
	expects := []string{finelineDemoPlanes[0], finelineDemoPlanes[1], finelineDemoPlanes[2]}
	for i, region := range withLine.Fineline.Regions {
		if region.Status != "verified" || region.Main != expects[i] {
			t.Fatalf("区 %d 应核验主层 %s：%+v", i, expects[i], region)
		}
		if region.MainWeight <= 0.5 {
			t.Fatalf("主层比例必须最大：%+v", region)
		}
	}
	plain := bundle.Run
	plain.Fineline = nil
	withoutLine, err := run(plain)
	if err != nil {
		t.Fatal(err)
	}
	fusedA, err := decode(withLine.Fused)
	if err != nil {
		t.Fatal(err)
	}
	fusedB, err := decode(withoutLine.Fused)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := decode(withLine.Sources)
	if err != nil {
		t.Fatal(err)
	}
	// 区外沿用普通合成：逐像素一致。
	region := bundle.Run.Fineline.Regions[0]
	rect := regionRect(region)
	outsideX, outsideY := withLine.Width-3, withLine.Height-3
	if image.Pt(outsideX, outsideY).In(rect.Sub(image.Pt(withLine.X, withLine.Y))) {
		t.Fatal("取样点应落在细线区外")
	}
	if fusedA.NRGBAAt(outsideX, outsideY) != fusedB.NRGBAAt(outsideX, outsideY) {
		t.Fatal("区外必须沿用普通合成")
	}
	// 区内使用恒定混合比例：来源图整区都是主层，且像素等于按报告权重的加权和。
	stack, err := load(bundle.Run.Planes)
	if err != nil {
		t.Fatal(err)
	}
	register(stack, bundle.Run.Shift)
	box := overlap(stack)
	ev := evalRegion(stack, box, region, bundle.Run.Fineline.Setting.Radius)
	if !ev.ok {
		t.Fatal(ev.reason)
	}
	weights := lineWeights(ev.evidence, ev.main, bundle.Run.Fineline.Setting.Strength)
	mainColor := planeColors[ev.main]
	for _, p := range []image.Point{{rect.Min.X + 2, rect.Min.Y + 2}, {rect.Max.X - 3, rect.Max.Y - 3}} {
		dx, dy := p.X-withLine.X, p.Y-withLine.Y
		if got := sources.NRGBAAt(dx, dy); got != mainColor {
			t.Fatalf("区内来源图应整区为主层：%v != %v", got, mainColor)
		}
		want := rgbMix(stack, weights, p.X, p.Y)
		if got := fusedA.NRGBAAt(dx, dy); got != want {
			t.Fatalf("区内像素应等于恒定比例的加权和：%v != %v", got, want)
		}
	}
}

func TestRunFinelineUnverified(t *testing.T) {
	bundle := finelineDemo()
	// 把第一个区的取样范围改到容不下线芯加背景：该段不出具已核验细线。
	bundle.Run.Fineline.Regions[0].Range = 1
	out, err := run(bundle.Run)
	if err != nil {
		t.Fatal(err)
	}
	region := out.Fineline.Regions[0]
	if region.Status != "unverified" || region.Reason != "线边超出取样范围" {
		t.Fatalf("该段不出具已核验细线：%+v", region)
	}
	plain := bundle.Run
	plain.Fineline = nil
	withoutLine, err := run(plain)
	if err != nil {
		t.Fatal(err)
	}
	fusedA, _ := decode(out.Fused)
	fusedB, _ := decode(withoutLine.Fused)
	// 未核验的区回落到普通合成。
	for y := 40; y < 48; y++ {
		for x := 40; x < 60; x++ {
			if fusedA.NRGBAAt(x, y) != fusedB.NRGBAAt(x, y) {
				t.Fatal("未核验的细线区必须沿用普通合成")
			}
		}
	}
}

func TestRunFinelineOverlapRejected(t *testing.T) {
	bundle := finelineDemo()
	bundle.Run.Fineline.Regions = append(bundle.Run.Fineline.Regions, bundle.Run.Fineline.Regions[0])
	if _, err := run(bundle.Run); err == nil {
		t.Fatal("互不相交的细线区是必填约束")
	}
}
