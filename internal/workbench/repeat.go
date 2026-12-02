package workbench

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
)

const (
	// repeatColorTau 是归一化 RGB 欧氏距离阈值：配准后同一静止内容在不同复拍中
	// 应几乎一致，移动微粒造成的局部色差远大于此。
	repeatColorTau = 0.22
	// repeatMinSupport 是三张复拍中与静止共识一致所需的最少片数（多数证据）。
	repeatMinSupport = 2
)

// rshot 是一个焦层高度组内的一张已解码原片。
type rshot struct {
	name  string
	rgb   *image.NRGBA
	light []float64
	shift offset // 共同视野坐标 -> 本张原片坐标的总平移（跨高度 + 组内漂移）
	focus integral
}

// heightGroup 是一个焦层高度及其按采集次序排列的 1–3 张复拍。
type heightGroup struct {
	name  string
	shots []*rshot
	cross offset // 共同视野坐标 -> 本组首张（组参考）坐标的跨高度配准平移
	color color.NRGBA
}

// repeatVote 是一个焦层在单个输出像素上的复拍共识结果。
type repeatVote struct {
	clean   color.NRGBA // 取自可信原片的干净像素（medoid，绝不混合微粒）
	score   float64     // 稳健的局部清晰度（瞬时高焦度被中位数排除）
	support int         // 与静止共识一致的复拍片数
	trust   float64     // support / 片数
}

func (s *rshot) at(x, y int) color.NRGBA {
	return s.rgb.NRGBAAt(x+s.shift.X, y+s.shift.Y)
}

