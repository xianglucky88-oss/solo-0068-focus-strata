package workbench

import (
	"image"
	"math"
)

// calibLayer 是一层通过标定后的完整信息。
type calibLayer struct {
	index     int
	frame     frame
	qualified bool
	reason    string
	lines     [3]affineLine
	support   int
	ambiguous [3]bool
	// 每像素每通道是否触顶（本层观测码为 255）。
	clipped []bool
}

// calibrateStack 执行灰阶卡标定，返回逐层结果与参考帧卡面统计；不足两层合格时由调用方拒绝出图。
func calibrateStack(r calibRequest, stack []frame) ([]calibLayer, [][3]channelStat) {
	rectOf := func(b calibBox, f frame) image.Rectangle {
		return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height).Add(image.Pt(f.shift.X, f.shift.Y))
	}
	// 先确认所有卡面框落在对应图像范围内。
	for _, card := range r.Cards {
		for _, box := range card.Boxes {
			f := stack[planeIndex(stack, box.Plane)]
			if !rectOf(box, f).In(f.rgb.Rect) {
				return failAll(stack, "卡阶 "+card.Name+" 的框超出图像范围"), nil
			}
		}
	}

	layers := make([]calibLayer, len(stack))
	for i := range stack {
		layers[i] = newCalibLayer(i, stack[i])
	}

	// 参考帧各阶框的中位数是参考码目标。
	refStats := make([][3]channelStat, len(r.Cards))
	for s, card := range r.Cards {
		box := card.Boxes[0]
		refStats[s] = boxStats(stack[0].rgb, rectOf(box, stack[0]))
	}
	holdoutStep := holdoutIndex(r.Cards)

	for li := range stack {
		if li == 0 {
			fitReference(&layers[0], r, stack, refStats, rectOf, holdoutStep)
			continue
		}
		fitLayer(&layers[li], r, stack, refStats, rectOf, holdoutStep)
	}
	return layers, refStats
}

func newCalibLayer(i int, f frame) calibLayer {
	n := f.rgb.Rect.Dx() * f.rgb.Rect.Dy()
	clipped := make([]bool, n*3)
	w := f.rgb.Rect.Dx()
	for y := 0; y < f.rgb.Rect.Dy(); y++ {
		for x := 0; x < w; x++ {
			pix := f.rgb.Pix[4*(y*w+x):]
			for c := 0; c < 3; c++ {
				if pix[c] == 255 {
					clipped[(y*w+x)*3+c] = true
				}
			}
		}
	}
	return calibLayer{index: i, frame: f, clipped: clipped}
}

func failAll(stack []frame, reason string) []calibLayer {
	out := make([]calibLayer, len(stack))
	for i, f := range stack {
		out[i] = newCalibLayer(i, f)
		out[i].reason = reason
	}
	return out
}

func planeIndex(stack []frame, name string) int {
	for i, f := range stack {
		if f.name == name {
			return i
		}
	}
	return 0
}

func holdoutIndex(cards []calibStep) int {
	for i, c := range cards {
		if c.Holdout {
			return i
		}
	}
	return -1
}

// fitReference 参考帧采用恒等标定，但同样要满足支持阶与留出核验要求。
func fitReference(layer *calibLayer, r calibRequest, stack []frame, refStats [][3]channelStat,
	rectOf func(calibBox, frame) image.Rectangle, holdoutStep int) {
	identity := affineLine{1, 0}
	usable := 0
	for s, stat := range refStats {
		if s == holdoutStep {
			continue
		}
		if anyClipped(stat) {
			continue
		}
		usable++
	}
	if usable < minSupport {
		layer.reason = "未触顶的可用卡阶不足三个"
		return
	}
	holdStat := refStats[holdoutStep]
	if anyClipped(holdStat) {
		layer.reason = "留出中灰在参考帧已触顶，无法核验"
		return
	}
	for c := 0; c < 3; c++ {
		layer.lines[c] = identity
		layer.support = usable
	}
	layer.qualified = true
}

func anyClipped(stat [3]channelStat) bool {
	return stat[0].clipped || stat[1].clipped || stat[2].clipped
}

