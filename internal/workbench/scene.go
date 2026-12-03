package workbench

import (
	"image"
	"image/color"
	"math"
)

const stripePeriod = 12.0

// stripeScene 生成带竖直干涉条纹与两个固定标记的标本。
// 条纹沿 x 周期变化，离焦模糊也沿 x 方向，保证同一离焦量在任意 x 处响应一致。
type stripeScene struct {
	w, h   int
	height func(x, y int) float64
}

func newStripeScene(w, h int, height func(x, y int) float64) *stripeScene {
	return &stripeScene{w: w, h: h, height: height}
}

// stripeLum 返回标本坐标处合焦时的条纹亮度（0–1），亮纹中心在 x=p/4+kp。
func (s *stripeScene) stripeLum(x, y int) float64 {
	wave := 0.5 + 0.5*math.Sin(2*math.Pi*float64(x)/stripePeriod)
	return 0.04 + 0.94*wave
}

// blurSigma 把离焦量（微米）线性映射为高斯模糊半径（像素）。
func blurSigma(defocus float64) float64 {
	return 3.0 * math.Abs(defocus)
}

func gaussKernel(sigma float64) []float64 {
	if sigma <= 1e-6 {
		return []float64{1}
	}
	r := int(math.Ceil(3 * sigma))
	k := make([]float64, 2*r+1)
	sum := 0.0
	for i := range k {
		d := float64(i - r)
		v := math.Exp(-(d * d) / (2 * sigma * sigma))
		k[i], sum = v, sum+v
	}
	for i := range k {
		k[i] /= sum
	}
	return k
}

// alignedBlocks 以最接近 brightX 的亮纹中心为基准，返回对齐相位的明、暗取样块。
func alignedBlocks(brightX, y, halfW, hh int) (sampleBlock, sampleBlock) {
	// sin(2πx/p) 峰在 x = p/4 + kp；把给定 x 吸附到最近亮纹中心。
	center := stripePeriod/4 + math.Round((float64(brightX)-stripePeriod/4)/stripePeriod)*stripePeriod
	bx := int(math.Round(center))
	light := sampleBlock{X: bx - halfW, Y: y - hh/2, W: 2*halfW + 1, H: hh}
	darkCenter := bx + stripePeriod/2 // 暗纹中心（sin 谷）
	dark := sampleBlock{X: darkCenter - halfW, Y: y - hh/2, W: 2*halfW + 1, H: hh}
	return light, dark
}

// renderPlane 在给定焦面 Z 渲染一帧，可横向反转并整数裁切。
// 返回片内图像与两个标记的片内坐标。
func (s *stripeScene) renderPlane(z float64, flip bool, crop image.Rectangle, marks [2]image.Point) (*image.NRGBA, [2]image.Point) {
	full := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	kernelCache := map[float64][]float64{}
	blurAt := func(x, y int, sigma float64) float64 {
		k := kernelCache[sigma]
		if k == nil {
			k = gaussKernel(sigma)
			kernelCache[sigma] = k
		}
		r := len(k) / 2
		lum := 0.0
		for i, wt := range k {
			xx := x + (i - r)
			xx = max(0, min(s.w-1, xx))
			lum += wt * s.stripeLum(xx, y)
		}
		return lum
	}
	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			sigma := blurSigma(z - s.height(x, y))
			lum := blurAt(x, y, sigma)
			v := uint8(math.Round(255 * clamp01(lum)))
			full.SetNRGBA(x, y, color.NRGBA{v, v, uint8(min(255, int(v)+18)), 255})
		}
	}
	s.paintMarks(full, marks)
	if flip {
		flipped := image.NewNRGBA(full.Rect)
		for y := 0; y < s.h; y++ {
			for x := 0; x < s.w; x++ {
				flipped.SetNRGBA(x, y, full.NRGBAAt(s.w-1-x, y))
			}
		}
		full = flipped
	}
	outW, outH := crop.Dx(), crop.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	var obs [2]image.Point
	for k, mp := range marks {
		sx := mp.X
		if flip {
			sx = s.w - 1 - mp.X
		}
		obs[k] = image.Pt(sx-crop.Min.X, mp.Y-crop.Min.Y)
	}
	for y := 0; y < outH; y++ {
		for x := 0; x < outW; x++ {
			out.SetNRGBA(x, y, full.NRGBAAt(x+crop.Min.X, y+crop.Min.Y))
		}
	}
	return out, obs
}

// paintMarks 在标本上画两个高对比十字标记。
func (s *stripeScene) paintMarks(img *image.NRGBA, marks [2]image.Point) {
	for _, mp := range marks {
		for d := -3; d <= 3; d++ {
			put := func(x, y int) {
				if image.Pt(x, y).In(img.Rect) {
					img.SetNRGBA(x, y, color.NRGBA{255, 30, 30, 255})
				}
			}
			put(mp.X+d, mp.Y)
			put(mp.X, mp.Y+d)
		}
	}
}

// patchContrast 在一块水平均匀（高度恒定）的参考条纹区，
// 用与窗测量完全相同的块和公式，经验读取给定离焦量下的对比（码）。
func (s *stripeScene) patchContrast(defocus float64, light, dark sampleBlock) float64 {
	sigma := blurSigma(defocus)
	k := gaussKernel(sigma)
	r := len(k) / 2
	lumAt := func(x, y int) float64 {
		lum := 0.0
		for i, wt := range k {
			xx := max(0, min(s.w-1, x+(i-r)))
			lum += wt * s.stripeLum(xx, y)
		}
		return lum
	}
	lSum, dSum, n := 0.0, 0.0, 0
	for y := light.Y; y < light.Y+light.H; y++ {
		for x := light.X; x < light.X+light.W; x++ {
			lSum += lumAt(x, y)
			n++
		}
	}
	lm := lSum / float64(n)
	n = 0
	for y := dark.Y; y < dark.Y+dark.H; y++ {
		for x := dark.X; x < dark.X+dark.W; x++ {
			dSum += lumAt(x, y)
			n++
		}
	}
	dm := dSum / float64(n)
	return math.Max(0, (lm-dm)/(lm+dm+1e-12)) * 100
}
