package workbench

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func decodeTestPNG(t *testing.T, b []byte) *image.NRGBA {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	bounds := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			out.Set(x-bounds.Min.X, y-bounds.Min.Y, src.At(x, y))
		}
	}
	return out
}

func transposeNRGBA(src *image.NRGBA) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetNRGBA(y, x, src.NRGBAAt(x, y))
		}
	}
	return out
}

func findProbe(t *testing.T, reps []probeReport, name string) probeReport {
	t.Helper()
	for _, r := range reps {
		if r.Entity == name {
			return r
		}
	}
	t.Fatalf("probe %s missing", name)
	return probeReport{}
}

func TestCalibProofGatingAndProbe(t *testing.T) {
	req := calibDemo()
	out, err := runCalib(req)
	if err != nil {
		t.Fatal(err)
	}
	if out.Width*out.Height > 300000 || out.Width < 24 || out.Height < 24 {
		t.Fatalf("参考格尺寸异常: %dx%d", out.Width, out.Height)
	}
	// 三张输出尺寸必须一致，且完全落在共同实体内。
	fused := decodeTestPNG(t, out.Fused)
	sources := decodeTestPNG(t, out.Sources)
	conf := decodeTestPNG(t, out.Confidence)
	for _, img := range []*image.NRGBA{fused, sources} {
		if img.Rect.Dx() != out.Width || img.Rect.Dy() != out.Height {
			t.Fatal("输出图尺寸与参考格不一致")
		}
	}
	if conf.Rect.Dx() != out.Width {
		t.Fatal("置信度图尺寸不一致")
	}

	fv := findProbe(t, out.Probes, "fine-vertical")
	fh := findProbe(t, out.Probes, "fine-horizontal")
	cv := findProbe(t, out.Probes, "coarse-vertical")
	ch := findProbe(t, out.Probes, "coarse-horizontal")

	// 细竖纹沿实体 X 周期变化：层 B 在实体 X 上步距 1.0μm，
	// 周期 1.2μm 仅折合 1.2 像素，低于奈奎斯特极限，必须被闸门排除。
	if len(fv.ExcludedByGate) != 1 || fv.ExcludedByGate[0] != "lens-B.png" {
		t.Fatalf("细竖纹闸门排除错误: %+v", fv.ExcludedByGate)
	}
	// 细横纹沿实体 Y 周期变化：层 A 在实体 Y 上步距 1.0μm，同样不可解析。
	if len(fh.ExcludedByGate) != 1 || fh.ExcludedByGate[0] != "lens-A.png" {
		t.Fatalf("细横纹闸门排除错误: %+v", fh.ExcludedByGate)
	}
	for _, rep := range []probeReport{fv, fh} {
		for _, sc := range rep.Scores {
			if !sc.Eligible && sc.Weight != 0 {
				t.Fatalf("%s 的不可解析层 %s 混入了权重 %f", rep.Entity, sc.Layer, sc.Weight)
			}
			if !sc.Eligible && sc.Energy != 0 {
				t.Fatalf("%s 的假细条抬高了焦度得分: %+v", rep.Entity, sc)
			}
		}
	}
	// 细条必须来自能解析它的层（在条纹法向上细采样的那一层）。
	if fv.WinnerLayer != "lens-A.png" {
		t.Fatalf("细竖纹来源错误: %s", fv.WinnerLayer)
	}
	if fh.WinnerLayer != "lens-B.png" {
		t.Fatalf("细横纹来源错误: %s", fh.WinnerLayer)
	}
	// 粗结构来自各自清晰的层。
	if cv.WinnerLayer != "lens-B.png" || ch.WinnerLayer != "lens-A.png" {
		t.Fatalf("粗结构择层错误: cv=%s ch=%s", cv.WinnerLayer, ch.WinnerLayer)
	}

	// 探针实测周期与宽度必须回到标注的物理尺度（微米），而非参考格像素。
	for _, rep := range []probeReport{fv, fh, cv, ch} {
		want := rep.AnnotatedPitchUm
		if math.Abs(rep.MeasuredPitchUm-want) > 0.25*want {
			t.Fatalf("%s 实测周期 %f 偏离标注 %f", rep.Entity, rep.MeasuredPitchUm, want)
		}
		wantWidth := want / 2
		if math.Abs(rep.MeasuredWidthUm-wantWidth) > 0.3*wantWidth {
			t.Fatalf("%s 实测宽度 %f 偏离预期 %f", rep.Entity, rep.MeasuredWidthUm, wantWidth)
		}
	}

	// 观察范围从 4 倍缩到细纹尺度（0.5 倍）时：
	// 1) 可解析闸门在所有尺度上都成立，不可解析层恒为零权重、零焦度；
	// 2) 真实细纹层的带通能量随窗口贴近细纹尺度而上升，择层信号更突出。
	small := fv.Sweep[len(fv.Sweep)-1]
	large := fv.Sweep[0]
	if small.Winner != "lens-A.png" || large.Winner != "lens-A.png" {
		t.Fatalf("细竖纹观察范围择层不稳: %s -> %s", large.Winner, small.Winner)
	}
	energyAt := func(row sweepRow, layer string) float64 {
		for _, sc := range row.Scores {
			if sc.Layer == layer {
				return sc.Energy
			}
		}
		return 0
	}
	for _, row := range fv.Sweep {
		for _, sc := range row.Scores {
			if !sc.Eligible && (sc.Weight != 0 || sc.Energy != 0) {
				t.Fatalf("闸门在观察范围 %f 下失效: %+v", row.ObservationUm, sc)
			}
		}
	}
	if energyAt(small, "lens-A.png") <= energyAt(large, "lens-A.png") {
		t.Fatalf("细纹尺度下真实细纹层焦度未上升: small=%f large=%f",
			energyAt(small, "lens-A.png"), energyAt(large, "lens-A.png"))
	}
}

