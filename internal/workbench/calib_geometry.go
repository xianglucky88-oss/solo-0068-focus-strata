package workbench

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// physRect 是实体物理坐标系（微米）中的轴对齐矩形，Min/Max 是四角坐标。
type physRect struct {
	MinX, MinY, MaxX, MaxY float64
}

func (r physRect) dx() float64 { return r.MaxX - r.MinX }
func (r physRect) dy() float64 { return r.MaxY - r.MinY }
func (r physRect) contains(x, y float64) bool {
	return x >= r.MinX && x <= r.MaxX && y >= r.MinY && y <= r.MaxY
}
func (r physRect) intersect(o physRect) physRect {
	return physRect{
		max(r.MinX, o.MinX), max(r.MinY, o.MinY),
		min(r.MaxX, o.MaxX), min(r.MaxY, o.MaxY),
	}
}
func (r physRect) empty() bool { return r.MaxX <= r.MinX || r.MaxY <= r.MinY }

// sampling 保存一层在图像采样坐标与实体物理坐标之间的标定关系。
// PitchXUm/PitchYUm 始终是“图像 x/y 轴”相邻像素的物理步距。
// 不换轴：图像 i -> 实体 X，图像 j -> 实体 Y；
// 换轴  ：图像 i -> 实体 Y，图像 j -> 实体 X。
type sampling struct {
	plane calibPlane
	w, h  int
	rect  physRect // 该层覆盖的实体视野
	stepX float64  // 图像 x 轴每像素对应的物理步距（= PitchX）
	stepY float64  // 图像 y 轴每像素对应的物理步距（= PitchY）
}

func newSampling(p calibPlane, w, h int) sampling {
	s := sampling{plane: p, w: w, h: h, stepX: p.PitchXUm, stepY: p.PitchYUm}
	if p.AxesSwapped {
		// 图像 w 个 x 像素（步距 PitchX）沿实体 Y；
		// 图像 h 个 y 像素（步距 PitchY）沿实体 X。
		s.rect = physRect{
			MinX: p.OriginXUm,
			MinY: p.OriginYUm,
			MaxX: p.OriginXUm + float64(h)*p.PitchYUm,
			MaxY: p.OriginYUm + float64(w)*p.PitchXUm,
		}
	} else {
		s.rect = physRect{
			MinX: p.OriginXUm,
			MinY: p.OriginYUm,
			MaxX: p.OriginXUm + float64(w)*p.PitchXUm,
			MaxY: p.OriginYUm + float64(h)*p.PitchYUm,
		}
	}
	return s
}

// toImage 把实体坐标换算成该层的连续图像坐标（像素中心为半整数偏移）。
func (s sampling) toImage(x, y float64) (ix, iy float64) {
	p := s.plane
	if p.AxesSwapped {
		// 实体 X 沿图像 y（步距 PitchY=stepY），实体 Y 沿图像 x（步距 PitchX=stepX）。
		ix = (y-p.OriginYUm)/s.stepX - 0.5
		iy = (x-p.OriginXUm)/s.stepY - 0.5
	} else {
		ix = (x-p.OriginXUm)/s.stepX - 0.5
		iy = (y-p.OriginYUm)/s.stepY - 0.5
	}
	return ix, iy
}

// physicalPitch 返回该层在指定“实体轴”上的采样步距（微米/像素）。
func (s sampling) physicalPitch(axis string) float64 {
	if s.plane.AxesSwapped {
		if axis == "x" {
			return s.stepY // 实体 X 沿图像 y
		}
		return s.stepX // 实体 Y 沿图像 x
	}
	if axis == "x" {
		return s.stepX
	}
	return s.stepY
}

func commonFOV(layers []sampling) (physRect, error) {
	fov := layers[0].rect
	for _, s := range layers[1:] {
		fov = fov.intersect(s.rect)
	}
	if fov.empty() {
		return physRect{}, fmt.Errorf("两层标定后的实体视野没有重叠区域")
	}
	return fov, nil
}

// referenceGrid 是按指定参考步距铺在共同视野上的各向同性网格，
// 最外层采样中心离视野边界至少留出半个参考步距。
type referenceGrid struct {
	originX, originY float64
	pitch            float64
	w, h             int
	fov              physRect
}

func newReferenceGrid(fov physRect, pitch float64) referenceGrid {
	w := int(math.Floor(fov.dx()/pitch + 1e-9))
	h := int(math.Floor(fov.dy()/pitch + 1e-9))
	spanX, spanY := float64(w)*pitch, float64(h)*pitch
	return referenceGrid{
		originX: fov.MinX + (fov.dx()-spanX)/2,
		originY: fov.MinY + (fov.dy()-spanY)/2,
		pitch:   pitch, w: w, h: h, fov: fov,
	}
}

// center 返回参考格 (i,j) 采样中心的实体坐标。
func (g referenceGrid) center(i, j int) (float64, float64) {
	return g.originX + (float64(i)+0.5)*g.pitch, g.originY + (float64(j)+0.5)*g.pitch
}

// resampleLayer 用双线性插值把一张原片重采样到参考格。
// 坐标换算全部走标定关系，绝不直接复用原片像素索引。
func resampleLayer(img *image.NRGBA, s sampling, g referenceGrid) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, g.w, g.h))
	for j := 0; j < g.h; j++ {
		for i := 0; i < g.w; i++ {
			x, y := g.center(i, j)
			ix, iy := s.toImage(x, y)
			x0, y0 := int(math.Floor(ix)), int(math.Floor(iy))
			fx, fy := ix-float64(x0), iy-float64(y0)
			// 超出实体视野的参考格点（理论上不应出现）按边界夹紧。
			x0c := max(0, min(s.w-1, x0))
			x1c := max(0, min(s.w-1, x0+1))
			y0c := max(0, min(s.h-1, y0))
			y1c := max(0, min(s.h-1, y0+1))
			p00 := img.NRGBAAt(x0c, y0c)
			p10 := img.NRGBAAt(x1c, y0c)
			p01 := img.NRGBAAt(x0c, y1c)
			p11 := img.NRGBAAt(x1c, y1c)
			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy
			mix := func(a, b, c, d uint8) uint8 {
				v := float64(a)*w00 + float64(b)*w10 + float64(c)*w01 + float64(d)*w11
				return uint8(math.Round(min(255, max(0, v))))
			}
			out.SetNRGBA(i, j, color.NRGBA{
				R: mix(p00.R, p10.R, p01.R, p11.R),
				G: mix(p00.G, p10.G, p01.G, p11.G),
				B: mix(p00.B, p10.B, p01.B, p11.B),
				A: 255,
			})
		}
	}
	return out
}
