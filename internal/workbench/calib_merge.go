package workbench

import (
	"image"
	"image/color"
	"math"
)

const (
	// flatEnergy 是共同证据的平均拉普拉斯能量下限（参考码平方均值），低于它视为无纹理。
	flatEnergy = 0.25
	// boundSlack 是触顶下界核验允许的两码标定余量（作用于参考码空间）。
	boundSlack = 2.0
	// epsilon 吸收浮点舍入，保证"两码"为含等号的闭区间。
	epsilon = 1e-9
)

// calibPlaneData 是一个合格层在参考码空间的全部像素数据。
type calibPlaneData struct {
	layer     *calibLayer
	values    [3][]float64
	clipped   [3][]bool
	integrals [3]integral
}

type donorReading struct {
	layerIndex int
	value      float64
}

type calibOutputs struct {
	photo, measurable         *image.NRGBA
	sourceR, sourceG, sourceB *image.Gray
	mains, confidence         *image.Gray
	undetermined              int
}

// calibMerge 在参考码空间内择优合成，并按规则处理触顶通道的跨层补读。
func calibMerge(layers []*calibLayer, box image.Rectangle, radius int, flats []image.Rectangle) calibOutputs {
	qualified := make([]*calibLayer, 0, len(layers))
	for i := range layers {
		if layers[i].qualified {
			qualified = append(qualified, layers[i])
		}
	}
	q := len(qualified)
	w, h := box.Dx(), box.Dy()

	// 各层换算到参考码空间；触顶位置置 0，由 clipped 标记单独管理。
	planes := make([]calibPlaneData, q)
	for i, layer := range qualified {
		fw := layer.frame.rgb.Rect.Dx()
		fh := layer.frame.rgb.Rect.Dy()
		n := fw * fh
		planes[i].layer = layer
		for c := 0; c < 3; c++ {
			values := make([]float64, n)
			clipped := make([]bool, n)
			for k := 0; k < n; k++ {
				if layer.clipped[k*3+c] {
					clipped[k] = true
					continue
				}
				obs := float64(layer.frame.rgb.Pix[4*k+c])
				values[k] = layer.lines[c].predict(obs)
			}
			planes[i].values[c] = values
			planes[i].clipped[c] = clipped
			planes[i].integrals[c] = summed(detail(values, fw, fh), fw, fh)
		}
	}

	out := calibOutputs{
		photo:      image.NewNRGBA(image.Rect(0, 0, w, h)),
		measurable: image.NewNRGBA(image.Rect(0, 0, w, h)),
		sourceR:    image.NewGray(image.Rect(0, 0, w, h)),
		sourceG:    image.NewGray(image.Rect(0, 0, w, h)),
		sourceB:    image.NewGray(image.Rect(0, 0, w, h)),
		mains:      image.NewGray(image.Rect(0, 0, w, h)),
		confidence: image.NewGray(image.Rect(0, 0, w, h)),
	}

	insideFlat := func(x, y int) bool {
		for _, rect := range flats {
			if x >= rect.Min.X && x < rect.Max.X && y >= rect.Min.Y && y < rect.Max.Y {
				return true
			}
		}
		return false
	}

	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dx, dy := x-box.Min.X, y-box.Min.Y
			local := make([]int, q)
			for i, layer := range qualified {
				local[i] = (y+layer.frame.shift.Y)*layer.frame.rgb.Rect.Dx() + (x + layer.frame.shift.X)
			}
			// 共同有效通道：所有合格层在该位置该通道都有未触顶的直接读数。
			commonChannels := make([]int, 0, 3)
			for c := 0; c < 3; c++ {
				common := true
				for i := range planes {
					if planes[i].clipped[c][local[i]] {
						common = false
						break
					}
				}
				if common {
					commonChannels = append(commonChannels, c)
				}
			}

			best, certain := 0, 0.0
			undetermined := len(commonChannels) == 0
			if !undetermined {
				scores := make([]float64, q)
				for i := range planes {
					energy := 0.0
					for _, c := range commonChannels {
						layer := planes[i].layer
						energy += planes[i].integrals[c].mean(x+layer.frame.shift.X, y+layer.frame.shift.Y, radius)
					}
					scores[i] = energy / float64(len(commonChannels))
				}
				runner := 0.0
				for i := 1; i < q; i++ {
					if scores[i] > scores[best] {
						best = i
					}
				}
				for i, s := range scores {
					if i != best && s > runner {
						runner = s
					}
				}
				if scores[best] < flatEnergy {
					undetermined = true // 共同有效证据不足：没有可比较的纹理
				} else {
					certain = (scores[best] - runner) / (scores[best] + .025)
					if certain < 0 {
						certain = 0
					}
				}
			}

			var rgb [3]uint8
			var measured [3]bool
			var src [3]uint8
			if undetermined {
				out.undetermined++
				out.mains.SetGray(dx, dy, color.Gray{0})
				out.confidence.SetGray(dx, dy, color.Gray{0})
			} else {
				main := planes[best]
				out.mains.SetGray(dx, dy, color.Gray{uint8(best + 1)})
				out.confidence.SetGray(dx, dy, color.Gray{uint8(math.Round(255 * certain))})
				flat := insideFlat(x, y)
				for c := 0; c < 3; c++ {
					if !main.clipped[c][local[best]] {
						// 主焦层能实测的通道（含平坦块）一律使用主层读数。
						measured[c] = true
						src[c] = uint8(best + 1)
						rgb[c] = code8(main.values[c][local[best]])
						continue
					}
					if !flat {
						continue // 非平坦块的触顶通道不允许跨层补读
					}
					value, donor, ok := readAcross(planes, local, best, c)
					if !ok {
						continue
					}
					measured[c] = true
					src[c] = uint8(donor + 1)
					rgb[c] = code8(value)
				}
			}
			out.photo.SetNRGBA(dx, dy, color.NRGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255})
			out.measurable.SetNRGBA(dx, dy, color.NRGBA{
				mark(measured[0]), mark(measured[1]), mark(measured[2]), 255,
			})
			out.sourceR.SetGray(dx, dy, color.Gray{src[0]})
			out.sourceG.SetGray(dx, dy, color.Gray{src[1]})
			out.sourceB.SetGray(dx, dy, color.Gray{src[2]})
		}
	}
	return out
}