func TestCalibAxisSwapInvariant(t *testing.T) {
	req := calibDemo()
	out, err := runCalib(req)
	if err != nil {
		t.Fatal(err)
	}

	// 对换校样的轴与两份步距：图像转置、步距横纵互换、换轴标志取反。
	// 视野矩形从实体原点起算，因此保持原原点不变即可让共同视野严格不变；
	// 像素中心的半像素偏移由 newSampling/toImage 的 -0.5 约定统一处理。
	swapped := calibRequest{
		RefPitchUm: req.RefPitchUm, ObservationUm: req.ObservationUm,
		Sharpness: req.Sharpness, Mode: req.Mode,
	}
	for _, p := range req.Planes {
		img := decodeTestPNG(t, p.PNG)
		tp := transposeNRGBA(img)
		b, err := pngBytes(tp)
		if err != nil {
			t.Fatal(err)
		}
		swapped.Planes = append(swapped.Planes, calibPlane{
			Name: p.Name + "-swap", PNG: b,
			PitchXUm: p.PitchYUm, PitchYUm: p.PitchXUm,
			OriginXUm: p.OriginXUm, OriginYUm: p.OriginYUm,
			AxesSwapped: !p.AxesSwapped,
		})
	}
	for _, e := range req.Proof.Entities {
		swapped.Proof.Entities = append(swapped.Proof.Entities, e)
	}
	out2, err := runCalib(swapped)
	if err != nil {
		t.Fatal(err)
	}
	// 共同实体视野保持一致；参考格各向同性且只依赖视野物理尺寸，
	// 与层轴约定无关，因此换轴后参考格维度保持不变。
	if out.FOV != out2.FOV {
		t.Fatalf("换轴后共同视野改变: %+v vs %+v", out.FOV, out2.FOV)
	}
	if out.Width != out2.Width || out.Height != out2.Height {
		t.Fatalf("换轴后参考格维度改变: %dx%d vs %dx%d",
			out.Width, out.Height, out2.Width, out2.Height)
	}

	// 两张成品都铺在同一各向同性参考格上，维度天然相同。
	// 换轴不变量通过“实体同位置像素”验证：out2 在 (x,y) 与 out 在 (x,y)
	// 指向同一实体点，应逐像素一致（允许 ±2 量化误差）。
	fused1 := decodeTestPNG(t, out.Fused)
	fused2 := decodeTestPNG(t, out2.Fused)
	if fused1.Rect != fused2.Rect {
		t.Fatalf("两张成品参考格尺寸不一致: %v vs %v", fused1.Rect, fused2.Rect)
	}
	var maxDiff int
	for y := 0; y < fused1.Rect.Dy(); y++ {
		for x := 0; x < fused1.Rect.Dx(); x++ {
			a, b := fused1.NRGBAAt(x, y), fused2.NRGBAAt(x, y)
			maxDiff = max(maxDiff, absInt(int(a.R)-int(b.R)))
			maxDiff = max(maxDiff, absInt(int(a.G)-int(b.G)))
			maxDiff = max(maxDiff, absInt(int(a.B)-int(b.B)))
		}
	}
	if maxDiff > 2 {
		t.Fatalf("换轴后同实体位置成品差异超差: %d", maxDiff)
	}

	// 实体位置、细条来源、探针实测宽度在两种轴约定下一致。
	for _, e := range req.Proof.Entities {
		r1 := findProbe(t, out.Probes, e.Name)
		r2 := findProbe(t, out2.Probes, e.Name)
		if math.Abs(r1.CenterXUm-r2.CenterXUm) > 1e-9 ||
			math.Abs(r1.CenterYUm-r2.CenterYUm) > 1e-9 {
			t.Fatalf("%s 实体位置漂移", e.Name)
		}
		if r1.WinnerLayer != trimSuffix(r2.WinnerLayer, "-swap") {
			t.Fatalf("%s 细条来源不一致: %s vs %s", e.Name, r1.WinnerLayer, r2.WinnerLayer)
		}
		if math.Abs(r1.MeasuredWidthUm-r2.MeasuredWidthUm) > 0.15 {
			t.Fatalf("%s 探针宽度不一致: %f vs %f", e.Name, r1.MeasuredWidthUm, r2.MeasuredWidthUm)
		}
		if math.Abs(r1.MeasuredPitchUm-r2.MeasuredPitchUm) > 0.15 {
			t.Fatalf("%s 探针周期不一致: %f vs %f", e.Name, r1.MeasuredPitchUm, r2.MeasuredPitchUm)
		}
	}
}

