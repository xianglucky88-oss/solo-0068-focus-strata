package workbench

import (
	"math"
	"sort"
)

// fitPoint 是单通道的一个卡阶证据点：x 为本层框中位数，y 为参考帧同阶中位数（参考码）。
type fitPoint struct {
	step    int
	x, y    float64
	clipped bool
}

// affineLine 表示参考码 r = gain*x + bias。
type affineLine struct {
	gain, bias float64
}

func (l affineLine) predict(x float64) float64 { return l.gain*x + l.bias }

const (
	fitTolerance   = 2.0 // 码：内点残差与核验阈值
	minSupport     = 3   // 至少三个互相支持且未触顶的不同卡阶
	minGain        = 1e-6
	clipCode       = 255.0
	clipLowerBound = 254.5 // 码值 255 的截断前下界
)

// leastSquares 用给定点集做普通最小二乘。点集在 x 方向必须有足够跨度。
func leastSquares(points []fitPoint) (affineLine, bool) {
	var sx, sy, sxx, sxy float64
	n := float64(len(points))
	for _, p := range points {
		sx += p.x
		sy += p.y
		sxx += p.x * p.x
		sxy += p.x * p.y
	}
	denom := n*sxx - sx*sx
	if math.Abs(denom) < 1e-9 {
		return affineLine{}, false
	}
	gain := (n*sxy - sx*sy) / denom
	if gain <= minGain { // 每通道只允许正增益
		return affineLine{}, false
	}
	bias := (sy - gain*sx) / n
	return affineLine{gain, bias}, true
}

type candidateLine struct {
	line        affineLine
	inliers     []int // 点索引
	maxResidual float64
	rms         float64
}

// fitChannel 对单通道枚举所有未触顶点的三点（含一点、两点退化情况由最小二乘拒绝），
// 以 2 码残差收集内点，返回按内点数、RMS、最大残差排序的候选，整阶错标因此被排除。
func fitChannel(points []fitPoint) []candidateLine {
	usable := make([]int, 0, len(points))
	for i, p := range points {
		if !p.clipped {
			usable = append(usable, i)
		}
	}
	seen := map[affineLine]bool{}
	var candidates []candidateLine
	for a := 0; a < len(usable); a++ {
		for b := a; b < len(usable); b++ {
			for c := b; c < len(usable); c++ {
				line, ok := leastSquares(base0(points, usable, a, b, c))
				if !ok {
					continue
				}
				key := affineLine{math.Round(line.gain*1e9) / 1e9, math.Round(line.bias*1e6) / 1e6}
				if seen[key] {
					continue
				}
				seen[key] = true
				cand := candidateLine{line: line}
				var sumSq float64
				for i, p := range points {
					if p.clipped {
						continue
					}
					res := math.Abs(line.predict(p.x) - p.y)
					if res <= fitTolerance {
						cand.inliers = append(cand.inliers, i)
						sumSq += res * res
						if res > cand.maxResidual {
							cand.maxResidual = res
						}
					}
				}
				if len(cand.inliers) < minSupport {
					continue
				}
				cand.rms = math.Sqrt(sumSq / float64(len(cand.inliers)))
				candidates = append(candidates, cand)
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if len(candidates[i].inliers) != len(candidates[j].inliers) {
			return len(candidates[i].inliers) > len(candidates[j].inliers)
		}
		if candidates[i].rms != candidates[j].rms {
			return candidates[i].rms < candidates[j].rms
		}
		if candidates[i].maxResidual != candidates[j].maxResidual {
			return candidates[i].maxResidual < candidates[j].maxResidual
		}
		// 完全持平时给出确定性结果
		return candidates[i].line.gain < candidates[j].line.gain
	})
	return candidates
}

// base0 只是让枚举写法清晰：返回三点组成的切片。
func base0(points []fitPoint, idx []int, a, b, c int) []fitPoint {
	return []fitPoint{points[idx[a]], points[idx[b]], points[idx[c]]}
}
