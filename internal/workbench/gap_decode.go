package workbench

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// inspectImage 解码取证原片：不透明 PNG，单帧允许与焦层融合流程不同的尺寸上限。
func inspectImage(name string, data []byte) (*image.NRGBA, error) {
	return decodeInspectPNG(name, data, 16)
}

// inspectMarkerImage 解码两端标记模板，模板允许小到 8 像素。
func inspectMarkerImage(name string, data []byte) (*image.NRGBA, error) {
	return decodeInspectPNG(name, data, 8)
}

func decodeInspectPNG(name string, data []byte, minSide int) (*image.NRGBA, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s：无法解码 PNG：%w", name, err)
	}
	w, h := config.Width, config.Height
	if w < minSide || h < minSide || w > 2048 || h > 2048 || w*h > 2_000_000 {
		return nil, fmt.Errorf("%s：PNG 边长必须为 %d–2048，总面积不超过 200 万像素", name, minSide)
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s：无法解码 PNG：%w", name, err)
	}
	bounds := source.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pixel := source.At(x+bounds.Min.X, y+bounds.Min.Y)
			if _, _, _, alpha := pixel.RGBA(); alpha != 0xffff {
				return nil, fmt.Errorf("%s：取证原片必须不透明", name)
			}
			c := color.NRGBAModel.Convert(pixel).(color.NRGBA)
			out.SetNRGBA(x, y, c)
		}
	}
	return out, nil
}
