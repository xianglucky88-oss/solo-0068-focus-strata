package workbench

import (
	"fmt"
)

// runMasked 处理启用了逐像素有效标注的请求：
// 每张焦层可携带同尺寸遮罩；合成视野固定为参考层（第一张 PNG）
// 的完整尺寸，而不是各平移帧的共同交集。
func runMasked(r request) (result, error) {
	if err := validate(r); err != nil {
		return result{}, err
	}
	stack, err := load(r.Planes)
	if err != nil {
		return result{}, err
	}

	masks := make([]*validityMask, len(stack))
	anyMask := false
	for i := range stack {
		data, inverted := r.planeMaskData(i)
		if len(data) == 0 {
			continue
		}
		m, err := decodeMask(data, stack[i].rgb.Bounds(), inverted)
		if err != nil {
			return result{}, fmt.Errorf("%s：%w", r.Planes[i].Name, err)
		}
		masks[i] = m
		anyMask = true
	}
	// 未携带遮罩的焦层视为整帧有效；仍由 validAt 负责平移后越界判定，
	// 因此参考层视野边缘不会把帧外零值误当成可用候选。
	for i, f := range stack {
		if masks[i] != nil {
			continue
		}
		w, h := f.rgb.Rect.Dx(), f.rgb.Rect.Dy()
		m := &validityMask{w: w, h: h, valid: make([]bool, w*h)}
		for j := range m.valid {
			m.valid[j] = true
		}
		masks[i] = m
	}

	if anyMask {
		registerValid(stack, masks, r.Shift)
	} else {
		register(stack, r.Shift)
	}

	box := stack[0].rgb.Rect
	merged := mergeMasked(stack, masks, focusMapsMasked(stack, masks), box, r)

	photo, err := pngBytes(merged.photo)
	if err != nil {
		return result{}, err
	}
	sources, err := pngBytes(merged.sources)
	if err != nil {
		return result{}, err
	}
	confidence, err := pngBytes(merged.confidence)
	if err != nil {
		return result{}, err
	}
	evidence, err := pngBytes(merged.evidence)
	if err != nil {
		return result{}, err
	}
	stats := make([]PlaneStats, len(stack))
	for i, f := range stack {
		stats[i] = PlaneStats{Name: f.name, Shift: f.shift, Pixels: merged.counts[i]}
	}
	return result{
		X:          box.Min.X,
		Y:          box.Min.Y,
		Width:      box.Dx(),
		Height:     box.Dy(),
		Fused:      photo,
		Sources:    sources,
		Confidence: confidence,
		Evidence:   evidence,
		Planes:     stats,
		Masked:     true,
		Missing:    merged.missing,
	}, nil
}
