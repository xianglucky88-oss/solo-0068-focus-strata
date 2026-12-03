package workbench

import (
	"fmt"
	"math"
	"sort"
)

// calibCurve 是单侧边的离峰偏移—对比响应，偏移取非负并按增序。
type calibCurve struct {
	offset   []float64
	contrast []float64
}

func buildCurves(c calibration) (calibCurve, calibCurve, error) {
	if len(c.Samples[0]) < 2 || len(c.Samples[1]) < 2 {
		return calibCurve{}, calibCurve{}, fmt.Errorf("校样卡每侧至少需要两个实测点")
	}
	var sides [2]calibCurve
	for s := 0; s < 2; s++ {
		pts := c.Samples[s]
		sort.Slice(pts, func(i, j int) bool { return math.Abs(pts[i].Offset) < math.Abs(pts[j].Offset) })
		cv := calibCurve{}
		for _, p := range pts {
			cv.offset = append(cv.offset, math.Abs(p.Offset))
			cv.contrast = append(cv.contrast, p.Contrast)
		}
		// 偏移需严格递增、对比总体随离峰下降。
		for i := 1; i < len(cv.offset); i++ {
			if cv.offset[i] <= cv.offset[i-1] {
				return calibCurve{}, calibCurve{}, fmt.Errorf("校样卡离峰偏移必须严格递增")
			}
			if cv.contrast[i] > cv.contrast[i-1]+0.5 {
				return calibCurve{}, calibCurve{}, fmt.Errorf("校样卡对比应随离峰单调下降")
			}
		}
		sides[s] = cv
	}
	// 峰两侧在半码内相符。
	n := len(sides[0].offset)
	if len(sides[1].offset) != n {
		return calibCurve{}, calibCurve{}, fmt.Errorf("校样卡两侧实测点数必须一致")
	}
	for i := 0; i < n; i++ {
		if math.Abs(sides[0].offset[i]-sides[1].offset[i]) > 1e-9 ||
			math.Abs(sides[0].contrast[i]-sides[1].contrast[i]) > 0.5 {
			return calibCurve{}, calibCurve{}, fmt.Errorf("校样卡峰两侧响应相差超过半码")
		}
	}
	return sides[0], sides[1], nil
}

// interpolateOffset 在单调响应上由对比反解离峰偏移（线性插值）。
// 对比高于近峰点或低于远端点时返回 false。
func (cv calibCurve) interpolateOffset(contrast float64) (float64, bool) {
	if contrast > cv.contrast[0] || contrast < cv.contrast[len(cv.contrast)-1] {
		return 0, false
	}
	for i := 1; i < len(cv.contrast); i++ {
		if contrast <= cv.contrast[i-1] && contrast >= cv.contrast[i] {
			span := cv.contrast[i-1] - cv.contrast[i]
			if span <= 1e-12 {
				return cv.offset[i-1], true
			}
			frac := (cv.contrast[i-1] - contrast) / span
			return cv.offset[i-1] + frac*(cv.offset[i]-cv.offset[i-1]), true
		}
	}
	return 0, false
}

type obsPoint struct {
	planeID  string
	z        float64
	contrast float64
	offset   float64
	side     string
	valid    bool
	reason   string
}

// evaluateWindow 对单个条纹窗汇总各片读数并判定焦高与状态。
func evaluateWindow(win windowSpec, obs []obsPoint, curve calibCurve, peakTol, gapLimit float64) (windowResult, *float64) {
	res := windowResult{ID: win.ID, PeakZ: win.PeakZ, Status: "unknown"}
	valid := make([]obsPoint, 0, len(obs))
	for _, o := range obs {
		info := observationInfo{PlaneID: o.planeID, Z: o.z, Contrast: o.contrast, Side: o.side, Valid: o.valid}
		if !o.valid {
			info.Reason = o.reason
		} else {
			off, ok := curve.interpolateOffset(o.contrast)
			if !ok {
				info.Valid = false
				info.Reason = "对比落在校样卡量程外"
			} else {
				info.Offset = off
				o.offset = off
				valid = append(valid, o)
			}
		}
		res.Observations = append(res.Observations, info)
	}
	if len(valid) < 2 {
		res.Status = "lack"
		return res, nil
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i].z < valid[j].z })
	// 有效观测需覆盖峰两侧。
	below, above := false, false
	for _, o := range valid {
		if o.z < win.PeakZ {
			below = true
		}
		if o.z > win.PeakZ {
			above = true
		}
	}
	if !below || !above {
		res.Status = "lack"
		return res, nil
	}
	// 相邻有效观测间隔过大时不能跨过该间隔推断焦高。
	for i := 1; i < len(valid); i++ {
		gap := valid[i].z - valid[i-1].z
		if gap > gapLimit && valid[i-1].z < win.PeakZ && win.PeakZ < valid[i].z {
			res.Status = "lack"
			return res, nil
		}
	}
	// 竞争峰优先判定：存在两个被有效观测夹出、彼此接近的局部极大时，
	// 峰位无法唯一确定，标为多峰且不计入已知长度。
	if hasCompetingPeak(valid) {
		res.Status = "multipeak"
		return res, nil
	}
	// 独立拟合峰位：取对比最高的有效观测，再用左右相邻档做抛物线顶点细化。
	best := 0
	for i, o := range valid {
		if o.contrast > valid[best].contrast {
			best = i
		}
	}
	peakEst := valid[best].z
	if best > 0 && best < len(valid)-1 {
		cl, cm, cr := valid[best-1].contrast, valid[best].contrast, valid[best+1].contrast
		denom := cl - 2*cm + cr
		if math.Abs(denom) > 1e-12 {
			// 等间距三档的抛物线顶点偏移（单位为档间距）。
			delta := 0.5 * (cl - cr) / denom
			peakEst = valid[best].z + delta*(valid[best+1].z-valid[best].z)
		}
	}
	res.PeakError = math.Abs(peakEst - win.PeakZ)
	if res.PeakError > peakTol+1e-9 {
		res.Status = "lack"
		return res, nil
	}
	// 焦高取独立实测峰位所在的 Z（与提供的实体峰位误差 ≤ 0.10 μm）。
	focus := peakEst
	res.FocusZ = &focus
	res.Status = "known"
	return res, &focus
}

// hasCompetingPeak 检测是否存在无法排除的竞争峰：
// 两个被有效观测夹出的局部极大（含观测序列两端的单侧峰），
// 且次高极大与主峰对比差在 2 码以内、各自有独立 Z 支撑。
func hasCompetingPeak(sorted []obsPoint) bool {
	var maxima []obsPoint
	isLocalMax := func(i int) bool {
		left := i == 0 || sorted[i].contrast >= sorted[i-1].contrast
		right := i == len(sorted)-1 || sorted[i].contrast >= sorted[i+1].contrast
		return left && right
	}
	// 平台型极大只保留一个代表点，避免重复计数。
	for i := 0; i < len(sorted); i++ {
		if !isLocalMax(i) {
			continue
		}
		if len(maxima) > 0 && maxima[len(maxima)-1].contrast == sorted[i].contrast {
			continue
		}
		maxima = append(maxima, sorted[i])
	}
	if len(maxima) < 2 {
		return false
	}
	top := maxima[0]
	for _, m := range maxima[1:] {
		if m.contrast > top.contrast {
			top = m
		}
	}
	for _, m := range maxima {
		if m.z != top.z && top.contrast-m.contrast <= 2.0 {
			return true
		}
	}
	return false
}
