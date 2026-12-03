package workbench

import "testing"

func makeFillPlanes(lines [2]affineLine, values [2]float64, clipped [2]bool) []calibPlaneData {
	planes := make([]calibPlaneData, 2)
	for i := 0; i < 2; i++ {
		planes[i] = calibPlaneData{
			layer:   &calibLayer{lines: linesFor(lines[i])},
			values:  [3][]float64{{values[i]}, {0}, {0}},
			clipped: [3][]bool{{clipped[i]}, {false}, {false}},
		}
	}
	return planes
}

func linesFor(line affineLine) [3]affineLine {
	return [3]affineLine{line, line, line}
}

// 主层触顶、另一层有直接读数，且全部核验通过：应补读到参考码 120。
func TestReadAcrossSucceeds(t *testing.T) {
	// observed=(120-bias)/gain=253（与 255 相差 2 内）；
	// 触顶下界（含两码余量）= gain*254.5+bias-2 ≈ 118.69 < 120。
	mainLine := affineLine{gain: 0.46, bias: 3.62}
	if observed := (120 - mainLine.bias) / mainLine.gain; abs(observed-255) > 2+1e-9 {
		t.Fatalf("setup invalid: observed %.2f not within 2 of 255", observed)
	}
	lower := mainLine.predict(clipLowerBound) - boundSlack
	if 120 < lower {
		t.Fatalf("setup invalid: donor 120 below relaxed bound %.2f", lower)
	}
	planes := makeFillPlanes([2]affineLine{mainLine, {1, 0}}, [2]float64{0, 120}, [2]bool{true, false})
	value, donor, ok := readAcross(planes, []int{0, 0}, 0, 0)
	if !ok {
		t.Fatal("expected successful cross-layer fill")
	}
	if donor != 1 || value != 120 {
		t.Fatalf("fill should come from layer 1 with value 120, got layer %d value %.2f", donor, value)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// 两个直接读数相差超过两码：证据冲突，判不可测。
func TestReadAcrossConflict(t *testing.T) {
	line := affineLine{gain: 1, bias: 0}
	planes := makeFillPlanes([2]affineLine{line, line}, [2]float64{120, 125}, [2]bool{true, false})
	planes = append(planes, calibPlaneData{
		layer:   &calibLayer{lines: linesFor(line)},
		values:  [3][]float64{{125}, {0}, {0}},
		clipped: [3][]bool{{false}, {false}, {false}},
	})
	// 三层：主层触顶，两个辅层读数 120 与 125，互差 5 码。
	planes[0].clipped[0][0] = true
	if _, _, ok := readAcross(planes, []int{0, 0, 0}, 0, 0); ok {
		t.Fatal("conflicting direct readings must be rejected")
	}
}

// 缺少直接读数（所有合格层都触顶）：判不可测。
func TestReadAcrossNoDirectReading(t *testing.T) {
	line := affineLine{gain: 1, bias: 0}
	planes := makeFillPlanes([2]affineLine{line, line}, [2]float64{0, 0}, [2]bool{true, true})
	if _, _, ok := readAcross(planes, []int{0, 0}, 0, 0); ok {
		t.Fatal("all-clipped channels have no direct reading")
	}
}

// 补读反算到主层空间与触顶码相差超过两码：判不可测。
func TestReadAcrossFailsObservedDistance(t *testing.T) {
	// 主层增益很大，参考码 120 反算到主层观测远小于 253。
	mainLine := affineLine{gain: 0.2, bias: 0} // observed = 120/0.2 = 600，不贴边
	planes := makeFillPlanes([2]affineLine{mainLine, {1, 0}}, [2]float64{0, 120}, [2]bool{true, false})
	if _, _, ok := readAcross(planes, []int{0, 0}, 0, 0); ok {
		t.Fatal("fill inconsistent with the main layer clip code must be rejected")
	}
}

// 触顶下界核验：辅层读数低于主层触顶下界（含两码余量）时拒绝。
func TestReadAcrossFailsClipLowerBound(t *testing.T) {
	// 主层增益很小：参考码 120 反算到观测空间落在触顶下界对应参考值之下。
	// observed=(120-bias)/gain=253 先通过距离核验；选择让下界高于 120 的参数。
	// 下界 r_low = gain*254.5+bias-2，要求 r_low>120，与 observed=253 联立：
	// gain*1.5 > 2，即 gain>1.333。取 gain=1.4，bias=120-1.4*253=-234.2。
	mainLine := affineLine{gain: 1.4, bias: 120 - 1.4*253}
	if observed := (120 - mainLine.bias) / mainLine.gain; abs(observed-255) > 2 {
		t.Fatalf("setup invalid: observed %.2f must stay within 2 of 255", observed)
	}
	lower := mainLine.predict(clipLowerBound) - boundSlack
	if 120 >= lower {
		t.Fatalf("setup invalid: lower bound %.2f should exceed 120", lower)
	}
	planes := makeFillPlanes([2]affineLine{mainLine, {1, 0}}, [2]float64{0, 120}, [2]bool{true, false})
	if _, _, ok := readAcross(planes, []int{0, 0}, 0, 0); ok {
		t.Fatal("reading below the clip lower bound must be rejected")
	}
}
