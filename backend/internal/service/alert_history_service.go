package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/models"
	"aqi-health-monitor/backend/internal/repository"
)

const (
	DefaultAlertsLimit = 20
	MaxAlertsLimit     = 100
)

var (
	ErrInvalidAlertsFilter = errors.New("invalid alerts history filter")
)

type alertHistoryUserSyncer interface {
	FindOrCreate(ctx context.Context, claims authpkg.Claims) (*models.User, error)
}

type alertHistoryRepository interface {
	CountByUserID(ctx context.Context, userID string, filter repository.AlertHistoryFilter) (int, error)
	ListByUserID(ctx context.Context, userID string, filter repository.AlertHistoryFilter) ([]repository.AlertHistoryRow, error)
}

// AlertHistoryQuery chứa tham số lọc đã parse cho GET /api/v1/alerts.
type AlertHistoryQuery struct {
	Limit   int
	Offset  int
	Channel *string
	Status  *string
}

type AlertHistoryStation struct {
	ID   string
	Name string
	City *string
}

type AlertHistoryLocation struct {
	ID    string
	Label string
	City  *string
}

type AlertHistoryItem struct {
	ID       string
	AQI      int
	Level    string
	Channel  string
	Status   string
	SentAt   time.Time
	Station  AlertHistoryStation
	Location *AlertHistoryLocation
}

type AlertHistoryPagination struct {
	Limit   int
	Offset  int
	Total   int
	HasMore bool
}

type AlertHistoryResult struct {
	Items      []AlertHistoryItem
	Pagination AlertHistoryPagination
}

// AlertHistoryService xử lý nghiệp vụ đọc lịch sử cảnh báo theo từng user (API-CONTRACT.md mục 4.8).
type AlertHistoryService struct {
	users alertHistoryUserSyncer
	logs  alertHistoryRepository
}

func NewAlertHistoryService(users alertHistoryUserSyncer, logs alertHistoryRepository) *AlertHistoryService {
	return &AlertHistoryService{
		users: users,
		logs:  logs,
	}
}

// ListByUser trả về lịch sử cảnh báo thuộc riêng user đã xác thực (chỉ đọc, không mutate alerts_log).
func (s *AlertHistoryService) ListByUser(ctx context.Context, claims authpkg.Claims, query AlertHistoryQuery) (*AlertHistoryResult, error) {
	if query.Limit == 0 {
		query.Limit = DefaultAlertsLimit
	}
	if query.Limit < 1 || query.Limit > MaxAlertsLimit || query.Offset < 0 {
		return nil, ErrInvalidAlertsFilter
	}
	if query.Channel != nil && *query.Channel != "" && *query.Channel != "web_push" && *query.Channel != "email" {
		return nil, ErrInvalidAlertsFilter
	}
	if query.Status != nil && *query.Status != "" && *query.Status != "sent" && *query.Status != "failed" {
		return nil, ErrInvalidAlertsFilter
	}

	user, err := s.users.FindOrCreate(ctx, claims)
	if err != nil {
		return nil, fmt.Errorf("sync user: %w", err)
	}

	repoFilter := repository.AlertHistoryFilter{
		Channel: query.Channel,
		Status:  query.Status,
		Limit:   query.Limit,
		Offset:  query.Offset,
	}

	total, err := s.logs.CountByUserID(ctx, user.ID, repoFilter)
	if err != nil {
		return nil, err
	}

	rows, err := s.logs.ListByUserID(ctx, user.ID, repoFilter)
	if err != nil {
		return nil, err
	}

	items := make([]AlertHistoryItem, 0, len(rows))
	for _, row := range rows {
		var loc *AlertHistoryLocation
		if row.LocationID != nil && row.LocationLabel != nil {
			loc = &AlertHistoryLocation{
				ID:    *row.LocationID,
				Label: *row.LocationLabel,
				City:  row.LocationCity,
			}
		}

		items = append(items, AlertHistoryItem{
			ID:      row.ID,
			AQI:     row.AQIValue,
			Level:   AQILevel(row.AQIValue),
			Channel: row.Channel,
			Status:  row.Status,
			SentAt:  row.SentAt,
			Station: AlertHistoryStation{
				ID:   row.StationID,
				Name: row.StationName,
				City: row.StationCity,
			},
			Location: loc,
		})
	}

	return &AlertHistoryResult{
		Items: items,
		Pagination: AlertHistoryPagination{
			Limit:   query.Limit,
			Offset:  query.Offset,
			Total:   total,
			HasMore: query.Offset+len(items) < total,
		},
	}, nil
}
