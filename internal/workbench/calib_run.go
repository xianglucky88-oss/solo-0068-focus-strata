package workbench

import (
	"fmt"
	"image"
)

// runCalib 执行完整的灰阶卡校准择优合成流程。
func runCalib(r calibRequest) (calibResult, error) {
	if err := validateCalib(r); err != nil {
		return calibResult{}, err
	}
	planes := make([]Plane, len(r.Planes))
	for i, p := range r.Planes {
		planes[i] = Plane{Name: p.Name, PNG: p.PNG}
	}
	stack, err := load(planes)
	if err != nil {
		return calibResult{}, err
	}
	for i, p := range r.Planes {
		stack[i].shift = p.Shift
	}
	box := overlap(stack)
	if box.Empty() {
		return calibResult{}, fmt.Errorf("按给定平移后没有共同视野")
	}

	layers, refStats := calibrateStack(r, stack)
	qualified := 0
	for i := range layers {
		if layers[i].qualified {
			qualified++
		}
	}
	if qualified < 2 {
		return calibResult{}, fmt.Errorf("合格层不足两层，不生成校准图：%s", firstReason(layers))
	}

	// 平坦色块裁剪到共同视野。
	flats := make([]image.Rectangle, 0, len(r.Flats))
	for _, f := range r.Flats {
		rect := image.Rect(f.X, f.Y, f.X+f.Width, f.Y+f.Height).Intersect(box)
		if !rect.Empty() {
			flats = append(flats, rect)
		}
	}
	layerPtrs := make([]*calibLayer, len(layers))
	for i := range layers {
		layerPtrs[i] = &layers[i]
	}
	out := calibMerge(layerPtrs, box, r.Radius, flats)

	enc := func(img image.Image) []byte {
		b, encErr := pngBytes(img)
		if encErr != nil {
			panic(encErr)
		}
		return b
	}
	return calibResult{
		X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy(),
		Fused: enc(out.photo), Measurable: enc(out.measurable),
		SourcesR: enc(out.sourceR), SourcesG: enc(out.sourceG), SourcesB: enc(out.sourceB),
		Mains: enc(out.mains), Confidence: enc(out.confidence),
		Layers: buildReports(r, layers, refStats), Undetermined: out.undetermined,
	}, nil
}

func firstReason(layers []calibLayer) string {
	for _, layer := range layers {
		if !layer.qualified && layer.reason != "" {
			return layer.frame.name + "：" + layer.reason
		}
	}
	return "详见逐层报告"
}

func buildReports(r calibRequest, layers []calibLayer, refStats [][3]channelStat) []calibLayerReport {
	out := make([]calibLayerReport, len(layers))
	holdoutStep := holdoutIndex(r.Cards)
	for i, layer := range layers {
		rep := calibLayerReport{
			Name: layer.frame.name, Shift: layer.frame.shift,
			Qualified: layer.qualified, Reason: layer.reason,
		}
		for c := 0; c < 3; c++ {
			if !layer.qualified {
				continue
			}
			gain, bias := layer.lines[c].gain, layer.lines[c].bias
			ch := calibChannelReport{
				Gain:      &gain,
				Bias:      &bias,
				Support:   layer.support,
				Ambiguous: layer.ambiguous[c],
			}
			box := r.Cards[holdoutStep].Boxes[layer.index]
			rect := image.Rect(box.X, box.Y, box.X+box.Width, box.Y+box.Height).
				Add(image.Pt(layer.frame.shift.X, layer.frame.shift.Y))
			stat := boxStats(layer.frame.rgb, rect)[c]
			if !stat.clipped {
				pred := layer.lines[c].predict(stat.median)
				res := pred - refStats[holdoutStep][c].median
				ch.HoldoutCode = &pred
				ch.HoldoutError = &res
			}
			rep.Channels[c] = ch
		}
		out[i] = rep
	}
	return out
}