// readAcross 在平坦块内对主层触顶通道做跨层补读，返回参考码值与实际来源层。
func readAcross(planes []calibPlaneData, local []int, best, c int) (float64, int, bool) {
	donors := make([]donorReading, 0, len(planes))
	for i := range planes {
		if planes[i].clipped[c][local[i]] {
			continue
		}
		donors = append(donors, donorReading{i, planes[i].values[c][local[i]]})
	}
	if len(donors) == 0 {
		return 0, 0, false // 缺少直接读数
	}
	// 直接读数之间相差不超过两码（统一折算到参考码空间比较）。
	lo, hi := donors[0].value, donors[0].value
	for _, d := range donors[1:] {
		lo = math.Min(lo, d.value)
		hi = math.Max(hi, d.value)
	}
	if hi-lo > fitTolerance+epsilon {
		return 0, 0, false // 证据冲突
	}
	// 每个合格层的触顶下界都必须被满足；两码标定余量作用在参考码空间。
	for i := range planes {
		layer := planes[i].layer
		bound := layer.lines[c].predict(clipLowerBound) - boundSlack
		if planes[i].clipped[c][local[i]] {
			for _, d := range donors {
				if d.value+epsilon < bound {
					return 0, 0, false
				}
			}
		}
	}
	// 补读反算到主层观测空间，必须与触顶码 255 相差不超过两码。
	mainLine := planes[best].layer.lines[c]
	for _, d := range donors {
		observed := (d.value - mainLine.bias) / mainLine.gain
		if math.Abs(observed-clipCode) > fitTolerance+epsilon {
			return 0, 0, false
		}
	}
	median := donorMedian(donors)
	return median.value, median.layerIndex, true
}

func donorMedian(donors []donorReading) donorReading {
	sorted := append([]donorReading(nil), donors...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j-1].value > sorted[j].value; j-- {
			sorted[j-1], sorted[j] = sorted[j], sorted[j-1]
		}
	}
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	// 偶数个取中间两者中层序更靠前者，保证来源层可追溯。
	if sorted[mid-1].layerIndex < sorted[mid].layerIndex {
		return sorted[mid-1]
	}
	return sorted[mid]
}

func mark(ok bool) uint8 {
	if ok {
		return 255
	}
	return 0
}

func code8(v float64) uint8 {
	r := math.Round(v)
	if r < 0 {
		return 0
	}
	if r > 255 {
		return 255
	}
	return uint8(r)
}
