package workbench

import (
	"image"
	"math"
)

// extractProfile 在合成图（参考格）上沿条纹法向穿过实体中心取亮度剖面。
// 采样长度直接按微米折算成参考格像素，得到的是物理距离序列。
func extractProfile(photo *image.NRGBA, g referenceGrid, e proofEntity) (distUm, profile []float64) {
	cx, cy := physicalToGrid(g, e.CenterXUm, e.CenterYUm)
	lengthUm := min(e.SizeXUm, e.SizeYUm) * 0.9
	steps := int(math.Floor(lengthUm / g.pitch))
	if steps < 4 {
		steps = 4
	}
	for k := -steps; k <= steps; k++ {
		d := float64(k) * g.pitch
		var gx, gy float64
		if e.Orientation == "vertical" {
			gx, gy = cx+float64(k), cy // 沿实体 X 横穿竖纹
		} else {
			gx, gy = cx, cy+float64(k) // 沿实体 Y 横穿横纹
		}
		ix := max(0, min(g.w-1, int(math.Round(gx))))
		iy := max(0, min(g.h-1, int(math.Round(gy))))
		c := photo.NRGBAAt(ix, iy)
		lum := (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
		distUm = append(distUm, d)
		profile = append(profile, lum)
	}
	return distUm, profile
}

func physicalToGrid(g referenceGrid, x, y float64) (float64, float64) {
	return (x-g.originX)/g.pitch - 0.5, (y-g.originY)/g.pitch - 0.5
}

// measurePeriod 用自相关第一峰估计剖面周期（单位：剖面自身的微米距离）。
func measurePeriod(dist, profile []float64, pitchUm float64) float64 {
	n := len(profile)
	if n < 6 {
		return 0
	}
	mean := 0.0
	for _, v := range profile {
		mean += v
	}
	mean /= float64(n)
	acf := make([]float64, n)
	for lag := 0; lag < n; lag++ {
		var s float64
		for i := 0; i+lag < n; i++ {
			s += (profile[i] - mean) * (profile[i+lag] - mean)
		}
		acf[lag] = s
	}
	if acf[0] <= 1e-12 {
		return 0
	}
	// 先越过零交叉，再取之后的第一个局部极大值。
	lag := 1
	for lag < n-1 && acf[lag] > 0 {
		lag++
	}
	for lag < n-2 && !(acf[lag] > acf[lag-1] && acf[lag] >= acf[lag+1]) {
		lag++
	}
	if lag >= n-2 {
		return 0
	}
	// 抛物线插值得到亚像素级峰位，再换算成微米。
	denom := acf[lag-1] - 2*acf[lag] + acf[lag+1]
	shift := 0.0
	if math.Abs(denom) > 1e-15 {
		shift = 0.5 * (acf[lag-1] - acf[lag+1]) / denom
	}
	return (float64(lag) + shift) * pitchUm
}

// measureWidth 估计单条亮纹/暗纹的平均宽度。等占空比方波中一个完整周期
// 包含亮段与暗段各一次，宽度取实测周期的一半；过零（过均值）次数仅用于
// 校验剖面确实在周期性切换，防止把平缓背景误判成条纹。
func measureWidth(dist, profile []float64, periodUm float64) float64 {
	if periodUm <= 0 || len(profile) < 4 {
		return 0
	}
	mean := 0.0
	for _, v := range profile {
		mean += v
	}
	mean /= float64(len(profile))
	crossings := 0
	for i := 1; i < len(profile); i++ {
		if (profile[i-1]-mean)*(profile[i]-mean) < 0 {
			crossings++
		}
	}
	if crossings < 2 {
		return 0
	}
	return periodUm / 2
}

// runProbes 在合成结果上对每个校样实体执行探针测量，并汇总各层焦度、
// 闸门排除情况与观察范围缩放时的择层变化。
func runProbes(photo *image.NRGBA, g referenceGrid, layers []sampling,
	lights [][]float64, proof proof, observationUm float64,
	sharpness float64) []probeReport {

	reports := make([]probeReport, 0, len(proof.Entities))
	sweepScales := []float64{4.0, 2.0, 1.0, 0.5}
	for _, e := range proof.Entities {
		rep := probeReport{
			Entity: e.Name, CenterXUm: e.CenterXUm, CenterYUm: e.CenterYUm,
			Orientation: e.Orientation, AnnotatedPitchUm: e.PitchUm,
		}
		dist, profile := extractProfile(photo, g, e)
		rep.MeasuredPitchUm = measurePeriod(dist, profile, g.pitch)
		rep.MeasuredWidthUm = measureWidth(dist, profile, rep.MeasuredPitchUm)

		energies := make([]float64, len(layers))
		allowed := make([]bool, len(layers))
		focuses := make([]entityFocus, len(layers))
		for p, s := range layers {
			f := evalEntityFocus(s, lights[p], e, observationUm)
			focuses[p] = f
			allowed[p] = f.eligible
			energies[p] = f.energy
			if !f.eligible {
				rep.ExcludedByGate = append(rep.ExcludedByGate, s.plane.Name)
			}
			rep.Scores = append(rep.Scores, layerScore{
				Layer: s.plane.Name, Eligible: f.eligible,
				WavelengthPx: f.wavelengthPx, Energy: f.energy,
				RawDetail: f.rawDetail,
			})
		}
		w := softmaxWeights(energies, allowed, sharpness)
		for i := range rep.Scores {
			rep.Scores[i].Weight = w[i]
		}
		rep.WinnerLayer = layers[argMaxWeight(w)].plane.Name

		// 观察范围缩放：缩小到细纹尺度时，可解析闸门不变，但窗口能量
		// 占比变化会让真实细纹的择层更明确；不可解析层在所有尺度上都被排除。
		for _, scale := range sweepScales {
			obs := observationUm * scale
			row := sweepRow{ObservationUm: obs}
			scE := make([]float64, len(layers))
			al := make([]bool, len(layers))
			for p, s := range layers {
				f := evalEntityFocus(s, lights[p], e, obs)
				al[p] = f.eligible
				scE[p] = f.energy
				row.Scores = append(row.Scores, layerScore{
					Layer: s.plane.Name, Eligible: f.eligible,
					WavelengthPx: f.wavelengthPx, Energy: f.energy,
					RawDetail: f.rawDetail,
				})
			}
			ww := softmaxWeights(scE, al, sharpness)
			for i := range row.Scores {
				row.Scores[i].Weight = ww[i]
			}
			row.Winner = layers[argMaxWeight(ww)].plane.Name
			rep.Sweep = append(rep.Sweep, row)
		}
		reports = append(reports, rep)
	}
	return reports
}
