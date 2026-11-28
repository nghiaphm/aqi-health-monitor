package service

import (
	"context"
	"errors"
	"testing"
	"time"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/models"
	"aqi-health-monitor/backend/internal/repository"
)

type mockAlertHistoryUserSyncer struct {
	user *models.User
	err  error
}

func (m *mockAlertHistoryUserSyncer) FindOrCreate(ctx context.Context, claims authpkg.Claims) (*models.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.user, nil
}

type mockAlertHistoryRepo struct {
	total     int
	rows      []repository.AlertHistoryRow
	countErr  error
	listErr   error
	gotUserID string
	gotFilter repository.AlertHistoryFilter
}

func (m *mockAlertHistoryRepo) CountByUserID(ctx context.Context, userID string, filter repository.AlertHistoryFilter) (int, error) {
	m.gotUserID = userID
	m.gotFilter = filter
	return m.total, m.countErr
}

func (m *mockAlertHistoryRepo) ListByUserID(ctx context.Context, userID string, filter repository.AlertHistoryFilter) ([]repository.AlertHistoryRow, error) {
	m.gotUserID = userID
	m.gotFilter = filter
	return m.rows, m.listErr
}

func TestAlertHistoryService_ListByUser(t *testing.T) {
	baseUser := &models.User{ID: "user-1", KeycloakID: "kc-1", Email: "u1@example.com"}
	claims := authpkg.Claims{Sub: "kc-1", Email: "u1@example.com"}
	hanoi := "Hà Nội"
	locID := "loc-1"
	locLabel := "current"
	t1 := time.Date(2026, 11, 28, 7, 5, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)

	t.Run("maps items, nullable location, AQI level, and pagination has_more", func(t *testing.T) {
		repo := &mockAlertHistoryRepo{
			total: 3,
			rows: []repository.AlertHistoryRow{
				{
					ID:            "alert-1",
					AQIValue:      168,
					Channel:       "web_push",
					Status:        "sent",
					SentAt:        t1,
					StationID:     "st-1",
					StationName:   "Trạm Hoàn Kiếm",
					StationCity:   &hanoi,
					LocationID:    &locID,
					LocationLabel: &locLabel,
					LocationCity:  &hanoi,
				},
				{
					ID:          "alert-2",
					AQIValue:    112,
					Channel:     "email",
					Status:      "failed",
					SentAt:      t2,
					StationID:   "st-1",
					StationName: "Trạm Hoàn Kiếm",
					StationCity: &hanoi,
					LocationID:  nil,
				},
			},
		}

		svc := NewAlertHistoryService(&mockAlertHistoryUserSyncer{user: baseUser}, repo)
		res, err := svc.ListByUser(context.Background(), claims, AlertHistoryQuery{Limit: 2, Offset: 0})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotUserID != "user-1" || repo.gotFilter.Limit != 2 || repo.gotFilter.Offset != 0 {
			t.Fatalf("unexpected repo args: user=%s filter=%+v", repo.gotUserID, repo.gotFilter)
		}
		if len(res.Items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(res.Items))
		}
		if res.Items[0].Level != "unhealthy" || res.Items[0].Location == nil || res.Items[0].Location.Label != "current" {
			t.Errorf("unexpected item 0: %+v", res.Items[0])
		}
		if res.Items[1].Level != "unhealthy_sensitive" || res.Items[1].Status != "failed" || res.Items[1].Location != nil {
			t.Errorf("unexpected item 1: %+v", res.Items[1])
		}
		if res.Pagination.Total != 3 || !res.Pagination.HasMore {
			t.Errorf("unexpected pagination: %+v", res.Pagination)
		}
	})

	t.Run("empty list returns non-nil slice and default limit 20", func(t *testing.T) {
		repo := &mockAlertHistoryRepo{total: 0, rows: nil}
		svc := NewAlertHistoryService(&mockAlertHistoryUserSyncer{user: baseUser}, repo)

		res, err := svc.ListByUser(context.Background(), claims, AlertHistoryQuery{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Items == nil || len(res.Items) != 0 {
			t.Fatalf("expected non-nil empty slice, got %#v", res.Items)
		}
		if res.Pagination.Limit != DefaultAlertsLimit || res.Pagination.Total != 0 || res.Pagination.HasMore {
			t.Errorf("unexpected empty pagination: %+v", res.Pagination)
		}
	})

	t.Run("rejects invalid filter values", func(t *testing.T) {
		svc := NewAlertHistoryService(&mockAlertHistoryUserSyncer{user: baseUser}, &mockAlertHistoryRepo{})
		badCh := "sms"
		badSt := "read"

		cases := []AlertHistoryQuery{
			{Limit: -1},
			{Limit: 101},
			{Limit: 10, Offset: -1},
			{Limit: 10, Channel: &badCh},
			{Limit: 10, Status: &badSt},
		}
		for _, tc := range cases {
			if _, err := svc.ListByUser(context.Background(), claims, tc); !errors.Is(err, ErrInvalidAlertsFilter) {
				t.Errorf("expected ErrInvalidAlertsFilter for %+v, got %v", tc, err)
			}
		}
	})
}
