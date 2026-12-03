package workbench

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// validityMask 是与焦层帧同尺寸的逐像素有效标注。
// valid[i] == true 表示该像素属于真实测量纹理，可以参与配准、
// 清晰度窗口、择层、加权与取色；false 表示观察孔、坏像素等缺测。
type validityMask struct {
	w, h  int
	valid []bool
}

// validAt 报告帧坐标 (x,y) 是否有效。nil 遮罩表示整帧有效；
// 越界坐标一律视为无效（平移后落到帧外的候选不能使用）。
func (m *validityMask) validAt(x, y int) bool {
	if m == nil {
		return true
	}
	if x < 0 || y < 0 || x >= m.w || y >= m.h {
		return false
	}
	return m.valid[y*m.w+x]
}

// decodeMask 解码一张逐像素遮罩 PNG，并按约定转成布尔标注。
//
// 常规约定（inverted=false）：像素的 alpha 与亮度都达到阈值时为有效，
// 因此二值黑白遮罩（白=有效、黑=无效）、灰度遮罩以及“不透明=有效、
// 透明=无效”的 alpha 遮罩都能正确识别。inverted=true 用于
// “亮/不透明区域本身就是无效区”的反向标注。
func decodeMask(data []byte, frameBounds image.Rectangle, inverted bool) (*validityMask, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("遮罩不是有效的 PNG：%w", err)
	}
	if cfg.Width != frameBounds.Dx() || cfg.Height != frameBounds.Dy() {
		return nil, fmt.Errorf("遮罩尺寸 %d×%d 与焦层 %d×%d 不一致",
			cfg.Width, cfg.Height, frameBounds.Dx(), frameBounds.Dy())
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("遮罩 PNG 解码失败：%w", err)
	}
	bounds := src.Bounds()
	m := &validityMask{w: cfg.Width, h: cfg.Height, valid: make([]bool, cfg.Width*cfg.Height)}
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			c := color.NRGBAModel.Convert(
				src.At(x+bounds.Min.X, y+bounds.Min.Y),
			).(color.NRGBA)
			r, g, b, a := c.R, c.G, c.B, c.A
			lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
			bright := lum >= 0.5
			opaque := a >= 128
			good := bright && opaque
			if inverted {
				good = !good
			}
			m.valid[y*m.w+x] = good
		}
	}
	return m, nil
}

// maskPNG 把布尔标注编码为灰度 PNG（255=有效，0=无效），
// 主要用于演示与测试构造遮罩。
func maskPNG(w, h int, valid func(x, y int) bool) ([]byte, error) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(0)
			if valid == nil || valid(x, y) {
				v = 255
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
	return pngBytes(img)
}
