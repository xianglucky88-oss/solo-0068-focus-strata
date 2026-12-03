package workbench

import (
	"bytes"
	"encoding/json"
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
	r := demo()
	r.Planes = []Plane{r.Planes[0], {Name: "copy", PNG: r.Planes[0].PNG}}
	out, err := run(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.Planes[1].Shift != (offset{}) || out.Planes[0].Pixels != out.Width*out.Height {
		t.Fatal("identical planes must use reference on ties")
	}
}
