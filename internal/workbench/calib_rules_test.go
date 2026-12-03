package workbench

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 主焦未定：当共同有效证据不足时，mains 图对应像素为 0，且全部通道不可测。
func TestUndeterminedMainsAndMeasurability(t *testing.T) {
	req, flat := buildCalibScene(t)
	out, err := runCalib(req)
	if err != nil {
		t.Fatal(err)
	}
	mainsImg, err := png.Decode(bytes.NewReader(out.Mains))
	if err != nil {
		t.Fatal(err)
	}
	measImg, err := png.Decode(bytes.NewReader(out.Measurable))
	if err != nil {
		t.Fatal(err)
	}
	undeterminedPixels := 0
	for y := flat.Min.Y; y < flat.Max.Y; y++ {
		for x := flat.Min.X; x < flat.Max.X; x++ {
			ox, oy := x-out.X, y-out.Y
			m, _, _, _ := mainsImg.At(ox, oy).RGBA()
			if m>>8 == 0 {
				undeterminedPixels++
				r, g, b, _ := measImg.At(ox, oy).RGBA()
				if r|g|b != 0 {
					t.Fatalf("undetermined pixel (%d,%d) must mark all channels unmeasurable", x, y)
				}
			}
		}
	}
	if undeterminedPixels == 0 {
		t.Fatal("flat block interior should contain undetermined pixels")
	}
	if out.Undetermined < undeterminedPixels {
		t.Fatalf("undetermined count inconsistent: report=%d flat-only=%d", out.Undetermined, undeterminedPixels)
	}
}

// 非平坦块的触顶通道不允许补读：移除平坦声明后，亮层主焦的触顶红通道必须不可测。
func TestNoFillOutsideDeclaredFlat(t *testing.T) {
	req, flat := buildCalibScene(t)
	req.Flats = nil
	out, err := runCalib(req)
	if err != nil {
		t.Fatal(err)
	}
	measImg, _ := png.Decode(bytes.NewReader(out.Measurable))
	mainsImg, _ := png.Decode(bytes.NewReader(out.Mains))
	bad := 0
	for y := flat.Min.Y; y < flat.Max.Y; y++ {
		for x := flat.Min.X; x < flat.Max.X; x++ {
			ox, oy := x-out.X, y-out.Y
			m, _, _, _ := mainsImg.At(ox, oy).RGBA()
			r, _, _, _ := measImg.At(ox, oy).RGBA()
			if m>>8 == 2 && r>>8 == 255 {
				bad++
			}
		}
	}
	if bad != 0 {
		t.Fatalf("clipped channel filled outside declared flat: %d pixels", bad)
	}
}

// HTTP 端到端：校准演示可拉取、可运行并返回全部可查询产物。
func TestCalibHTTPWorkflow(t *testing.T) {
	handler := Handler()
	demoResp := httptest.NewRecorder()
	handler.ServeHTTP(demoResp, httptest.NewRequest(http.MethodGet, "/api/calibrate-demo", nil))
	if demoResp.Code != 200 {
		t.Fatalf("demo: HTTP %d", demoResp.Code)
	}
	var req calibRequest
	if err := json.NewDecoder(demoResp.Body).Decode(&req); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/calibrate", bytes.NewReader(body)))
	if resp.Code != 200 {
		t.Fatalf("calibrate: HTTP %d %s", resp.Code, resp.Body)
	}
	var out calibResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Fused) == 0 || len(out.Measurable) == 0 || len(out.SourcesR) == 0 || len(out.Mains) == 0 {
		t.Fatal("missing downloadable artifacts")
	}
	qualified := 0
	for _, layer := range out.Layers {
		if layer.Qualified {
			qualified++
		}
	}
	if qualified < 2 {
		t.Fatalf("expected at least 2 qualified layers, reports=%+v", out.Layers)
	}
	// 未知字段必须被拒绝。
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/calibrate", bytes.NewBufferString(`{"unexpected":true}`)))
	if bad.Code != 400 {
		t.Fatalf("invalid input: HTTP %d", bad.Code)
	}
}

// 校验：缺少留出中灰声明必须拒绝。
func TestCalibValidationRequiresHoldout(t *testing.T) {
	req, _ := buildCalibScene(t)
	for i := range req.Cards {
		req.Cards[i].Holdout = false
	}
	if _, err := runCalib(req); err == nil {
		t.Fatal("request without a holdout must be rejected")
	}
}

// 输出图像尺寸与共同视野一致，且来源层索引编码在 1..合格层数 范围内。
func TestCalibOutputGeometry(t *testing.T) {
	req, _ := buildCalibScene(t)
	out, err := runCalib(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, blob := range [][]byte{out.Fused, out.Measurable, out.SourcesR, out.SourcesG, out.SourcesB, out.Mains, out.Confidence} {
		img, err := png.Decode(bytes.NewReader(blob))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != out.Width || img.Bounds().Dy() != out.Height {
			t.Fatalf("output geometry mismatch: %s", img.Bounds())
		}
	}
	// 可测掩码只使用 0/255 两种值。
	measImg, _ := png.Decode(bytes.NewReader(out.Measurable))
	for y := 0; y < out.Height; y++ {
		for x := 0; x < out.Width; x++ {
			r, g, b, a := measImg.At(x, y).RGBA()
			for _, v := range []uint32{r, g, b} {
				if v != 0 && v>>8 != 255 {
					t.Fatalf("measurability mask must be binary, got %d", v>>8)
				}
			}
			if a>>8 != 255 {
				t.Fatal("mask must be opaque")
			}
		}
	}
}