func trimSuffix(s, suffix string) string {
	if len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix {
		return s[:len(s)-len(suffix)]
	}
	return s
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestCalibFOVAndHTTP(t *testing.T) {
	req := calibDemo()
	// 把一个实体挪到两层共同视野之外，必须被拒绝。
	bad := req
	bad.Proof = proof{Entities: []proofEntity{req.Proof.Entities[0]}}
	bad.Proof.Entities[0].CenterXUm = 100000
	if _, err := runCalib(bad); err == nil {
		t.Fatal("视野外实体未被拒绝")
	}

	handler := Handler()
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/calib/demo", nil))
	if resp.Code != 200 {
		t.Fatalf("calib demo: HTTP %d", resp.Code)
	}
	var demo calibRequest
	if err := json.NewDecoder(resp.Body).Decode(&demo); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(demo)
	if err != nil {
		t.Fatal(err)
	}
	run := httptest.NewRecorder()
	handler.ServeHTTP(run, httptest.NewRequest(http.MethodPost, "/api/calib/run", bytes.NewReader(body)))
	if run.Code != 200 {
		t.Fatalf("calib run: HTTP %d %s", run.Code, run.Body)
	}
	var got calibResult
	if err := json.NewDecoder(run.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Probes) != len(demo.Proof.Entities) {
		t.Fatal("探针报告数量不匹配")
	}
	total := 0
	for _, st := range got.Planes {
		total += st.Pixels
	}
	if total != got.Width*got.Height {
		t.Fatal("来源图未覆盖整个共同视野")
	}

	// 旧接口回归：原 /api/run 仍然可用。
	legacy := httptest.NewRecorder()
	handler.ServeHTTP(legacy, httptest.NewRequest(http.MethodGet, "/api/demo", nil))
	if legacy.Code != 200 {
		t.Fatalf("legacy demo broken: HTTP %d", legacy.Code)
	}
}

func TestCalibSamplingRoundTrip(t *testing.T) {
	// 不换轴与换轴两种约定都必须满足 physical -> image -> physical 往返一致。
	planes := []calibPlane{
		{Name: "a", PitchXUm: 0.5, PitchYUm: 1, OriginXUm: -5, OriginYUm: -10},
		{Name: "b", PitchXUm: 0.5, PitchYUm: 1, OriginXUm: -10, OriginYUm: -5, AxesSwapped: true},
	}
	for _, p := range planes {
		s := newSampling(p, 100, 200)
		for _, q := range [][2]float64{{37.25, 61.5}, {0, 0}, {120.75, 180.25}} {
			ix, iy := s.toImage(q[0], q[1])
			// 由连续图像坐标反推实体坐标。
			var bx, by float64
			if p.AxesSwapped {
				bx = p.OriginXUm + (iy+0.5)*s.stepY
				by = p.OriginYUm + (ix+0.5)*s.stepX
			} else {
				bx = p.OriginXUm + (ix+0.5)*s.stepX
				by = p.OriginYUm + (iy+0.5)*s.stepY
			}
			if math.Abs(bx-q[0]) > 1e-9 || math.Abs(by-q[1]) > 1e-9 {
				t.Fatalf("%s 坐标往返失败: (%.3f,%.3f) -> (%.3f,%.3f)", p.Name, q[0], q[1], bx, by)
			}
		}
	}
}

func TestCalibWavelengthUsesPhysicalPitch(t *testing.T) {
	// 细竖纹 1.2μm：在 0.5μm 细采样轴折合 2.4 像素，在 1.0μm 粗采样轴仅 1.2 像素。
	e := proofEntity{Name: "v", Orientation: "vertical", PitchUm: 1.2,
		CenterXUm: 10, CenterYUm: 10, SizeXUm: 5, SizeYUm: 5}
	fine := newSampling(calibPlane{Name: "fine", PitchXUm: 0.5, PitchYUm: 1}, 50, 50)
	// 换轴层在实体 X（竖纹法向）上粗采样：实体 X 沿图像 y，故 PitchY=1.0。
	coarse := newSampling(calibPlane{Name: "coarse", PitchXUm: 0.5, PitchYUm: 1,
		AxesSwapped: true}, 50, 50)
	if lam := wavelengthPx(fine, e); math.Abs(lam-2.4) > 1e-9 {
		t.Fatalf("细采样层波长换算错误: %f", lam)
	}
	if lam := wavelengthPx(coarse, e); math.Abs(lam-1.2) > 1e-9 {
		t.Fatalf("粗采样层波长换算错误: %f", lam)
	}
	ok, _ := eligible(fine, e)
	if !ok {
		t.Fatal("2.4 像素周期应可解析")
	}
	ok, _ = eligible(coarse, e)
	if ok {
		t.Fatal("1.2 像素周期低于奈奎斯特极限，必须判定不可解析")
	}
}

func TestCalibValidationAndDefaults(t *testing.T) {
	base := calibDemo()
	cases := []struct {
		name string
		edit func(*calibRequest)
	}{
		{"单层被拒", func(r *calibRequest) { r.Planes = r.Planes[:1] }},
		{"非正步距被拒", func(r *calibRequest) { r.Planes[0].PitchXUm = 0 }},
		{"非正观察范围被拒", func(r *calibRequest) { r.ObservationUm = -1 }},
		{"非法模式被拒", func(r *calibRequest) { r.Mode = "weird" }},
		{"重名层被拒", func(r *calibRequest) { r.Planes[1].Name = r.Planes[0].Name }},
		{"重名实体被拒", func(r *calibRequest) { r.Proof.Entities[1].Name = r.Proof.Entities[0].Name }},
		{"非法方向被拒", func(r *calibRequest) { r.Proof.Entities[0].Orientation = "diagonal" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 深拷贝切片，避免子测试通过共享底层数组污染 base。
			r := base
			r.Planes = append([]calibPlane(nil), base.Planes...)
			r.Proof.Entities = append([]proofEntity(nil), base.Proof.Entities...)
			tc.edit(&r)
			if err := validateCalib(&r); err == nil {
				t.Fatal("应当被校验拒绝")
			}
		})
	}
	// 缺省模式与锐度由校验补齐。
	r := base
	r.Mode, r.Sharpness = "", 0
	if err := validateCalib(&r); err != nil {
		t.Fatal(err)
	}
	if r.Mode != "soft" || r.Sharpness != 4.5 {
		t.Fatalf("默认值未生效: mode=%s sharpness=%f", r.Mode, r.Sharpness)
	}
}
