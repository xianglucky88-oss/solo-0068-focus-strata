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

func gray16PNG(t *testing.T, w, h int, value func(x, y int) uint16) []byte {
	t.Helper()
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray16(x, y, color.Gray16{value(x, y)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gray8PNG(t *testing.T, w, h int, value func(x, y int) uint8) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{value(x, y)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeFusedGray16(t *testing.T, data []byte) *image.Gray16 {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	g16, ok := img.(*image.Gray16)
	if !ok {
		t.Fatalf("fused output must be 16-bit grayscale, got %T", img)
	}
	return g16
}

func grayRequest(planes ...Plane) request {
	return request{Planes: planes, Shift: 0, Radius: 3, Mode: "hard", Sharpness: 4.5, Channel: "gray16"}
}

func TestGrayDecodeRuler(t *testing.T) {
	w, h := 24, 24
	p8 := Plane{"eight", gray8PNG(t, w, h, func(x, y int) uint8 { return 100 })}
	p16 := Plane{"sixteen", gray16PNG(t, w, h, func(x, y int) uint16 { return 25700 })}
	frames, err := loadGray([]Plane{p8, p16})
	if err != nil {
		t.Fatal(err)
	}
	if frames[0].quantum != 257 || frames[1].quantum != 1 {
		t.Fatalf("native quanta = %d, %d", frames[0].quantum, frames[1].quantum)
	}
	for i, f := range frames {
		for _, v := range f.codes {
			if v != 25700 {
				t.Fatalf("plane %d code = %d, want shared-ruler 25700", i, v)
			}
		}
	}
	// Endpoints of the 8-bit range map onto the ruler extremes.
	edges, err := loadGray([]Plane{
		{"lo", gray8PNG(t, w, h, func(x, y int) uint8 { return 0 })},
		{"hi", gray8PNG(t, w, h, func(x, y int) uint8 { return 255 })},
	})
	if err != nil {
		t.Fatal(err)
	}
	if edges[0].codes[0] != 0 || edges[1].codes[0] != 65535 {
		t.Fatalf("ruler endpoints = %d, %d", edges[0].codes[0], edges[1].codes[0])
	}
}

func TestGrayRejectsTranslucent16Bit(t *testing.T) {
	bounds := image.Rect(0, 0, 24, 24)
	src := image.NewNRGBA64(bounds)
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			src.SetNRGBA64(x, y, color.NRGBA64{R: 25700, G: 25700, B: 25700, A: 65535})
		}
	}
	// One translucent low-alpha sample must still be rejected.
	src.SetNRGBA64(23, 23, color.NRGBA64{R: 25700, G: 25700, B: 25700, A: 65534})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := decodeGray(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "焦层输入必须不透明") {
		t.Fatalf("expected opacity error, got %v", err)
	}
}

func TestGrayHardPreservesMeasuredCodes(t *testing.T) {
	w, h := 48, 32
	// Identical 16-bit plates with an arbitrary measured code: hard fusion
	// must write that exact code into the downloadable Gray16 PNG.
	const measured = 41123
	plate := func(name string) Plane {
		return Plane{name, gray16PNG(t, w, h, func(x, y int) uint16 { return measured })}
	}
	out, err := run(grayRequest(plate("a"), plate("b")))
	if err != nil {
		t.Fatal(err)
	}
	g16 := decodeFusedGray16(t, out.Fused)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if g16.Gray16At(x, y).Y != measured {
				t.Fatalf("code at (%d,%d) = %d, want %d", x, y, g16.Gray16At(x, y).Y, measured)
			}
		}
	}
	if out.Planes[1].Pixels != 0 || out.Planes[0].Pixels != w*h {
		t.Fatal("identical plates must select the first input on ties")
	}
}

func TestGraySelectsLowBitTextureByVisibleDetail(t *testing.T) {
	w, h := 48, 32
	// Both plates share the high byte (25700 >> 8 == 100); only low bits
	// differ. Plate a has genuine fine stripes, plate b stays within ±1 code.
	stripes := func(x, y int) uint16 {
		v := uint16(25700)
		if x >= 12 && x < 36 && y >= 8 && y < 24 && x%4 < 2 {
			v += 9
		}
		return v
	}
	jitter := func(x, y int) uint16 {
		return 25700 + uint16((x+y)%2)
	}
	out, err := run(grayRequest(
		Plane{"jitter", gray16PNG(t, w, h, jitter)},
		Plane{"stripes", gray16PNG(t, w, h, stripes)},
	))
	if err != nil {
		t.Fatal(err)
	}
	g16 := decodeFusedGray16(t, out.Fused)
	probe := g16.Gray16At(13, 12).Y
	if probe != 25709 {
		t.Fatalf("stripe window selected code %d, want 25709", probe)
	}
	// Outside the stripe region the scores tie, so the first input wins.
	if flat := g16.Gray16At(2, 2).Y; flat != 25700 {
		t.Fatalf("flat tie window code = %d, want first-layer 25700", flat)
	}
	if out.Planes[1].Pixels == 0 {
		t.Fatal("the plate carrying visible low-bit texture must be selected")
	}
}

