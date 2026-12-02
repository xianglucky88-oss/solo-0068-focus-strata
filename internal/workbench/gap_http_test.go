package workbench

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInspectHTTPWorkflow(t *testing.T) {
	handler := Handler()
	demoResp := httptest.NewRecorder()
	handler.ServeHTTP(demoResp, httptest.NewRequest(http.MethodGet, "/api/inspect-demo", nil))
	if demoResp.Code != http.StatusOK {
		t.Fatalf("inspect-demo: HTTP %d", demoResp.Code)
	}
	var req gapRequest
	if err := json.NewDecoder(demoResp.Body).Decode(&req); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/inspect", bytes.NewReader(body)))
	if resp.Code != http.StatusOK {
		t.Fatalf("inspect: HTTP %d %s", resp.Code, resp.Body)
	}
	var report inspectReport
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" || len(report.NewGaps) != 1 || len(report.RecoveredGaps) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	// 下载结果必须带可点回的原片与片内位置。
	if report.Baseline.Markers[0].Frame == "" || report.Baseline.Cells[1].Evidence == nil {
		t.Fatal("report lacks traceable frame evidence")
	}
	// 未知字段必须拒绝，避免输入静默丢失。
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/inspect",
		bytes.NewBufferString(`{"line_id":"x","unexpected":true}`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid input: HTTP %d", bad.Code)
	}
	// 校验失败返回 422。
	req.MinGap = -1
	bad2, _ := json.Marshal(req)
	badResp := httptest.NewRecorder()
	handler.ServeHTTP(badResp, httptest.NewRequest(http.MethodPost, "/api/inspect", bytes.NewReader(bad2)))
	if badResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("validation: HTTP %d", badResp.Code)
	}
}
