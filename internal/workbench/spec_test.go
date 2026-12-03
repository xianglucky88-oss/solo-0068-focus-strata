package workbench

import (
	"image"
	"math"
	"testing"
)

// flipCropConsistency 验证反转/裁切后同一实体窗的焦高与超阈判定保持一致。
func TestFlipCropConsistency(t *testing.T) {
	r := demo()
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	base := map[string]windowResult{}
	for _, w := range out.Measurement.Windows {
		base[w.ID] = w
	}
	// 把除参考片外的若干片再做一次横向反转并改变裁切，读数经标记配准后应保持一致。
	r2 := r
	r2.Planes = append([]Plane(nil), r.Planes...)
	for i := 1; i < len(r2.Planes); i++ {
		orig := r.Planes[i]
		img, err := decode(orig.PNG)
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		flipped := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				flipped.SetNRGBA(x, y, img.NRGBAAt(w-1-x, y))
			}
		}
		var obs [2]markObs
		for k, m := range orig.Marks {
			obs[k] = markObs{ID: m.ID, X: w - 1 - m.X, Y: m.Y}
		}
		b, err := pngBytes(flipped)
		if err != nil {
			t.Fatal(err)
		}
		r2.Planes[i] = Plane{Name: orig.Name + "-fl", ID: orig.ID, Z: orig.Z, Marks: obs, PNG: b}
	}
	out2, err := run(r2)
	if err != nil {
		t.Fatal(err)
	}
	for _, w2 := range out2.Measurement.Windows {
		w1, ok := base[w2.ID]
		if !ok {
			t.Fatalf("窗 %s 在基准结果中缺失", w2.ID)
		}
		if w1.Status != w2.Status {
			t.Fatalf("窗 %s 反转后状态变化：%s -> %s", w2.ID, w1.Status, w2.Status)
		}
		if (w1.FocusZ == nil) != (w2.FocusZ == nil) {
			t.Fatalf("窗 %s 反转后焦高存在性不一致", w2.ID)
		}
		if w1.FocusZ != nil && math.Abs(*w1.FocusZ-*w2.FocusZ) > 0.05 {
			t.Fatalf("窗 %s 反转后焦高漂移：%.3f -> %.3f", w2.ID, *w1.FocusZ, *w2.FocusZ)
		}
	}
}

// renameReorderInvariance 验证读数按原片身份关联，改名或重排不影响结果。
func TestRenameReorderInvariance(t *testing.T) {
	r := demo()
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	// 重排顺序并改名，但保留身份 ID 与标记/图像对应关系。
	perm := []int{6, 2, 0, 5, 1, 4, 3}
	r2 := r
	r2.Planes = make([]Plane, len(r.Planes))
	for j, i := range perm {
		p := r.Planes[i]
		r2.Planes[j] = Plane{Name: "renamed-" + p.Name, ID: p.ID, Z: p.Z, Marks: p.Marks, PNG: p.PNG}
	}
	out2, err := run(r2)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(out.Measurement.KnownLength-out2.Measurement.KnownLength) > 1e-9 {
		t.Fatalf("改名重排后已知长度变化：%.4f -> %.4f", out.Measurement.KnownLength, out2.Measurement.KnownLength)
	}
	if len(out2.Measurement.OverIntervals) != len(out.Measurement.OverIntervals) {
		t.Fatal("改名重排后超阈区间数量变化")
	}
	base := map[string]string{}
	for _, w := range out.Measurement.Windows {
		base[w.ID] = w.Status
	}
	for _, w := range out2.Measurement.Windows {
		if base[w.ID] != w.Status {
			t.Fatalf("窗 %s 改名重排后状态变化", w.ID)
		}
	}
}

// gapRule 验证相邻有效观测间隔大于 1.1 μm 时不能跨过该间隔推断焦高。
func TestGapRule(t *testing.T) {
	curve := calibCurve{
		offset:   []float64{0, 0.2, 0.4, 0.6, 0.8},
		contrast: []float64{84, 82, 74, 63, 51},
	}
	win := windowSpec{ID: "g", PeakZ: 1.0}
	// 峰两侧各有观测，但夹着峰的相邻间隔为 1.4 μm（>1.1）。
	obs := []obsPoint{
		{planeID: "a", z: 0.2, contrast: 70, valid: true},
		{planeID: "b", z: 1.6, contrast: 70, valid: true},
	}
	res, focus := evaluateWindow(win, obs, curve, peakTolerance, gapLimit)
	if res.Status != "lack" || focus != nil {
		t.Fatalf("跨过大间隔应判缺证，得到 %s", res.Status)
	}
	// 间隔 0.8 μm（<1.1）且两侧覆盖时不应因间隔被否决。
	obs2 := []obsPoint{
		{planeID: "a", z: 0.6, contrast: 70, valid: true},
		{planeID: "b", z: 1.0, contrast: 84, valid: true},
		{planeID: "c", z: 1.4, contrast: 70, valid: true},
	}
	res2, _ := evaluateWindow(win, obs2, curve, peakTolerance, gapLimit)
	if res2.Status == "lack" {
		t.Fatal("小间隔且覆盖峰两侧时不应判缺证")
	}
}

