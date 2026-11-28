package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/service"
)

type mockAlertHistoryService struct {
	res      *service.AlertHistoryResult
	err      error
	gotQuery service.AlertHistoryQuery
}

func (m *mockAlertHistoryService) ListByUser(ctx context.Context, claims authpkg.Claims, query service.AlertHistoryQuery) (*service.AlertHistoryResult, error) {
	m.gotQuery = query
	return m.res, m.err
}

func TestAlertHandler_List_Unauthorized(t *testing.T) {
	h := NewAlertHandler(&mockAlertHistoryService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	rec := httptest.NewRecorder()

	h.List(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAlertHandler_List_ValidationErrors(t *testing.T) {
	h := NewAlertHandler(&mockAlertHistoryService{})
	claims := authpkg.Claims{Sub: "kc-1", Email: "u1@example.com"}

	cases := []string{
		"/api/v1/alerts?limit=0",
		"/api/v1/alerts?limit=101",
		"/api/v1/alerts?limit=abc",
		"/api/v1/alerts?offset=-1",
		"/api/v1/alerts?channel=sms",
		"/api/v1/alerts?status=delivered",
	}

	for _, url := range cases {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req = req.WithContext(authpkg.ContextWithClaims(req.Context(), claims))
		rec := httptest.NewRecorder()

		h.List(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", url, rec.Code)
		}
		var body struct {
			Error struct {
				Code    string       `json:"code"`
				Details []fieldError `json:"details"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode error: %v", url, err)
		}
		if body.Error.Code != "VALIDATION_ERROR" || len(body.Error.Details) == 0 {
			t.Errorf("%s: expected VALIDATION_ERROR with details, got %+v", url, body)
		}
	}
}

func TestAlertHandler_List_SuccessAndEmptyArray(t *testing.T) {
	hanoi := "Hà Nội"
	mockSvc := &mockAlertHistoryService{
		res: &service.AlertHistoryResult{
			Items: []service.AlertHistoryItem{
				{
					ID:      "a-1",
					AQI:     168,
					Level:   "unhealthy",
					Channel: "web_push",
					Status:  "sent",
					SentAt:  time.Date(2026, 11, 28, 7, 5, 0, 0, time.UTC),
					Station: service.AlertHistoryStation{ID: "st-1", Name: "Trạm Hoàn Kiếm", City: &hanoi},
					Location: &service.AlertHistoryLocation{
						ID: "loc-1", Label: "current", City: &hanoi,
					},
				},
			},
			Pagination: service.AlertHistoryPagination{Limit: 10, Offset: 5, Total: 12, HasMore: true},
		},
	}

	h := NewAlertHandler(mockSvc)
	claims := authpkg.Claims{Sub: "kc-1", Email: "u1@example.com"}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts?limit=10&offset=5&channel=web_push&status=sent", nil)
	req = req.WithContext(authpkg.ContextWithClaims(req.Context(), claims))
	rec := httptest.NewRecorder()

	h.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if mockSvc.gotQuery.Limit != 10 || mockSvc.gotQuery.Offset != 5 || mockSvc.gotQuery.Channel == nil || *mockSvc.gotQuery.Channel != "web_push" || mockSvc.gotQuery.Status == nil || *mockSvc.gotQuery.Status != "sent" {
		t.Fatalf("unexpected parsed query: %+v", mockSvc.gotQuery)
	}

	var payload alertListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].SentAt != "2026-11-28T07:05:00Z" || !payload.Pagination.HasMore {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	// Empty state must serialize as JSON array [] (not null)
	emptySvc := &mockAlertHistoryService{
		res: &service.AlertHistoryResult{
			Items:      nil,
			Pagination: service.AlertHistoryPagination{Limit: 20, Offset: 0, Total: 0, HasMore: false},
		},
	}
	hEmpty := NewAlertHandler(emptySvc)
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	reqEmpty = reqEmpty.WithContext(authpkg.ContextWithClaims(reqEmpty.Context(), claims))
	recEmpty := httptest.NewRecorder()

	hEmpty.List(recEmpty, reqEmpty)

	var raw map[string]any
	if err := json.Unmarshal(recEmpty.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode empty: %v", err)
	}
	items, ok := raw["items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("expected JSON items: [], got %#v", raw["items"])
	}
}
