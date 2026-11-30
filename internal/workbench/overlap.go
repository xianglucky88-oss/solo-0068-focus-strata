package workbench

import "image"

func overlap(stack []frame) image.Rectangle {
	joint := stack[0].rgb.Rect
	for _, f := range stack[1:] {
		joint = joint.Intersect(f.rgb.Rect.Sub(image.Pt(f.shift.X, f.shift.Y)))
	}
	return joint
}
