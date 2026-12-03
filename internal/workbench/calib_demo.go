package workbench

import (
	"image"
	"image/color"
)

// exposure 是每通道（正向）曝光参数：观测码 = a*参考码 + d。
type exposure struct{ a, d [3]float64 }

// calibDemo 构造带灰阶卡、局部反光、整阶错标与触顶红边的三层演示请求。
func calibDemo() calibRequest {
	const w, h = 240, 160
	levels := []uint8{30, 70, 110, 150, 190, 230}
	const holdout = 2 // 110 为留出中灰
	cardW, cardH := 24, 18
	cardX0, cardY0 := 4, 12

	base := image.NewNRGBA(image.Rect(0, 0, w, h))
	scene := specimen(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			base.SetNRGBA(x, y, scene.NRGBAAt(x, y))
		}
	}
	// 灰阶卡：各阶为同名中性灰，画在固定参考坐标。
	type cardRect struct {
		step int
		rect image.Rectangle
	}
	cards := make([]cardRect, len(levels))
	for s, level := range levels {
		rect := image.Rect(cardX0+s*(cardW+4), cardY0, cardX0+s*(cardW+4)+cardW, cardY0+cardH)
		cards[s] = cardRect{s, rect}
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				base.SetNRGBA(x, y, color.NRGBA{level, level, level, 255})
			}
		}
	}
	// 平坦色块：中性灰 125，声明可跨层补读，亮层红通道将在此触顶。
	flatRect := image.Rect(186, 118, 226, 150)
	for y := flatRect.Min.Y; y < flatRect.Max.Y; y++ {
		for x := flatRect.Min.X; x < flatRect.Max.X; x++ {
			base.SetNRGBA(x, y, color.NRGBA{125, 125, 125, 255})
		}
	}

	shifts := []offset{{0, 0}, {2, -1}, {-2, 1}}
	settings := []exposure{
		{[3]float64{1, 1, 1}, [3]float64{0, 0, 0}},
		{[3]float64{1.08, 1.05, 1.02}, [3]float64{5, 4, 6}},
		{[3]float64{0.7, 0.8, 0.9}, [3]float64{-4, 3, 8}},
	}
	planes := make([]calibPlane, 3)
	for i := 0; i < 3; i++ {
		rendered := expose(base, i%3, shifts[i])
		img := applyExposure(rendered, shifts[i], settings[i], base)
		// 亮层红边：平坦块红色推到触顶（模拟过曝红边）。
		if i == 1 {
			for y := flatRect.Min.Y + shifts[i].Y; y < flatRect.Max.Y+shifts[i].Y; y++ {
				for x := flatRect.Min.X + shifts[i].X; x < flatRect.Max.X+shifts[i].X; x++ {
					idx := 4 * (y*w + x)
					img.Pix[idx] = 255
				}
			}
		}
		b, err := pngBytes(img)
		if err != nil {
			panic(err)
		}
		planes[i] = calibPlane{
			Name: []string{"01-ref.png", "02-bright.png", "03-dark.png"}[i],
			PNG:  b, Shift: shifts[i],
		}
	}

	steps := make([]calibStep, len(levels))
	for s := range levels {
		step := calibStep{Name: cardName(s), Holdout: s == holdout}
		boxes := make([]calibBox, 3)
		for i, sh := range shifts {
			r := cards[s].rect
			boxes[i] = calibBox{
				Plane: planes[i].Name,
				X:     r.Min.X + sh.X, Y: r.Min.Y + sh.Y,
				Width: r.Dx(), Height: r.Dy(),
			}
		}
		step.Boxes = boxes
		steps[s] = step
	}
	// 整阶错标：亮层第 5 阶框指向第 4 阶位置（局部反光再叠加在第 1 阶）。
	wrong := steps[4].Boxes[1]
	wrongTarget := cards[3].rect
	wrong.X = wrongTarget.Min.X + shifts[1].X
	wrong.Y = wrongTarget.Min.Y + shifts[1].Y
	steps[4].Boxes[1] = wrong
	// 局部反光：亮层第 1 阶框内注入少量亮斑，中位数仍应稳定。
	glint := cards[1].rect
	for k := 0; k < 6; k++ {
		x := glint.Min.X + 2 + k*3 + shifts[1].X
		y := glint.Min.Y + 3 + shifts[1].Y
		idx := 4 * (y*w + x)
		img := decodePNGMust(planes[1].PNG)
		for c := 0; c < 3; c++ {
			img.Pix[idx+c] = 255
		}
		planes[1].PNG = encodePNGMust(img)
	}

	return calibRequest{
		Planes: planes,
		Cards:  steps,
		Flats:  []calibRect{{flatRect.Min.X, flatRect.Min.Y, flatRect.Dx(), flatRect.Dy()}},
		Radius: 3,
	}
}

func cardName(s int) string {
	return string(rune('A'+s)) + "阶"
}

// applyExposure 按每通道仿射变换曝光，平移后的采样点回到基准坐标取色。
func applyExposure(img *image.NRGBA, shift offset, e exposure, base *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(img.Rect)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ux, uy := x-shift.X, y-shift.Y
			var p color.NRGBA
			if ux >= 0 && ux < w && uy >= 0 && uy < h {
				p = base.NRGBAAt(ux, uy)
			} else {
				p = img.NRGBAAt(x, y)
			}
			values := [3]uint8{p.R, p.G, p.B}
			for c := 0; c < 3; c++ {
				v := e.a[c]*float64(values[c]) + e.d[c]
				if v < 0 {
					v = 0
				} else if v > 255 {
					v = 255
				}
				values[c] = uint8(v + 0.5)
			}
			out.SetNRGBA(x, y, color.NRGBA{values[0], values[1], values[2], 255})
		}
	}
	return out
}

func decodePNGMust(b []byte) *image.NRGBA {
	img, err := decode(b)
	if err != nil {
		panic(err)
	}
	return img
}

func encodePNGMust(img *image.NRGBA) []byte {
	b, err := pngBytes(img)
	if err != nil {
		panic(err)
	}
	return b
}
