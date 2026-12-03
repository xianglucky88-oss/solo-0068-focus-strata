package workbench

import (
	"image"
)

// 双通道校样的几何与已知真值。校样由潜在的红、绿强度场生成，再叠加
// 线性串色与按结构区分的离焦模糊，因此测试可以独立核对解混后的码值。
const (
	proofW, proofH = 216, 144

	proofDarkR, proofDarkG = 10.0, 8.0
	proofRR, proofRG       = 0.90, 0.12 // 纯红在 R、G 通道的响应
	proofGR, proofGG       = 0.08, 0.85 // 纯绿在 R、G 通道的响应

	proofRedPadLevel   = 140
	proofGreenPadLevel = 150
	proofRedLineLevel  = 200 // 亮红纹
	proofWeakGreen     = 40  // 亮红纹旁的弱绿线
	proofCrossGreen    = 170 // 与红纹交叉的绿线

	proofRedCol   = 120
	proofWeakCol  = 128
	proofCrossRow = 72
)

// proofGeometry 汇总校样坐标，测试与演示共用同一套真值。
type proofGeometry struct {
	dark, redPad, greenPad CalibRegion
	redCol, weakCol        int
	crossRow               int
}

func dualProofGeometry() proofGeometry {
	return proofGeometry{
		dark:     CalibRegion{X: 12, Y: 12, Width: 24, Height: 24},
		redPad:   CalibRegion{X: 12, Y: 56, Width: 24, Height: 24, Intensity: proofRedPadLevel},
		greenPad: CalibRegion{X: 12, Y: 108, Width: 24, Height: 24, Intensity: proofGreenPadLevel},
		redCol:   proofRedCol,
		weakCol:  proofWeakCol,
		crossRow: proofCrossRow,
	}
}

// latentLayer 是一个潜在染色结构的强度场，按焦平面独立模糊后再叠加。
type latentLayer struct {
	values []float64
	// radii[i] 是该结构在第 i 张原片上的离焦半径，0 表示该层在此焦平面清晰。
	radii []int
}

func newLayer(w, h int, radii []int) latentLayer {
	return latentLayer{values: make([]float64, w*h), radii: radii}
}

func (l latentLayer) set(x, y int, level float64) {
	l.values[y*proofW+x] = level
}

// blurBox 对单通道强度场做带边缘钳制的盒式模糊，模拟指定焦平面上的离焦。
func blurBox(src []float64, w, h, radius int) []float64 {
	if radius == 0 {
		out := make([]float64, len(src))
		copy(out, src)
		return out
	}
	out := make([]float64, len(src))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sum, n := 0.0, 0
			for dy := -radius; dy <= radius; dy++ {
				v := y + dy
				if v < 0 {
					v = 0
				} else if v >= h {
					v = h - 1
				}
				for dx := -radius; dx <= radius; dx++ {
					u := x + dx
					if u < 0 {
						u = 0
					} else if u >= w {
						u = w - 1
					}
					sum += src[v*w+u]
					n++
				}
			}
			out[y*w+x] = sum / float64(n)
		}
	}
	return out
}

// buildProofLayers 构造校样的潜在结构：校准垫、亮红竖纹、旁边的弱绿竖线、
// 以及与红纹同位置交叉但在另一焦层才清晰的绿横线。
func buildProofLayers() (redLayers, greenLayers []latentLayer, geo proofGeometry) {
	geo = dualProofGeometry()
	// 三个焦平面：红纹在第 0 张清晰，弱绿线在第 1 张，交叉绿线在第 2 张。
	redPad := newLayer(proofW, proofH, []int{0, 0, 0})
	redLine := newLayer(proofW, proofH, []int{0, 3, 5})
	greenPad := newLayer(proofW, proofH, []int{0, 0, 0})
	weakGreen := newLayer(proofW, proofH, []int{5, 0, 3})
	crossGreen := newLayer(proofW, proofH, []int{5, 3, 0})

	fill := func(l latentLayer, rect image.Rectangle, level float64) {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				l.set(x, y, level)
			}
		}
	}
	// 校准垫比标定区域大，留出离焦边缘余量，保证区内取值恒定。
	fill(redPad, image.Rect(8, 52, 44, 100), proofRedPadLevel)
	fill(greenPad, image.Rect(8, 104, 44, 140), proofGreenPadLevel)
	for y := 20; y < 124; y++ {
		redLine.set(proofRedCol, y, proofRedLineLevel)
		weakGreen.set(proofWeakCol, y, proofWeakGreen)
	}
	for x := 60; x < 200; x++ {
		crossGreen.set(x, proofCrossRow, proofCrossGreen)
	}
	return []latentLayer{redPad, redLine}, []latentLayer{greenPad, weakGreen, crossGreen}, geo
}

// exposeProof 在指定焦平面叠加各结构（按各自离焦半径模糊），再施加线性串色。
func exposeProof(plane int, redLayers, greenLayers []latentLayer) *image.NRGBA {
	w, h := proofW, proofH
	red := make([]float64, w*h)
	green := make([]float64, w*h)
	for _, l := range redLayers {
		blurred := blurBox(l.values, w, h, l.radii[plane])
		for i := range red {
			red[i] += blurred[i]
		}
	}
	for _, l := range greenLayers {
		blurred := blurBox(l.values, w, h, l.radii[plane])
		for i := range green {
			green[i] += blurred[i]
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	clamp := func(v float64) uint8 {
		v += 0.5
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	for i := range red {
		observedR := proofDarkR + proofRR*red[i] + proofGR*green[i]
		observedG := proofDarkG + proofRG*red[i] + proofGG*green[i]
		out.Pix[4*i] = clamp(observedR)
		out.Pix[4*i+1] = clamp(observedG)
		out.Pix[4*i+2] = 0
		out.Pix[4*i+3] = 255
	}
	return out
}

// dualDemo 返回带校准区的双通道定量合成请求；shift=0 使校准坐标与输出像素
// 直接对应，便于在浏览器与测试中逐像素核对。
func dualDemo() request {
	redLayers, greenLayers, geo := buildProofLayers()
	planes := make([]Plane, 0, 3)
	for i, name := range []string{"01-red-focus.png", "02-weak-green-focus.png", "03-cross-green-focus.png"} {
		b, err := pngBytes(exposeProof(i, redLayers, greenLayers))
		if err != nil {
			panic(err)
		}
		planes = append(planes, Plane{name, b})
	}
	return request{
		Planes:    planes,
		Shift:     0,
		Radius:    3,
		Mode:      "hard",
		Sharpness: 4.5,
		Calibration: &Calibration{
			Dark:  geo.dark,
			Red:   geo.redPad,
			Green: geo.greenPad,
		},
	}
}

// proofTruth 在交叉与弱绿线位置给出独立测量的真值强度，供测试比对。
func proofTruth() map[image.Point][2]uint8 {
	return map[image.Point][2]uint8{
		{X: proofRedCol, Y: 40}:            {proofRedLineLevel, 0},               // 纯红纹段（无绿结构）
		{X: proofRedCol, Y: proofCrossRow}: {proofRedLineLevel, proofCrossGreen}, // 真实交叉
		{X: proofWeakCol, Y: 40}:           {0, proofWeakGreen},                  // 亮红纹旁的弱绿线
	}
}