func TestGrayOneCodeJitterIsFlatField(t *testing.T) {
	w, h := 48, 32
	// Worst-case allowed jitter: a +/-1 checkerboard reaches the Laplacian
	// bound of 8 quanta (a +1 pixel ringed by four -1 pixels). Two opposite
	// phases must still both score zero everywhere.
	checker := func(phase int) func(x, y int) uint16 {
		return func(x, y int) uint16 {
			if (x+y+phase)&1 == 0 {
				return 25701
			}
			return 25699
		}
	}
	out, err := run(grayRequest(
		Plane{"phase-a", gray16PNG(t, w, h, checker(0))},
		Plane{"phase-b", gray16PNG(t, w, h, checker(1))},
	))
	if err != nil {
		t.Fatal(err)
	}
	conf, err := png.Decode(bytes.NewReader(out.Confidence))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if c := conf.(*image.Gray).GrayAt(x, y).Y; c != 0 {
				t.Fatalf("confidence at (%d,%d) = %d, +/-1 jitter must not raise confidence", x, y, c)
			}
		}
	}
	if out.Planes[0].Pixels != w*h {
		t.Fatal("equal-score flat fields must follow input order")
	}
	// The selected layer's measured jitter codes must be preserved exactly.
	g16 := decodeFusedGray16(t, out.Fused)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if got := g16.Gray16At(x, y).Y; got != checker(0)(x, y) {
				t.Fatalf("code at (%d,%d) = %d, want measured %d", x, y, got, checker(0)(x, y))
			}
		}
	}
}

func TestGrayDifferentBaseGrayFlatTieKeepsInputOrder(t *testing.T) {
	w, h := 48, 32
	// Different base grays but zero detail: scores are equal, first layer wins.
	out, err := run(grayRequest(
		Plane{"first", gray16PNG(t, w, h, func(x, y int) uint16 { return 25700 })},
		Plane{"second", gray16PNG(t, w, h, func(x, y int) uint16 { return 26214 })},
	))
	if err != nil {
		t.Fatal(err)
	}
	g16 := decodeFusedGray16(t, out.Fused)
	if v := g16.Gray16At(0, 0).Y; v != 25700 {
		t.Fatalf("flat tie picked code %d, want first-layer 25700", v)
	}
	if out.Planes[1].Pixels != 0 {
		t.Fatal("the later flat layer must not be selected on a score tie")
	}
}

func TestGraySoftMixInRangeAndKeepsLowBitContrast(t *testing.T) {
	w, h := 48, 32
	lo := uint16(25700)
	hi := uint16(25704)
	// Identical focus structure in both layers forces shared weights, so the
	// blend lands between the low-bit codes instead of collapsing to one.
	same := func(x, y int) bool { return x >= 12 && x < 36 && y >= 8 && y < 24 && x%4 < 2 }
	out, err := run(func() request {
		r := grayRequest(
			Plane{"lo", gray16PNG(t, w, h, func(x, y int) uint16 {
				if same(x, y) {
					return lo
				}
				return lo
			})},
			Plane{"hi", gray16PNG(t, w, h, func(x, y int) uint16 {
				if same(x, y) {
					return hi
				}
				return hi
			})},
		)
		r.Mode = "soft"
		return r
	}())
	if err != nil {
		t.Fatal(err)
	}
	g16 := decodeFusedGray16(t, out.Fused)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := g16.Gray16At(x, y).Y
			if v < lo || v > hi {
				t.Fatalf("blended code %d at (%d,%d) outside layer range [%d,%d]", v, x, y, lo, hi)
			}
		}
	}
	mixed := g16.Gray16At(13, 12).Y
	if mixed != 25702 {
		t.Fatalf("low-bit contrast lost: blended code %d, want 25702", mixed)
	}
}

