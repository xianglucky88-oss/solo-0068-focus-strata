package workbench

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodePNG(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			out.SetNRGBA(x-bounds.Min.X, y-bounds.Min.Y, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
	return out
}

func decodeGray(t *testing.T, data []byte) *image.Gray {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	gray, ok := img.(*image.Gray)
	if !ok {
		t.Fatalf("期望灰度图，得到 %T", img)
	}
	return gray
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// TestDualQuantitativeProof 用含纯红串色、真实红绿交叉和亮红纹旁弱绿线的
// 校样，逐项核对任务给出的定量验收标准。
func TestDualQuantitativeProof(t *testing.T) {
	req := dualDemo()
	out, err := runDual(req)
	if err != nil {
		t.Fatalf("定量合成失败: %v", err)
	}
	redImg := decodeGray(t, out.Red)
	greenImg := decodeGray(t, out.Green)
	comp := decodePNG(t, out.Composite)

	// 校准报告必须复现生成校样时使用的已知线性响应。
	if absInt(int(out.Calib.RedResponse[0]*100)-int(proofRR*100)) > 1 {
		t.Fatalf("红自响应偏差: %+v", out.Calib.RedResponse)
	}
	if absInt(int(out.Calib.GreenResponse[1]*100)-int(proofGG*100)) > 1 {
		t.Fatalf("绿自响应偏差: %+v", out.Calib.GreenResponse)
	}
	if out.Calib.Residual > 1.0 {
		t.Fatalf("校准往返残差过大: %.3f", out.Calib.Residual)
	}
	if out.Calib.Determinant <= 0 {
		t.Fatalf("响应矩阵行列式必须为正: %v", out.Calib.Determinant)
	}

	truth := proofTruth()
	// 纯红纹上的绿响应最多两个 8 位码值。
	if got := int(greenImg.GrayAt(redOnlyPoint().X, redOnlyPoint().Y).Y); got > 2 {
		t.Fatalf("纯红线上的绿响应 = %d，超过 2 个码值", got)
	}
	// 真实交叉处同时保留两条线，且红、绿强度与独立测量差不超过 3 个码值。
	cross := image.Pt(proofRedCol, proofCrossRow)
	crossWant := truth[cross]
	if got := int(redImg.GrayAt(cross.X, cross.Y).Y); absInt(got-int(crossWant[0])) > 3 {
		t.Fatalf("交叉处红强度 = %d，真值 %d，偏差超过 3", got, crossWant[0])
	}
	if got := int(greenImg.GrayAt(cross.X, cross.Y).Y); absInt(got-int(crossWant[1])) > 3 {
		t.Fatalf("交叉处绿强度 = %d，真值 %d，偏差超过 3", got, crossWant[1])
	}
	if comp.NRGBAAt(cross.X, cross.Y).R == 0 || comp.NRGBAAt(cross.X, cross.Y).G == 0 {
		t.Fatal("真实交叉处必须同时保留红、绿两条线")
	}
	// 亮红纹旁的弱绿线必须保留（不能被红纹的串色淹没或被焦点选择丢弃）。
	weak := image.Pt(proofWeakCol, 40)
	weakWant := truth[weak][1]
	if got := int(greenImg.GrayAt(weak.X, weak.Y).Y); absInt(got-int(weakWant)) > 3 {
		t.Fatalf("弱绿线强度 = %d，真值 %d，未被保留", got, weakWant)
	}
	if got := redImg.GrayAt(weak.X, weak.Y).Y; got > 2 {
		t.Fatalf("弱绿线位置不应出现红色染色，得到 %d", got)
	}
}

func redOnlyPoint() image.Point { return image.Pt(proofRedCol, 40) }

// TestDualSourcesTraceable 核对每个颜色分量的来源平面可分别回溯：
// 红纹应来自红焦平面，交叉绿线来自绿焦平面，且交叉处两个分量来源不同。
func TestDualSourcesTraceable(t *testing.T) {
	req := dualDemo()
	out, err := runDual(req)
	if err != nil {
		t.Fatal(err)
	}
	redSrc := decodePNG(t, out.RedSources)
	greenSrc := decodePNG(t, out.GreenSources)
	cross := image.Pt(proofRedCol, proofCrossRow)
	if redSrc.NRGBAAt(cross.X, cross.Y) != planeColors[0] {
		t.Fatalf("交叉处红分量应来自红焦平面 0，得到 %v", redSrc.NRGBAAt(cross.X, cross.Y))
	}
	if greenSrc.NRGBAAt(cross.X, cross.Y) != planeColors[2] {
		t.Fatalf("交叉处绿分量应来自交叉绿焦平面 2，得到 %v", greenSrc.NRGBAAt(cross.X, cross.Y))
	}
	// 弱绿线在第 1 张原片上最清晰，应被选为其来源。
	weak := image.Pt(proofWeakCol, 40)
	if greenSrc.NRGBAAt(weak.X, weak.Y) != planeColors[1] {
		t.Fatalf("弱绿线应来自弱绿焦平面 1，得到 %v", greenSrc.NRGBAAt(weak.X, weak.Y))
	}
	// 点取交叉像素时，能找到提供各自清晰细节的两张原片：来源图索引不同。
	if redSrc.NRGBAAt(cross.X, cross.Y) == greenSrc.NRGBAAt(cross.X, cross.Y) {
		t.Fatal("交叉处红绿分量来源相同，无法回溯到两张各自清晰的原片")
	}
	// 来源平面计数必须完整覆盖输出画面。
	for _, stats := range [][]PlaneStats{out.RedPlanes, out.GreenPlanes} {
		total := 0
		for _, p := range stats {
			total += p.Pixels
		}
		if total != out.Width*out.Height {
			t.Fatalf("来源覆盖不完整: %d / %d", total, out.Width*out.Height)
		}
	}
}

// TestRedCrosstalkNotGreenEvidence 红纹在绿观测通道造成的梯度，经解混后
// 不得成为绿线的清晰证据：纯红纹段的绿色通道清晰度不应选择离焦的其他平面。
func TestRedCrosstalkNotGreenEvidence(t *testing.T) {
	req := dualDemo()
	stack, err := load(req.Planes)
	if err != nil {
		t.Fatal(err)
	}
	register(stack, req.Shift)
	model, err := fitCalibration(stack[0], *req.Calibration)
	if err != nil {
		t.Fatal(err)
	}
	dual := unmixStack(stack, model)
	p := redOnlyPoint()
	// 解混后，纯红纹位置的绿强度在所有焦平面都应接近 0（无真实绿结构）。
	for i := range stack {
		v := dual.green[i].values[p.Y*proofW+p.X]
		if v > 2 {
			t.Fatalf("焦平面 %d 纯红纹处解混绿强度 = %.2f，串色被误判为绿证据", i, v)
		}
	}
}

// TestDualRejectsIndistinguishableResponse 两种颜色响应无法区分时，
// 必须报错且不发布双通道成品。
func TestDualRejectsIndistinguishableResponse(t *testing.T) {
	// 1) 纯数学：共线响应矩阵的相对行列式低于可区分阈值。
	bad := linearModel{
		darkR: 10, darkG: 8,
		red:   channelResponse{0.9, 0.3},
		green: channelResponse{0.3, 0.1}, // 与红方向共线，行列式为 0
	}
	bad.det = bad.red.red*bad.green.green - bad.red.green*bad.green.red
	if !(math.Abs(bad.det) < 0.05*bad.red.red*bad.green.green) {
		t.Fatalf("共线矩阵应低于可区分阈值，相对行列式 %v", bad.det/(bad.red.red*bad.green.green))
	}
	// 2) 数据级：构造红、绿在 R/G 上同比例响应的校准区，fitCalibration 必须拒绝。
	req := dualDemo()
	stack, err := load(req.Planes)
	if err != nil {
		t.Fatal(err)
	}
	cal := Calibration{
		Dark:  CalibRegion{X: 0, Y: 0, Width: 4, Height: 4},
		Red:   CalibRegion{X: 4, Y: 0, Width: 4, Height: 4, Intensity: 100},
		Green: CalibRegion{X: 8, Y: 0, Width: 4, Height: 4, Intensity: 100},
	}
	for i, region := range []CalibRegion{cal.Dark, cal.Red, cal.Green} {
		base := []uint8{10, 100, 100}[i] // 红、绿均值相同 → 同方向响应
		for y := region.Y; y < region.Y+region.Height; y++ {
			for x := region.X; x < region.X+region.Width; x++ {
				stack[0].rgb.SetNRGBA(x, y, color.NRGBA{R: base, G: base / 2, B: 0, A: 255})
			}
		}
	}
	if _, err := fitCalibration(stack[0], cal); err == nil ||
		!strings.Contains(err.Error(), "无法定量合成") {
		t.Fatalf("响应无法区分时应明确报告无法定量合成，得到 %v", err)
	}
}

// TestDualRejectsSaturatedCalibration 校准区内出现饱和样点必须拒绝。
func TestDualRejectsSaturatedCalibration(t *testing.T) {
	req := dualDemo()
	stack, err := load(req.Planes)
	if err != nil {
		t.Fatal(err)
	}
	stack[0].rgb.SetNRGBA(req.Calibration.Red.X, req.Calibration.Red.Y, color.NRGBA{R: 255, G: 200, A: 255})
	if _, err := fitCalibration(stack[0], *req.Calibration); err == nil ||
		!strings.Contains(err.Error(), "饱和") {
		t.Fatalf("饱和校准区应被拒绝，得到 %v", err)
	}
	// 仅蓝通道饱和同样违反“区内没有饱和样点”的前提。
	stack2, err := load(req.Planes)
	if err != nil {
		t.Fatal(err)
	}
	stack2[0].rgb.SetNRGBA(req.Calibration.Green.X, req.Calibration.Green.Y, color.NRGBA{R: 10, G: 10, B: 255, A: 255})
	if _, err := fitCalibration(stack2[0], *req.Calibration); err == nil ||
		!strings.Contains(err.Error(), "饱和") {
		t.Fatalf("蓝通道饱和的校准区应被拒绝，得到 %v", err)
	}
}

// TestDualRejectsOverlappingAndOutOfBoundsRegions 校准区几何校验。
func TestDualRejectsOverlappingAndOutOfBoundsRegions(t *testing.T) {
	req := dualDemo()
	stack, err := load(req.Planes)
	if err != nil {
		t.Fatal(err)
	}
	geo := dualProofGeometry()
	overlap := *req.Calibration
	overlap.Green = geo.redPad
	if _, err := fitCalibration(stack[0], overlap); err == nil ||
		!strings.Contains(err.Error(), "重叠") {
		t.Fatalf("重叠校准区应被拒绝，得到 %v", err)
	}
	outOfBounds := *req.Calibration
	outOfBounds.Dark = CalibRegion{X: proofW - 4, Y: 0, Width: 20, Height: 4}
	if _, err := fitCalibration(stack[0], outOfBounds); err == nil ||
		!strings.Contains(err.Error(), "超出原片") {
		t.Fatalf("越界校准区应被拒绝，得到 %v", err)
	}
	missingLevel := *req.Calibration
	missingLevel.Red.Intensity = 0
	if _, err := fitCalibration(stack[0], missingLevel); err == nil ||
		!strings.Contains(err.Error(), "已知的正强度") {
		t.Fatalf("缺少已知强度应被拒绝，得到 %v", err)
	}
}

// TestDualUnmixInvertsObservation 解混是观测模型的逆：随机红绿组合经
// 串色再解混后，应在 1 个码值内还原。
func TestDualUnmixInvertsObservation(t *testing.T) {
	model := linearModel{
		darkR: proofDarkR, darkG: proofDarkG,
		red:   channelResponse{proofRR, proofRG},
		green: channelResponse{proofGR, proofGG},
	}
	model.det = model.red.red*model.green.green - model.red.green*model.green.red
	cases := [][2]float64{{0, 0}, {200, 0}, {0, 170}, {140, 150}, {200, 170}, {40, 40}}
	for _, c := range cases {
		obsR := model.darkR + model.red.red*c[0] + model.green.red*c[1]
		obsG := model.darkG + model.red.green*c[0] + model.green.green*c[1]
		gotR, gotG := model.unmix(obsR, obsG)
		if absInt(int(gotR)-int(c[0])) > 1 || absInt(int(gotG)-int(c[1])) > 1 {
			t.Fatalf("解混 (%v) 得到 (%.1f, %.1f)", c, gotR, gotG)
		}
	}
}

// TestDualHTTPWorkflow 端到端：双通道请求经 HTTP 返回全部可核对产物，
// 无法定量时返回 422 且不含成品；无校准请求继续走普通 RGB 合成。
func TestDualHTTPWorkflow(t *testing.T) {
	handler := Handler()
	// 双通道演示端点。
	demoResp := httptest.NewRecorder()
	handler.ServeHTTP(demoResp, httptest.NewRequest(http.MethodGet, "/api/dual-demo", nil))
	if demoResp.Code != 200 {
		t.Fatalf("dual-demo: HTTP %d", demoResp.Code)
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
	if resp.Code != 200 {
		t.Fatalf("双通道合成: HTTP %d %s", resp.Code, resp.Body)
	}
	var dual DualResult
	if err := json.NewDecoder(resp.Body).Decode(&dual); err != nil {
		t.Fatal(err)
	}
	if len(dual.Red) == 0 || len(dual.Green) == 0 || len(dual.Composite) == 0 ||
		len(dual.RedSources) == 0 || len(dual.GreenSources) == 0 ||
		len(dual.RedConfidence) == 0 || len(dual.GreenConfidence) == 0 {
		t.Fatal("双通道结果缺少可分别核对的产物")
	}
	// 无法定量合成时返回 422。
	bad := req
	bad.Calibration.Red.Intensity = 0
	badBody, _ := json.Marshal(bad)
	badResp := httptest.NewRecorder()
	handler.ServeHTTP(badResp, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(badBody)))
	if badResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("无法定量应返回 422，得到 %d", badResp.Code)
	}
	if strings.Contains(badResp.Body.String(), "composite") {
		t.Fatal("拒绝时不应发布任何双通道成品")
	}
	// 无校准的普通 RGB 合成继续可用，返回旧版 result 结构。
	plain := req
	plain.Calibration = nil
	plainBody, _ := json.Marshal(plain)
	plainResp := httptest.NewRecorder()
	handler.ServeHTTP(plainResp, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(plainBody)))
	if plainResp.Code != 200 {
		t.Fatalf("普通 RGB 合成应继续可用: HTTP %d %s", plainResp.Code, plainResp.Body)
	}
	var ordinary result
	if err := json.NewDecoder(plainResp.Body).Decode(&ordinary); err != nil {
		t.Fatal(err)
	}
	if len(ordinary.Fused) == 0 || ordinary.Width != proofW || ordinary.Height != proofH {
		t.Fatalf("普通合成结果异常: %+v", ordinary)
	}
}
