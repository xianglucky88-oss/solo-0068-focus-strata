package workbench

import (
	"fmt"
	"image"
	"math"
	"sort"
)

// MarkerBox 是操作者在某张原片上就某个同名标记框出的查找范围。
// 框只限定搜索区域，标记实际位置可以偏离框中心。
type MarkerBox struct {
	Plane  string `json:"plane"`
	Name   string `json:"name"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// MarkerPoint 是匹配后在某张原片上定位到的标记中心（亚像素）。
type MarkerPoint struct {
	Plane string  `json:"plane"`
	Name  string  `json:"name"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

func (b MarkerBox) rect() image.Rectangle {
	return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
}

// minMarkerNCC 低于该 NCC 时认为框内没有可靠的同名标记。
const minMarkerNCC = 0.55

// markerEdge 是两张原片上一对同名观察框匹配得到的证据。
type markerEdge struct {
	a, b   int // 原片下标，a < b
	name   string
	pa, pb MarkerPoint
	dx, dy float64 // b 相对 a 的内容位移（center_b - center_a）
	ncc    float64
}

// matchPair 在两张原片间匹配同一个标记。
//
// 模板取自 A 的框中心半区，再拿这块真实图案到 B 的框内搜索，因此
// 匹配到的相对位移只取决于图案本身，与两个框各自的中心位置无关
// （框只要把标记包含在内即可）。返回两张图上的标记中心（亚像素）。
func matchPair(lightA []float64, boxA image.Rectangle, lightB []float64, w, h int, boxB image.Rectangle) (caX, caY, cbX, cbY, score float64, err error) {
	if !boxA.In(image.Rect(0, 0, w, h)) || !boxB.In(image.Rect(0, 0, w, h)) {
		return 0, 0, 0, 0, 0, fmt.Errorf("标记框超出原片边界")
	}
	if boxA.Dx() < 6 || boxA.Dy() < 6 || boxB.Dx() < 6 || boxB.Dy() < 6 {
		return 0, 0, 0, 0, 0, fmt.Errorf("标记框至少需要 6 × 6 像素")
	}
	tw, th := boxA.Dx()/2, boxA.Dy()/2
	if tw < 3 || th < 3 {
		return 0, 0, 0, 0, 0, fmt.Errorf("标记框过小，无法提取模板")
	}
	ax0 := boxA.Min.X + (boxA.Dx()-tw)/2
	ay0 := boxA.Min.Y + (boxA.Dy()-th)/2
	n := float64(tw * th)
	var tSum, tSum2 float64
	for ty := 0; ty < th; ty++ {
		for tx := 0; tx < tw; tx++ {
			v := lightA[(ay0+ty)*w+ax0+tx]
			tSum += v
			tSum2 += v * v
		}
	}
	tMean := tSum / n
	tVar := tSum2/n - tMean*tMean
	if tVar < 1e-8 {
		return 0, 0, 0, 0, 0, fmt.Errorf("模板缺少纹理，无法定位标记")
	}
	tStd := math.Sqrt(tVar)
	type hit struct {
		x, y int
		ncc  float64
	}
	best := hit{ncc: -2}
	nccBetween := func(sx, sy int) float64 {
		var sSum, sSum2, cross float64
		for ty := 0; ty < th; ty++ {
			rowA := (ay0+ty)*w + ax0
			rowB := (sy+ty)*w + sx
			for tx := 0; tx < tw; tx++ {
				tv := lightA[rowA+tx] - tMean
				sv := lightB[rowB+tx]
				sSum += sv
				sSum2 += sv * sv
				cross += tv * sv
			}
		}
		sMean := sSum / n
		sVar := sSum2/n - sMean*sMean
		if sVar < 1e-10 {
			return -2
		}
		return cross / (n * tStd * math.Sqrt(sVar))
	}
	for sy := boxB.Min.Y; sy+th <= boxB.Max.Y; sy++ {
		for sx := boxB.Min.X; sx+tw <= boxB.Max.X; sx++ {
			if ncc := nccBetween(sx, sy); ncc > best.ncc {
				best = hit{sx, sy, ncc}
			}
		}
	}
	if best.ncc < minMarkerNCC {
		return 0, 0, 0, 0, best.ncc, fmt.Errorf("标记匹配置信度 %.2f 过低，框内找不到可靠同名标记", best.ncc)
	}
	// 一维抛物线亚像素求精（整数模板原点为参考，平移场景下无偏）。
	fit := func(ox, oy int) float64 {
		sx, sy := best.x+ox, best.y+oy
		if sx < boxB.Min.X || sx+tw > boxB.Max.X || sy < boxB.Min.Y || sy+th > boxB.Max.Y {
			return best.ncc
		}
		return nccBetween(sx, sy)
	}
	subX := subpeak(fit(-1, 0), best.ncc, fit(1, 0))
	subY := subpeak(fit(0, -1), best.ncc, fit(0, 1))
	caX = float64(ax0) + float64(tw)/2
	caY = float64(ay0) + float64(th)/2
	cbX = float64(best.x) + subX + float64(tw)/2
	cbY = float64(best.y) + subY + float64(th)/2
	return caX, caY, cbX, cbY, best.ncc, nil
}

// subpeak 对一维三点做抛物线极值，返回相对中心的偏移并夹到 [-1,1]。
func subpeak(vm, v0, vp float64) float64 {
	d := 2*v0 - vm - vp
	if math.Abs(d) < 1e-12 {
		return 0
	}
	return clamp1(0.5 * (vm - vp) / d)
}

func clamp1(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

// buildMarkerEdges 把每个同名标记在各原片上的观察框两两匹配，得到图边。
// 每对都以下标较小的原片为模板来源，保证结果与框中心抖动无关。
func buildMarkerEdges(stack []frame, boxes []MarkerBox) ([]markerEdge, []MarkerPoint, error) {
	index := map[string]int{}
	for i, f := range stack {
		index[f.name] = i
	}
	groups := map[string][]MarkerBox{}
	var order []string
	seenGroup := map[string]bool{}
	seenObs := map[string]bool{}
	for _, b := range boxes {
		if _, ok := index[b.Plane]; !ok {
			return nil, nil, fmt.Errorf("标记 %q 引用了不存在的原片 %q", b.Name, b.Plane)
		}
		key := b.Plane + "\x00" + b.Name
		if seenObs[key] {
			return nil, nil, fmt.Errorf("原片 %q 上的标记 %q 重复框选", b.Plane, b.Name)
		}
		seenObs[key] = true
		if !seenGroup[b.Name] {
			seenGroup[b.Name] = true
			order = append(order, b.Name)
		}
		groups[b.Name] = append(groups[b.Name], b)
	}
	edges := []markerEdge{}
	pointSeen := map[string]bool{}
	points := []MarkerPoint{}
	addPoint := func(p MarkerPoint) {
		k := p.Plane + "\x00" + p.Name
		if !pointSeen[k] {
			pointSeen[k] = true
			points = append(points, p)
		}
	}
	for _, name := range order {
		obs := map[int]MarkerBox{}
		for _, b := range groups[name] {
			obs[index[b.Plane]] = b
		}
		planes := make([]int, 0, len(obs))
		for pi := range obs {
			planes = append(planes, pi)
		}
		sort.Ints(planes)
		if len(planes) < 2 {
			return nil, nil, fmt.Errorf("标记 %q 至少需要在两张原片上框选，才能构成同名配对", name)
		}
		w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
		for i := 1; i < len(planes); i++ {
			for j := 0; j < i; j++ {
				a, b := planes[j], planes[i]
				caX, caY, cbX, cbY, ncc, err := matchPair(
					stack[a].light, obs[a].rect(), stack[b].light, w, h, obs[b].rect())
				if err != nil {
					return nil, nil, fmt.Errorf("标记 %q（%s↔%s）：%w", name, stack[a].name, stack[b].name, err)
				}
				pa := MarkerPoint{stack[a].name, name, caX, caY}
				pb := MarkerPoint{stack[b].name, name, cbX, cbY}
				addPoint(pa)
				addPoint(pb)
				edges = append(edges, markerEdge{
					a: a, b: b, name: name, pa: pa, pb: pb,
					dx: cbX - caX, dy: cbY - caY, ncc: ncc,
				})
			}
		}
	}
	if len(edges) == 0 {
		return nil, nil, fmt.Errorf("每个标记至少需要在两张原片上框选，才能构成同名配对")
	}
	return edges, points, nil
}
