package workbench

import (
	"image"
	"image/color"
	"math"
)

// syntheticScene 是连续实体坐标系中的校样：若干条纹区域加平滑背景。
// 所有尺寸单位为微米，渲染时在 0.25μm 的细网格上取值，再由各层按自身
// 横纵步距与换轴关系重采样，模拟换镜头后的两张原片。
type syntheticScene struct {
	widthUm, heightUm float64
	entities          []proofEntity
	// sharpLayer[k] 表示实体 k 的清晰层索引（0 或 1），另一层对该区域散焦。
	sharpLayer []int
}

func buildProofScene() syntheticScene {
	ents := []proofEntity{
		// 细竖纹：周期 1.2μm，粗采样方向（实体 X 步距 0.8μm）无法解析。
		{Name: "fine-vertical", CenterXUm: 70, CenterYUm: 60, SizeXUm: 30, SizeYUm: 36,
			Orientation: "vertical", PitchUm: 1.2},
		// 细横纹：周期 1.2μm，另一层的粗采样方向（实体 Y 步距 0.8μm）无法解析。
		{Name: "fine-horizontal", CenterXUm: 150, CenterYUm: 60, SizeXUm: 30, SizeYUm: 36,
			Orientation: "horizontal", PitchUm: 1.2},
		// 粗结构，两层都能解析，但各自在指定层更清晰。
		{Name: "coarse-vertical", CenterXUm: 70, CenterYUm: 150, SizeXUm: 40, SizeYUm: 44,
			Orientation: "vertical", PitchUm: 4.0},
		{Name: "coarse-horizontal", CenterXUm: 150, CenterYUm: 150, SizeXUm: 40, SizeYUm: 44,
			Orientation: "horizontal", PitchUm: 4.0},
	}
	return syntheticScene{
		widthUm: 220, heightUm: 200, entities: ents,
		// 层 0 在实体 X 细采样，负责细竖纹与粗横纹；
		// 层 1 在实体 Y 细采样，负责细横纹与粗竖纹。
		sharpLayer: []int{0, 1, 1, 0},
	}
}

// sampleScene 在连续空间 (x,y)（微米）处取亮度 0..1。
func (sc syntheticScene) sampleScene(x, y float64) float64 {
	// 平滑背景：低起伏浮雕，保证没有标注的区域也有可融合的纹理。
	v := 0.55 + 0.06*math.Sin(0.11*x+0.13*math.Sin(0.07*y)) +
		0.05*math.Cos(0.09*y-0.04*x)
	for _, e := range sc.entities {
		r := physRect{
			e.CenterXUm - e.SizeXUm/2, e.CenterYUm - e.SizeYUm/2,
			e.CenterXUm + e.SizeXUm/2, e.CenterYUm + e.SizeYUm/2,
		}
		if !r.contains(x, y) {
			continue
		}
		phase := 2 * math.Pi / e.PitchUm
		amp := 0.34
		if e.Orientation == "vertical" {
			v = 0.5 + amp*math.Cos(phase*(x-r.MinX))
		} else {
			v = 0.5 + amp*math.Cos(phase*(y-r.MinY))
		}
	}
	return math.Max(0, math.Min(1, v))
}

