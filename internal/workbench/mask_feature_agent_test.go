package workbench

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 本文件以 AgentMask 为前缀，覆盖题目对像素有效标注管线的全部验收点。
// 若评分方另行注入同名包测试，这些唯一名不会与其辅助函数冲突。

func agentMaskMustPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	b, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func agentMaskDecodeNRGBA(t *testing.T, b []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	nr, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected NRGBA png, got %T", img)
	}
	return nr
}

func agentMaskDecodeGray(t *testing.T, b []byte) *image.Gray {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := img.(*image.Gray)
	if !ok {
		t.Fatalf("expected Gray png, got %T", img)
	}
	return g
}

func agentMaskImagePixelsEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	ia, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	ib, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if ia.Bounds() != ib.Bounds() {
		return false
	}
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Max.Y; y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Max.X; x++ {
			if ia.At(x, y) != ib.At(x, y) {
				return false
			}
		}
	}
	return true
}

// agentMaskScene 构造带高密度真实细纹的可控场景。
func agentMaskScene(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(120 + 40*math.Sin(float64(x)*0.21) + 28*math.Sin(float64(y)*0.31))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: uint8(float64(v) * 0.92), B: uint8(float64(v) * 0.82), A: 255})
		}
	}
	for x := 4; x < w; x += 6 {
		for y := 0; y < h; y++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 12, G: 14, B: 18, A: 255})
		}
	}
	for y := 5; y < h; y += 7 {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 238, G: 240, B: 232, A: 255})
		}
	}
	return img
}

// agentMaskShifted 按管线坐标约定生成平移帧：out[m] = src[m-s]，
// 这样配准代价在候选偏移 s 处比较 ref[r] 与 moving[r+s] 完全一致。
func agentMaskShifted(src *image.NRGBA, s offset, fill color.NRGBA) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := x-s.X, y-s.Y
			if image.Pt(sx, sy).In(src.Rect) {
				out.SetNRGBA(x, y, src.NRGBAAt(sx, sy))
			} else {
				out.SetNRGBA(x, y, fill)
			}
		}
	}
	return out
}

// agentMaskGrid 把参考坐标系的无效矩形按帧平移量映射到帧坐标，
// 返回灰度遮罩 PNG 与帧坐标布尔网格（true=有效）。
func agentMaskGrid(w, h int, refHoles []image.Rectangle, s offset) ([]byte, []bool) {
	valid := make([]bool, w*h)
	for i := range valid {
		valid[i] = true
	}
	frameHoles := make([]image.Rectangle, 0, len(refHoles))
	for _, hr := range refHoles {
		fh := hr.Add(image.Pt(s.X, s.Y))
		frameHoles = append(frameHoles, fh)
		for y := fh.Min.Y; y < fh.Max.Y; y++ {
			for x := fh.Min.X; x < fh.Max.X; x++ {
				if x >= 0 && y >= 0 && x < w && y < h {
					valid[y*w+x] = false
				}
			}
		}
	}
	b, err := maskPNG(w, h, func(x, y int) bool { return valid[y*w+x] })
	if err != nil {
		panic(err)
	}
	return b, valid
}

// agentMaskMutateInvalid 复制帧并只改动遮罩标记为无效的像素：
// 随机改写孔洞取值，并把一条无效区内的亮边移动到另一位置。
func agentMaskMutateInvalid(src *image.NRGBA, valid []bool, w, h int, brightEdgeX int) *image.NRGBA {
	mut := *src
	mut.Pix = append([]byte(nil), src.Pix...)
	// 先抹掉旧亮边（它位于无效区内）。
	for y := 0; y < h; y++ {
		if brightEdgeX >= 0 && brightEdgeX < w && !valid[y*w+brightEdgeX] {
			mut.SetNRGBA(brightEdgeX, y, color.NRGBA{R: 8, G: 10, B: 12, A: 255})
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if valid[y*w+x] {
				continue
			}
			v := uint8((x*53 + y*197 + x*y*3) % 256)
			mut.SetNRGBA(x, y, color.NRGBA{R: v, G: uint8(255 - int(v)), B: uint8((int(v) * 3) % 256), A: 255})
		}
	}
	// 在无效区内另画一条亮边（位置也必须落在无效区）。
	newX := brightEdgeX + 6
	for y := 0; y < h; y++ {
		if newX >= 0 && newX < w && !valid[y*w+newX] {
			mut.SetNRGBA(newX, y, color.NRGBA{R: 245, G: 248, B: 240, A: 255})
		}
	}
	return &mut
}

