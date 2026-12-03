package workbench

import (
	"fmt"
	"image"
)

// normalizeToSpecimen 把每片按标记变换重建到统一的标本坐标画布，
// 使反转、裁切后的帧回到同一实体视野，便于复用等尺寸融合流程。
func normalizeToSpecimen(stack []frame, forms []xform, bounds image.Rectangle) []frame {
	w, h := bounds.Dx(), bounds.Dy()
	out := make([]frame, len(stack))
	for i, f := range stack {
		canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
		t := forms[i]
		for sy := bounds.Min.Y; sy < bounds.Max.Y; sy++ {
			for sx := bounds.Min.X; sx < bounds.Max.X; sx++ {
				p := t.apply(image.Pt(sx, sy))
				if image.Pt(p.X, p.Y).In(f.rgb.Rect) {
					canvas.SetNRGBA(sx-bounds.Min.X, sy-bounds.Min.Y, f.rgb.NRGBAAt(p.X, p.Y))
				}
			}
		}
		nf := frame{
			name: f.name, id: f.id, z: f.z, hasZ: f.hasZ,
			rgb: canvas, light: luminance(canvas),
			flipX: f.flipX, crop: f.crop, shift: offset{},
			markPts: f.markPts,
		}
		out[i] = nf
	}
	return out
}

func requireSameSize(stack []frame) error {
	for i := 1; i < len(stack); i++ {
		if stack[i].rgb.Bounds() != stack[0].rgb.Bounds() {
			return fmt.Errorf("%s 的图像尺寸与参考帧不一致，融合模式要求同尺寸", stack[i].name)
		}
	}
	return nil
}
