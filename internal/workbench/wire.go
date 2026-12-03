package workbench

type request struct {
	Planes      []Plane      `json:"planes"`
	Shift       int          `json:"shift"`
	Radius      int          `json:"radius"`
	Mode        string       `json:"mode"`
	Sharpness   float64      `json:"sharpness"`
	Calibration *Calibration `json:"calibration,omitempty"`
}
type Plane struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}

// Calibration 描述操作者在原片上标出的暗场与纯红、纯绿校准区。
// 区域坐标相对每张原片自身的像素网格，所有焦平面尺寸一致。
type Calibration struct {
	Dark  CalibRegion `json:"dark"`
	Red   CalibRegion `json:"red"`
	Green CalibRegion `json:"green"`
}
type CalibRegion struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
	// Intensity 为该纯染色区已知的线性 8 位码值强度；暗场区忽略该值并按 0 处理。
	Intensity float64 `json:"intensity,omitempty"`
}

type result struct {
	X          int          `json:"x"`
	Y          int          `json:"y"`
	Width      int          `json:"width"`
	Height     int          `json:"height"`
	Fused      []byte       `json:"fused"`
	Sources    []byte       `json:"sources"`
	Confidence []byte       `json:"confidence"`
	Planes     []PlaneStats `json:"planes"`
}
type PlaneStats struct {
	Name   string `json:"name"`
	Shift  offset `json:"shift"`
	Pixels int    `json:"pixels"`
}

// DualResult 是双通道定量合成的可核对产物。每个颜色分量的强度图、来源
// 平面图与置信度图分别给出，来源平面可逐像素回溯到具体原片。
type DualResult struct {
	X               int          `json:"x"`
	Y               int          `json:"y"`
	Width           int          `json:"width"`
	Height          int          `json:"height"`
	Composite       []byte       `json:"composite"`
	Red             []byte       `json:"red"`
	Green           []byte       `json:"green"`
	RedSources      []byte       `json:"redSources"`
	GreenSources    []byte       `json:"greenSources"`
	RedConfidence   []byte       `json:"redConfidence"`
	GreenConfidence []byte       `json:"greenConfidence"`
	RedPlanes       []PlaneStats `json:"redPlanes"`
	GreenPlanes     []PlaneStats `json:"greenPlanes"`
	Calib           CalibReport  `json:"calibration"`
}

// CalibReport 公开由校准数据确定的线性响应，供操作者独立核对取色过程。
// 观测码值 = 暗场 + 响应矩阵 × 染色强度。
type CalibReport struct {
	Dark          [2]float64 `json:"dark"`          // 暗场 R、G 码值
	RedResponse   [2]float64 `json:"redResponse"`   // 纯红在 R、G 通道的斜率
	GreenResponse [2]float64 `json:"greenResponse"` // 纯绿在 R、G 通道的斜率
	Determinant   float64    `json:"determinant"`
	Residual      float64    `json:"residual"` // 校准区往返重建的最大残差（码值）
	Samples       int        `json:"samples"`
}
