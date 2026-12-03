package workbench

import "testing"

// 演示数据：三层全部合格；亮层的整阶错标被排除（支持 4 阶），框内反光不影响精度。
func TestCalibDemoRobustness(t *testing.T) {
	req := calibDemo()
	stack := mustLoadStack(t, req)
	layers, _ := calibrateStack(req, stack)
	qualified := 0
	for _, layer := range layers {
		if layer.qualified {
			qualified++
		} else {
			t.Fatalf("layer %s unexpectedly disqualified: %s", layer.frame.name, layer.reason)
		}
	}
	if qualified != 3 {
		t.Fatalf("all 3 demo layers must qualify, got %d", qualified)
	}
	bright := layers[1]
	// 错标阶被排除后，亮层应有 4 个共同支持阶（6 阶 - 1 留出 - 1 错标）。
	if bright.support != 4 {
		t.Fatalf("mislabeled step must leave 4 support steps, got %d", bright.support)
	}
	// 反光与曝光量化下，反演参数应贴近理论值 r=(x-d)/a。
	want := []affineLine{
		{1 / 1.08, -5 / 1.08},
		{1 / 1.05, -4 / 1.05},
		{1 / 1.02, -6 / 1.02},
	}
	for c, line := range want {
		got := bright.lines[c]
		if abs(got.gain-line.gain) > 0.02 || abs(got.bias-line.bias) > 1.5 {
			t.Fatalf("channel %d expected g=%.4f b=%.3f, got g=%.4f b=%.3f", c, line.gain, line.bias, got.gain, got.bias)
		}
	}
}

// 演示端到端：合格层足够时正常出图，主焦未定像素存在，且每层都有完整标定。
func TestCalibDemoProducesQueryableOutput(t *testing.T) {
	out, err := runCalib(calibDemo())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Layers) != 3 || out.Undetermined <= 0 {
		t.Fatalf("unexpected demo output: %+v", out)
	}
	for _, layer := range out.Layers {
		for c, ch := range layer.Channels {
			if ch.Gain == nil {
				t.Fatalf("layer %s channel %d missing calibration", layer.Name, c)
			}
		}
	}
}
