package workbench

import (
	"bytes"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"
)

func imagePoint(x, y int) image.Point { return image.Pt(x, y) }

func TestHTTPWorkflow(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/", "/app.js", "/api/demo"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 200 || response.Body.Len() == 0 {
			t.Fatalf("%s: HTTP %d", path, response.Code)
		}
	}
	sample, err := json.Marshal(fusionDemo())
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
	if out.Width != 211 || out.Height != 141 || len(out.Confidence) < 100 {
		t.Fatalf("invalid stack crop: %d x %d, %+v", out.Width, out.Height, out.Planes)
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

func TestIdenticalPlanes(t *testing.T) {
	r := fusionDemo()
	r.Planes = []Plane{r.Planes[0], Plane{Name: "copy", PNG: r.Planes[0].PNG}}
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Planes[1].Shift != (offset{}) || out.Planes[0].Pixels != out.Width*out.Height {
		t.Fatal("identical planes must use reference on ties")
	}
}

func TestMeasurementWorkflow(t *testing.T) {
	r := demo()
	if r.Measurement == nil {
		t.Fatal("demo must carry a measurement request")
	}
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Measurement == nil {
		t.Fatal("measurement report missing")
	}
	rep := out.Measurement
	if len(rep.HeightMap) == 0 || rep.MapWidth <= 0 || rep.MapHeight <= 0 {
		t.Fatal("height map missing")
	}
	if len(rep.Transforms) != len(r.Planes) {
		t.Fatal("transform traceability incomplete")
	}
	status := map[string]string{}
	for _, w := range rep.Windows {
		status[w.ID] = w.Status
	}
	if status["win-known"] != "known" || status["win-known-2"] != "known" {
		t.Fatalf("expected known windows, got %+v", status)
	}
	if status["win-multipeak"] != "multipeak" {
		t.Fatalf("expected multipeak window, got %q", status["win-multipeak"])
	}
	if status["win-lack"] != "lack" {
		t.Fatalf("expected lack window, got %q", status["win-lack"])
	}
	if len(rep.OverIntervals) == 0 {
		t.Fatal("expected at least one over-threshold interval")
	}
	if rep.KnownLength <= 0 || rep.TotalLength <= rep.KnownLength {
		t.Fatalf("invalid lengths: known=%v total=%v", rep.KnownLength, rep.TotalLength)
	}
	for _, iv := range rep.OverIntervals {
		if !iv.BoundaryOK {
			t.Fatalf("interval boundary exceeds one pixel step: %+v", iv)
		}
	}
}

func TestMarkerTransformRoundTrip(t *testing.T) {
	marks := [2]markSpec{{ID: "m1", X: 26, Y: 30}, {ID: "m2", X: 226, Y: 96}}
	// 模拟横向反转 + 整数裁切。
	w := 256
	cropX, cropY := 4, 2
	xf := xform{flip: -1, crop: imagePoint(cropX, cropY), shift: imagePoint(w-1, 0)}
	var obs [2]image.Point
	for i, mp := range []image.Point{{X: 26, Y: 30}, {X: 226, Y: 96}} {
		obs[i] = xf.apply(mp)
	}
	got, err := solveXform(marks, obs, w, 160)
	if err != nil {
		t.Fatal(err)
	}
	for i, mp := range []image.Point{{X: 26, Y: 30}, {X: 226, Y: 96}} {
		if got.apply(mp) != obs[i] {
			t.Fatalf("round trip mismatch at %v: got %v want %v", mp, got.apply(mp), obs[i])
		}
	}
	if got.flip != -1 {
		t.Fatal("horizontal flip not recovered")
	}
}
