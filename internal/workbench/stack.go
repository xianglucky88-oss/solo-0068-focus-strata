package workbench

import (
	"fmt"
	"image"
)

type frame struct {
	name  string
	rgb   *image.NRGBA
	light []float64
	shift offset
}

func load(planes []Plane) ([]frame, error) {
	out := make([]frame, 0, len(planes))
	for _, p := range planes {
		img, err := decode(p.PNG)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", p.Name, err)
		}
		if len(out) > 0 && img.Bounds() != out[0].rgb.Bounds() {
			return nil, fmt.Errorf("%s 的图像尺寸与参考帧不一致", p.Name)
		}
		out = append(out, frame{name: p.Name, rgb: img, light: luminance(img)})
	}
	return out, nil
}
