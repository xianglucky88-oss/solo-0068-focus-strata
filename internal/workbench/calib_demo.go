package workbench

// calibDemo 构造一个自包含的换镜头校样：
//   - 层 A：图像 x（实体 X）细采样 0.5μm，图像 y（实体 Y）粗采样 1.0μm，不换轴；
//   - 层 B：图像 x（实体 Y）细采样 0.5μm，图像 y（实体 X）粗采样 1.0μm，换轴；
//
// 两张原片的细采样方向在实体坐标系中互相垂直。
func calibDemo() calibRequest {
	scene := buildProofScene()
	planeA := calibPlane{
		Name: "lens-A.png", PitchXUm: 0.5, PitchYUm: 1.0,
		OriginXUm: -5, OriginYUm: -10, AxesSwapped: false,
	}
	planeB := calibPlane{
		Name: "lens-B.png", PitchXUm: 0.5, PitchYUm: 1.0,
		OriginXUm: -10, OriginYUm: -5, AxesSwapped: true,
	}
	aW := int((scene.widthUm + 10) / planeA.PitchXUm)
	aH := int((scene.heightUm + 20) / planeA.PitchYUm)
	// 换轴：图像宽沿实体 Y（PitchX），图像高沿实体 X（PitchY）。
	bW := int((scene.heightUm + 10) / planeB.PitchXUm)
	bH := int((scene.widthUm + 20) / planeB.PitchYUm)
	imgA := scene.renderPlane(planeA, aW, aH, 0)
	imgB := scene.renderPlane(planeB, bW, bH, 1)
	pngA, err := pngBytes(imgA)
	if err != nil {
		panic(err)
	}
	pngB, err := pngBytes(imgB)
	if err != nil {
		panic(err)
	}
	planeA.PNG, planeB.PNG = pngA, pngB
	return calibRequest{
		RefPitchUm: 0.5, ObservationUm: 14, Sharpness: 4.5, Mode: "soft",
		Planes: []calibPlane{planeA, planeB},
		Proof:  proof{Entities: scene.entities},
	}
}
