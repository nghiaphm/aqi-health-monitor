package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/service"
)

type mockAQIService struct {
	result     *service.CurrentAQIResult
	err        error
	histResult *service.HistoryAQIResult
	histErr    error
	gotLocID   *string
	gotRange   string
}

func (m *mockAQIService) GetCurrent(ctx context.Context, claims authpkg.Claims, locationID *string) (*service.CurrentAQIResult, error) {
	m.gotLocID = locationID
	return m.result, m.err
}

func (m *mockAQIService) GetHistory(ctx context.Context, claims authpkg.Claims, locationID *string, rangeStr string) (*service.HistoryAQIResult, error) {
	m.gotLocID = locationID
	m.gotRange = rangeStr
	return m.histResult, m.histErr
}

func TestAQIHandler_GetCurrent_Unauthorized(t *testing.T) {
	h := NewAQIHandler(&mockAQIService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/current", nil)
	rec := httptest.NewRecorder()

	h.GetCurrent(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}

	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["error"]["code"] != "UNAUTHORIZED" {
		t.Errorf("expected error code UNAUTHORIZED, got %v", body["error"]["code"])
	}
}

func TestAQIHandler_GetCurrent_InvalidUUID(t *testing.T) {
	h := NewAQIHandler(&mockAQIService{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/current?location_id=not-a-valid-uuid", nil)
	claims := authpkg.Claims{Sub: "user-1", Email: "test@example.com"}
	ctx := authpkg.ContextWithClaims(req.Context(), claims)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetCurrent(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	errObj, ok := body["error"].(map[string]any)
	if !ok || errObj["code"] != "VALIDATION_ERROR" {
		t.Fatalf("expected code VALIDATION_ERROR, got %v", errObj["code"])
	}

	details, ok := errObj["details"].([]any)
	if !ok || len(details) != 1 {
		t.Fatalf("expected 1 detail item, got %v", errObj["details"])
	}
	detailMap := details[0].(map[string]any)
	if detailMap["field"] != "location_id" {
		t.Errorf("expected detail field 'location_id', got %v", detailMap["field"])
	}
}

func TestAQIHandler_GetCurrent_ErrorMappings(t *testing.T) {
	tests := []struct {
		name       string
		serviceErr error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "location not found",
			serviceErr: service.ErrLocationNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "LOCATION_NOT_FOUND",
		},
		{
			name:       "no station coverage",
			serviceErr: service.ErrNoStationCoverage,
			wantStatus: http.StatusNotFound,
			wantCode:   "NO_STATION_COVERAGE",
		},
		{
			name:       "no data",
			serviceErr: service.ErrNoData,
			wantStatus: http.StatusNotFound,
			wantCode:   "NO_DATA",
		},
		{
			name:       "data stale",
			serviceErr: service.ErrDataStale,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "DATA_STALE",
		},
		{
			name:       "internal error",
			serviceErr: errors.New("db connection failure"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockAQIService{err: tt.serviceErr}
			h := NewAQIHandler(mock)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/current", nil)
			claims := authpkg.Claims{Sub: "user-1", Email: "test@example.com"}
			req = req.WithContext(authpkg.ContextWithClaims(req.Context(), claims))

			rec := httptest.NewRecorder()
			h.GetCurrent(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, rec.Code)
			}

			var body map[string]map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}
			if body["error"]["code"] != tt.wantCode {
				t.Errorf("expected error code %q, got %q", tt.wantCode, body["error"]["code"])
			}
		})
	}
}

func TestAQIHandler_GetCurrent_Success(t *testing.T) {
	hanoi := "Hà Nội"
	dom := "pm25"
	pm25Val := 68.5
	pm10Val := 110.0
	measuredAt := time.Date(2026, 9, 7, 10, 0, 0, 0, time.UTC)

	mockResult := &service.CurrentAQIResult{
		Location: service.CurrentLocation{
			ID:        "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
			Label:     "current",
			Latitude:  21.028511,
			Longitude: 105.854444,
			City:      &hanoi,
		},
		Station: service.CurrentStation{
			ID:        "b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
			Name:      "Trạm Hoàn Kiếm",
			City:      &hanoi,
			DistanceM: 1420,
		},
		Reading: service.CurrentReading{
			AQI:               155,
			Level:             "unhealthy",
			MeasuredAt:        measuredAt,
			DominantPollutant: &dom,
			Pollutants: service.Pollutants{
				PM25: &pm25Val,
				PM10: &pm10Val,
				O3:   nil,
				NO2:  nil,
				SO2:  nil,
				CO:   nil,
			},
		},
		Advice: service.Advice{
			Summary: "Chất lượng không khí ở mức Xấu.",
			Actions: []string{"Đeo khẩu trang N95", "Đóng cửa sổ"},
		},
	}

	h := NewAQIHandler(&mockAQIService{result: mockResult})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/current", nil)
	claims := authpkg.Claims{Sub: "user-1", Email: "test@example.com"}
	req = req.WithContext(authpkg.ContextWithClaims(req.Context(), claims))

	rec := httptest.NewRecorder()
	h.GetCurrent(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp currentAQIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Location.ID != mockResult.Location.ID {
		t.Errorf("location.id = %q, want %q", resp.Location.ID, mockResult.Location.ID)
	}
	if resp.Station.DistanceM != 1420 {
		t.Errorf("station.distance_m = %d, want 1420", resp.Station.DistanceM)
	}
	if resp.Reading.AQI != 155 {
		t.Errorf("reading.aqi = %d, want 155", resp.Reading.AQI)
	}
	if resp.Reading.Level != "unhealthy" {
		t.Errorf("reading.level = %q, want unhealthy", resp.Reading.Level)
	}
	if resp.Reading.MeasuredAt != "2026-09-07T10:00:00Z" {
		t.Errorf("reading.measured_at = %q, want 2026-09-07T10:00:00Z", resp.Reading.MeasuredAt)
	}
	if resp.Reading.Pollutants.PM25 == nil || *resp.Reading.Pollutants.PM25 != 68.5 {
		t.Errorf("pollutants.pm25 mismatch")
	}
	if resp.Reading.Pollutants.O3 != nil {
		t.Errorf("pollutants.o3 should be nil, got %v", resp.Reading.Pollutants.O3)
	}
	if len(resp.Advice.Actions) != 2 {
		t.Errorf("advice.actions length = %d, want 2", len(resp.Advice.Actions))
	}
}

func TestAQIHandler_GetHistory_Unauthorized(t *testing.T) {
	h := NewAQIHandler(&mockAQIService{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/history", nil)
	rec := httptest.NewRecorder()

	h.GetHistory(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAQIHandler_GetHistory_ValidationErrors(t *testing.T) {
	cases := []struct {
		name       string
		target     string
		wantFields []string
	}{
		{
			name:       "invalid range",
			target:     "/api/v1/aqi/history?range=14d",
			wantFields: []string{"range"},
		},
		{
			name:       "invalid location_id uuid",
			target:     "/api/v1/aqi/history?location_id=not-uuid",
			wantFields: []string{"location_id"},
		},
		{
			name:       "both range and location_id invalid",
			target:     "/api/v1/aqi/history?range=90d&location_id=bad",
			wantFields: []string{"range", "location_id"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewAQIHandler(&mockAQIService{})
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req = req.WithContext(authpkg.ContextWithClaims(req.Context(), authpkg.Claims{Sub: "user-1", Email: "u@example.com"}))
			rec := httptest.NewRecorder()

			h.GetHistory(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}

			var body struct {
				Error struct {
					Code    string `json:"code"`
					Details []struct {
						Field string `json:"field"`
					} `json:"details"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error body: %v", err)
			}
			if body.Error.Code != "VALIDATION_ERROR" {
				t.Fatalf("expected VALIDATION_ERROR, got %q", body.Error.Code)
			}
			if len(body.Error.Details) != len(tc.wantFields) {
				t.Fatalf("expected %d details, got %+v", len(tc.wantFields), body.Error.Details)
			}
			for i, want := range tc.wantFields {
				if body.Error.Details[i].Field != want {
					t.Errorf("detail[%d].field = %q, want %q", i, body.Error.Details[i].Field, want)
				}
			}
		})
	}
}

func TestAQIHandler_GetHistory_ErrorMappings(t *testing.T) {
	tests := []struct {
		name       string
		serviceErr error
		wantStatus int
		wantCode   string
	}{
		{"location not found", service.ErrLocationNotFound, http.StatusNotFound, "LOCATION_NOT_FOUND"},
		{"no station coverage", service.ErrNoStationCoverage, http.StatusNotFound, "NO_STATION_COVERAGE"},
		{"internal error", errors.New("boom"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewAQIHandler(&mockAQIService{histErr: tt.serviceErr})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/history?range=30d", nil)
			req = req.WithContext(authpkg.ContextWithClaims(req.Context(), authpkg.Claims{Sub: "u1", Email: "u@example.com"}))
			rec := httptest.NewRecorder()

			h.GetHistory(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d", tt.wantStatus, rec.Code)
			}
			var body map[string]map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body["error"]["code"] != tt.wantCode {
				t.Errorf("expected code %q, got %v", tt.wantCode, body["error"]["code"])
			}
		})
	}
}

func TestAQIHandler_GetHistory_SuccessAndEmptyPoints(t *testing.T) {
	hanoi := "Hà Nội"
	locID := "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
	from := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	t.Run("default range 7d with points", func(t *testing.T) {
		mock := &mockAQIService{
			histResult: &service.HistoryAQIResult{
				Location:       service.CurrentLocation{ID: locID, Label: "current", Latitude: 21.02, Longitude: 105.85, City: &hanoi},
				Station:        service.CurrentStation{ID: "st-1", Name: "Trạm Hoàn Kiếm", City: &hanoi, DistanceM: 900},
				Range:          "7d",
				BucketInterval: "6 hours",
				From:           from,
				To:             to,
				Points: []service.HistoryPoint{
					{
						BucketStart: from.Add(6 * time.Hour),
						AvgAQI:      115,
						MinAQI:      99,
						MaxAQI:      132,
						Level:       "unhealthy_sensitive",
						SampleCount: 4,
					},
				},
			},
		}
		h := NewAQIHandler(mock)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/history?location_id="+locID, nil)
		req = req.WithContext(authpkg.ContextWithClaims(req.Context(), authpkg.Claims{Sub: "u1", Email: "u@example.com"}))
		rec := httptest.NewRecorder()

		h.GetHistory(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if mock.gotRange != "7d" {
			t.Errorf("expected default range '7d', got %q", mock.gotRange)
		}
		if mock.gotLocID == nil || *mock.gotLocID != locID {
			t.Errorf("expected location_id %q, got %v", locID, mock.gotLocID)
		}

		var resp historyAQIResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.BucketInterval != "6 hours" || len(resp.Points) != 1 || resp.Points[0].AvgAQI != 115 {
			t.Fatalf("unexpected history response: %+v", resp)
		}
		if resp.Points[0].BucketStart != "2026-11-08T18:00:00Z" {
			t.Errorf("unexpected bucket_start format: %q", resp.Points[0].BucketStart)
		}
	})

	t.Run("empty points serializes as [] not null", func(t *testing.T) {
		mock := &mockAQIService{
			histResult: &service.HistoryAQIResult{
				Location:       service.CurrentLocation{ID: locID, Label: "current", Latitude: 21.02, Longitude: 105.85},
				Station:        service.CurrentStation{ID: "st-1", Name: "Trạm A", DistanceM: 500},
				Range:          "30d",
				BucketInterval: "1 day",
				From:           from,
				To:             to,
				Points:         nil, // even if slice nil, handler forces []
			},
		}
		h := NewAQIHandler(mock)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/aqi/history?range=30d", nil)
		req = req.WithContext(authpkg.ContextWithClaims(req.Context(), authpkg.Claims{Sub: "u1", Email: "u@example.com"}))
		rec := httptest.NewRecorder()

		h.GetHistory(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var raw map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode raw: %v", err)
		}
		pts, ok := raw["points"].([]any)
		if !ok || len(pts) != 0 {
			t.Fatalf("expected empty JSON array [], got %T %v", raw["points"], raw["points"])
		}
	})
}