// fitLayer 对非参考层逐通道稳健拟合，再用三通道共同支持阶与留出中灰做最终裁决。
func fitLayer(layer *calibLayer, r calibRequest, stack []frame, refStats [][3]channelStat,
	rectOf func(calibBox, frame) image.Rectangle, holdoutStep int) {
	type channelFit struct {
		best      candidateLine
		all       []candidateLine
		points    []fitPoint
		holdout   fitPoint
		ambiguous bool
		report    calibChannelReport
	}
	fits := make([]channelFit, 3)
	holdoutBox := r.Cards[holdoutStep].Boxes[layer.index]
	holdStats := boxStats(layer.frame.rgb, rectOf(holdoutBox, layer.frame))

	for c := 0; c < 3; c++ {
		points := make([]fitPoint, 0, len(r.Cards))
		for s, card := range r.Cards {
			if s == holdoutStep {
				continue
			}
			box := card.Boxes[layer.index]
			stat := boxStats(layer.frame.rgb, rectOf(box, layer.frame))
			points = append(points, fitPoint{
				step: s, x: stat[c].median, y: refStats[s][c].median,
				clipped: stat[c].clipped || refStats[s][c].clipped,
			})
		}
		candidates := fitChannel(points)
		if len(candidates) == 0 {
			fits[c].points = points
			fits[c].report = calibChannelReport{}
			continue
		}
		best := candidates[0]
		// 留出点：本层或参考任一触顶都无法核验。
		hold := fitPoint{x: holdStats[c].median, y: refStats[holdoutStep][c].median,
			clipped: holdStats[c].clipped || refStats[holdoutStep][c].clipped}
		// 证据无法区分的候选（同样多内点）若对留出中灰折算极差超过两码，判歧义。
		spread := 0.0
		for _, cand := range candidates {
			if len(cand.inliers) != len(best.inliers) {
				break
			}
			p := cand.line.predict(hold.x)
			d := math.Abs(p - best.line.predict(hold.x))
			if d > spread {
				spread = d
			}
		}
		fits[c] = channelFit{best: best, all: candidates, points: points, holdout: hold,
			ambiguous: spread > fitTolerance}
	}

	// 三通道内点阶的交集 = 互相支持的卡阶。
	supportSet := map[int]bool{}
	for _, idx := range fits[0].best.inliers {
		supportSet[idx] = true
	}
	for c := 1; c < 3; c++ {
		if len(fits[c].all) == 0 {
			layer.reason = "存在通道无法取得三个支持卡阶"
			return
		}
		next := map[int]bool{}
		for _, idx := range fits[c].best.inliers {
			if supportSet[idx] {
				next[idx] = true
			}
		}
		supportSet = next
	}
	if len(supportSet) < minSupport {
		layer.reason = "三通道互相支持的未触顶卡阶不足三个"
		return
	}

	// 用共同支持阶重新最小二乘拟合，并迭代剔除超过两码的点。
	supportPoints := func(c int) []fitPoint {
		out := make([]fitPoint, 0, len(supportSet))
		for idx := range supportSet {
			out = append(out, fits[c].points[idx])
		}
		return out
	}
	lines := [3]affineLine{}
	for c := 0; c < 3; c++ {
		pts := supportPoints(c)
		line, ok := leastSquares(pts)
		if !ok {
			layer.reason = "共同支持阶拟合退化或增益非正"
			return
		}
		for {
			worst, worstRes := -1, 0.0
			for i, p := range pts {
				if res := math.Abs(line.predict(p.x) - p.y); res > fitTolerance && res > worstRes {
					worst, worstRes = i, res
				}
			}
			if worst < 0 {
				break
			}
			pts = append(pts[:worst], pts[worst+1:]...)
			if len(pts) < minSupport {
				layer.reason = "共同支持阶在两码残差下不足三个"
				return
			}
			line, ok = leastSquares(pts)
			if !ok {
				layer.reason = "共同支持阶拟合退化或增益非正"
				return
			}
		}
		lines[c] = line
	}
	supportCount := 0
	for range supportSet {
		supportCount++
	}

	// 留出中灰核验（只用于核验，从不参与拟合）。
	for c := 0; c < 3; c++ {
		hold := fits[c].holdout
		if hold.clipped {
			layer.reason = "留出中灰触顶，无法核验"
			return
		}
		pred := lines[c].predict(hold.x)
		if math.Abs(pred-hold.y) > fitTolerance {
			layer.reason = "留出中灰折算超出两码核验误差"
			return
		}
		if fits[c].ambiguous {
			layer.reason = "卡面证据存在无法区分且对中灰折算相差超过两码的标定"
			return
		}
		layer.ambiguous[c] = fits[c].ambiguous
	}

	layer.qualified = true
	layer.lines = lines
	layer.support = supportCount
}
