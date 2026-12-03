package workbench

import "fmt"

func validate(r request) error {
	if len(r.Planes) < 2 || len(r.Planes) > 8 || r.Shift < 0 || r.Shift > 10 || r.Radius < 1 || r.Radius > 8 || (r.Mode != "hard" && r.Mode != "soft") || r.Sharpness < 1 || r.Sharpness > 8 {
		return fmt.Errorf("焦平面数量或融合参数超出范围")
	}
	names := map[string]bool{}
	ids := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("文件名不能为空或重复")
		}
		names[p.Name] = true
		if p.ID != "" {
			if ids[p.ID] {
				return fmt.Errorf("原片身份 ID 不能重复")
			}
			ids[p.ID] = true
		}
	}
	return nil
}