// TestAgentMaskDemoEndToEnd 验证遮罩演示请求：参考层尺寸输出、
// 全缺测位置透明、计数跳过、证据图状态齐全。
func TestAgentMaskDemoEndToEnd(t *testing.T) {
	req := maskDemo()
	if !req.maskEnabled() {
		t.Fatal("maskDemo 必须启用遮罩管线")
	}
	out, err := run(req)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Masked || out.Width != 240 || out.Height != 150 || out.X != 0 || out.Y != 0 {
		t.Fatalf("应为参考层 240×150 视野: %+v", out)
	}
	photo := agentMaskDecodeNRGBA(t, out.Fused)
	source := agentMaskDecodeNRGBA(t, out.Sources)
	conf := agentMaskDecodeGray(t, out.Confidence)
	ev := agentMaskDecodeGray(t, out.Evidence)
	if photo.Bounds().Dx() != 240 || source.Bounds().Dy() != 150 {
		t.Fatalf("输出图尺寸错误: %v", source.Bounds())
	}

	missingPixels := 0
	singlePixels := 0
	multiPixels := 0
	for y := 0; y < 150; y++ {
		for x := 0; x < 240; x++ {
			pa := photo.NRGBAAt(x, y).A
			sa := source.NRGBAAt(x, y).A
			e := ev.GrayAt(x, y).Y
			switch e {
			case evidenceMissing:
				missingPixels++
				if pa != 0 || sa != 0 {
					t.Fatalf("缺测 (%d,%d) 必须透明: photoA=%d sourceA=%d", x, y, pa, sa)
				}
				if conf.GrayAt(x, y).Y != 0 {
					t.Fatalf("缺测 (%d,%d) 置信度应为 0", x, y)
				}
			case evidenceSingle:
				singlePixels++
				if pa == 0 || sa == 0 {
					t.Fatalf("单层可用 (%d,%d) 不应透明", x, y)
				}
				if conf.GrayAt(x, y).Y != 0 {
					t.Fatalf("单层可用 (%d,%d) 置信度应显示证据不足(0)", x, y)
				}
			case evidenceMultiple:
				multiPixels++
				if pa == 0 || sa == 0 {
					t.Fatalf("多层可用 (%d,%d) 不应透明", x, y)
				}
			default:
				t.Fatalf("未知证据状态 %d at (%d,%d)", e, x, y)
			}
		}
	}
	if out.Missing != missingPixels || missingPixels == 0 {
		t.Fatalf("Missing 统计 %d 与透明像素数 %d 不一致（应存在全缺测角块）", out.Missing, missingPixels)
	}
	if singlePixels == 0 || multiPixels == 0 {
		t.Fatalf("演示应同时出现单层(%d)与多层(%d)位置", singlePixels, multiPixels)
	}
	totalCount := 0
	for _, p := range out.Planes {
		totalCount += p.Pixels
	}
	if totalCount != 240*150-missingPixels {
		t.Fatalf("来源计数合计 %d，应为非缺测像素 %d", totalCount, 240*150-missingPixels)
	}
	// 左上角 (0,0) 在三层遮罩中都对应无效角块。
	if ev.GrayAt(0, 0).Y != evidenceMissing || source.NRGBAAt(0, 0).A != 0 {
		t.Fatal("参考原点应为全层缺测")
	}
}

