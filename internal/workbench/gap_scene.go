package workbench

import (
	"image"
	"image/color"
	"math"
)

// gapScene 描述一张合成取证原片的物理布局，用于演示与测试。
// 刻线沿水平方向，坐标单位与请求中的实体单位一致。
type gapScene struct {
	width, height int
	scale         float64
	axisY         float64 // 像素
	refOffset     float64 // 参考细纹相对刻线的横向实体偏移（+t 方向）
	markerA       image.Point
	markerB       image.Point
	markerW       int
	markerH       int
	gaps          [][2]float64 // 实体 s 区间内刻线缺失
	refBreaks     [][2]float64 // 实体 s 区间内同平面参考细纹缺失
	dim           float64      // 整体亮度倍率（变暗不算缺口）
	blur          int          // 失焦半径（参考细纹因此不可分辨）
	hotspot       bool         // 缺口内的孤立亮点
	decoy         bool         // 起点查找窗内更靠近中心的重复亮刻线
	noMarkers     bool         // 不绘制两端标记
	seed          uint64
}

const (
	gapBottomLevel = 0.30
	gapLineLevel   = 0.72
	gapRefLevel    = 0.58
	gapMarkerLevel = 0.85
)

func (sc gapScene) render() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, sc.width, sc.height))
	rnd := newRng(sc.seed)
	lineT := sc.axisY
	refY := sc.axisY + sc.refOffset
	for y := 0; y < sc.height; y++ {
		for x := 0; x < sc.width; x++ {
			level := gapBottomLevel + 0.03*math.Sin(float64(x)*0.7)*math.Cos(float64(y)*0.5)
			level += 0.02 * (rnd.float64() - 0.5)
			img.SetNRGBA(x, y, grayLevel(level))
		}
	}
	// 同平面参考细纹（细而连续，占两行像素），失焦时会被均值化。
	ry := int(math.Round(refY))
	for x := 0; x < sc.width; x++ {
		s := float64(x-sc.markerA.X) * sc.scale
		if sc.inBreak(s) {
			continue
		}
		img.SetNRGBA(x, ry-1, grayLevel(gapRefLevel))
		img.SetNRGBA(x, ry, grayLevel(gapRefLevel))
	}
	// 主亮刻线，按实体缺口区间断开。
	for x := 0; x < sc.width; x++ {
		s := float64(x-sc.markerA.X) * sc.scale
		if sc.inGap(s) {
			continue
		}
		img.SetNRGBA(x, int(math.Round(lineT)), grayLevel(gapLineLevel))
	}
	if sc.hotspot {
		// 孤立亮点落在缺口中段，不足以把连续缺口切成两段。
		hp := sc.markerA.X + int(math.Round((sc.gaps[0][0]+sc.gaps[0][1])/2/sc.scale))
		img.SetNRGBA(hp, int(math.Round(lineT)), grayLevel(gapLineLevel))
	}
	// 两端标记：实心方块模板。
	if !sc.noMarkers {
		sc.stampMarker(img, sc.markerA)
		sc.stampMarker(img, sc.markerB)
	}
	if sc.decoy {
		// 比真正标记更靠近查找窗中心的重复刻线段，考验“先核对身份”。
		for y := sc.markerA.Y - 2; y <= sc.markerA.Y+2; y++ {
			for x := sc.markerA.X + 22; x < sc.markerA.X+34; x++ {
				img.SetNRGBA(x, y, grayLevel(gapLineLevel))
			}
		}
	}
	if sc.dim > 0 {
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i] = uint8(float64(img.Pix[i]) * sc.dim)
			img.Pix[i+1] = uint8(float64(img.Pix[i+1]) * sc.dim)
			img.Pix[i+2] = uint8(float64(img.Pix[i+2]) * sc.dim)
			img.Pix[i+3] = 255
		}
	}
	if sc.blur > 0 {
		img = boxBlur(img, sc.blur)
	}
	return img
}

func (sc gapScene) stampMarker(img *image.NRGBA, p image.Point) {
	for y := p.Y - sc.markerH/2; y < p.Y+(sc.markerH+1)/2; y++ {
		for x := p.X - sc.markerW/2; x < p.X+(sc.markerW+1)/2; x++ {
			img.SetNRGBA(x, y, grayLevel(gapMarkerLevel))
		}
	}
}

func (sc gapScene) inGap(s float64) bool {
	for _, g := range sc.gaps {
		if s >= g[0] && s < g[1] {
			return true
		}
	}
	return false
}

func (sc gapScene) inBreak(s float64) bool {
	for _, g := range sc.refBreaks {
		if s >= g[0] && s < g[1] {
			return true
		}
	}
	return false
}

func grayLevel(level float64) color.NRGBA {
	v := uint8(clampF(level, 0, 1) * 255)
	return color.NRGBA{R: v, G: v, B: v, A: 255}
}

func boxBlur(src *image.NRGBA, r int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(src.Bounds())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum [3]float64
			n := 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					xx, yy := clampI(x+dx, 0, w-1), clampI(y+dy, 0, h-1)
					p := src.NRGBAAt(xx, yy)
					sum[0] += float64(p.R)
					sum[1] += float64(p.G)
					sum[2] += float64(p.B)
					n++
				}
			}
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(sum[0] / float64(n)),
				G: uint8(sum[1] / float64(n)),
				B: uint8(sum[2] / float64(n)),
				A: 255,
			})
		}
	}
	return out
}

// rng 为确定性的轻量伪随机数，避免引入 math/rand 全局状态。
type rng struct{ state uint64 }

func newRng(seed uint64) *rng {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &rng{state: seed}
}

func (r *rng) uint64() uint64 {
	r.state ^= r.state << 13
	r.state ^= r.state >> 7
	r.state ^= r.state << 17
	return r.state
}

func (r *rng) float64() float64 {
	return float64(r.uint64()>>11) / float64(uint64(1)<<53)
}
