package workbench

import (
	"image"
	"image/color"
)

// stampFiducials 在给定中心加盖非对称、带明确朝向的高对比基准标记。
// 由一条粗直角（L 形）与对角实心方块组成：边缘锐利且各向异性，
// 归一化互相关能稳定锁定同一位置。整体控制在 ±6px 内，可连同查找框
// 一起放进原片的边缘定位带（该带在各焦层都不做失焦模糊）。
func stampFiducials(img *image.NRGBA, centers []image.Point) {
	dark := color.NRGBA{15, 17, 23, 255}
	bright := color.NRGBA{250, 248, 240, 255}
	const arm, thick = 5, 3
	for _, c := range centers {
		// L 形拐角，拐角位于左下方（带朝向，无旋转歧义）。
		for t := 0; t < arm; t++ {
			for k := 0; k < thick; k++ {
				img.SetNRGBA(c.X-arm/2+k, c.Y-arm/2+t, dark) // 竖臂
				img.SetNRGBA(c.X-arm/2+t, c.Y+arm/2-k, dark) // 横臂
			}
		}
		// 对角实心方块，打破对称并补充另一方向的强边缘。
		bx, by := c.X+arm/2, c.Y-arm/2
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				img.SetNRGBA(bx+dx, by+dy, bright)
			}
		}
	}
}
