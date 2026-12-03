package workbench

import (
	"image"
	"image/color"
)

// maskDemo 返回题目场景的完整示例请求：三张沿两轴平移的焦层原片，
// 边缘观察孔在不同焦层上遮挡，其中一层内部还有坏像素；每张 PNG
// 都带同尺寸逐像素遮罩。启用后输出参考层（240×150）视野。
func maskDemo() request {
	const w, h = 240, 150
	scene := maskDemoScene(w, h)
	shifts := []offset{{X: 0, Y: 0}, {X: 3, Y: -2}, {X: -2, Y: 1}}
	names := []string{"01-reference.png", "02-edge-holes.png", "03-bad-pixels.png"}

	// 参考坐标系下的无效区域：
	// 左上角小块在三层都被挡住（产生全缺测透明点）；
	// 左缘观察孔挡住第 0、1 层；右缘观察孔挡住第 1、2 层；
	// 第 2 层内部另有一块坏像素。
	corner := image.Rect(0, 0, 18, 18)
	leftHole := image.Rect(0, 24, 40, 128)
	rightHole := image.Rect(200, 22, 240, 130)
	badCenter := image.Pt(120, 76)
	badRadius := 10

	refHoles := [][]image.Rectangle{
		{corner, leftHole},
		{corner, leftHole, rightHole},
		{corner, rightHole},
	}
	planeBad := []bool{false, false, true}

	planes := make([]Plane, len(shifts))
	for i, s := range shifts {
		img := expose(scene, i, s)
		frameHoles := make([]image.Rectangle, 0, len(refHoles[i]))
		for _, hr := range refHoles[i] {
			frameHoles = append(frameHoles, hr.Add(image.Pt(s.X, s.Y)))
		}
		paintMaskedRegions(img, frameHoles, badCenter, badRadius, planeBad[i])

		png, err := pngBytes(img)
		if err != nil {
			panic(err)
		}
		mask, err := maskPNG(w, h, func(x, y int) bool {
			p := image.Pt(x, y)
			for _, hr := range frameHoles {
				// 外扩 1px，把画出的观察孔亮边也归入无效标注。
				if p.In(hr.Inset(-1)) {
					return false
				}
			}
			if planeBad[i] && maskInDisk(x, y, badCenter.Add(image.Pt(s.X, s.Y)), badRadius+1) {
				return false
			}
			return true
		})
		if err != nil {
			panic(err)
		}
		planes[i] = Plane{Name: names[i], PNG: png, Mask: mask}
	}
	return request{
		Planes:    planes,
		Shift:     6,
		Radius:    3,
		Mode:      "soft",
		Sharpness: 4.5,
		Masked:    true,
	}
}

// maskDemoScene 在既有显微纹理上叠加高密度真实刻线（横纵细条纹），
// 让遮挡边界可能压住细纹，便于检查遮罩感知的配准与清晰度。
func maskDemoScene(w, h int) *image.NRGBA {
	img := specimen(w, h)
	dark := color.NRGBA{R: 26, G: 30, B: 34, A: 255}
	light := color.NRGBA{R: 228, G: 231, B: 222, A: 255}
	for x := 6; x < w; x += 11 {
		for y := 0; y < h; y++ {
			img.SetNRGBA(x, y, dark)
			if x+1 < w {
				img.SetNRGBA(x+1, y, light)
			}
		}
	}
	for y := 8; y < h; y += 13 {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, dark)
			if y+1 < h {
				img.SetNRGBA(x, y+1, light)
			}
		}
	}
	// 中央再加一组更密的斜向细纹，提供强拉普拉斯响应。
	for k := -h; k < w+h; k += 7 {
		for y := 0; y < h; y++ {
			x := k + y/2
			if x >= 0 && x < w {
				img.SetNRGBA(x, y, dark)
			}
		}
	}
	return img
}

// paintMaskedRegions 把无效区域画成观察孔外观：深色孔洞加一圈亮边，
// 坏像素圆盘内填充确定性的异常值。这些像素在管线中只会被遮罩排除。
func paintMaskedRegions(img *image.NRGBA, holes []image.Rectangle, bad image.Point, radius int, withBad bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	holeFill := color.NRGBA{R: 10, G: 14, B: 17, A: 255}
	rim := color.NRGBA{R: 214, G: 218, B: 208, A: 255}
	for _, hr := range holes {
		for y := hr.Min.Y; y < hr.Max.Y; y++ {
			for x := hr.Min.X; x < hr.Max.X; x++ {
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				img.SetNRGBA(x, y, holeFill)
			}
		}
		// 亮边压在孔洞边界上（包含边界外一圈），模拟被挡住的亮缘。
		for y := hr.Min.Y - 1; y <= hr.Max.Y; y++ {
			for x := hr.Min.X - 1; x <= hr.Max.X; x++ {
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				onEdge := x == hr.Min.X-1 || x == hr.Max.X || y == hr.Min.Y-1 || y == hr.Max.Y ||
					x == hr.Min.X || x == hr.Max.X-1 || y == hr.Min.Y || y == hr.Max.Y-1
				if onEdge {
					img.SetNRGBA(x, y, rim)
				}
			}
		}
	}
	if withBad {
		for y := bad.Y - radius; y <= bad.Y+radius; y++ {
			for x := bad.X - radius; x <= bad.X+radius; x++ {
				if x < 0 || y < 0 || x >= w || y >= h || !maskInDisk(x, y, bad, radius) {
					continue
				}
				v := uint8((x*37 + y*91 + x*y) % 256)
				bv := uint8((int(v) * 7) % 256)
				img.SetNRGBA(x, y, color.NRGBA{R: v, G: uint8(255 - int(v)), B: bv, A: 255})
			}
		}
	}
}

func maskInDisk(x, y int, c image.Point, r int) bool {
	dx, dy := x-c.X, y-c.Y
	return dx*dx+dy*dy <= r*r
}
