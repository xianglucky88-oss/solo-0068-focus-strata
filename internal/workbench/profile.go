package workbench

import (
	"image"
	"image/color"
	"math"
)

type cellInfo struct {
	height *float64
	status string
	winID  string
}

// lineProfile 沿斜测线按合成像素步距采样，逐点关联窗焦高。
func lineProfile(m measurement, cells map[string]cellInfo, bounds image.Rectangle) []profilePoint {
	dx := m.Line.To.X - m.Line.From.X
	dy := m.Line.To.Y - m.Line.From.Y
	length := math.Hypot(dx, dy)
	step := math.Hypot(m.StepX, m.StepY)
	n := max(1, int(math.Round(length/step)))
	full := physicalLength(dx, dy, m.StepX, m.StepY)
	out := make([]profilePoint, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		x := m.Line.From.X + t*dx
		y := m.Line.From.Y + t*dy
		pp := profilePoint{X: x, Y: y, Distance: t * full, Status: "unknown"}
		ix, iy := int(math.Round(x)), int(math.Round(y))
		key := cellKey(ix, iy)
		if c, ok := cells[key]; ok {
			pp.Height = c.height
			pp.Status = c.status
			pp.WindowID = c.winID
		}
		out = append(out, pp)
	}
	return out
}

// physicalLength 把像素位移按横纵步距折算为实物长度。
func physicalLength(px, py, stepX, stepY float64) float64 {
	return math.Hypot(px*stepX, py*stepY)
}

func cellKey(x, y int) string {
	return string(rune(x+0x8000)) + string(rune(y+0x8000))
}

// buildIntervals 由剖面点划分超阈区间，端点做亚像素线性细化，
// 并与独立实测边界比对（容差一个像素步距）。
func buildIntervals(profile []profilePoint, m measurement, wins map[string]windowSpec) []overInterval {
	var ivs []overInterval
	i := 0
	stepLen := math.Hypot(m.StepX, m.StepY)
	for i < len(profile) {
		// 只在已知且超阈的点上开启区间。
		if profile[i].Height == nil || *profile[i].Height <= m.ThresholdZ {
			i++
			continue
		}
		start := i
		winID := profile[i].WindowID
		for i < len(profile) && profile[i].Height != nil && *profile[i].Height > m.ThresholdZ {
			i++
		}
		end := i - 1
		from := refineBoundary(profile, start, true, m.ThresholdZ)
		to := refineBoundary(profile, end, false, m.ThresholdZ)
		iv := overInterval{
			From:     linePoint{X: from.x, Y: from.y},
			To:       linePoint{X: to.x, Y: to.y},
			Length:   physicalLength(to.x-from.x, to.y-from.y, m.StepX, m.StepY),
			WindowID: winID,
		}
		// 与独立实测边界比对。
		if b, ok := wins[winID]; ok && b.IndepBoundary != nil {
			ib := b.IndepBoundary
			iv.IndepFrom = &ib.From
			iv.IndepTo = &ib.To
			dFrom := physicalLength(ib.From.X-iv.From.X, ib.From.Y-iv.From.Y, m.StepX, m.StepY)
			dTo := physicalLength(ib.To.X-iv.To.X, ib.To.Y-iv.To.Y, m.StepX, m.StepY)
			iv.BoundaryOK = dFrom <= stepLen+1e-9 && dTo <= stepLen+1e-9
		} else {
			iv.BoundaryOK = true // 无独立边界时不否决
		}
		ivs = append(ivs, iv)
	}
	return ivs
}

type xy struct{ x, y float64 }

// refineBoundary 在阈值跨越的两个剖面点之间做高度线性插值，得到亚像素端点。
// 邻点若为未知（无高度），则把端点退回到当前已知点本身，避免产生 NaN。
func refineBoundary(profile []profilePoint, idx int, entering bool, threshold float64) xy {
	a := profile[idx]
	var b profilePoint
	hasB := false
	if entering && idx > 0 {
		b, hasB = profile[idx-1], true
	} else if !entering && idx < len(profile)-1 {
		b, hasB = profile[idx+1], true
	}
	if !hasB || b.Height == nil {
		return xy{a.X, a.Y}
	}
	ha, hb := *a.Height, *b.Height
	span := ha - hb
	if math.Abs(span) < 1e-12 {
		return xy{a.X, a.Y}
	}
	frac := (threshold - hb) / span
	return xy{
		x: b.X + frac*(a.X-b.X),
		y: b.Y + frac*(a.Y-b.Y),
	}
}

// renderHeightMap 绘制标注测线、超阈区间与未知段的高度图。
func renderHeightMap(bounds image.Rectangle, m measurement, cells map[string]cellInfo, profile []profilePoint, ivs []overInterval) *image.NRGBA {
	img := image.NewNRGBA(bounds)
	// 底色：按窗焦高上蓝—红色；未知/缺证/多峰用中性灰。
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c, ok := cells[cellKey(x, y)]
			switch {
			case !ok || c.status == "unknown" || c.status == "lack":
				img.SetNRGBA(x-bounds.Min.X, y-bounds.Min.Y, color.NRGBA{120, 120, 120, 255})
			case c.status == "multipeak":
				img.SetNRGBA(x-bounds.Min.X, y-bounds.Min.Y, color.NRGBA{150, 90, 160, 255})
			default:
				t := clamp01((ptrVal(c.height) - m.ThresholdZ + 1) / 2)
				img.SetNRGBA(x-bounds.Min.X, y-bounds.Min.Y, color.NRGBA{
					uint8(80 + 160*t), uint8(60), uint8(220 - 160*t), 255,
				})
			}
		}
	}
	// 测线：白色基线，超阈段绿色，未知段黄色虚线。
	drawLine(img, bounds, m.Line.From, m.Line.To, color.NRGBA{255, 255, 255, 255})
	for _, iv := range ivs {
		drawLine(img, bounds, iv.From, iv.To, color.NRGBA{60, 230, 120, 255})
	}
	return img
}

func drawLine(img *image.NRGBA, bounds image.Rectangle, a, b linePoint, c color.NRGBA) {
	dx, dy := b.X-a.X, b.Y-a.Y
	steps := int(math.Max(math.Abs(dx), math.Abs(dy))) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := int(math.Round(a.X + t*dx))
		y := int(math.Round(a.Y + t*dy))
		if image.Pt(x, y).In(bounds) {
			img.SetNRGBA(x-bounds.Min.X, y-bounds.Min.Y, c)
		}
	}
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func ptrVal(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
