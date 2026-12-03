package workbench

import "fmt"

// 可解析门槛：条纹周期在某层采样轴上折合的像素数必须严格高于奈奎斯特
// 极限（2 像素/周期）。低于该值的层物理上无法解析，其响应只能是混叠。
const minWavelengthPx = 2.0

// calibRequest 是物理标定管线的输入。
// 所有长度字段均以微米为单位，像素步距指该层图像相邻采样点的物理间距。
type calibRequest struct {
	// RefPitchUm 指定参考格的各向同性步距（微米/像素），合成图按它重采样。
	RefPitchUm float64 `json:"ref_pitch_um"`
	// ObservationUm 是焦度评估的观察范围（微米），按各层自己的步距换算窗口。
	ObservationUm float64 `json:"observation_um"`
	// Sharpness 是软加权的锐度指数，Mode 取 "hard" 或 "soft"。
	Sharpness float64      `json:"sharpness"`
	Mode      string       `json:"mode"`
	Planes    []calibPlane `json:"planes"`
	Proof     proof        `json:"proof"`
}

// calibPlane 描述一张原片：自身图像坐标系下的横纵步距、同一实体坐标系
// 下像素 (0,0) 中心的物理原点，以及横纵轴是否与实体坐标系互换。
type calibPlane struct {
	Name        string  `json:"name"`
	PNG         []byte  `json:"png"`
	PitchXUm    float64 `json:"pitch_x_um"`
	PitchYUm    float64 `json:"pitch_y_um"`
	OriginXUm   float64 `json:"origin_x_um"`
	OriginYUm   float64 `json:"origin_y_um"`
	AxesSwapped bool    `json:"axes_swapped"`
}

// proof 是校样标注：条纹实体在同一实体坐标系中的位置、方向与线距。
type proof struct {
	Entities []proofEntity `json:"entities"`
}

// proofEntity 中 Orientation 为 "vertical"（竖纹，沿物理 X 方向周期变化）
// 或 "horizontal"（横纹，沿物理 Y 方向周期变化）。PitchUm 是相邻同色线的间距。
type proofEntity struct {
	Name        string  `json:"name"`
	CenterXUm   float64 `json:"center_x_um"`
	CenterYUm   float64 `json:"center_y_um"`
	SizeXUm     float64 `json:"size_x_um"`
	SizeYUm     float64 `json:"size_y_um"`
	Orientation string  `json:"orientation"`
	PitchUm     float64 `json:"pitch_um"`
}

type calibResult struct {
	// 共同实体视野（微米）与参考格尺寸，三张图都只覆盖该视野。
	FOV         physRect      `json:"fov_um"`
	GridOriginX float64       `json:"grid_origin_x_um"`
	GridOriginY float64       `json:"grid_origin_y_um"`
	RefPitchUm  float64       `json:"ref_pitch_um"`
	Width       int           `json:"width"`
	Height      int           `json:"height"`
	Fused       []byte        `json:"fused_png"`
	Sources     []byte        `json:"sources_png"`
	Confidence  []byte        `json:"confidence_png"`
	Planes      []calibStats  `json:"planes"`
	Probes      []probeReport `json:"probes"`
}

type calibStats struct {
	Name   string `json:"name"`
	Pixels int    `json:"pixels"`
}

type layerScore struct {
	Layer        string  `json:"layer"`
	Eligible     bool    `json:"eligible"`
	WavelengthPx float64 `json:"wavelength_px"`
	Energy       float64 `json:"energy"`
	// RawDetail 是不参与加权的原始细节能量，用来证明假细条被闸门排除。
	RawDetail float64 `json:"raw_detail_um_scale"`
	Weight    float64 `json:"weight"`
}

type sweepRow struct {
	ObservationUm float64      `json:"observation_um"`
	Winner        string       `json:"winner"`
	Scores        []layerScore `json:"scores"`
}

type probeReport struct {
	Entity           string       `json:"entity"`
	CenterXUm        float64      `json:"center_x_um"`
	CenterYUm        float64      `json:"center_y_um"`
	Orientation      string       `json:"orientation"`
	AnnotatedPitchUm float64      `json:"annotated_pitch_um"`
	MeasuredPitchUm  float64      `json:"measured_pitch_um"`
	MeasuredWidthUm  float64      `json:"measured_width_um"`
	WinnerLayer      string       `json:"winner_layer"`
	ExcludedByGate   []string     `json:"excluded_layers"`
	Scores           []layerScore `json:"scores"`
	Sweep            []sweepRow   `json:"observation_sweep"`
}

func validateCalib(r *calibRequest) error {
	if len(r.Planes) != 2 {
		return fmt.Errorf("标定管线需要恰好两个焦层")
	}
	if r.RefPitchUm <= 0 || r.ObservationUm <= 0 {
		return fmt.Errorf("参考步距与观察范围必须为正的微米值")
	}
	if r.Mode == "" {
		r.Mode = "soft"
	}
	if r.Mode != "hard" && r.Mode != "soft" {
		return fmt.Errorf("融合模式只能是 hard 或 soft")
	}
	if r.Sharpness <= 0 {
		r.Sharpness = 4.5
	}
	names := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("焦层名称不能为空或重复")
		}
		names[p.Name] = true
		if p.PitchXUm <= 0 || p.PitchYUm <= 0 {
			return fmt.Errorf("%s 的横纵像素步距必须为正", p.Name)
		}
	}
	if len(r.Proof.Entities) == 0 {
		return fmt.Errorf("校样至少要标注一个条纹实体")
	}
	ents := map[string]bool{}
	for _, e := range r.Proof.Entities {
		if e.Name == "" || ents[e.Name] {
			return fmt.Errorf("条纹实体名称不能为空或重复")
		}
		ents[e.Name] = true
		if e.SizeXUm <= 0 || e.SizeYUm <= 0 || e.PitchUm <= 0 {
			return fmt.Errorf("%s 的尺寸与线距必须为正", e.Name)
		}
		if e.Orientation != "vertical" && e.Orientation != "horizontal" {
			return fmt.Errorf("%s 的方向只能是 vertical 或 horizontal", e.Name)
		}
	}
	return nil
}
