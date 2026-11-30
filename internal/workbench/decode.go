package workbench

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

func decode(data []byte) (*image.NRGBA, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := config.Width, config.Height
	if w < 24 || w > 640 || h < 24 || h > 640 || w*h > 300000 {
		return nil, fmt.Errorf("PNG 尺寸必须为 24–640，总面积不超过 30 万像素")
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := color.NRGBAModel.Convert(source.At(x+source.Bounds().Min.X, y+source.Bounds().Min.Y)).(color.NRGBA)
			if p.A != 255 {
				return nil, fmt.Errorf("焦层输入必须不透明")
			}
			out.SetNRGBA(x, y, p)
		}
	}
	return out, nil
}
