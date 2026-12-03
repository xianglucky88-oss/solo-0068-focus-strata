package workbench

import "fmt"

func validate(r request) error {
	if err := checkBase(baseParams{r.Shift, r.Radius, r.Mode, r.Sharpness}, len(r.Planes)); err != nil {
		return err
	}
	names := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("文件名不能为空或重复")
		}
		names[p.Name] = true
	}
	if r.Fineline != nil {
		if err := checkFinelineInput(r.Fineline); err != nil {
			return err
		}
	}
	return nil
}
