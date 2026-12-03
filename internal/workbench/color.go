package workbench

import (
	"image/color"
	"math"
)

// pixel 在输出坐标 (x,y) 对应的该层浮点位置做双线性取色。
func (f frame) pixel(x, y int) color.NRGBA {
	return sampleBilinear(f.rgb, float64(x)+f.shift.X, float64(y)+f.shift.V)
}

// rgbMix 按清晰度权重在同一物理位置混合各层颜色。
func rgbMix(stack []frame, w []float64, x, y int) color.NRGBA {
	fx, fy := float64(x), float64(y)
	r, g, b := 0.0, 0.0, 0.0
	for i, f := range stack {
		c := sampleBilinear(f.rgb, fx+f.shift.X, fy+f.shift.V)
		r += w[i] * float64(c.R)
		g += w[i] * float64(c.G)
		b += w[i] * float64(c.B)
	}
	return color.NRGBA{uint8(math.Round(r)), uint8(math.Round(g)), uint8(math.Round(b)), 255}
}
