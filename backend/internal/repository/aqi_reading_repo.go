package repository

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"aqi-health-monitor/backend/internal/models"
)

type AQIReadingRepo struct {
	db *sqlx.DB
}

func NewAQIReadingRepo(db *sqlx.DB) *AQIReadingRepo {
	return &AQIReadingRepo{db: db}
}

// Insert lưu 1 reading + cập nhật stations.last_synced_at trong CÙNG 1 transaction
// (chọn phương án gộp transaction: cùng commit hoặc cùng rollback).
// Dùng ON CONFLICT (station_id, time) DO NOTHING — chạy trùng không ghi đè lịch sử.
// Trả về inserted=false khi reading đã tồn tại (vẫn coi là fetch thành công nên
// last_synced_at vẫn được cập nhật).
func (r *AQIReadingRepo) Insert(ctx context.Context, rd models.AQIReading) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO aqi_readings
		     (time, station_id, aqi, pm25, pm10, o3, no2, so2, co, dominant_pollutant)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 ON CONFLICT (station_id, time) DO NOTHING`,
		rd.Time, rd.StationID, rd.AQI, rd.PM25, rd.PM10, rd.O3, rd.NO2, rd.SO2, rd.CO, rd.DominantPollutant,
	)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE stations SET last_synced_at = now() WHERE id = $1`, rd.StationID,
	); err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows > 0, nil
}

// GetLatest lấy bản ghi reading mới nhất của 1 trạm. Không có reading trả về sql.ErrNoRows.
func (r *AQIReadingRepo) GetLatest(ctx context.Context, stationID string) (*models.AQIReading, error) {
	var rd models.AQIReading
	query := `
		SELECT time, station_id, aqi, pm25, pm10, o3, no2, so2, co, dominant_pollutant
		FROM aqi_readings
		WHERE station_id = $1
		ORDER BY time DESC
		LIMIT 1`
	err := r.db.GetContext(ctx, &rd, query, stationID)
	if err != nil {
		return nil, err
	}
	return &rd, nil
}

// HistoryBucketRow là 1 điểm gộp theo khoảng thời gian từ TimescaleDB time_bucket.
type HistoryBucketRow struct {
	BucketStart time.Time `db:"bucket_start"`
	AvgAQI      int       `db:"avg_aqi"`
	MinAQI      int       `db:"min_aqi"`
	MaxAQI      int       `db:"max_aqi"`
	SampleCount int       `db:"sample_count"`
}

// GetHistoryBuckets tổng hợp aqi_readings theo time_bucket trong khoảng [from, to].
// Chỉ trả về các bucket có ít nhất 1 reading, sắp xếp tăng dần theo thời gian.
func (r *AQIReadingRepo) GetHistoryBuckets(
	ctx context.Context,
	stationID, bucketInterval string,
	from, to time.Time,
) ([]HistoryBucketRow, error) {
	var rows []HistoryBucketRow
	query := `
		SELECT
			time_bucket($2::interval, time) AS bucket_start,
			ROUND(AVG(aqi))::int AS avg_aqi,
			MIN(aqi)::int AS min_aqi,
			MAX(aqi)::int AS max_aqi,
			COUNT(*)::int AS sample_count
		FROM aqi_readings
		WHERE station_id = $1
		  AND time >= $3
		  AND time <= $4
		GROUP BY 1
		ORDER BY 1 ASC`
	if err := r.db.SelectContext(ctx, &rows, query, stationID, bucketInterval, from.UTC(), to.UTC()); err != nil {
		return nil, err
	}
	return rows, nil
}
