package workbench

import (
	"image"
	"math"
)

type markerMatch struct {
	x, y  float64 // 模板中心在帧中的像素坐标
	score float64
}

// matchTemplate 在查找窗内做归一化互相关（零均值）。窗口中心附近出现的重复刻线不会被优待：
// 全窗逐位移扫描，只接受相关分最高且达标的位置。平局时取位移范数更小的位置，
// 保证与原片顺序无关、结果确定。
func matchTemplate(f gapFrame, win gapWindow, tpl *image.NRGBA) (markerMatch, bool) {
	tw, th := tpl.Bounds().Dx(), tpl.Bounds().Dy()
	tLight := luminance(tpl)
	tMean, tNorm := normalizedTemplate(tLight)
	if tNorm == 0 {
		return markerMatch{}, false
	}
	centered := make([]float64, len(tLight))
	for i, v := range tLight {
		centered[i] = v - tMean
	}
	best := markerMatch{score: math.Inf(-1)}
	bestDist := math.Inf(1)
	found := false
	for y := win.Y; y+th <= win.Y+win.Height; y++ {
		for x := win.X; x+tw <= win.X+win.Width; x++ {
			mean := 0.0
			for j := 0; j < th; j++ {
				for i := 0; i < tw; i++ {
					mean += f.light[(y+j)*f.w+x+i]
				}
			}
			mean /= float64(tw * th)
			num, norm := 0.0, 0.0
			for j := 0; j < th; j++ {
				for i := 0; i < tw; i++ {
					d := f.light[(y+j)*f.w+x+i] - mean
					num += d * centered[j*tw+i]
					norm += d * d
				}
			}
			if norm == 0 {
				continue
			}
			score := num / (math.Sqrt(norm) * tNorm)
			cx, cy := float64(x)+float64(tw)/2, float64(y)+float64(th)/2
			wcx := float64(win.X) + float64(win.Width)/2
			wcy := float64(win.Y) + float64(win.Height)/2
			dist := math.Hypot(cx-wcx, cy-wcy)
			if score > best.score+1e-12 || (math.Abs(score-best.score) <= 1e-12 && dist < bestDist) {
				best = markerMatch{cx, cy, score}
				bestDist = dist
				found = true
			}
		}
	}
	return best, found
}

func normalizedTemplate(light []float64) (mean, norm float64) {
	for _, v := range light {
		mean += v
	}
	mean /= float64(len(light))
	for _, v := range light {
		d := v - mean
		norm += d * d
	}
	return mean, math.Sqrt(norm)
}