func rgbDist(a, b color.NRGBA) float64 {
	dr := float64(a.R-b.R) / 255
	dg := float64(a.G-b.G) / 255
	db := float64(a.B-b.B) / 255
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func medianNRGBA(values []color.NRGBA) color.NRGBA {
	rs := make([]uint8, len(values))
	gs := make([]uint8, len(values))
	bs := make([]uint8, len(values))
	for i, c := range values {
		rs[i], gs[i], bs[i] = c.R, c.G, c.B
	}
	return color.NRGBA{R: medianByte(rs), G: medianByte(gs), B: medianByte(bs), A: 255}
}

func medianByte(values []uint8) uint8 {
	sorted := append([]uint8(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return uint8((int(sorted[n/2-1]) + int(sorted[n/2])) / 2)
}

func medianFloat(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// vote 汇总同一焦层各复拍在 (x,y) 处的对齐颜色与局部清晰度。
// 三张复拍中若有一张被移动微粒占据，其余两张的静止内容构成多数共识：
// medoid 代表必为干净原片，清晰度取各片的中位数，使单张瞬时高焦度
// （例如微粒边缘的拉普拉斯能量尖峰）不计入该高度的证据。
func (g *heightGroup) vote(x, y, radius int) repeatVote {
	k := len(g.shots)
	colors := make([]color.NRGBA, k)
	scores := make([]float64, k)
	for i, s := range g.shots {
		colors[i] = s.at(x, y)
		scores[i] = s.focus.mean(x+s.shift.X, y+s.shift.Y, radius)
	}
	if k == 1 {
		return repeatVote{clean: colors[0], score: scores[0], support: 1, trust: 1}
	}

	// medoid：到其余各片颜色距离之和最小的真实原片像素。
	best := 0
	bestSum := math.Inf(1)
	for m := 0; m < k; m++ {
		sum := 0.0
		for j := 0; j < k; j++ {
			if m != j {
				sum += rgbDist(colors[m], colors[j])
			}
		}
		if sum < bestSum-1e-12 {
			bestSum = sum
			best = m
		}
	}

	// 以逐通道中位数作为静止共识，统计支持片数。
	consensus := medianNRGBA(colors)
	support := 0
	for _, c := range colors {
		if rgbDist(c, consensus) <= repeatColorTau {
			support++
		}
	}
	return repeatVote{
		clean:   colors[best],
		score:   medianFloat(scores),
		support: support,
		trust:   float64(support) / float64(k),
	}
}

func loadGroups(groups []PlaneGroup) ([]*heightGroup, error) {
	out := make([]*heightGroup, 0, len(groups))
	var refBounds image.Rectangle
	for gi, pg := range groups {
		hg := &heightGroup{name: pg.Name, color: planeColors[gi]}
		for si, sh := range pg.Shots {
			img, err := decode(sh.PNG)
			if err != nil {
				return nil, fmt.Errorf("焦层 %q 的第 %d 张复拍：%w", pg.Name, si+1, err)
			}
			b := img.Bounds()
			if len(out) == 0 && si == 0 {
				refBounds = b
			} else if b != refBounds {
				return nil, fmt.Errorf("焦层 %q 的第 %d 张复拍尺寸与参考帧不一致", pg.Name, si+1)
			}
			light := luminance(img)
			w, h := b.Dx(), b.Dy()
			name := sh.Name
			if name == "" {
				name = fmt.Sprintf("%s#%d", pg.Name, si+1)
			}
			hg.shots = append(hg.shots, &rshot{
				name:  name,
				rgb:   img,
				light: light,
				focus: summed(detail(light, w, h), w, h),
			})
		}
		out = append(out, hg)
	}
	return out, nil
}

// registerGroups 先用固定标记/静止纹理把各焦层的组参考片对齐到首个焦层，
// 再在组内把每张复拍按采集次序对齐到本组首张，校正台面小幅漂移。
// 组内平移叠加到跨高度平移上，得到每张原片的有效采样平移。
func registerGroups(gs []*heightGroup, radius int) {
	w, h := gs[0].shots[0].rgb.Rect.Dx(), gs[0].shots[0].rgb.Rect.Dy()
	ref := gs[0].shots[0].light
	for gi, g := range gs {
		if gi == 0 || radius == 0 {
			g.cross = offset{}
		} else {
			g.cross = bestShift(ref, g.shots[0].light, w, h, radius)
		}
		g.shots[0].shift = g.cross
		for si := 1; si < len(g.shots); si++ {
			if radius == 0 {
				g.shots[si].shift = g.cross
				continue
			}
			within := bestShift(g.shots[0].light, g.shots[si].light, w, h, radius)
			g.shots[si].shift = offset{X: g.cross.X + within.X, Y: g.cross.Y + within.Y}
		}
	}
}

// groupsOverlap 取所有原片在各自有效平移下的共同视野，保证每个采样都在图内。
func groupsOverlap(gs []*heightGroup) image.Rectangle {
	joint := gs[0].shots[0].rgb.Rect
	for _, g := range gs {
		for _, s := range g.shots {
			joint = joint.Intersect(s.rgb.Rect.Sub(image.Pt(s.shift.X, s.shift.Y)))
		}
	}
	return joint
}

// winnerAmong 只在具备可信重复证据的焦层候选中比较稳健清晰度。
// 候选为空（所有焦层此处都无共识）时退回全部焦层，避免输出空白。
func winnerAmong(scores []float64, candidates []int) (int, float64) {
	best := candidates[0]
	for _, i := range candidates[1:] {
		if scores[i] > scores[best] {
			best = i
		}
	}
	runner := 0.0
	for _, i := range candidates {
		if i != best {
			runner = math.Max(runner, scores[i])
		}
	}
	return best, (scores[best] - runner) / (scores[best] + .025)
}

// groupWeights 与旧 weights 相同的幂次加权，但不可信焦层权重为 0。
func groupWeights(values []float64, candidates []int, best int, sharpness float64, out []float64) {
	for i := range out {
		out[i] = 0
	}
	top := values[best] + .004
	total := 0.0
	for _, i := range candidates {
		out[i] = math.Pow((values[i]+.004)/top, sharpness)
		total += out[i]
	}
	if total > 0 {
		for i := range out {
			out[i] /= total
		}
	}
}

func mixGroupColors(votes []repeatVote, w []float64) color.NRGBA {
	rr, gg, bb := 0.0, 0.0, 0.0
	for i, v := range votes {
		rr += w[i] * float64(v.clean.R)
		gg += w[i] * float64(v.clean.G)
		bb += w[i] * float64(v.clean.B)
	}
	return color.NRGBA{
		R: uint8(math.Round(rr)), G: uint8(math.Round(gg)), B: uint8(math.Round(bb)), A: 255,
	}
}

func mergeGroups(gs []*heightGroup, box image.Rectangle, r request) fused {
	bounds := box.Sub(box.Min)
	n := len(gs)
	total := bounds.Dx() * bounds.Dy()
	out := fused{
		photo:       image.NewNRGBA(bounds),
		sources:     image.NewNRGBA(bounds),
		confidence:  image.NewGray(bounds),
		counts:      make([]int, n),
		evidence:    make([]float64, n),
		evidencePix: make([]int, n),
	}
	votes := make([]repeatVote, n)
	scores := make([]float64, n)
	weights := make([]float64, n)
	candidates := make([]int, 0, n)

	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			candidates = candidates[:0]
			for gi, g := range gs {
				v := g.vote(x, y, r.Radius)
				votes[gi] = v
				scores[gi] = v.score
				trusted := len(g.shots) == 1 || v.support >= repeatMinSupport
				if trusted {
					candidates = append(candidates, gi)
					out.evidencePix[gi]++
				}
			}
			if len(candidates) == 0 {
				for gi := range gs {
					candidates = append(candidates, gi)
				}
			}
			best, certainty := winnerAmong(scores, candidates)

			var p color.NRGBA
			if r.Mode == "soft" {
				groupWeights(scores, candidates, best, r.Sharpness, weights)
				p = mixGroupColors(votes, weights)
			} else {
				p = votes[best].clean
			}

			dx, dy := x-box.Min.X, y-box.Min.Y
			out.photo.SetNRGBA(dx, dy, p)
			// 来源图始终按焦层高度（组）着色，而不是按某一张复拍。
			out.sources.SetNRGBA(dx, dy, gs[best].color)
			out.confidence.SetGray(dx, dy, color.Gray{uint8(math.Round(255 * certainty))})
			out.counts[best]++
		}
	}
	for gi := range gs {
		out.evidence[gi] = float64(out.evidencePix[gi]) / float64(total)
	}
	return out
}

func repeatNote(shotCount int, evidence float64) string {
	if shotCount < 2 {
		return "仅 1 张原片，缺少复拍依据，按单次采集流程处理"
	}
	return fmt.Sprintf("%d 张复拍按采集次序对齐，静止内容可信覆盖 %.1f%%", shotCount, 100*evidence)
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func runGroups(r request) (result, error) {
	if err := validateGroups(r); err != nil {
		return result{}, err
	}
	gs, err := loadGroups(r.Groups)
	if err != nil {
		return result{}, err
	}
	registerGroups(gs, r.Shift)
	box := groupsOverlap(gs)
	if box.Dx() <= 0 || box.Dy() <= 0 {
		return result{}, fmt.Errorf("复拍校正后的共同视野为空，请检查平移范围与图像尺寸")
	}
	out := mergeGroups(gs, box, r)
	photo, err := pngBytes(out.photo)
	if err != nil {
		return result{}, err
	}
	sources, err := pngBytes(out.sources)
	if err != nil {
		return result{}, err
	}
	confidence, err := pngBytes(out.confidence)
	if err != nil {
		return result{}, err
	}
	total := box.Dx() * box.Dy()
	stats := make([]PlaneStats, len(gs))
	multiShotGroups := 0
	for i, g := range gs {
		k := len(g.shots)
		if k >= 2 {
			multiShotGroups++
		}
		names := make([]string, k)
		shifts := make([]offset, k)
		for j, s := range g.shots {
			names[j] = s.name
			shifts[j] = s.shift
		}
		evidence := out.evidence[i]
		stats[i] = PlaneStats{
			Name:           g.name,
			Shift:          g.cross,
			Pixels:         out.counts[i],
			Shots:          k,
			Repeats:        k >= 2,
			Evidence:       round3(evidence),
			MissingRepeat:  k < 2,
			ShotNames:      names,
			ShotShifts:     shifts,
			EvidencePixels: out.evidencePix[i],
			TotalPixels:    total,
			Note:           repeatNote(k, evidence),
			Captures:       k,
			Frames:         k,
			RepeatCount:    k - 1,
			HasRepeats:     k >= 2,
			NoRepeat:       k < 2,
			RepeatEvidence: round3(evidence),
		}
	}
	return result{
		X:                    box.Min.X,
		Y:                    box.Min.Y,
		Width:                box.Dx(),
		Height:               box.Dy(),
		Fused:                photo,
		Sources:              sources,
		Confidence:           confidence,
		Planes:               stats,
		MultiShot:            multiShotGroups > 0,
		RepeatGroups:         multiShotGroups,
		MissingRepeats:       missingRepeatNames(stats),
		MissingRepeatHeights: missingRepeatNames(stats),
	}, nil
}
