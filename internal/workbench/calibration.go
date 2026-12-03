package workbench

import (
	"fmt"
	"image"
	"math"
)

// channelResponse 保存一种染色在两个观测通道上的线性斜率。
type channelResponse struct {
	red, green float64
}

// linearModel 是校准得到的双通道线性串色模型：
//
//	观测R = darkR + rr*红强度 + gr*绿强度
//	观测G = darkG + rg*红强度 + gg*绿强度
type linearModel struct {
	darkR, darkG float64
	red          channelResponse // rr, rg
	green        channelResponse // gr, gg
	det          float64
	report       CalibReport
}

// regionSamples 在指定帧（原片像素坐标）上收集校准区内的 R、G 码值。
// 区域与画面求交，返回交点内全部样点；任一 RGB 通道出现饱和样点即拒绝，
// 因为饱和破坏线性码值前提，整组数据不能用于定量校准。
func regionSamples(f frame, region CalibRegion) (rs, gs []float64, rect image.Rectangle, err error) {
	bounds := f.rgb.Rect
	rect = image.Rect(region.X, region.Y, region.X+region.Width, region.Y+region.Height)
	if !rect.In(bounds) {
		inter := rect.Intersect(bounds)
		if inter.Empty() {
			return nil, nil, rect, fmt.Errorf("校准区 %v 超出原片范围 %v", rect, bounds)
		}
		rect = inter
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			p := f.rgb.NRGBAAt(x, y)
			if p.R == 255 || p.G == 255 || p.B == 255 {
				return nil, nil, rect, fmt.Errorf("校准区 (%d,%d) 存在饱和样点，不能用于定量校准", x, y)
			}
			rs = append(rs, float64(p.R))
			gs = append(gs, float64(p.G))
		}
	}
	return rs, gs, rect, nil
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// fitCalibration 用参考帧上的暗场、纯红、纯绿校准区确定线性响应。
// 两个颜色响应无法区分（矩阵接近奇异）时返回错误，本组数据不发布成品。
func fitCalibration(ref frame, cal Calibration) (linearModel, error) {
	if err := validateCalibration(ref.rgb.Rect, cal); err != nil {
		return linearModel{}, err
	}
	darkR, darkG, nDark, err := regionMeans(ref, cal.Dark)
	if err != nil {
		return linearModel{}, fmt.Errorf("暗场区：%w", err)
	}
	pureRedR, pureRedG, nRed, err := regionMeans(ref, cal.Red)
	if err != nil {
		return linearModel{}, fmt.Errorf("纯红校准区：%w", err)
	}
	pureGreenR, pureGreenG, nGreen, err := regionMeans(ref, cal.Green)
	if err != nil {
		return linearModel{}, fmt.Errorf("纯绿校准区：%w", err)
	}
	if nDark < 4 || nRed < 4 || nGreen < 4 {
		return linearModel{}, fmt.Errorf("校准区有效样点不足，暗场、纯红、纯绿每组至少需要 4 个样点")
	}
	redLevel := cal.Red.Intensity
	if redLevel <= 0 {
		return linearModel{}, fmt.Errorf("纯红校准区必须给出已知的正强度码值")
	}
	greenLevel := cal.Green.Intensity
	if greenLevel <= 0 {
		return linearModel{}, fmt.Errorf("纯绿校准区必须给出已知的正强度码值")
	}

	rr := (pureRedR - darkR) / redLevel
	rg := (pureRedG - darkG) / redLevel
	gr := (pureGreenR - darkR) / greenLevel
	gg := (pureGreenG - darkG) / greenLevel

	// 物理上自响应必须为正且占主导；否则数据与模型假设矛盾。
	if rr <= 0 || gg <= 0 {
		return linearModel{}, fmt.Errorf("本组无法定量合成：颜色自响应非正，校准数据与线性模型矛盾")
	}
	det := rr*gg - rg*gr
	// 行列式相对自响应过小意味着两种染色在 R/G 上的方向几乎共线，无法区分。
	scale := rr * gg
	if math.Abs(det) < 0.05*scale {
		return linearModel{}, fmt.Errorf("本组无法定量合成：红绿响应无法区分（相对行列式 %.4f）", det/scale)
	}

	model := linearModel{
		darkR: darkR, darkG: darkG,
		red:   channelResponse{rr, rg},
		green: channelResponse{gr, gg},
		det:   det,
	}
	model.report = CalibReport{
		Dark:          [2]float64{darkR, darkG},
		RedResponse:   [2]float64{rr, rg},
		GreenResponse: [2]float64{gr, gg},
		Determinant:   det,
		Samples:       nRed + nGreen,
	}
	model.report.Residual = model.residual(ref, cal)
	return model, nil
}

func regionMeans(f frame, region CalibRegion) (r, g float64, n int, err error) {
	rs, gs, _, err := regionSamples(f, region)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(rs) == 0 {
		return 0, 0, 0, fmt.Errorf("校准区没有有效样点")
	}
	return mean(rs), mean(gs), len(rs), nil
}

// residual 把校准区均值代回模型，报告最大往返重建残差（码值）。
func (m linearModel) residual(ref frame, cal Calibration) float64 {
	type pair struct{ r, g float64 }
	got := []pair{}
	for _, region := range []CalibRegion{cal.Dark, cal.Red, cal.Green} {
		r, g, _, err := regionMeans(ref, region)
		if err != nil {
			return math.NaN()
		}
		got = append(got, pair{r, g})
	}
	levels := [][2]float64{{0, 0}, {cal.Red.Intensity, 0}, {0, cal.Green.Intensity}}
	worst := 0.0
	for i, level := range levels {
		predR := m.darkR + m.red.red*level[0] + m.green.red*level[1]
		predG := m.darkG + m.red.green*level[0] + m.green.green*level[1]
		worst = math.Max(worst, math.Abs(predG-got[i].g))
		worst = math.Max(worst, math.Abs(predR-got[i].r))
	}
	return worst
}

// unmix 由单个像素的观测 R、G 码值反解红、绿染色的线性强度。
// 结果钳制到 8 位码值范围，返回浮点强度供清晰度计算与定量输出共用。
func (m linearModel) unmix(observedR, observedG float64) (red, green float64) {
	dr := observedR - m.darkR
	dg := observedG - m.darkG
	red = (m.green.green*dr - m.green.red*dg) / m.det
	green = (m.red.red*dg - m.red.green*dr) / m.det
	if red < 0 {
		red = 0
	}
	if green < 0 {
		green = 0
	}
	if red > 255 {
		red = 255
	}
	if green > 255 {
		green = 255
	}
	return red, green
}

func validateCalibration(bounds image.Rectangle, cal Calibration) error {
	regions := map[string]CalibRegion{"暗场": cal.Dark, "纯红": cal.Red, "纯绿": cal.Green}
	seen := map[image.Rectangle]string{}
	for name, region := range regions {
		if region.Width <= 0 || region.Height <= 0 {
			return fmt.Errorf("%s校准区必须给出正的宽高", name)
		}
		rect := image.Rect(region.X, region.Y, region.X+region.Width, region.Y+region.Height)
		if !rect.In(bounds) {
			return fmt.Errorf("%s校准区 %v 超出原片范围 %v", name, rect, bounds)
		}
		for otherRect, otherName := range seen {
			if rect.Overlaps(otherRect) {
				return fmt.Errorf("%s校准区与%s校准区重叠", name, otherName)
			}
		}
		seen[rect] = name
	}
	return nil
}
