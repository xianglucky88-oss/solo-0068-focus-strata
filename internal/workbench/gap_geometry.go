package workbench

import (
	"image"
	"math"
	"sort"
)

type gapFrame struct {
	name  string
	img   *image.NRGBA
	light []float64
	w, h  int
}

// lineGeom 由两次标记定位建立的刻线坐标系。
// s 为沿刻线自起点标记量起的实体距离，t 为横向实体偏移。
type lineGeom struct {
	ax, ay float64 // 起点标记中心（像素）
	ux, uy float64 // 沿刻线单位向量（像素）
	px, py float64 // 横向单位向量（像素）
	scale  float64 // 每像素实体长度
}

func newLineGeom(a, b [2]float64, scale float64) lineGeom {
	dx, dy := b[0]-a[0], b[1]-a[1]
	length := math.Hypot(dx, dy)
	ux, uy := dx/length, dy/length
	return lineGeom{
		ax: a[0], ay: a[1],
		ux: ux, uy: uy,
		px: -uy, py: ux,
		scale: scale,
	}
}

// point 把实体坐标 (s,t) 映射为帧像素坐标。
func (g lineGeom) point(s, t float64) (float64, float64) {
	along, across := s/g.scale, t/g.scale
	return g.ax + along*g.ux + across*g.px, g.ay + along*g.uy + across*g.py
}

// sample 双线性读取亮度，越界位置夹到边缘像素。
func (f gapFrame) sample(x, y float64) float64 {
	x = clampF(x, 0, float64(f.w-1))
	y = clampF(y, 0, float64(f.h-1))
	x0, y0 := math.Floor(x), math.Floor(y)
	ix, iy := int(x0), int(y0)
	ix1, iy1 := min(ix+1, f.w-1), min(iy+1, f.h-1)
	fx, fy := x-x0, y-y0
	i00 := f.light[iy*f.w+ix]
	i10 := f.light[iy*f.w+ix1]
	i01 := f.light[iy1*f.w+ix]
	i11 := f.light[iy1*f.w+ix1]
	top := i00*(1-fx) + i10*fx
	bottom := i01*(1-fx) + i11*fx
	return top*(1-fy) + bottom*fy
}

// stripReading 沿实体条带 [s0,s1]×[t0,t1] 网格采样，返回亮度中位数与像素包围盒。
// 中位数使孤立亮点/坏点无法主导读数，避免把连续缺口切开。
func (g lineGeom) stripReading(f gapFrame, s0, s1, t0, t1 float64) (float64, gapRect) {
	nS := clampI(int((s1-s0)/g.scale), 1, 48)
	nT := clampI(int((t1-t0)/g.scale), 1, 24)
	values := make([]float64, 0, nS*nT)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for i := 0; i < nS; i++ {
		s := s0 + (float64(i)+0.5)*(s1-s0)/float64(nS)
		for j := 0; j < nT; j++ {
			t := t0 + (float64(j)+0.5)*(t1-t0)/float64(nT)
			x, y := g.point(s, t)
			values = append(values, f.sample(x, y))
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		}
	}
	sort.Float64s(values)
	median := values[len(values)/2]
	box := gapRect{
		X:      int(math.Floor(minX)),
		Y:      int(math.Floor(minY)),
		Width:  max(1, int(math.Ceil(maxX))-int(math.Floor(minX))+1),
		Height: max(1, int(math.Ceil(maxY))-int(math.Floor(minY))+1),
	}
	return median, box
}

// overlap 返回条带 s 区间与 [s0,s1] 的交集；无交集时 ok=false。
func (r gapStrip) overlap(s0, s1 float64) (float64, float64, bool) {
	from, to := max(s0, r.From), min(s1, r.To)
	return from, to, to > from
}

func clampF(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
func clampI(v, lo, hi int) int         { return max(lo, min(hi, v)) }