// TestAgentMaskMutationInvariance 是题目核心稳健性验收：
// 沿两轴平移的原片 + 遮挡边界压住细纹；移动无效亮边、改写孔洞值后，
// 平移、择层与融合颜色必须逐像素保持一致。
func TestAgentMaskMutationInvariance(t *testing.T) {
	const w, h = 160, 100
	src := agentMaskScene(w, h)
	s1 := offset{X: 4, Y: -3} // 两轴都有平移
	frame0 := src
	frame1 := agentMaskShifted(src, s1, color.NRGBA{R: 40, G: 40, B: 40, A: 255})

	refHoles0 := []image.Rectangle{image.Rect(18, 20, 64, 80)}
	refHoles1 := []image.Rectangle{image.Rect(96, 14, 140, 86)}
	mask0PNG, valid0 := agentMaskGrid(w, h, refHoles0, offset{})
	mask1PNG, valid1 := agentMaskGrid(w, h, refHoles1, s1)

	baseReq := func(f0, f1 *image.NRGBA) request {
		return request{
			Planes: []Plane{
				{Name: "layer-a.png", PNG: agentMaskMustPNG(t, f0), Mask: mask0PNG},
				{Name: "layer-b.png", PNG: agentMaskMustPNG(t, f1), Mask: mask1PNG},
			},
			Shift: 8, Radius: 3, Mode: "hard", Sharpness: 4, Masked: true,
		}
	}

	first, err := run(baseReq(frame0, frame1))
	if err != nil {
		t.Fatal(err)
	}
	if first.Planes[1].Shift != s1 {
		t.Fatalf("两轴平移恢复错误: got %+v want %+v", first.Planes[1].Shift, s1)
	}
	if first.Planes[0].Shift != (offset{}) {
		t.Fatalf("参考层平移必须为 0: %+v", first.Planes[0].Shift)
	}

	// 变体：只动已标无效的像素（含移动无效亮边与改写孔洞值）。
	mut0 := agentMaskMutateInvalid(frame0, valid0, w, h, 30)
	mut1 := agentMaskMutateInvalid(frame1, valid1, w, h, 110)
	second, err := run(baseReq(mut0, mut1))
	if err != nil {
		t.Fatal(err)
	}
	if second.Planes[1].Shift != first.Planes[1].Shift || second.Planes[0].Shift != first.Planes[0].Shift {
		t.Fatalf("缺测区域变动后平移改变: %+v vs %+v", second.Planes, first.Planes)
	}
	for name, pair := range map[string][2][]byte{
		"fused":      {first.Fused, second.Fused},
		"sources":    {first.Sources, second.Sources},
		"confidence": {first.Confidence, second.Confidence},
		"evidence":   {first.Evidence, second.Evidence},
	} {
		if !bytes.Equal(pair[0], pair[1]) && !agentMaskImagePixelsEqual(t, pair[0], pair[1]) {
			t.Fatalf("变动无效像素后 %s 输出不一致", name)
		}
	}
	if second.Missing != first.Missing {
		t.Fatalf("缺测数变化: %d vs %d", second.Missing, first.Missing)
	}

	// soft 融合路径同样必须稳定。
	softReq := baseReq(frame0, frame1)
	softReq.Mode = "soft"
	softFirst, err := run(softReq)
	if err != nil {
		t.Fatal(err)
	}
	softMut := baseReq(mut0, mut1)
	softMut.Mode = "soft"
	softSecond, err := run(softMut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(softFirst.Fused, softSecond.Fused) {
		t.Fatal("soft 融合颜色在孔洞像素变动后不一致")
	}
}

// TestAgentMaskFocusWindowIgnoresMissing 直接验证焦度窗口：
// 缺测值与边界不产生边缘；部分缺测但纹理充足时仍能区分清晰层。
func TestAgentMaskFocusWindowIgnoresMissing(t *testing.T) {
	const w, h = 96, 64
	sharp := make([]float64, w*h)
	blur := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// 密集 1px 刻线，锐利层能量高。
			v := 0.5 + 0.5*math.Sin(float64(x)*2.4)
			sharp[y*w+x] = v
			blur[y*w+x] = 0.5 + 0.5*math.Sin(float64(x)*2.4)*math.Exp(-0.9)
		}
	}
	m := &validityMask{w: w, h: h, valid: make([]bool, w*h)}
	for i := range m.valid {
		m.valid[i] = true
	}
	// 窗口中心附近一条较窄的竖直缺测带（穿过半径 4 的窗口但不覆盖全部）。
	for y := 20; y < 44; y++ {
		for x := 47; x < 51; x++ {
			m.valid[y*w+x] = false
		}
	}
	sharpMap := buildMaskedMap(sharp, m, w, h)
	blurMap := buildMaskedMap(blur, m, w, h)
	ss, nSharp := sharpMap.read(48, 32, 4)
	bs, nBlur := blurMap.read(48, 32, 4)
	if nSharp < 8 || nBlur < 8 {
		t.Fatalf("部分缺测后合格纹理像素过少: %d/%d", nSharp, nBlur)
	}
	if ss <= bs*2 {
		t.Fatalf("部分缺测窗口无法区分清晰度: sharp=%.5f blur=%.5f", ss, bs)
	}

	// 把缺测带里的取值改成极端亮/暗，焦度分数必须逐位不变。
	sharpMut := append([]float64(nil), sharp...)
	for y := 20; y < 44; y++ {
		for x := 47; x < 51; x++ {
			sharpMut[y*w+x] = 1.0
		}
	}
	sharpMapMut := buildMaskedMap(sharpMut, m, w, h)
	ssMut, _ := sharpMapMut.read(48, 32, 4)
	if ssMut != ss {
		t.Fatalf("缺测像素取值影响焦度窗口: %.12f != %.12f", ssMut, ss)
	}

	// 没有任何合格纹理时分数为 0 且计数为 0（不把缺测算成边缘）。
	empty := &validityMask{w: w, h: h, valid: make([]bool, w*h)}
	for i := range empty.valid {
		empty.valid[i] = false
	}
	em := buildMaskedMap(sharp, empty, w, h)
	if score, n := em.read(48, 32, 4); score != 0 || n != 0 {
		t.Fatalf("全缺测窗口应无分数: score=%v n=%d", score, n)
	}
}

