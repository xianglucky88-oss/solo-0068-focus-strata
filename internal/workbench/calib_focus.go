package workbench

import (
	"math"
)

// gaborKernel 构造一维偶对称 Gabor 核：高斯包络乘以余弦。
// wavelengthPx 是目标条纹在该层采样轴上折合的像素周期；
// 带宽固定约一个倍频程（sigma = wavelength / pi），对目标周期有选择性。
func gaborKernel(wavelengthPx float64) []float64 {
	sigma := wavelengthPx / math.Pi
	half := int(math.Ceil(2.5 * sigma))
	k := make([]float64, 2*half+1)
	k0 := 2 * math.Pi / wavelengthPx
	var norm float64
	for n := -half; n <= half; n++ {
		v := math.Exp(-0.5*math.Pow(float64(n)/sigma, 2)) * math.Cos(k0*float64(n))
		k[n+half] = v
		norm += v
	}
	// 去掉直流分量，保证均匀区域能量为零。
	norm /= float64(len(k))
	for i := range k {
		k[i] -= norm
	}
	return k
}

// convolve1D 对 data 沿水平（axis="x"）或垂直（axis="y"）做零均值相关，边界夹紧。
func convolve1D(data []float64, w, h int, kernel []float64, axis string) []float64 {
	out := make([]float64, w*h)
	half := len(kernel) / 2
	at := func(x, y int) float64 { return data[y*w+x] }
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var acc float64
			for n := -half; n <= half; n++ {
				kv := kernel[n+half]
				if axis == "x" {
					xx := max(0, min(w-1, x+n))
					acc += kv * at(xx, y)
				} else {
					yy := max(0, min(h-1, y+n))
					acc += kv * at(x, yy)
				}
			}
			out[y*w+x] = acc
		}
	}
	return out
}

// bandpassEnergy 在一层原片上按指定实体方向做 Gabor 带通，返回每像素的
// 响应平方（即该方向、目标周期的细节能量）。
// normalImageAxis 返回实体法向在该层图像上落在哪个采样轴。
// 竖纹法向是实体 X，横纹法向是实体 Y；换轴时图像轴归属对调。
func normalImageAxis(s sampling, orientation string) string {
	normalPhys := "x"
	if orientation == "horizontal" {
		normalPhys = "y"
	}
	if s.plane.AxesSwapped {
		if normalPhys == "x" {
			return "y"
		}
		return "x"
	}
	return normalPhys
}

// wavelengthPx 把校样标注的物理线距换算成某层图像轴上的像素周期。
// 这里必须使用标定后的物理步距，不能套用参考格像素距离。
func wavelengthPx(s sampling, e proofEntity) float64 {
	axis := "x"
	if e.Orientation == "horizontal" {
		axis = "y"
	}
	return e.PitchUm / s.physicalPitch(axis)
}

// eligible 判断该层在物理上能否解析这条条纹（奈奎斯特 + 安全余量）。
// 不可解析的层不允许用它的混叠响应参与焦度得分与加权。
func eligible(s sampling, e proofEntity) (bool, float64) {
	lam := wavelengthPx(s, e)
	return lam >= minWavelengthPx, lam
}

// entityFocus 计算一层在某条纹实体上的带通焦度。
// 观察范围（微米）按该层自身步距换算成图像窗口，窗口中心由实体物理
// 中心经标定关系定位，全程不引用参考格的像素尺寸。
type entityFocus struct {
	eligible     bool
	wavelengthPx float64
	energy       float64 // 窗口内带通能量均值（亮度归一化）
	rawDetail    float64 // 同窗口的原始梯度细节，仅用于审计，不参与加权
}

func evalEntityFocus(s sampling, light []float64, e proofEntity, observationUm float64) entityFocus {
	ok, lam := eligible(s, e)
	res := entityFocus{eligible: ok, wavelengthPx: lam}
	ix, iy := s.toImage(e.CenterXUm, e.CenterYUm)
	cx, cy := int(math.Round(ix)), int(math.Round(iy))
	axis := normalImageAxis(s, e.Orientation)
	// 观察窗口在两个实体轴上的半径（像素），分别按该轴物理步距换算，
	// 而不是套用参考格的像素半径。
	rx := int(math.Ceil(observationUm / 2 / s.physicalPitch("x")))
	ry := int(math.Ceil(observationUm / 2 / s.physicalPitch("y")))
	x0, y0 := max(1, cx-rx), max(1, cy-ry)
	x1, y1 := min(s.w-2, cx+rx), min(s.h-2, cy+ry)
	if x1 <= x0 || y1 <= y0 {
		return res
	}
	// 原始细节能量（带闸门审计用途）：沿条纹法向的一阶差分平方。
	var raw float64
	var nRaw int
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if axis == "x" {
				raw += math.Pow(light[y*s.w+x+1]-light[y*s.w+x-1], 2)
			} else {
				raw += math.Pow(light[(y+1)*s.w+x]-light[(y-1)*s.w+x], 2)
			}
			nRaw++
		}
	}
	res.rawDetail = raw / float64(max(1, nRaw))
	if !ok {
		// 不可解析层：带通焦度强制为零，交错产生的假细条无法抬高得分。
		return res
	}
	kernel := gaborKernel(lam)
	filtered := convolve1D(light, s.w, s.h, kernel, axis)
	var energy, mean float64
	var n int
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			energy += filtered[y*s.w+x] * filtered[y*s.w+x]
			mean += light[y*s.w+x]
			n++
		}
	}
	if n == 0 {
		return res
	}
	mean /= float64(n)
	// 用平均亮度归一化，避免不同曝光层仅凭对比度占优。
	res.energy = energy / float64(n) / max(1e-6, mean*mean)
	return res
}

// tenengradMap 计算一层的通用清晰度（Sobel 梯度平方），用于没有条纹
// 标注的背景区域；它不做周期选择，因此背景不会被混叠条纹误导。
func tenengradMap(light []float64, w, h int) []float64 {
	out := make([]float64, w*h)
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			gx := -light[(y-1)*w+x-1] + light[(y-1)*w+x+1] -
				2*light[y*w+x-1] + 2*light[y*w+x+1] -
				light[(y+1)*w+x-1] + light[(y+1)*w+x+1]
			gy := -light[(y-1)*w+x-1] - 2*light[(y-1)*w+x] - light[(y-1)*w+x+1] +
				light[(y+1)*w+x-1] + 2*light[(y+1)*w+x] + light[(y+1)*w+x+1]
			out[y*w+x] = gx*gx + gy*gy
		}
	}
	return out
}
