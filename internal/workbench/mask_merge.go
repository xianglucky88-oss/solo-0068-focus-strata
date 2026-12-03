package workbench

import (
	"image"
	"image/color"
	"math"
)

// 证据图灰度状态，供界面点取与外部检查区分三种位置。
const (
	evidenceMissing  = 0 // 所有焦层在该位置都缺测
	evidenceSingle   = 1 // 只有一个有效候选，直接取色，证据不足
	evidenceMultiple = 2 // 两个及以上有效候选，参与择层/加权
)

type maskedFused struct {
	photo      *image.NRGBA
	sources    *image.NRGBA
	confidence *image.Gray
	evidence   *image.Gray
	counts     []int
	missing    int
	single     int
}

// mergeMasked 在参考层尺寸的视野内逐像素合成：
//   - 候选只包含遮罩有效的焦层（平移后采样坐标越界也算无效）；
//   - 0 个候选：合成图与来源图保持透明，置信度/证据记缺测，不计来源；
//   - 1 个候选：直接取该层颜色，置信度为 0（证据不足）；
//   - ≥2 个候选：清晰度分数只来自有效纹理，择优或加权都只在有效候选间进行。
func mergeMasked(stack []frame, masks []*validityMask, maps []maskedMap, box image.Rectangle, r request) maskedFused {
	bounds := box.Sub(box.Min)
	out := maskedFused{
		photo:      image.NewNRGBA(bounds),
		sources:    image.NewNRGBA(bounds),
		confidence: image.NewGray(bounds),
		evidence:   image.NewGray(bounds),
		counts:     make([]int, len(stack)),
	}
	scores := make([]float64, 0, len(stack))
	avail := make([]int, 0, len(stack))
	weightsBuf := make([]float64, len(stack))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dx, dy := x-box.Min.X, y-box.Min.Y

			avail = avail[:0]
			for i, f := range stack {
				fx, fy := x+f.shift.X, y+f.shift.Y
				if masks[i].validAt(fx, fy) {
					avail = append(avail, i)
				}
			}

			switch len(avail) {
			case 0:
				// photo/sources 维持零值即透明；置信度保持 0。
				out.evidence.SetGray(dx, dy, color.Gray{Y: evidenceMissing})
				out.missing++
				continue

			case 1:
				i := avail[0]
				out.photo.SetNRGBA(dx, dy, stack[i].pixel(x, y))
				out.sources.SetNRGBA(dx, dy, planeColors[i])
				out.confidence.SetGray(dx, dy, color.Gray{Y: 0})
				out.evidence.SetGray(dx, dy, color.Gray{Y: evidenceSingle})
				out.counts[i]++
				out.single++

			default:
				scores = scores[:0]
				for _, i := range avail {
					fx, fy := x+stack[i].shift.X, y+stack[i].shift.Y
					score, _ := maps[i].read(fx, fy, r.Radius)
					scores = append(scores, score)
				}
				bestPos, certainty := winner(scores)
				best := avail[bestPos]

				var p color.NRGBA
				if r.Mode == "soft" {
					w := weightsBuf[:len(avail)]
					weights(scores, bestPos, r.Sharpness, w)
					p = rgbMixValid(stack, avail, w, x, y)
				} else {
					p = stack[best].pixel(x, y)
				}
				out.photo.SetNRGBA(dx, dy, p)
				out.sources.SetNRGBA(dx, dy, planeColors[best])
				out.confidence.SetGray(dx, dy, color.Gray{Y: uint8(math.Round(255 * certainty))})
				out.evidence.SetGray(dx, dy, color.Gray{Y: evidenceMultiple})
				out.counts[best]++
			}
		}
	}
	return out
}

// rgbMixValid 只混合给定的有效候选，权重已在候选子集内归一。
func rgbMixValid(stack []frame, avail []int, w []float64, x, y int) color.NRGBA {
	r, g, b := 0.0, 0.0, 0.0
	for k, i := range avail {
		c := stack[i].pixel(x, y)
		r += w[k] * float64(c.R)
		g += w[k] * float64(c.G)
		b += w[k] * float64(c.B)
	}
	return color.NRGBA{
		R: uint8(math.Round(r)),
		G: uint8(math.Round(g)),
		B: uint8(math.Round(b)),
		A: 255,
	}
}