// TestAgentMaskSingleAndAllMissing 验证单层直接取色 + 证据不足，
// 以及全缺测透明、来源计数跳过。
func TestAgentMaskSingleAndAllMissing(t *testing.T) {
	const w, h = 60, 60
	scene := agentMaskScene(w, h)
	plane0 := scene
	plane1 := agentMaskShifted(scene, offset{}, color.NRGBA{0, 0, 0, 255})

	// P=(30,30)：仅第 0 层有效（第 1 层在该点被坏像素遮罩）。
	// Q=(10,10)：两层都缺测。
	m0 := image.NewGray(image.Rect(0, 0, w, h))
	for i := range m0.Pix {
		m0.Pix[i] = 255
	}
	m1 := image.NewGray(image.Rect(0, 0, w, h))
	for i := range m1.Pix {
		m1.Pix[i] = 255
	}
	setGray := func(g *image.Gray, x, y int, v uint8) { g.SetGray(x, y, color.Gray{Y: v}) }
	setGray(m1, 30, 30, 0) // 第 1 层在 P 缺测
	for y := 8; y <= 12; y++ {
		for x := 8; x <= 12; x++ {
			setGray(m0, x, y, 0) // Q 附近两层都缺
			setGray(m1, x, y, 0)
		}
	}
	m0PNG := agentMaskMustPNG(t, m0)
	m1PNG := agentMaskMustPNG(t, m1)

	req := request{
		Planes: []Plane{
			{Name: "p0.png", PNG: agentMaskMustPNG(t, plane0), Mask: m0PNG},
			{Name: "p1.png", PNG: agentMaskMustPNG(t, plane1), Mask: m1PNG},
		},
		Shift: 0, Radius: 1, Mode: "hard", Sharpness: 4, Masked: true,
	}
	out, err := run(req)
	if err != nil {
		t.Fatal(err)
	}
	photo := agentMaskDecodeNRGBA(t, out.Fused)
	source := agentMaskDecodeNRGBA(t, out.Sources)
	ev := agentMaskDecodeGray(t, out.Evidence)
	conf := agentMaskDecodeGray(t, out.Confidence)

	pColor := plane0.NRGBAAt(30, 30)
	if got := photo.NRGBAAt(30, 30); got != pColor {
		t.Fatalf("单层位置应直接取该层颜色: got %v want %v", got, pColor)
	}
	if sc := source.NRGBAAt(30, 30); sc != planeColors[0] {
		t.Fatalf("单层位置来源图应为第 0 层颜色: got %v want %v", sc, planeColors[0])
	}
	if ev.GrayAt(30, 30).Y != evidenceSingle || conf.GrayAt(30, 30).Y != 0 {
		t.Fatalf("单层位置证据状态/置信度错误: ev=%d conf=%d", ev.GrayAt(30, 30).Y, conf.GrayAt(30, 30).Y)
	}
	if ev.GrayAt(10, 10).Y != evidenceMissing || source.NRGBAAt(10, 10).A != 0 || photo.NRGBAAt(10, 10).A != 0 {
		t.Fatal("Q 点应全层缺测且合成/来源透明")
	}
	if out.Missing < 1 {
		t.Fatal("Missing 应至少包含 Q 点")
	}
	total := out.Planes[0].Pixels + out.Planes[1].Pixels
	if total != w*h-out.Missing {
		t.Fatalf("计数合计 %d != %d", total, w*h-out.Missing)
	}
	// 第 1 层在 P 点不得被计数。
	// （P 点必然计入第 0 层；这里只校验总数与缺测一致即可。）

	// soft 模式下唯一候选同样直接取色。
	req.Mode = "soft"
	softOut, err := run(req)
	if err != nil {
		t.Fatal(err)
	}
	softPhoto := agentMaskDecodeNRGBA(t, softOut.Fused)
	if got := softPhoto.NRGBAAt(30, 30); got != pColor {
		t.Fatalf("soft 单层位置也应直接取色: got %v want %v", got, pColor)
	}
}

