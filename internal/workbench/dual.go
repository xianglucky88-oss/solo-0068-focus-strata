package workbench

import (
	"image"
	"image/color"
	"math"
)

// channelPlane 保存一张原片解混后的单通道强度场（线性码值，浮点）。
type channelPlane struct {
	values []float64
	detail integral
}

// dualStack 保存全部原片在红、绿两个染色通道上的定量强度与清晰度。
type dualStack struct {
	red   []channelPlane
	green []channelPlane
}

// unmixStack 对每张原片逐像素反解红绿强度，并分别建立拉普拉斯清晰度图。
// 红纹在绿通道造成的梯度出现在观测 G 里，但解混后只进入红强度，因此
// 绿色通道的清晰度只由真实绿染色结构贡献。
func unmixStack(stack []frame, model linearModel) dualStack {
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	out := dualStack{
		red:   make([]channelPlane, len(stack)),
		green: make([]channelPlane, len(stack)),
	}
	for i, f := range stack {
		redVals := make([]float64, w*h)
		greenVals := make([]float64, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p := f.rgb.NRGBAAt(x, y)
				redVals[y*w+x], greenVals[y*w+x] = model.unmix(float64(p.R), float64(p.G))
			}
		}
		out.red[i] = channelPlane{redVals, summed(detail(redVals, w, h), w, h)}
		out.green[i] = channelPlane{greenVals, summed(detail(greenVals, w, h), w, h)}
	}
	return out
}

// channelFused 是单通道的融合结果：强度灰度图、来源平面图、置信度图、计数。
type channelFused struct {
	intensity  *image.Gray
	sources    *image.NRGBA
	confidence *image.Gray
	counts     []int
}

// mergeChannel 按该通道自己的清晰度独立选择焦平面，与另一通道的选择互不影响。
// 这样真实交叉处两条位于不同焦层的线都能各自保留清晰细节。
func mergeChannel(planes []channelPlane, stack []frame, box image.Rectangle, radius int, mode string, sharpness float64) channelFused {
	bounds := box.Sub(box.Min)
	out := channelFused{
		intensity:  image.NewGray(bounds),
		sources:    image.NewNRGBA(bounds),
		confidence: image.NewGray(bounds),
		counts:     make([]int, len(planes)),
	}
	scores, w := make([]float64, len(planes)), make([]float64, len(planes))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			for i := range planes {
				scores[i] = planes[i].detail.mean(x+stack[i].shift.X, y+stack[i].shift.Y, radius)
			}
			best, certainty := winner(scores)
			level := planes[best].values[(y+stack[best].shift.Y)*planes[best].detail.width+(x+stack[best].shift.X)]
			if mode == "soft" {
				weights(scores, best, sharpness, w)
				level = 0
				for i := range planes {
					level += w[i] * planes[i].values[(y+stack[i].shift.Y)*planes[i].detail.width+(x+stack[i].shift.X)]
				}
			}
			dx, dy := x-box.Min.X, y-box.Min.Y
			out.intensity.SetGray(dx, dy, color.Gray{uint8(math.Round(level))})
			out.sources.SetNRGBA(dx, dy, planeColors[best])
			out.confidence.SetGray(dx, dy, color.Gray{uint8(math.Round(255 * certainty))})
			out.counts[best]++
		}
	}
	return out
}

// composite 把两个定量通道合成为可直接查看的 RGB 图：R 取红强度，G 取绿强度，
// B 保持暗场（双染色切片蓝色不携带红绿染色信息）。
func composite(red, green *image.Gray, box image.Rectangle) *image.NRGBA {
	bounds := box.Sub(box.Min)
	out := image.NewNRGBA(bounds)
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			out.SetNRGBA(x, y, color.NRGBA{
				R: red.GrayAt(x, y).Y,
				G: green.GrayAt(x, y).Y,
				B: 0,
				A: 255,
			})
		}
	}
	return out
}
