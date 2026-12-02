package workbench

import "fmt"

func validate(r request) error {
	if r.Channel != "" && r.Channel != "color" && r.Channel != "gray16" {
		return fmt.Errorf("通道必须为 color 或 gray16")
	}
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
	return nil
}
