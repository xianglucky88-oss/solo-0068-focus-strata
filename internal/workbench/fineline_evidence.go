package workbench

import (
	"image"
	"math"
)

// 清晰证据的最小领先幅度：半级灰度，低于此值视为证据不足。
const minClearMargin = 0.5 / 255

// 细线区矩形（裁切前参考坐标）：中心段加两侧取样范围。
func regionRect(g lineRegion) image.Rectangle {
	if g.Axis == "h" {
		return image.Rect(g.X, g.Y-g.Range, g.X+g.Length, g.Y+g.Range+1)
	}
	return image.Rect(g.X-g.Range, g.Y, g.X+g.Range+1, g.Y+g.Length)
}

// 线芯相对线中心的偏移范围（含端点）。
func coreOffsets(width int) (lo, hi int) {
	return -((width - 1) / 2), width / 2
}

func regionPoint(g lineRegion, t, o int) (x, y int) {
	if g.Axis == "h" {
		return g.X + t, g.Y + o
	}
	return g.X + o, g.Y + t
}

func offsetOf(g lineRegion, p offset) (t, o int) {
	if g.Axis == "h" {
		return p.X - g.X, p.Y - g.Y
	}
	return p.Y - g.Y, p.X - g.X
}

// 亮纹像素须落在线芯内、中心段上。
func pointInCore(g lineRegion, p offset) bool {
	t, o := offsetOf(g, p)
	lo, hi := coreOffsets(g.Width)
	return t >= 0 && t < g.Length && o >= lo && o <= hi
}

// 背景像素须落在两侧取样范围内、线芯之外。
func pointInSides(g lineRegion, p offset) bool {
	t, o := offsetOf(g, p)
	lo, hi := coreOffsets(g.Width)
	if t < 0 || t >= g.Length || o < -g.Range || o > g.Range {
		return false
	}
	return o < lo || o > hi
}

type regionEval struct {
	main     int
	evidence []float64
	ok       bool
	reason   string
}

// 评判一个焦度半径：只在该半径与标注范围内取横向对比，要求同一层以清晰优势覆盖整段。
func evalRegion(stack []frame, box image.Rectangle, g lineRegion, radius int) regionEval {
	lo, hi := coreOffsets(g.Width)
	if g.Range <= hi || g.Range <= -lo {
		return regionEval{reason: "线边超出取样范围"}
	}
	if !regionRect(g).In(box) {
		return regionEval{reason: "对齐后所需的边样本不全"}
	}
	profiles := make([][]float64, len(stack))
	for i, f := range stack {
		profiles[i] = contrastProfile(f, g, lo, hi)
	}
	evidence := make([]float64, len(stack))
	main := -1
	for t := 0; t < g.Length; t++ {
		t0, t1 := max(0, t-radius), min(g.Length-1, t+radius)
		best, second := -1.0, -1.0
		winner := -1
		for i, profile := range profiles {
			mean := 0.0
			for k := t0; k <= t1; k++ {
				mean += profile[k]
			}
			mean /= float64(t1 - t0 + 1)
			evidence[i] += mean
			if mean > best {
				second, best, winner = best, mean, i
			} else if mean > second {
				second = mean
			}
		}
		if best-second <= minClearMargin {
			return regionEval{reason: "证据不足"}
		}
		if main < 0 {
			main = winner
		} else if winner != main {
			return regionEval{reason: "没有一层覆盖整段"}
		}
	}
	for i := range evidence {
		evidence[i] /= float64(g.Length)
	}
	return regionEval{main: main, evidence: evidence, ok: true}
}

// 沿线每个位置的横向对比：线芯均值减两侧背景均值（对齐后的该层坐标）。
func contrastProfile(f frame, g lineRegion, lo, hi int) []float64 {
	w := f.rgb.Rect.Dx()
	profile := make([]float64, g.Length)
	for t := 0; t < g.Length; t++ {
		core, sides := 0.0, 0.0
		nc, ns := 0, 0
		for o := -g.Range; o <= g.Range; o++ {
			x, y := regionPoint(g, t, o)
			v := f.light[(y+f.shift.Y)*w+x+f.shift.X]
			if o >= lo && o <= hi {
				core += v
				nc++
			} else {
				sides += v
				ns++
			}
		}
		profile[t] = math.Abs(core/float64(nc) - sides/float64(ns))
	}
	return profile
}

// 区内恒定混合比例：按整段证据以加权强度为指数归一，无有效证据的层不参与。
// 主层证据最强故比例最大；有两层有效证据时两者均大于零；证据不变时强度越大主层占比越高。
func lineWeights(evidence []float64, main int, strength float64) []float64 {
	top := evidence[main]
	if top <= 0 {
		return nil
	}
	out := make([]float64, len(evidence))
	total := 0.0
	for i, e := range evidence {
		if e <= 0 {
			continue
		}
		out[i] = math.Pow(e/top, strength)
		total += out[i]
	}
	if total == 0 {
		return nil
	}
	for i := range out {
		out[i] /= total
	}
	return out
}

func weightReports(stack []frame, weights []float64) []weightReport {
	var out []weightReport
	for i, w := range weights {
		if w > 0 {
			out = append(out, weightReport{stack[i].name, w})
		}
	}
	return out
}