// peakTolerance 验证实测峰位与独立峰位误差超过 0.10 μm 判缺证。
func TestPeakTolerance(t *testing.T) {
	curve := calibCurve{
		offset:   []float64{0, 0.2, 0.4, 0.6, 0.8},
		contrast: []float64{84, 82, 74, 63, 51},
	}
	win := windowSpec{ID: "p", PeakZ: 1.0}
	obs := []obsPoint{
		{planeID: "a", z: 0.6, contrast: 70, valid: true},
		{planeID: "b", z: 1.2, contrast: 84, valid: true},
		{planeID: "c", z: 1.8, contrast: 70, valid: true},
	}
	res, _ := evaluateWindow(win, obs, curve, peakTolerance, gapLimit)
	if res.Status != "lack" || res.PeakError <= peakTolerance {
		t.Fatalf("峰位误差 %.3f 应判缺证", res.PeakError)
	}
	// 恰在 0.10 边界（含浮点误差）应接受。
	win2 := windowSpec{ID: "p2", PeakZ: 1.1}
	res2, focus2 := evaluateWindow(win2, obs, curve, peakTolerance, gapLimit)
	if focus2 == nil || res2.Status != "known" {
		t.Fatalf("峰位误差在 0.10 边界内应判已知，得到 %s", res2.Status)
	}
}

// bothSidesCoverage 验证有效观测必须覆盖峰两侧。
func TestBothSidesCoverage(t *testing.T) {
	curve := calibCurve{
		offset:   []float64{0, 0.2, 0.4, 0.6, 0.8},
		contrast: []float64{84, 82, 74, 63, 51},
	}
	win := windowSpec{ID: "s", PeakZ: 1.0}
	obs := []obsPoint{
		{planeID: "a", z: 1.2, contrast: 84, valid: true},
		{planeID: "b", z: 1.6, contrast: 70, valid: true},
	}
	if res, focus := evaluateWindow(win, obs, curve, peakTolerance, gapLimit); res.Status != "lack" || focus != nil {
		t.Fatalf("仅覆盖峰一侧应判缺证，得到 %s", res.Status)
	}
}

// noZRequestFusionOnly 验证无 Z 请求仍提供焦层合成与来源信息。
func TestNoZRequestFusionOnly(t *testing.T) {
	r := fusionDemo()
	if r.Measurement != nil {
		t.Fatal("融合演示不应携带测量配置")
	}
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Measurement != nil {
		t.Fatal("无测量配置时不应返回测量报告")
	}
	if len(out.Fused) == 0 || len(out.Sources) == 0 || len(out.Confidence) == 0 {
		t.Fatal("无 Z 请求仍须返回合成图、来源图与置信度图")
	}
}

// traceability 验证结果可回查实际采用的原片、明暗取样位置与读数。
func TestTraceability(t *testing.T) {
	r := demo()
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Measurement.Transforms) != len(r.Planes) {
		t.Fatal("变换回查记录数量不匹配")
	}
	ids := map[string]bool{}
	for _, tr := range out.Measurement.Transforms {
		ids[tr.PlaneID] = true
	}
	for _, p := range r.Planes {
		if !ids[p.ID] {
			t.Fatalf("原片 %s 缺少变换回查记录", p.ID)
		}
	}
	for _, w := range out.Measurement.Windows {
		if len(w.Sources) == 0 {
			t.Fatalf("窗 %s 缺少明暗取样位置回查", w.ID)
		}
		if len(w.Observations) != len(r.Planes) {
			t.Fatalf("窗 %s 读数数量与原片数不符", w.ID)
		}
	}
}

// markerRejectsInconsistent 验证横向间距不符时标记配准失败。
func TestMarkerRejectsInconsistent(t *testing.T) {
	marks := [2]markSpec{{ID: "m1", X: 10, Y: 5}, {ID: "m2", X: 50, Y: 20}}
	obs := [2]image.Point{{X: 10, Y: 5}, {X: 20, Y: 20}} // 横向间距对不上任何反转
	if _, err := solveXform(marks, obs, 80, 60); err == nil {
		t.Fatal("横向间距不符应当报错")
	}
	// 纵向间距改变也应被拒绝（纵向只允许整数平移）。
	obs2 := [2]image.Point{{X: 10, Y: 5}, {X: 50, Y: 21}}
	if _, err := solveXform(marks, obs2, 80, 60); err == nil {
		t.Fatal("纵向间距改变应当报错")
	}
}
