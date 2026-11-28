package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/service"
)

type alertHistoryService interface {
	ListByUser(ctx context.Context, claims authpkg.Claims, query service.AlertHistoryQuery) (*service.AlertHistoryResult, error)
}

// AlertHandler xử lý endpoint GET /api/v1/alerts (API-CONTRACT.md mục 4.8).
type AlertHandler struct {
	svc alertHistoryService
}

func NewAlertHandler(svc alertHistoryService) *AlertHandler {
	return &AlertHandler{svc: svc}
}

type alertStationDTO struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	City *string `json:"city"`
}

type alertLocationDTO struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	City  *string `json:"city"`
}

type alertItemDTO struct {
	ID       string            `json:"id"`
	AQI      int               `json:"aqi"`
	Level    string            `json:"level"`
	Channel  string            `json:"channel"`
	Status   string            `json:"status"`
	SentAt   string            `json:"sent_at"`
	Station  alertStationDTO   `json:"station"`
	Location *alertLocationDTO `json:"location"`
}

type alertPaginationDTO struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	Total   int  `json:"total"`
	HasMore bool `json:"has_more"`
}

type alertListResponse struct {
	Items      []alertItemDTO     `json:"items"`
	Pagination alertPaginationDTO `json:"pagination"`
}

func (h *AlertHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := authpkg.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Token không hợp lệ hoặc đã hết hạn.")
		return
	}

	query, details := parseAlertHistoryQuery(r)
	if len(details) > 0 {
		writeErrorWithDetails(w, http.StatusBadRequest, "VALIDATION_ERROR", "Tham số truy vấn không hợp lệ.", details)
		return
	}

	res, err := h.svc.ListByUser(r.Context(), claims, query)
	if err != nil {
		if errors.Is(err, service.ErrInvalidAlertsFilter) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Tham số truy vấn không hợp lệ.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Lỗi hệ thống khi lấy lịch sử cảnh báo.")
		return
	}

	writeJSON(w, http.StatusOK, toAlertListResponse(res))
}

func parseAlertHistoryQuery(r *http.Request) (service.AlertHistoryQuery, []fieldError) {
	q := r.URL.Query()
	res := service.AlertHistoryQuery{
		Limit:  service.DefaultAlertsLimit,
		Offset: 0,
	}
	var details []fieldError

	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v < 1 || v > service.MaxAlertsLimit {
			details = append(details, fieldError{Field: "limit", Reason: "must_be_between_1_and_100"})
		} else {
			res.Limit = v
		}
	}

	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		v, err := strconv.Atoi(rawOffset)
		if err != nil || v < 0 {
			details = append(details, fieldError{Field: "offset", Reason: "must_be_non_negative_integer"})
		} else {
			res.Offset = v
		}
	}

	if rawChannel := strings.TrimSpace(q.Get("channel")); rawChannel != "" {
		if rawChannel != "web_push" && rawChannel != "email" {
			details = append(details, fieldError{Field: "channel", Reason: "must_be_web_push_or_email"})
		} else {
			ch := rawChannel
			res.Channel = &ch
		}
	}

	if rawStatus := strings.TrimSpace(q.Get("status")); rawStatus != "" {
		if rawStatus != "sent" && rawStatus != "failed" {
			details = append(details, fieldError{Field: "status", Reason: "must_be_sent_or_failed"})
		} else {
			st := rawStatus
			res.Status = &st
		}
	}

	return res, details
}

func toAlertListResponse(res *service.AlertHistoryResult) alertListResponse {
	items := make([]alertItemDTO, 0, len(res.Items))
	for _, it := range res.Items {
		var loc *alertLocationDTO
		if it.Location != nil {
			loc = &alertLocationDTO{
				ID:    it.Location.ID,
				Label: it.Location.Label,
				City:  it.Location.City,
			}
		}

		items = append(items, alertItemDTO{
			ID:      it.ID,
			AQI:     it.AQI,
			Level:   it.Level,
			Channel: it.Channel,
			Status:  it.Status,
			SentAt:  formatUTC(it.SentAt),
			Station: alertStationDTO{
				ID:   it.Station.ID,
				Name: it.Station.Name,
				City: it.Station.City,
			},
			Location: loc,
		})
	}

	return alertListResponse{
		Items: items,
		Pagination: alertPaginationDTO{
			Limit:   res.Pagination.Limit,
			Offset:  res.Pagination.Offset,
			Total:   res.Pagination.Total,
			HasMore: res.Pagination.HasMore,
		},
	}
}