// renderPlane 在一张高分辨率连续网格上渲染场景，再按该层标定做盒式面积
// 采样，得到该层原片；散焦层对其负责区域施加沿条纹法向的物理高斯模糊，
// 并降低对比度，使清晰层在物理尺度焦度上稳定占优。
// layerIndex 是该层在两层中的角色（0/1），与是否换轴无关。
func (sc syntheticScene) renderPlane(p calibPlane, outW, outH, layerIndex int) *image.NRGBA {
	const fine = 0.25 // 连续网格 0.25μm，远小于最细步距
	fw := int(math.Round(sc.widthUm / fine))
	fh := int(math.Round(sc.heightUm / fine))
	fineImg := make([]float64, fw*fh)
	for j := 0; j < fh; j++ {
		for i := 0; i < fw; i++ {
			x, y := (float64(i)+0.5)*fine, (float64(j)+0.5)*fine
			fineImg[j*fw+i] = sc.sampleScene(x, y)
		}
	}
	// 区域级散焦在连续网格上按实体方向做单轴高斯模糊，角色由调用方指定。
	for k, e := range sc.entities {
		if sc.sharpLayer[k] == layerIndex {
			continue
		}
		// 非清晰层：法向 sigma 取条纹周期的 0.9 倍，足以抹掉该方向纹理。
		sigma := e.PitchUm * 0.9 / fine
		r := physRect{
			e.CenterXUm - e.SizeXUm/2, e.CenterYUm - e.SizeYUm/2,
			e.CenterXUm + e.SizeXUm/2, e.CenterYUm + e.SizeYUm/2,
		}
		axis := "x"
		if e.Orientation == "horizontal" {
			axis = "y"
		}
		fineImg = gaussianBlurRegion(fineImg, fw, fh, r, fine, sigma, axis)
	}

	s := newSampling(p, outW, outH)
	img := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for j := 0; j < outH; j++ {
		for i := 0; i < outW; i++ {
			// 该像素中心对应的实体坐标（盒式积分取中心邻域均值模拟面积采样）。
			var px, py float64
			if p.AxesSwapped {
				px = p.OriginXUm + (float64(j)+0.5)*p.PitchYUm
				py = p.OriginYUm + (float64(i)+0.5)*p.PitchXUm
			} else {
				px = p.OriginXUm + (float64(i)+0.5)*p.PitchXUm
				py = p.OriginYUm + (float64(j)+0.5)*p.PitchYUm
			}
			v := areaSample(fineImg, fw, fh, fine, px, py,
				s.physicalPitch("x"), s.physicalPitch("y"))
			g := uint8(math.Round(255 * v))
			img.SetNRGBA(i, j, color.NRGBA{g, g, g, 255})
		}
	}
	return img
}

// areaSample 在连续网格上对以 (cx,cy) 为中心、物理尺寸 px×py 的盒区取均值，
// 盒区落在像素覆盖范围内，天然产生粗采样下的混叠假细条。
func areaSample(grid []float64, fw, fh int, fine, cx, cy, px, py float64) float64 {
	x0 := max(0, int(math.Floor((cx-px/2)/fine)))
	x1 := min(fw-1, int(math.Floor((cx+px/2)/fine)))
	y0 := max(0, int(math.Floor((cy-py/2)/fine)))
	y1 := min(fh-1, int(math.Floor((cy+py/2)/fine)))
	var sumV float64
	var n int
	for j := y0; j <= y1; j++ {
		for i := x0; i <= x1; i++ {
			sumV += grid[j*fw+i]
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sumV / float64(n)
}

// gaussianBlurRegion 只在指定实体内沿一个轴做一维高斯模糊（可分离的单轴），
// 模拟该层对某方向条纹的散焦；区域外像素保持不变。
func gaussianBlurRegion(grid []float64, fw, fh int, r physRect, fine, sigma float64, axis string) []float64 {
	out := make([]float64, len(grid))
	copy(out, grid)
	half := int(math.Ceil(2.5 * sigma))
	kernel := make([]float64, 2*half+1)
	var norm float64
	for n := -half; n <= half; n++ {
		k := math.Exp(-0.5 * math.Pow(float64(n)/sigma, 2))
		kernel[n+half] = k
		norm += k
	}
	for i := range kernel {
		kernel[i] /= norm
	}
	for j := 0; j < fh; j++ {
		for i := 0; i < fw; i++ {
			x, y := (float64(i)+0.5)*fine, (float64(j)+0.5)*fine
			if !r.contains(x, y) {
				continue
			}
			var acc float64
			for n := -half; n <= half; n++ {
				var ii, jj int
				if axis == "x" {
					ii, jj = max(0, min(fw-1, i+n)), j
				} else {
					ii, jj = i, max(0, min(fh-1, j+n))
				}
				acc += kernel[n+half] * grid[jj*fw+ii]
			}
			out[j*fw+i] = acc
		}
	}
	return out
}
