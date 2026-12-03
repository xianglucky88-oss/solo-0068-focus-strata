package workbench

import (
	"image"
	"image/color"
	"math"
)

// merged 保存参考格上的合成结果与来源/置信度图。
type merged struct {
	photo      *image.NRGBA
	sources    *image.NRGBA
	confidence *image.Gray
	counts     []int
}

// gridEntity 把校样实体栅格化到参考格：owner 标记每个参考像素归属的实体。
func buildOwnerGrid(g referenceGrid, proof proof) ([][]int, []physRect) {
	owner := make([][]int, g.h)
	rects := make([]physRect, len(proof.Entities))
	for j := range owner {
		owner[j] = make([]int, g.w)
		for i := range owner[j] {
			owner[j][i] = -1
		}
	}
	for k, e := range proof.Entities {
		r := physRect{
			e.CenterXUm - e.SizeXUm/2, e.CenterYUm - e.SizeYUm/2,
			e.CenterXUm + e.SizeXUm/2, e.CenterYUm + e.SizeYUm/2,
		}
		rects[k] = r
		for j := 0; j < g.h; j++ {
			for i := 0; i < g.w; i++ {
				x, y := g.center(i, j)
				if r.contains(x, y) {
					owner[j][i] = k
				}
			}
		}
	}
	return owner, rects
}

// softmaxWeights 只在通过可解析性闸门的层之间归一化；
// 闸门排除的层权重恒为零，假细条不会混入加权。
func softmaxWeights(energies []float64, allowed []bool, sharpness float64) []float64 {
	w := make([]float64, len(energies))
	top := 0.0
	for i := range energies {
		if allowed[i] && energies[i] > top {
			top = energies[i]
		}
	}
	if top <= 0 {
		// 没有任何层拿到有效焦度时，回退为首个可解析层，保证权重和为 1。
		for i := range allowed {
			if allowed[i] {
				w[i] = 1
				break
			}
		}
		if sum(w) == 0 {
			w[0] = 1
		}
		return w
	}
	total := 0.0
	for i := range energies {
		if allowed[i] {
			w[i] = math.Pow((energies[i]+0.004)/(top+0.004), sharpness)
			total += w[i]
		}
	}
	for i := range w {
		w[i] /= total
	}
	return w
}

func sum(v []float64) float64 {
	t := 0.0
	for _, x := range v {
		t += x
	}
	return t
}

// resampleFloat 把一层的原生标量图重采样到参考格（最近邻，清晰度图无需插值平滑）。
func resampleFloat(values []float64, s sampling, g referenceGrid) []float64 {
	out := make([]float64, g.w*g.h)
	for j := 0; j < g.h; j++ {
		for i := 0; i < g.w; i++ {
			x, y := g.center(i, j)
			ix, iy := s.toImage(x, y)
			xi := max(0, min(s.w-1, int(math.Round(ix))))
			yi := max(0, min(s.h-1, int(math.Round(iy))))
			out[j*g.w+i] = values[yi*s.w+xi]
		}
	}
	return out
}

// mergeGrid 在参考格上合成。实体区域走物理尺度的带通焦度与可解析闸门，
// 背景区域走各层通用清晰度；输出全部限制在共同视野内。
func mergeGrid(planes []*image.NRGBA, layers []sampling, grids []*image.NRGBA,
	bgMaps [][]float64, g referenceGrid, proof proof,
	entityWeights [][]float64, mode string, sharpness float64) merged {

	owner, _ := buildOwnerGrid(g, proof)
	bounds := image.Rect(0, 0, g.w, g.h)
	out := merged{
		photo:      image.NewNRGBA(bounds),
		sources:    image.NewNRGBA(bounds),
		confidence: image.NewGray(bounds),
		counts:     make([]int, len(layers)),
	}
	n := len(layers)
	scores := make([]float64, n)
	allowed := make([]bool, n)
	for i := range allowed {
		allowed[i] = true
	}
	// 背景清晰度窗口固定为 ±2 个参考像素，对应约 2 个参考步距的物理尺度。
	radius := 2
	for j := 0; j < g.h; j++ {
		for i := 0; i < g.w; i++ {
			var w []float64
			k := owner[j][i]
			if k >= 0 {
				w = entityWeights[k]
			} else {
				for p := 0; p < n; p++ {
					scores[p] = localMean(bgMaps[p], g.w, g.h, i, j, radius)
				}
				w = softmaxWeights(scores, allowed, sharpness)
				if mode == "hard" {
					best := argMax(scores)
					w = zeroExcept(n, best)
				}
			}
			if mode == "hard" && k >= 0 {
				best := argMaxWeight(w)
				w = zeroExcept(n, best)
			}
			var r, gg, b float64
			for p := 0; p < n; p++ {
				c := grids[p].NRGBAAt(i, j)
				r += w[p] * float64(c.R)
				gg += w[p] * float64(c.G)
				b += w[p] * float64(c.B)
			}
			best := argMaxWeight(w)
			runner := 0.0
			for p := range w {
				if p != best && w[p] > runner {
					runner = w[p]
				}
			}
			certainty := (w[best] - runner) / (w[best] + 1e-6)
			out.photo.SetNRGBA(i, j, color.NRGBA{
				uint8(math.Round(min(255, max(0, r)))),
				uint8(math.Round(min(255, max(0, gg)))),
				uint8(math.Round(min(255, max(0, b)))), 255,
			})
			out.sources.SetNRGBA(i, j, planeColors[best])
			out.confidence.SetGray(i, j, color.Gray{uint8(math.Round(255 * certainty))})
			out.counts[best]++
		}
	}
	return out
}

func localMean(data []float64, w, h, x, y, r int) float64 {
	x0, y0 := max(0, x-r), max(0, y-r)
	x1, y1 := min(w, x+r+1), min(h, y+r+1)
	var sumV float64
	var n int
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			sumV += data[yy*w+xx]
			n++
		}
	}
	return sumV / float64(max(1, n))
}

func argMax(v []float64) int {
	best := 0
	for i := 1; i < len(v); i++ {
		if v[i] > v[best] {
			best = i
		}
	}
	return best
}

func argMaxWeight(w []float64) int { return argMax(w) }

func zeroExcept(n, best int) []float64 {
	w := make([]float64, n)
	w[best] = 1
	return w
}
