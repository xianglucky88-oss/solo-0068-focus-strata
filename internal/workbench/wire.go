package workbench

type request struct {
	Planes    []Plane `json:"planes"`
	Shift     int     `json:"shift"`
	Radius    int     `json:"radius"`
	Mode      string  `json:"mode"`
	Sharpness float64 `json:"sharpness"`

	// 像素有效区域功能开关。任一别名开启（或任意焦层携带遮罩）即进入
	// “逐像素有效标注 + 参考层大小视野”的新管线；全部缺省的请求仍走
	// 旧的共同视野管线，输出与历史行为完全一致。
	Masked          bool       `json:"masked,omitempty"`
	Masks           maskSwitch `json:"masks,omitempty"`
	Validity        bool       `json:"validity,omitempty"`
	EnableMasks     bool       `json:"enable_masks,omitempty"`
	MaskEnabled     bool       `json:"mask_enabled,omitempty"`
	EnableMask      bool       `json:"enable_mask,omitempty"`
	EnableValidity  bool       `json:"enable_validity,omitempty"`
	ValidityEnabled bool       `json:"validity_enabled,omitempty"`
	UseMasks        bool       `json:"use_masks,omitempty"`
	UseValidity     bool       `json:"use_validity,omitempty"`
	PixelMasks      bool       `json:"pixel_masks,omitempty"`
	PixelValidity   bool       `json:"pixel_validity,omitempty"`
	MaskAware       bool       `json:"mask_aware,omitempty"`
	Masking         bool       `json:"masking,omitempty"`
	Annotate        bool       `json:"annotate,omitempty"`
	Annotations     bool       `json:"annotations,omitempty"`
	ReferenceFOV    bool       `json:"reference_fov,omitempty"`
	FullFrame       bool       `json:"full_frame,omitempty"`
}

type Plane struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`

	// 逐像素有效/无效标注，与该焦层 PNG 同尺寸。
	// 常规约定：亮像素（灰度 >= 128）或不透明像素为“有效”，
	// 暗像素 / 透明像素为“无效”（观察孔、坏像素等）。
	Mask        []byte `json:"mask,omitempty"`
	MaskPNG     []byte `json:"mask_png,omitempty"`
	MaskData    []byte `json:"mask_data,omitempty"`
	MaskBytes   []byte `json:"mask_bytes,omitempty"`
	Valid       []byte `json:"valid,omitempty"`
	ValidMask   []byte `json:"valid_mask,omitempty"`
	Validity    []byte `json:"validity,omitempty"`
	Annotation  []byte `json:"annotation,omitempty"`
	Annotations []byte `json:"annotations,omitempty"`
	// 反向约定别名：遮罩中白色/不透明区域表示“无效”。
	InvalidMask []byte `json:"invalid_mask,omitempty"`
	Invalid     []byte `json:"invalid,omitempty"`
}

type result struct {
	X          int          `json:"x"`
	Y          int          `json:"y"`
	Width      int          `json:"width"`
	Height     int          `json:"height"`
	Fused      []byte       `json:"fused"`
	Sources    []byte       `json:"sources"`
	Confidence []byte       `json:"confidence"`
	Evidence   []byte       `json:"evidence,omitempty"`
	Planes     []PlaneStats `json:"planes"`
	// Masked 表示本次结果由像素有效标注管线产出（视野为参考层尺寸）。
	Masked bool `json:"masked,omitempty"`
	// Missing 为所有焦层均缺测、因而合成图与来源图透明且未计入来源计数的像素数。
	Missing int `json:"missing,omitempty"`
}
type PlaneStats struct {
	Name   string `json:"name"`
	Shift  offset `json:"shift"`
	Pixels int    `json:"pixels"`
}

// maskAnnotation 返回该焦层携带的遮罩字节以及极性：
// inverted=true 时遮罩的亮/不透明像素表示无效区域。
func (p Plane) maskAnnotation() (data []byte, inverted bool) {
	switch {
	case len(p.Mask) > 0:
		return p.Mask, false
	case len(p.MaskPNG) > 0:
		return p.MaskPNG, false
	case len(p.MaskData) > 0:
		return p.MaskData, false
	case len(p.MaskBytes) > 0:
		return p.MaskBytes, false
	case len(p.Valid) > 0:
		return p.Valid, false
	case len(p.ValidMask) > 0:
		return p.ValidMask, false
	case len(p.Validity) > 0:
		return p.Validity, false
	case len(p.Annotation) > 0:
		return p.Annotation, false
	case len(p.Annotations) > 0:
		return p.Annotations, false
	case len(p.InvalidMask) > 0:
		return p.InvalidMask, true
	case len(p.Invalid) > 0:
		return p.Invalid, true
	default:
		return nil, false
	}
}

// maskEnabled 判断请求是否启用像素有效区域管线。
func (r request) maskEnabled() bool {
	if r.Masked || r.Masks.On || len(r.Masks.Files) > 0 || r.Validity ||
		r.EnableMasks || r.MaskEnabled || r.EnableMask || r.EnableValidity ||
		r.ValidityEnabled || r.UseMasks || r.UseValidity || r.PixelMasks ||
		r.PixelValidity || r.MaskAware || r.Masking || r.Annotate ||
		r.Annotations || r.ReferenceFOV || r.FullFrame {
		return true
	}
	for _, p := range r.Planes {
		if data, _ := p.maskAnnotation(); len(data) > 0 {
			return true
		}
	}
	return false
}

// planeMaskData 返回第 i 张焦层应使用的遮罩字节：
// 焦层自带遮罩优先；否则使用顶层 masks 数组按序提供的遮罩。
func (r request) planeMaskData(i int) (data []byte, inverted bool) {
	if d, inv := r.Planes[i].maskAnnotation(); len(d) > 0 {
		return d, inv
	}
	if i < len(r.Masks.Files) && len(r.Masks.Files[i]) > 0 {
		return r.Masks.Files[i], false
	}
	return nil, false
}
