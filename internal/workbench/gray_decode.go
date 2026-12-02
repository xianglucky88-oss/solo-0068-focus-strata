package workbench

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// grayScale maps a native 8-bit code onto the shared 16-bit ruler:
// code 100 on an 8-bit plate is the same tone as 25700 on a 16-bit plate.
const grayScale uint32 = 257

// grayFrame keeps every sample on the shared 16-bit code ruler. quantum is
// one native code step expressed on that ruler (257 for 8-bit sources, 1 for
// 16-bit sources), which lets the focus measure judge noise in native codes.
type grayFrame struct {
	name    string
	codes   []uint16
	quantum uint16
	width   int
	height  int
	shift   offset
}

// decodeGray reads an opaque PNG and returns its grayscale samples on the
// shared 16-bit ruler together with its native code quantum. Native gray
// PNGs are preferred; opaque color PNGs are reduced by the Rec. 709 luma
// weights. Any translucent sample is rejected with the color pipeline's
// message so existing handling stays compatible.
func decodeGray(data []byte) (codes []uint16, quantum uint16, w, h int, err error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, 0, err
	}
	w, h = config.Width, config.Height
	if w < 24 || w > 640 || h < 24 || h > 640 || w*h > 300000 {
		return nil, 0, 0, 0, fmt.Errorf("PNG 尺寸必须为 24–640，总面积不超过 30 万像素")
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, 0, err
	}
	bounds := source.Bounds()
	codes = make([]uint16, w*h)
	switch img := source.(type) {
	case *image.Gray16:
		quantum = 1
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				codes[y*w+x] = img.Gray16At(x+bounds.Min.X, y+bounds.Min.Y).Y
			}
		}
	case *image.Gray:
		quantum = uint16(grayScale)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				codes[y*w+x] = uint16(uint32(img.GrayAt(x+bounds.Min.X, y+bounds.Min.Y).Y) * grayScale)
			}
		}
	default:
		// Opaque color, palette or alpha-carrying images: validate alpha on
		// the full 16-bit range before touching the color channels.
		quantum = uint16(grayScale)
		if _, is16 := source.(*image.NRGBA64); is16 {
			quantum = 1
		}
		if _, is16 := source.(*image.RGBA64); is16 {
			quantum = 1
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				pixel := source.At(x+bounds.Min.X, y+bounds.Min.Y)
				r, g, b, alpha := pixel.RGBA()
				if alpha != 0xffff {
					return nil, 0, 0, 0, fmt.Errorf("焦层输入必须不透明")
				}
				// NRGBA/NRGBA64 expose non-premultiplied samples directly,
				// so the luma weights run on the recorded codes.
				switch p := pixel.(type) {
				case color.NRGBA:
					codes[y*w+x] = luma8(p.R, p.G, p.B)
				case color.NRGBA64:
					codes[y*w+x] = luma16(p.R, p.G, p.B)
				default:
					codes[y*w+x] = luma16(uint16(r), uint16(g), uint16(b))
				}
			}
		}
	}
	return codes, quantum, w, h, nil
}

func luma8(r, g, b uint8) uint16 {
	v := .2126*float64(r) + .7152*float64(g) + .0722*float64(b)
	return uint16(uint32(max(0, min(255, v))+.5) * grayScale)
}

func luma16(r, g, b uint16) uint16 {
	v := .2126*float64(r) + .7152*float64(g) + .0722*float64(b)
	return uint16(max(0, min(65535, v)) + .5)
}

func loadGray(planes []Plane) ([]grayFrame, error) {
	out := make([]grayFrame, 0, len(planes))
	for _, p := range planes {
		codes, quantum, w, h, err := decodeGray(p.PNG)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", p.Name, err)
		}
		if len(out) > 0 && (w != out[0].width || h != out[0].height) {
			return nil, fmt.Errorf("%s 的图像尺寸与参考帧不一致", p.Name)
		}
		out = append(out, grayFrame{name: p.Name, codes: codes, quantum: quantum, width: w, height: h})
	}
	return out, nil
}

func (f grayFrame) code(x, y int) uint16 {
	return f.codes[(y+f.shift.Y)*f.width+(x+f.shift.X)]
}

func grayOverlap(stack []grayFrame) image.Rectangle {
	joint := image.Rect(0, 0, stack[0].width, stack[0].height)
	for _, f := range stack[1:] {
		joint = joint.Intersect(image.Rect(0, 0, f.width, f.height).Sub(image.Pt(f.shift.X, f.shift.Y)))
	}
	return joint
}
