package workbench

import "math"

// maskedMap 是清晰度细节的双积分图：sum 为“合格拉普拉斯响应”之和，
// cnt 为产生该响应的像素数。窗口均值只统计真实纹理像素，
// 缺测本身以及有效/无效边界都不会被算成边缘。
type maskedMap struct {
	width, height int
	sum           []float64
	cnt           []int
}

// focusMapsMasked 为每个焦层构建遮罩感知的局部清晰度积分图。
func focusMapsMasked(stack []frame, masks []*validityMask) []maskedMap {
	out := make([]maskedMap, len(stack))
	for i, f := range stack {
		w, h := f.rgb.Rect.Dx(), f.rgb.Rect.Dy()
		out[i] = buildMaskedMap(f.light, masks[i], w, h)
	}
	return out
}

func buildMaskedMap(data []float64, m *validityMask, w, h int) maskedMap {
	pitch := w + 1
	mm := maskedMap{
		width:  w,
		height: h,
		sum:    make([]float64, pitch*(h+1)),
		cnt:    make([]int, pitch*(h+1)),
	}
	for y := 0; y < h; y++ {
		rowSum := 0.0
		rowCnt := 0
		for x := 0; x < w; x++ {
			i := y*w + x
			// 邻域坐标沿用 detail 的边界钳制约定；边界外不再引入新像素。
			xl, xr := max(0, x-1), min(w-1, x+1)
			yu, yd := max(0, y-1), min(h-1, y+1)
			eligible := m == nil || m.valid[i]
			detail := 0.0
			if eligible && m != nil {
				// 拉普拉斯模板的五个采样点必须全部有效：
				// 否则孔洞/坏像素的极端取值会在边界制造假边缘。
				eligible = m.validAt(xl, y) && m.validAt(xr, y) &&
					m.validAt(x, yu) && m.validAt(x, yd)
			}
			if eligible {
				detail = math.Abs(4*data[i] -
					data[y*w+xl] - data[y*w+xr] -
					data[yu*w+x] - data[yd*w+x])
				rowCnt++
			}
			rowSum += detail
			mm.sum[(y+1)*pitch+(x+1)] = rowSum + mm.sum[y*pitch+(x+1)]
			mm.cnt[(y+1)*pitch+(x+1)] = rowCnt + mm.cnt[y*pitch+(x+1)]
		}
	}
	return mm
}

// read 返回以帧坐标 (x,y) 为中心、半径 r 的窗口内，
// 每像素合格清晰度均值以及参与统计的像素数。
// 窗口虽有缺测，只要还有合格纹理像素就会给出可比的分数。
func (s maskedMap) read(x, y, r int) (score float64, counted int) {
	x0, y0 := max(0, x-r), max(0, y-r)
	x1, y1 := min(s.width, x+r+1), min(s.height, y+r+1)
	p := s.width + 1
	rectSum := s.sum[y1*p+x1] - s.sum[y1*p+x0] - s.sum[y0*p+x1] + s.sum[y0*p+x0]
	rectCnt := s.cnt[y1*p+x1] - s.cnt[y1*p+x0] - s.cnt[y0*p+x1] + s.cnt[y0*p+x0]
	if rectCnt == 0 {
		return 0, 0
	}
	return max(0, rectSum/float64(rectCnt)), rectCnt
}
