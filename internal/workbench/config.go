package workbench

import "fmt"

func validate(r request) error {
	if len(r.Planes) < 2 || len(r.Planes) > 8 || r.Shift < 0 || r.Shift > 10 || r.Radius < 1 || r.Radius > 8 || (r.Mode != "hard" && r.Mode != "soft") || r.Sharpness < 1 || r.Sharpness > 8 {
		return fmt.Errorf("焦平面数量或融合参数超出范围")
	}
	names := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("文件名不能为空或重复")
		}
		names[p.Name] = true
	}
	for _, m := range r.Markers {
		if m.Name == "" || m.Plane == "" {
			return fmt.Errorf("标记名称与所属原片不能为空")
		}
		if !names[m.Plane] {
			return fmt.Errorf("标记 %q 引用了不存在的原片 %q", m.Name, m.Plane)
		}
		if m.Width < 6 || m.Height < 6 || m.X < 0 || m.Y < 0 {
			return fmt.Errorf("标记 %q 的框尺寸或坐标无效（至少 6 × 6，坐标非负）", m.Name)
		}
	}
	return nil
}
