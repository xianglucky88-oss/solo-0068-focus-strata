package workbench

import (
	"image"
	"image/color"
	"math"
)

// repeatDemoSize 是复拍演示场景尺寸（满足 24–640 与面积限制）。
const repeatDemoW, repeatDemoH = 240, 160

var repeatBandCenters = [3]float64{.19, .50, .81}

// repeatBandCurveX 复现 expose 的聚焦轴：某焦带中心 c 对应的静止细丝曲线 x(y)。
func repeatBandCurveX(w, h int, band int, y int) float64 {
	c := repeatBandCenters[band]
	return float64(w) * (c - .07*math.Sin(float64(y)*.065))
}

// drawRepeatMarker 在角落绘制高对比固定标记（台面漂移时随标本一起移动，
// 是组内复拍配准的稳定依据）。标记落在 expose 的边缘保持清晰区内。
func drawRepeatMarker(img *image.NRGBA, cx, cy int) {
	const half = 6
	dark := color.NRGBA{16, 20, 24, 255}
	light := color.NRGBA{232, 236, 228, 255}
	for y := cy - half; y < cy+half; y++ {
		for x := cx - half; x < cx+half; x++ {
			img.SetNRGBA(x, y, dark)
		}
	}
	for y := cy - 2; y < cy+2; y++ {
		for x := cx - 2; x < cx+2; x++ {
			img.SetNRGBA(x, y, light)
		}
	}
}

// drawRepeatLine 画一条 1px 亮丝（沿给定采样点）。
func drawRepeatLine(img *image.NRGBA, points []image.Point, c color.NRGBA) {
	for _, p := range points {
		if p.In(img.Bounds()) {
			img.SetNRGBA(p.X, p.Y, c)
		}
	}
}

// drawRepeatBlob 在已渲染原片上叠加一个移动微粒（纯色圆盘，边缘产生瞬时高焦度）。
func drawRepeatBlob(img *image.NRGBA, cx, cy, radius int, c color.NRGBA) {
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= radius*radius && image.Pt(x, y).In(img.Bounds()) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

type repeatBlob struct {
	x, y, r int
	c       color.NRGBA
}

// repeatSpecimen 在基础纹理上加入固定标记与三条分别属于三个焦带的静止细丝。
func repeatSpecimen() *image.NRGBA {
	scene := specimen(repeatDemoW, repeatDemoH)
	for _, m := range []image.Point{
		{12, 12}, {repeatDemoW - 12, 12}, {12, repeatDemoH - 12}, {repeatDemoW - 12, repeatDemoH - 12},
	} {
		drawRepeatMarker(scene, m.X, m.Y)
	}
	filament := color.NRGBA{248, 242, 214, 255}
	darkFilament := color.NRGBA{28, 32, 40, 255}
	for band := range repeatBandCenters {
		col := filament
		if band == 1 {
			col = darkFilament
		}
		points := make([]image.Point, 0, repeatDemoH-52)
		for y := 26; y < repeatDemoH-26; y++ {
			x := int(math.Round(repeatBandCurveX(repeatDemoW, repeatDemoH, band, y)))
			points = append(points, image.Pt(x, y))
			// 加粗到 2px，保证不同半径的清晰度窗都能读到细丝能量。
			points = append(points, image.Pt(x+1, y))
		}
		drawRepeatLine(scene, points, col)
	}
	return scene
}

// renderRepeatShot 按既有 expose 的约定生成一张原片：
// 输出 (x,y) 取自场景坐标 (x-shift) 附近的焦带模糊，随后叠加微粒。
func renderRepeatShot(scene *image.NRGBA, band int, shift offset, blobs []repeatBlob) []byte {
	img := expose(scene, band, shift)
	particle := color.NRGBA{214, 61, 54, 255}
	for _, b := range blobs {
		c := b.c
		if c == (color.NRGBA{}) {
			c = particle
		}
		drawRepeatBlob(img, b.x, b.y, b.r, c)
	}
	b, err := pngBytes(img)
	if err != nil {
		panic(err)
	}
	return b
}

// demoRepeats 构造短时复拍示例：
//   - 01 近层：3 张按序复拍，组内有小幅漂移；红色微粒在三张中位于不同位置，
//     其中第 2 张恰好遮住近层亮丝；
//   - 02 中层：3 张干净复拍，仅含组内漂移，用于确认静止证据；
//   - 03 远层：只有 1 张原片，用来演示“缺少复拍依据”的高度标记。
func demoRepeats() request {
	scene := repeatSpecimen()
	cross := []offset{{0, 0}, {3, -2}, {-2, 1}}
	within := [][]offset{
		{{0, 0}, {1, 1}, {-1, 0}},
		{{0, 0}, {1, 0}, {0, -1}},
		{{0, 0}},
	}
	names := []string{"01-近层细丝", "02-中层暗丝", "03-远层背景"}

	// 近层亮丝（band 0）在 y=84 处的曲线点，是微粒第 2 张复拍的遮挡位置。
	crossY := 84
	crossX := int(math.Round(repeatBandCurveX(repeatDemoW, repeatDemoH, 0, crossY)))

	// 每个组每张片上的微粒（坐标为该张原片的输出坐标）。
	groupBlobs := [][][]repeatBlob{
		{
			{{x: 182, y: 34, r: 3}},
			{{x: crossX + within[0][1].X, y: crossY + within[0][1].Y, r: 3}},
			{{x: 150 + within[0][2].X, y: 120 + within[0][2].Y, r: 3}},
		},
		nil,
		nil,
	}

	groups := make([]PlaneGroup, 0, 3)
	for gi := 0; gi < 3; gi++ {
		shots := make([]Shot, 0, len(within[gi]))
		for si, w := range within[gi] {
			eff := offset{X: cross[gi].X + w.X, Y: cross[gi].Y + w.Y}
			var blobs []repeatBlob
			if gi < len(groupBlobs) && si < len(groupBlobs[gi]) {
				blobs = groupBlobs[gi][si]
			}
			png := renderRepeatShot(scene, gi, eff, blobs)
			shots = append(shots, Shot{Name: fmtShotName(names[gi], si), PNG: png})
		}
		groups = append(groups, PlaneGroup{Name: names[gi], Shots: shots})
	}
	return request{Groups: groups, Shift: 6, Radius: 3, Mode: "soft", Sharpness: 4.5}
}

func fmtShotName(group string, index int) string {
	return group + "-复拍" + string(rune('1'+index)) + ".png"
}