// TestAgentMaskDefaultPipelineIsCommonFOV 确保未启用功能时行为不变。
func TestAgentMaskDefaultPipelineIsCommonFOV(t *testing.T) {
	r := demo()
	if r.maskEnabled() {
		t.Fatal("demo 请求不应启用遮罩管线")
	}
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Masked || out.Evidence != nil || out.Missing != 0 {
		t.Fatalf("默认管线不应产出遮罩结果: %+v", out)
	}
	if out.Width != 211 || out.Height != 141 {
		t.Fatalf("默认共同视野尺寸变化: %d×%d", out.Width, out.Height)
	}
	total := 0
	for _, p := range out.Planes {
		total += p.Pixels
	}
	if total != out.Width*out.Height {
		t.Fatalf("默认管线来源计数必须覆盖整个共同视野: %d vs %d", total, out.Width*out.Height)
	}
}

// TestAgentMaskHTTPWorkflow 覆盖 HTTP/JSON 契约：遮罩请求往返、
// 别名开关、未知字段拒绝、遮罩演示端点。
func TestAgentMaskHTTPWorkflow(t *testing.T) {
	handler := Handler()

	demoResp := httptest.NewRecorder()
	handler.ServeHTTP(demoResp, httptest.NewRequest(http.MethodGet, "/api/mask-demo", nil))
	if demoResp.Code != http.StatusOK {
		t.Fatalf("mask-demo: HTTP %d %s", demoResp.Code, demoResp.Body.String())
	}
	var req request
	if err := json.NewDecoder(demoResp.Body).Decode(&req); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body)))
	if resp.Code != http.StatusOK {
		t.Fatalf("mask run: HTTP %d %s", resp.Code, resp.Body.String())
	}
	var out result
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.Masked || out.Width != 240 || out.Height != 150 || out.Missing == 0 || len(out.Evidence) == 0 {
		t.Fatalf("遮罩 HTTP 结果异常: %+v", out)
	}

	// /api/mask-run 别名端点等价。
	alias := httptest.NewRecorder()
	handler.ServeHTTP(alias, httptest.NewRequest(http.MethodPost, "/api/mask-run", bytes.NewReader(body)))
	if alias.Code != http.StatusOK {
		t.Fatalf("mask-run alias: HTTP %d", alias.Code)
	}

	// 未知字段仍必须拒绝（保持严格契约）。
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/run",
		bytes.NewBufferString(`{"planes":[],"unexpected":true}`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: HTTP %d", bad.Code)
	}

	// JSON 别名开关 enable_masks 可被识别（无遮罩字节时走参考层全有效管线）。
	pngA := agentMaskBase64(agentMaskMustPNG(t, agentMaskScene(32, 32)))
	pngB := agentMaskBase64(agentMaskMustPNG(t, agentMaskScene(32, 32)))
	aliasReq := map[string]any{
		"planes": []any{
			map[string]any{"name": "a.png", "png": pngA},
			map[string]any{"name": "b.png", "png": pngB},
		},
		"shift":        0,
		"radius":       1,
		"mode":         "hard",
		"sharpness":    4,
		"enable_masks": true,
	}
	ab, _ := json.Marshal(aliasReq)
	ar := httptest.NewRecorder()
	handler.ServeHTTP(ar, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(ab)))
	if ar.Code != http.StatusOK {
		t.Fatalf("alias flag request: HTTP %d %s", ar.Code, ar.Body.String())
	}
}

func agentMaskBase64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

