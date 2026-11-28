package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"aqi-health-monitor/backend/internal/models"
)

const alertLogColumns = `id, user_id, station_id, location_id, aqi_value, channel, sent_at, status`

// AlertHistoryFilter chứa tiêu chí lọc & phân trang cho truy vấn lịch sử cảnh báo theo user.
type AlertHistoryFilter struct {
	Channel *string
	Status  *string
	Limit   int
	Offset  int
}

// AlertHistoryRow ánh xạ 1 dòng kết quả JOIN từ alerts_log + stations + user_locations.
type AlertHistoryRow struct {
	ID            string    `db:"id"`
	AQIValue      int       `db:"aqi_value"`
	Channel       string    `db:"channel"`
	Status        string    `db:"status"`
	SentAt        time.Time `db:"sent_at"`
	StationID     string    `db:"station_id"`
	StationName   string    `db:"station_name"`
	StationCity   *string   `db:"station_city"`
	LocationID    *string   `db:"location_id"`
	LocationLabel *string   `db:"location_label"`
	LocationCity  *string   `db:"location_city"`
}

// AlertLogRepo truy vấn & ghi bảng alerts_log (worker cooldown + API-CONTRACT.md mục 4.8).
type AlertLogRepo struct {
	db *sqlx.DB
}

func NewAlertLogRepo(db *sqlx.DB) *AlertLogRepo {
	return &AlertLogRepo{db: db}
}

// HasSentSince kiểm tra trong cooldown window (từ since tới hiện tại) đã có cảnh báo
// status='sent' cho cặp (user_id, station_id) hay chưa (dùng index idx_alerts_log_user_station_sent_at).
func (r *AlertLogRepo) HasSentSince(ctx context.Context, userID, stationID string, since time.Time) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists,
		`SELECT EXISTS (
			SELECT 1
			FROM alerts_log
			WHERE user_id = $1
			  AND station_id = $2
			  AND status = 'sent'
			  AND sent_at > $3
		)`,
		userID, stationID, since.UTC(),
	)
	return exists, err
}

// Insert ghi 1 bản ghi kết quả gửi cảnh báo vào alerts_log.
func (r *AlertLogRepo) Insert(ctx context.Context, entry models.AlertLog) (*models.AlertLog, error) {
	var out models.AlertLog
	var err error
	if entry.SentAt.IsZero() {
		err = r.db.GetContext(ctx, &out,
			`INSERT INTO alerts_log (user_id, station_id, location_id, aqi_value, channel, status)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 RETURNING `+alertLogColumns,
			entry.UserID, entry.StationID, entry.LocationID, entry.AQIValue, entry.Channel, entry.Status,
		)
	} else {
		err = r.db.GetContext(ctx, &out,
			`INSERT INTO alerts_log (user_id, station_id, location_id, aqi_value, channel, sent_at, status)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 RETURNING `+alertLogColumns,
			entry.UserID, entry.StationID, entry.LocationID, entry.AQIValue, entry.Channel, entry.SentAt.UTC(), entry.Status,
		)
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// CountByUserID đếm tổng số bản ghi alerts_log thuộc user khớp bộ lọc (phục vụ pagination.total).
func (r *AlertLogRepo) CountByUserID(ctx context.Context, userID string, filter AlertHistoryFilter) (int, error) {
	whereClause, args := buildAlertHistoryWhere(userID, filter)
	query := fmt.Sprintf(`SELECT COUNT(*) FROM alerts_log a WHERE %s`, whereClause)

	var total int
	if err := r.db.GetContext(ctx, &total, query, args...); err != nil {
		return 0, fmt.Errorf("count alerts_log by user: %w", err)
	}
	return total, nil
}

// ListByUserID trả về danh sách lịch sử cảnh báo của riêng user (sắp xếp sent_at DESC, id DESC).
// Dùng LEFT JOIN user_locations vì alerts_log.location_id có thể NULL (ON DELETE SET NULL).
func (r *AlertLogRepo) ListByUserID(ctx context.Context, userID string, filter AlertHistoryFilter) ([]AlertHistoryRow, error) {
	whereClause, args := buildAlertHistoryWhere(userID, filter)
	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	args = append(args, filter.Limit, filter.Offset)

	query := fmt.Sprintf(`
		SELECT
			a.id,
			a.aqi_value,
			a.channel::text AS channel,
			a.status::text AS status,
			a.sent_at,
			s.id AS station_id,
			s.name AS station_name,
			s.city AS station_city,
			ul.id AS location_id,
			ul.label AS location_label,
			ul.city AS location_city
		FROM alerts_log a
		JOIN stations s ON s.id = a.station_id
		LEFT JOIN user_locations ul ON ul.id = a.location_id
		WHERE %s
		ORDER BY a.sent_at DESC, a.id DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, limitPos, offsetPos)

	var rows []AlertHistoryRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("list alerts_log by user: %w", err)
	}
	return rows, nil
}

func buildAlertHistoryWhere(userID string, filter AlertHistoryFilter) (string, []any) {
	conds := []string{"a.user_id = $1"}
	args := []any{userID}

	if filter.Channel != nil && *filter.Channel != "" {
		args = append(args, *filter.Channel)
		conds = append(conds, fmt.Sprintf("a.channel = $%d::alert_channel_enum", len(args)))
	}
	if filter.Status != nil && *filter.Status != "" {
		args = append(args, *filter.Status)
		conds = append(conds, fmt.Sprintf("a.status = $%d::alert_status_enum", len(args)))
	}

	return strings.Join(conds, " AND "), args
}