func TestGrayMixedDepthEndToEnd(t *testing.T) {
	w, h := 48, 32
	// The 8-bit plate maps to ruler code 25700; the 16-bit plate adds visible
	// low-bit stripes and must win the stripe region while the 8-bit plate
	// remains traceable through the sources map and plane stats.
	p8 := Plane{"eight-bit", gray8PNG(t, w, h, func(x, y int) uint8 { return 100 })}
	p16 := Plane{"sixteen-bit", gray16PNG(t, w, h, func(x, y int) uint16 {
		v := uint16(25700)
		if x >= 10 && x < 38 && y >= 8 && y < 24 && x%5 < 2 {
			v += 11
		}
		return v
	})}
	out, err := run(grayRequest(p8, p16))
	if err != nil {
		t.Fatal(err)
	}
	g16 := decodeFusedGray16(t, out.Fused)
	if v := g16.Gray16At(2, 2).Y; v != 25700 {
		t.Fatalf("8-bit plate ruler code = %d, want 25700", v)
	}
	if v := g16.Gray16At(11, 12).Y; v != 25711 {
		t.Fatalf("16-bit stripe code = %d, want 25711", v)
	}
	total := 0
	for _, p := range out.Planes {
		total += p.Pixels
	}
	if total != w*h {
		t.Fatal("source map coverage mismatch")
	}
}

func TestGrayHTTPWorkflow(t *testing.T) {
	handler := Handler()
	demoResponse := httptest.NewRecorder()
	handler.ServeHTTP(demoResponse, httptest.NewRequest(http.MethodGet, "/api/demo-gray", nil))
	if demoResponse.Code != 200 || demoResponse.Body.Len() == 0 {
		t.Fatalf("gray demo: HTTP %d", demoResponse.Code)
	}
	body, err := json.Marshal(grayDemo())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body)))
	if response.Code != 200 {
		t.Fatalf("gray run: HTTP %d %s", response.Code, response.Body)
	}
	var out result
	if err := json.NewDecoder(response.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Width != 120 || out.Height != 80 {
		t.Fatalf("gray demo crop = %d x %d", out.Width, out.Height)
	}
	if len(out.Planes) != 3 {
		t.Fatalf("gray demo plane count = %d", len(out.Planes))
	}
	for i, p := range out.Planes {
		if p.Pixels <= 0 {
			t.Fatalf("gray demo plane %d (%s) has no selected pixels", i, p.Name)
		}
	}
	g16 := decodeFusedGray16(t, out.Fused)
	// The right-hand flat field ties at zero detail, so the first (8-bit)
	// plate wins and its code 100 reads back as ruler code 25700.
	if flat := g16.Gray16At(110, 4).Y; flat != 25700 {
		t.Fatalf("flat-field code %d, want 8-bit-derived 25700", flat)
	}
	// The sharp regions carry the surviving low-bit stripe codes.
	if stripe := g16.Gray16At(13, 12).Y; stripe != 25709 {
		t.Fatalf("top stripe code %d, want 25709", stripe)
	}
	if stripe := g16.Gray16At(13, 60).Y; stripe != 25709 {
		t.Fatalf("bottom stripe code %d, want 25709", stripe)
	}
}

func TestInvalidChannelRejected(t *testing.T) {
	r := grayDemo()
	r.Channel = "infrared"
	if _, err := run(r); err == nil || !strings.Contains(err.Error(), "通道必须为 color") {
		t.Fatalf("expected channel validation error, got %v", err)
	}
}

func TestGrayMixStaysInsideLayerCodes(t *testing.T) {
	// Three layers at one pixel with deliberately awkward weights and codes;
	// rounding must never escape the min/max of the participating layers.
	stack := []grayFrame{
		{codes: []uint16{25700}, width: 1, height: 1},
		{codes: []uint16{25704}, width: 1, height: 1},
		{codes: []uint16{25701}, width: 1, height: 1},
	}
	cases := [][]float64{
		{0.1, 0.1, 0.8},
		{0.34, 0.33, 0.33},
		{0.01, 0.98, 0.01},
		{0, 0, 1},
		{0.7, 0.2, 0.1},
	}
	for _, weights := range cases {
		got := grayMix(stack, weights, 0, 0)
		lo, hi := uint16(65535), uint16(0)
		mean := 0.0
		for i, f := range stack {
			if weights[i] == 0 {
				continue
			}
			lo = min(lo, f.codes[0])
			hi = max(hi, f.codes[0])
			mean += weights[i] * float64(f.codes[0])
		}
		if got < lo || got > hi {
			t.Fatalf("grayMix(%v) = %d outside participating range [%d,%d]", weights, got, lo, hi)
		}
		if diff := math.Abs(float64(got) - mean); diff > 1 {
			t.Fatalf("grayMix(%v) = %d too far from weighted mean %v", weights, got, mean)
		}
	}
}
