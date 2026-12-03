package workbench

import (
	"image"
	"image/color"
	"math"
)

// shift 是原片相对首张（参考帧）的位移：输出位置 (x,y) 在该原片上
// 对应采样位置 (x+dx, y+dy)。允许小数。
type shift struct {
	X float64 `json:"x"`
	V float64 `json:"y"`
}

// sampleBilinear 在浮点坐标处做双线性采样。调用方必须保证位置落在
// [0,w-1]×[0,h-1] 内（即有效样点均有界内像素支撑）。
func sampleBilinear(img *image.NRGBA, fx, fy float64) color.NRGBA {
	w := img.Rect.Dx()
	h := img.Rect.Dy()
	// 防御性边界检查：正常流程下 overlap 已保证不会触发。
	if fx < 0 || fy < 0 || fx > float64(w-1) || fy > float64(h-1) {
		x := int(math.Round(fx))
		y := int(math.Round(fy))
		x = max(0, min(w-1, x))
		y = max(0, min(h-1, y))
		return img.NRGBAAt(x, y)
	}
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	i00 := (y0*w + x0) * 4
	i10 := i00 + 4
	i01 := i00 + w*4
	i11 := i01 + 4
	pix := img.Pix
	mix := func(a, b byte, t float64) uint8 {
		return uint8(math.Round(float64(a)*(1-t) + float64(b)*t))
	}
	return color.NRGBA{
		R: mix(mix(pix[i00], pix[i10], tx), mix(pix[i01], pix[i11], tx), ty),
		G: mix(mix(pix[i00+1], pix[i10+1], tx), mix(pix[i01+1], pix[i11+1], tx), ty),
		B: mix(mix(pix[i00+2], pix[i10+2], tx), mix(pix[i01+2], pix[i11+2], tx), ty),
		A: 255,
	}
}

// windowMean 计算整数中心、边长 2r+1 的窗口均值；窗口必须完全在界内，
// 否则返回 ok=false，由调用方据此把该点排除在共同视野之外。
func (s integral) windowMean(x, y, r int) (float64, bool) {
	x0, y0, x1, y1 := x-r, y-r, x+r+1, y+r+1
	if x0 < 0 || y0 < 0 || x1 > s.width || y1 > s.height {
		return 0, false
	}
	d := s.width + 1
	return max(0, (s.sum[y1*d+x1]-s.sum[y1*d+x0]-s.sum[y0*d+x1]+s.sum[y0*d+x0])/
		float64((x1-x0)*(y1-y0))), true
}

// sampleMean 在积分图的浮点中心上取评分窗口均值，按四角双线性权重
// 读取；四个整数窗都必须完全有界，否则 ok=false。保证小数位移下
// 评分与取色对准同一物理位置，且有效样点均有界内像素支撑。
func (s integral) sampleMean(fx, fy float64, r int) (float64, bool) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	m00, ok := s.windowMean(x0, y0, r)
	if !ok {
		return 0, false
	}
	if tx == 0 && ty == 0 {
		return m00, true
	}
	m10, ok := s.windowMean(x0+1, y0, r)
	if !ok {
		return 0, false
	}
	m01, ok := s.windowMean(x0, y0+1, r)
	if !ok {
		return 0, false
	}
	m11, ok := s.windowMean(x0+1, y0+1, r)
	if !ok {
		return 0, false
	}
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	return max(0, w00*m00+w10*m10+w01*m01+w11*m11), true
}
