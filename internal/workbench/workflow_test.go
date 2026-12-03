package workbench

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPWorkflow(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/", "/app.js", "/api/demo"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatalf("%s: HTTP %d", path, response.Code)
		}
	}
	sample, err := json.Marshal(demo())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(sample)))
	if response.Code != 200 {
		t.Fatalf("run: HTTP %d %s", response.Code, response.Body)
	}
	var out result
	if err := json.NewDecoder(response.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	// 标记模式下亚像素位移会把共同视野收紧，但应接近整像素结果。
	if out.Width < 200 || out.Width > 211 || out.Height < 130 || out.Height > 141 || len(out.Confidence) < 100 {
		t.Fatalf("invalid stack crop: %d x %d, %+v", out.Width, out.Height, out.Planes)
	}
	if out.Registration == nil || out.Registration.Mode != "marker" {
		t.Fatal("marker demo must report marker registration")
	}
	if len(out.Registration.Outliers) != 0 {
		t.Fatalf("clean demo must have no outliers: %+v", out.Registration.Outliers)
	}
	total := 0
	for _, p := range out.Planes {
		if p.Pixels < 500 {
			t.Fatalf("plane unused: %+v", p)
		}
		total += p.Pixels
	}
	if total != out.Width*out.Height {
		t.Fatal("source map coverage mismatch")
	}
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewBufferString(`{"unexpected":true}`)))
	if bad.Code != 400 {
		t.Fatalf("invalid input: HTTP %d", bad.Code)
	}
}

func TestLegacyTranslationKeepsIntegerCrop(t *testing.T) {
	// 不带标记的平移输入继续走整像素搜索，位移小数部分必须为 0。
	r := demo()
	r.Markers = nil
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Registration != nil {
		t.Fatal("marker-free input must not carry a marker report")
	}
	for i, want := range []shift{{0, 0}, {3, -2}, {-2, 1}} {
		got := out.Planes[i].Shift
		if math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.V-want.V) > 1e-9 {
			t.Fatalf("plane %d shift = %+v, want %+v", i, got, want)
		}
	}
	// 有界支撑语义下的共同视野（逐点穷举校验见 TestBoundedSupport）。
	if out.Width != 205 || out.Height != 135 {
		t.Fatalf("legacy crop changed: %d x %d", out.Width, out.Height)
	}
}

func TestIdenticalPlanes(t *testing.T) {
	r := demo()
	r.Planes = []Plane{r.Planes[0], {"copy", r.Planes[0].PNG}}
	r.Markers = nil // 复制件改名后，演示标记不再适用；走无标记平移路径。
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Planes[1].Shift != (shift{}) || out.Planes[0].Pixels != out.Width*out.Height {
		t.Fatal("identical planes must use reference on ties")
	}
}

func TestHTTPRejectsDisconnectedMarkerPlane(t *testing.T) {
	// 去掉最后一张原片的全部标记框，使其在标记图中孤立，服务应返回 422。
	r := demo()
	last := r.Planes[len(r.Planes)-1].Name
	kept := r.Markers[:0]
	for _, m := range r.Markers {
		if m.Plane != last {
			kept = append(kept, m)
		}
	}
	r.Markers = kept
	body, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("disconnected plane: HTTP %d %s", rec.Code, rec.Body)
	}
}