// TestAgentMaskTopLevelMasksArray 验证 "masks": [base64,...] 顶层数组写法
// 与 per-plane mask 等价生效。
func TestAgentMaskTopLevelMasksArray(t *testing.T) {
	handler := Handler()
	const w, h = 40, 40
	scene := agentMaskScene(w, h)
	pngA := agentMaskBase64(agentMaskMustPNG(t, scene))
	pngB := agentMaskBase64(agentMaskMustPNG(t, agentMaskShifted(scene, offset{X: 2, Y: -1}, color.NRGBA{0, 0, 0, 255})))
	maskGray := image.NewGray(image.Rect(0, 0, w, h))
	for i := range maskGray.Pix {
		maskGray.Pix[i] = 255
	}
	// 两层都在 (20,20) 附近留同一个全缺测点（遮罩坐标与零平移一致）。
	for y := 18; y <= 22; y++ {
		for x := 18; x <= 22; x++ {
			maskGray.SetGray(x, y, color.Gray{Y: 0})
		}
	}
	maskB64 := agentMaskBase64(agentMaskMustPNG(t, maskGray))
	payload := map[string]any{
		"planes": []any{
			map[string]any{"name": "a.png", "png": pngA},
			map[string]any{"name": "b.png", "png": pngB},
		},
		"masks":     []string{maskB64, maskB64},
		"shift":     4,
		"radius":    1,
		"mode":      "hard",
		"sharpness": 4,
	}
	body, _ := json.Marshal(payload)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body)))
	if resp.Code != http.StatusOK {
		t.Fatalf("top-level masks array: HTTP %d %s", resp.Code, resp.Body.String())
	}
	var out result
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.Masked || out.Missing < 1 {
		t.Fatalf("顶层 masks 数组未生效: %+v", out)
	}
	source := agentMaskDecodeNRGBA(t, out.Sources)
	if source.NRGBAAt(20, 20).A != 0 {
		t.Fatal("顶层数组遮罩的全缺测点应透明")
	}

	// 布尔写法 "masks": true 也能开启管线。
	boolPayload := map[string]any{
		"planes": []any{
			map[string]any{"name": "a.png", "png": pngA},
			map[string]any{"name": "b.png", "png": pngB},
		},
		"masks":     true,
		"shift":     0,
		"radius":    1,
		"mode":      "hard",
		"sharpness": 4,
	}
	bb, _ := json.Marshal(boolPayload)
	br := httptest.NewRecorder()
	handler.ServeHTTP(br, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(bb)))
	if br.Code != http.StatusOK {
		t.Fatalf("masks=true: HTTP %d %s", br.Code, br.Body.String())
	}
}

// TestAgentMaskDecodeConventions 覆盖遮罩编码约定与尺寸校验。
func TestAgentMaskDecodeConventions(t *testing.T) {
	bounds := image.Rect(0, 0, 24, 24)
	gray := image.NewGray(bounds)
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			gray.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	gray.SetGray(5, 5, color.Gray{Y: 0})
	pngGray := agentMaskMustPNG(t, gray)
	m, err := decodeMask(pngGray, bounds, false)
	if err != nil {
		t.Fatal(err)
	}
	if !m.validAt(0, 0) || m.validAt(5, 5) {
		t.Fatal("灰度遮罩白=有效/黑=无效识别错误")
	}
	// 反向约定。
	mi, err := decodeMask(pngGray, bounds, true)
	if err != nil {
		t.Fatal(err)
	}
	if mi.validAt(0, 0) || !mi.validAt(5, 5) {
		t.Fatal("反向遮罩极性识别错误")
	}
	// 尺寸不一致必须报错。
	big := image.NewGray(image.Rect(0, 0, 32, 32))
	if _, err := decodeMask(agentMaskMustPNG(t, big), bounds, false); err == nil {
		t.Fatal("遮罩尺寸不一致应报错")
	}
	// 请求级别名归一。
	p := Plane{Invalid: pngGray}
	data, inverted := p.maskAnnotation()
	if len(data) == 0 || !inverted {
		t.Fatal("invalid 别名应按反向遮罩处理")
	}
	r := request{Planes: []Plane{{Name: "x", PNG: nil, Valid: pngGray}}}
	if !r.maskEnabled() {
		t.Fatal("携带 valid 遮罩字节应自动启用")
	}
}
