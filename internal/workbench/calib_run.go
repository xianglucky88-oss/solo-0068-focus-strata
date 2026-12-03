package workbench

import (
	"fmt"
	"image"
)

type calibLayer struct {
	img    *image.NRGBA
	light  []float64
	sample sampling
	grid   *image.NRGBA
	bgMap  []float64
}

func runCalib(r calibRequest) (calibResult, error) {
	if err := validateCalib(&r); err != nil {
		return calibResult{}, err
	}
	layers := make([]calibLayer, len(r.Planes))
	for i, p := range r.Planes {
		img, err := decode(p.PNG)
		if err != nil {
			return calibResult{}, fmt.Errorf("%s：%w", p.Name, err)
		}
		s := newSampling(p, img.Rect.Dx(), img.Rect.Dy())
		layers[i] = calibLayer{img: img, light: luminance(img), sample: s}
	}
	samplings := make([]sampling, len(layers))
	lights := make([][]float64, len(layers))
	planeImgs := make([]*image.NRGBA, len(layers))
	for i := range layers {
		samplings[i] = layers[i].sample
		lights[i] = layers[i].light
		planeImgs[i] = layers[i].img
	}
	fov, err := commonFOV(samplings)
	if err != nil {
		return calibResult{}, err
	}
	// 校样实体必须整体位于两层共同实体内，否则探针可能读到视野外数据。
	for _, e := range r.Proof.Entities {
		r := physRect{
			e.CenterXUm - e.SizeXUm/2, e.CenterYUm - e.SizeYUm/2,
			e.CenterXUm + e.SizeXUm/2, e.CenterYUm + e.SizeYUm/2,
		}
		if !fov.contains(r.MinX, r.MinY) || !fov.contains(r.MaxX, r.MaxY) {
			return calibResult{}, fmt.Errorf("实体 %s 超出两层共同实体视野", e.Name)
		}
	}
	grid := newReferenceGrid(fov, r.RefPitchUm)
	grids := make([]*image.NRGBA, len(layers))
	bgMaps := make([][]float64, len(layers))
	for i := range layers {
		grids[i] = resampleLayer(layers[i].img, layers[i].sample, grid)
		bg := tenengradMap(layers[i].light, layers[i].sample.w, layers[i].sample.h)
		bgMaps[i] = resampleFloat(bg, layers[i].sample, grid)
	}

	// 每个实体独立计算各层带通焦度与可解析闸门权重。
	entityWeights := make([][]float64, len(r.Proof.Entities))
	for k, e := range r.Proof.Entities {
		energies := make([]float64, len(layers))
		allowed := make([]bool, len(layers))
		for p := range layers {
			f := evalEntityFocus(layers[p].sample, layers[p].light, e, r.ObservationUm)
			energies[p] = f.energy
			allowed[p] = f.eligible
		}
		entityWeights[k] = softmaxWeights(energies, allowed, r.Sharpness)
	}

	out := mergeGrid(planeImgs, samplings, grids, bgMaps, grid, r.Proof,
		entityWeights, r.Mode, r.Sharpness)
	probes := runProbes(out.photo, grid, samplings, lights, r.Proof,
		r.ObservationUm, r.Sharpness)

	photoPNG, err := pngBytes(out.photo)
	if err != nil {
		return calibResult{}, err
	}
	sourcePNG, err := pngBytes(out.sources)
	if err != nil {
		return calibResult{}, err
	}
	confPNG, err := pngBytes(out.confidence)
	if err != nil {
		return calibResult{}, err
	}
	stats := make([]calibStats, len(layers))
	for i, l := range layers {
		stats[i] = calibStats{Name: l.sample.plane.Name, Pixels: out.counts[i]}
	}
	return calibResult{
		FOV: fov, GridOriginX: grid.originX, GridOriginY: grid.originY,
		RefPitchUm: r.RefPitchUm, Width: grid.w, Height: grid.h,
		Fused: photoPNG, Sources: sourcePNG, Confidence: confPNG,
		Planes: stats, Probes: probes,
	}, nil
}
