package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/models"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/pkg/waqi"
)

var (
	ErrLocationNotFound    = errors.New("location not found")
	ErrNoStationCoverage   = errors.New("no station coverage within 20km")
	ErrNoData              = errors.New("no data for station")
	ErrDataStale           = errors.New("data stale")
	ErrInvalidHistoryRange = errors.New("invalid history range")
)

type CurrentLocation struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	City      *string `json:"city"`
}

type CurrentStation struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	City      *string `json:"city"`
	DistanceM int     `json:"distance_m"`
}

type Pollutants struct {
	PM25 *float64 `json:"pm25"`
	PM10 *float64 `json:"pm10"`
	O3   *float64 `json:"o3"`
	NO2  *float64 `json:"no2"`
	SO2  *float64 `json:"so2"`
	CO   *float64 `json:"co"`
}

type CurrentReading struct {
	AQI               int        `json:"aqi"`
	Level             string     `json:"level"`
	MeasuredAt        time.Time  `json:"measured_at"`
	DominantPollutant *string    `json:"dominant_pollutant"`
	Pollutants        Pollutants `json:"pollutants"`
}

type Advice struct {
	Summary string   `json:"summary"`
	Actions []string `json:"actions"`
}

type CurrentAQIResult struct {
	Location CurrentLocation `json:"location"`
	Station  CurrentStation  `json:"station"`
	Reading  CurrentReading  `json:"reading"`
	Advice   Advice          `json:"advice"`
}

// HistoryPoint đại diện 1 bucket AQI tổng hợp (theo time_bucket) trên biểu đồ lịch sử.
type HistoryPoint struct {
	BucketStart time.Time `json:"bucket_start"`
	AvgAQI      int       `json:"avg_aqi"`
	MinAQI      int       `json:"min_aqi"`
	MaxAQI      int       `json:"max_aqi"`
	Level       string    `json:"level"`
	SampleCount int       `json:"sample_count"`
}

// HistoryAQIResult chứa chuỗi lịch sử AQI theo khoảng 7d hoặc 30d cho 1 vị trí của user.
type HistoryAQIResult struct {
	Location       CurrentLocation `json:"location"`
	Station        CurrentStation  `json:"station"`
	Range          string          `json:"range"`
	BucketInterval string          `json:"bucket_interval"`
	From           time.Time       `json:"from"`
	To             time.Time       `json:"to"`
	Points         []HistoryPoint  `json:"points"`
}

const cacheTTL = 20 * time.Minute

// cityBounds: bounding box gần đúng để discovery trạm cho 2 thành phố trong scope MVP
// (dùng cho /map/bounds/). Điều chỉnh khi đối chiếu mật độ trạm thực tế lần đầu.
type cityBounds struct {
	city                   string
	lat1, lng1, lat2, lng2 float64
}

var syncBounds = []cityBounds{
	{"hanoi", 20.85, 105.70, 21.20, 106.00},
	{"ho-chi-minh-city", 10.65, 106.55, 10.95, 106.85},
}

// SyncStationsResult là log tổng kết 1 lần sync_stations.
type SyncStationsResult struct {
	Discovered int
	Upserted   int
	Errors     int
}

// FetchReadingsResult là log tổng kết 1 lần fetch_readings.
type FetchReadingsResult struct {
	Total         int
	Success       int
	Skipped       int
	Failed        int
	Inserted      int
	AlertEnqueued int
}

// AlertCheckEnqueuer đẩy job check_alerts(station_id) sau khi có reading mới.
type AlertCheckEnqueuer interface {
	EnqueueCheckAlerts(ctx context.Context, stationID string) error
}

type aqiWAQIClient interface {
	FetchStationsInBounds(ctx context.Context, lat1, lng1, lat2, lng2 float64) ([]waqi.BoundsStation, error)
	FetchStationFeed(ctx context.Context, waqiStationID string) (*waqi.Feed, error)
}

// cachedReading là payload lưu Redis key aqi:current:{station_id} (cache-aside).
type cachedReading struct {
	AQI               int       `json:"aqi"`
	PM25              *float64  `json:"pm25"`
	PM10              *float64  `json:"pm10"`
	O3                *float64  `json:"o3"`
	NO2               *float64  `json:"no2"`
	SO2               *float64  `json:"so2"`
	CO                *float64  `json:"co"`
	DominantPollutant *string   `json:"dominant_pollutant"`
	MeasuredAt        time.Time `json:"measured_at"`
}

type aqiUserSyncer interface {
	FindOrCreate(ctx context.Context, claims authpkg.Claims) (*models.User, error)
}

type aqiLocationReader interface {
	FindByIDAndUserID(ctx context.Context, id, userID string) (*models.UserLocation, error)
	FindByUserAndLabel(ctx context.Context, userID, label string) (*models.UserLocation, error)
}

type aqiStationRepository interface {
	UpsertByWAQIID(ctx context.Context, waqiStationID, name string, lat, lon float64, city *string) (*models.Station, error)
	ListActive(ctx context.Context) ([]models.Station, error)
	FindNearestWithin(ctx context.Context, lat, lon, maxMeters float64) (*repository.NearestStation, error)
}

type aqiReadingRepository interface {
	Insert(ctx context.Context, rd models.AQIReading) (bool, error)
	GetLatest(ctx context.Context, stationID string) (*models.AQIReading, error)
	GetHistoryBuckets(ctx context.Context, stationID, bucketInterval string, from, to time.Time) ([]repository.HistoryBucketRow, error)
}

// AQIService xử lý ingestion: đồng bộ trạm + fetch reading + ghi cache, và API tra cứu AQI hiện tại / lịch sử.
type AQIService struct {
	waqi          aqiWAQIClient
	stations      aqiStationRepository
	readings      aqiReadingRepository
	redis         *redis.Client
	users         aqiUserSyncer
	locations     aqiLocationReader
	alertEnqueuer AlertCheckEnqueuer
	nowFunc       func() time.Time
}

func NewAQIService(
	waqiClient *waqi.Client,
	stations *repository.StationRepo,
	readings *repository.AQIReadingRepo,
	rdb *redis.Client,
	users *UserSyncer,
	locations *repository.LocationRepo,
) *AQIService {
	svc := &AQIService{
		redis:   rdb,
		nowFunc: time.Now,
	}
	if waqiClient != nil {
		svc.waqi = waqiClient
	}
	if stations != nil {
		svc.stations = stations
	}
	if readings != nil {
		svc.readings = readings
	}
	if users != nil {
		svc.users = users
	}
	if locations != nil {
		svc.locations = locations
	}
	return svc
}

// SetAlertEnqueuer gắn enqueuer để FetchReadings kích hoạt check_alerts khi có reading mới.
func (s *AQIService) SetAlertEnqueuer(e AlertCheckEnqueuer) {
	s.alertEnqueuer = e
}

func (s *AQIService) SetNowFunc(f func() time.Time) {
	s.nowFunc = f
}

func (s *AQIService) now() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc().UTC()
	}
	return time.Now().UTC()
}

// SyncStations discovery trạm cho Hà Nội + TP.HCM rồi upsert theo waqi_station_id.
func (s *AQIService) SyncStations(ctx context.Context) (SyncStationsResult, error) {
	var result SyncStationsResult

	for _, b := range syncBounds {
		list, err := s.waqi.FetchStationsInBounds(ctx, b.lat1, b.lng1, b.lat2, b.lng2)
		if err != nil {
			result.Errors++
			slog.Warn("sync_stations: fetch bounds failed", "city", b.city, "error", err)
			continue
		}

		city := b.city
		for _, st := range list {
			result.Discovered++
			if st.UID == 0 || st.Name == "" {
				result.Errors++
				slog.Warn("sync_stations: skip invalid station entry", "city", b.city, "uid", st.UID)
				continue
			}
			waqiID := strconv.Itoa(st.UID)
			if _, err := s.stations.UpsertByWAQIID(ctx, waqiID, st.Name, st.Lat, st.Lon, &city); err != nil {
				result.Errors++
				slog.Warn("sync_stations: upsert failed", "waqi_station_id", waqiID, "error", err)
				continue
			}
			result.Upserted++
		}
	}

	slog.Info("sync_stations done",
		"discovered", result.Discovered,
		"upserted", result.Upserted,
		"errors", result.Errors,
	)
	return result, nil
}

// FetchReadings duyệt trạm active, lấy feed, lưu reading + cache.
// Record thiếu aqi hoặc lỗi 1 trạm → log WARNING và bỏ qua, KHÔNG fail cả job.
func (s *AQIService) FetchReadings(ctx context.Context) (FetchReadingsResult, error) {
	var result FetchReadingsResult

	stations, err := s.stations.ListActive(ctx)
	if err != nil {
		return result, err
	}
	result.Total = len(stations)

	for _, st := range stations {
		feed, err := s.waqi.FetchStationFeed(ctx, st.WAQIStationID)
		if err != nil {
			result.Failed++
			slog.Warn("fetch_readings: fetch feed failed", "waqi_station_id", st.WAQIStationID, "error", err)
			continue
		}
		if !feed.HasAQI {
			result.Skipped++
			slog.Warn("fetch_readings: missing aqi, skip record (BUSINESS-RULES.md mục 3)", "waqi_station_id", st.WAQIStationID)
			continue
		}

		reading := models.AQIReading{
			Time:              feed.MeasuredAt,
			StationID:         st.ID,
			AQI:               feed.AQI,
			PM25:              feed.PM25,
			PM10:              feed.PM10,
			O3:                feed.O3,
			NO2:               feed.NO2,
			SO2:               feed.SO2,
			CO:                feed.CO,
			DominantPollutant: feed.DominantPollutant,
		}

		inserted, err := s.readings.Insert(ctx, reading)
		if err != nil {
			result.Failed++
			slog.Warn("fetch_readings: insert failed", "waqi_station_id", st.WAQIStationID, "error", err)
			continue
		}

		if err := s.cacheReading(ctx, st.ID, reading); err != nil {
			slog.Warn("fetch_readings: cache failed", "station_id", st.ID, "error", err)
		}

		result.Success++
		if inserted {
			result.Inserted++
			if s.alertEnqueuer != nil {
				if err := s.alertEnqueuer.EnqueueCheckAlerts(ctx, st.ID); err != nil {
					slog.Warn("fetch_readings: enqueue check_alerts failed", "station_id", st.ID, "error", err)
				} else {
					result.AlertEnqueued++
				}
			}
		}
	}

	slog.Info("fetch_readings done",
		"total", result.Total,
		"success", result.Success,
		"skipped", result.Skipped,
		"failed", result.Failed,
		"inserted", result.Inserted,
		"alert_enqueued", result.AlertEnqueued,
	)
	return result, nil
}

func (s *AQIService) cacheReading(ctx context.Context, stationID string, rd models.AQIReading) error {
	if s.redis == nil {
		return nil
	}
	payload := cachedReading{
		AQI:               rd.AQI,
		PM25:              rd.PM25,
		PM10:              rd.PM10,
		O3:                rd.O3,
		NO2:               rd.NO2,
		SO2:               rd.SO2,
		CO:                rd.CO,
		DominantPollutant: rd.DominantPollutant,
		MeasuredAt:        rd.Time,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.redis.Set(ctx, cacheKey(stationID), b, cacheTTL).Err()
}

func cacheKey(stationID string) string {
	return "aqi:current:" + stationID
}

func (s *AQIService) resolveLocationAndNearestStation(
	ctx context.Context,
	claims authpkg.Claims,
	locationID *string,
) (*models.UserLocation, *repository.NearestStation, error) {
	user, err := s.users.FindOrCreate(ctx, claims)
	if err != nil {
		return nil, nil, err
	}

	var loc *models.UserLocation
	if locationID != nil {
		loc, err = s.locations.FindByIDAndUserID(ctx, *locationID, user.ID)
	} else {
		loc, err = s.locations.FindByUserAndLabel(ctx, user.ID, "current")
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrLocationNotFound
	} else if err != nil {
		return nil, nil, err
	}

	nearestStation, err := s.stations.FindNearestWithin(ctx, loc.Latitude, loc.Longitude, 20000)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNoStationCoverage
	} else if err != nil {
		return nil, nil, err
	}

	return loc, nearestStation, nil
}

func toLocationAndStationDTO(loc *models.UserLocation, st *repository.NearestStation) (CurrentLocation, CurrentStation) {
	var locCity *string
	if loc.City.Valid {
		c := loc.City.String
		locCity = &c
	}
	var stationCity *string
	if st.City.Valid {
		c := st.City.String
		stationCity = &c
	}
	return CurrentLocation{
			ID:        loc.ID,
			Label:     loc.Label,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
			City:      locCity,
		},
		CurrentStation{
			ID:        st.ID,
			Name:      st.Name,
			City:      stationCity,
			DistanceM: st.DistanceM,
		}
}

func parseHistoryRange(rangeStr string) (normalized, bucketInterval string, window time.Duration, err error) {
	switch rangeStr {
	case "", "7d":
		return "7d", "6 hours", 7 * 24 * time.Hour, nil
	case "30d":
		return "30d", "1 day", 30 * 24 * time.Hour, nil
	default:
		return "", "", 0, ErrInvalidHistoryRange
	}
}

// GetCurrent lấy AQI hiện tại cho 1 vị trí của user (hoặc vị trí mặc định 'current').
func (s *AQIService) GetCurrent(ctx context.Context, claims authpkg.Claims, locationID *string) (*CurrentAQIResult, error) {
	loc, nearestStation, err := s.resolveLocationAndNearestStation(ctx, claims, locationID)
	if err != nil {
		return nil, err
	}

	reading, err := s.getOrFetchReading(ctx, nearestStation.ID)
	if err != nil {
		return nil, err
	}

	// Rule DATA_STALE: reading cũ hơn 3 giờ so với hiện tại
	if s.now().Sub(reading.MeasuredAt) > 3*time.Hour {
		return nil, ErrDataStale
	}

	level := AQILevel(reading.AQI)
	advice := AQIAdvice(level)
	locDTO, stationDTO := toLocationAndStationDTO(loc, nearestStation)

	return &CurrentAQIResult{
		Location: locDTO,
		Station:  stationDTO,
		Reading: CurrentReading{
			AQI:               reading.AQI,
			Level:             level,
			MeasuredAt:        reading.MeasuredAt,
			DominantPollutant: reading.DominantPollutant,
			Pollutants: Pollutants{
				PM25: reading.PM25,
				PM10: reading.PM10,
				O3:   reading.O3,
				NO2:  reading.NO2,
				SO2:  reading.SO2,
				CO:   reading.CO,
			},
		},
		Advice: advice,
	}, nil
}

// GetHistory lấy chuỗi lịch sử AQI gộp theo time_bucket ('6 hours' cho 7d, '1 day' cho 30d).
// Khi trạm hợp lệ chưa có dữ liệu trong khoảng, trả points = [] (empty slice, không trả 404).
func (s *AQIService) GetHistory(ctx context.Context, claims authpkg.Claims, locationID *string, rangeStr string) (*HistoryAQIResult, error) {
	normalizedRange, bucketInterval, window, err := parseHistoryRange(rangeStr)
	if err != nil {
		return nil, err
	}

	loc, nearestStation, err := s.resolveLocationAndNearestStation(ctx, claims, locationID)
	if err != nil {
		return nil, err
	}

	to := s.now()
	from := to.Add(-window)
	rows, err := s.readings.GetHistoryBuckets(ctx, nearestStation.ID, bucketInterval, from, to)
	if err != nil {
		return nil, err
	}

	points := make([]HistoryPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, HistoryPoint{
			BucketStart: row.BucketStart.UTC(),
			AvgAQI:      row.AvgAQI,
			MinAQI:      row.MinAQI,
			MaxAQI:      row.MaxAQI,
			Level:       AQILevel(row.AvgAQI),
			SampleCount: row.SampleCount,
		})
	}

	locDTO, stationDTO := toLocationAndStationDTO(loc, nearestStation)
	return &HistoryAQIResult{
		Location:       locDTO,
		Station:        stationDTO,
		Range:          normalizedRange,
		BucketInterval: bucketInterval,
		From:           from,
		To:             to,
		Points:         points,
	}, nil
}

func (s *AQIService) getOrFetchReading(ctx context.Context, stationID string) (*cachedReading, error) {
	// 1. Check Redis cache-aside
	if s.redis != nil {
		val, err := s.redis.Get(ctx, cacheKey(stationID)).Bytes()
		if err == nil {
			var cached cachedReading
			if err := json.Unmarshal(val, &cached); err == nil {
				return &cached, nil
			}
		}
	}

	// 2. Cache miss -> query DB
	dbReading, err := s.readings.GetLatest(ctx, stationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoData
	} else if err != nil {
		return nil, err
	}

	res := &cachedReading{
		AQI:               dbReading.AQI,
		PM25:              dbReading.PM25,
		PM10:              dbReading.PM10,
		O3:                dbReading.O3,
		NO2:               dbReading.NO2,
		SO2:               dbReading.SO2,
		CO:                dbReading.CO,
		DominantPollutant: dbReading.DominantPollutant,
		MeasuredAt:        dbReading.Time,
	}

	// Ghi cache lại vào Redis
	if s.redis != nil {
		_ = s.cacheReading(ctx, stationID, *dbReading)
	}

	return res, nil
}

// AQILevel phân loại mức AQI thành 6 cấp độ chuẩn (API Contract mục 2.8).
func AQILevel(aqi int) string {
	switch {
	case aqi <= 50:
		return "good"
	case aqi <= 100:
		return "moderate"
	case aqi <= 150:
		return "unhealthy_sensitive"
	case aqi <= 200:
		return "unhealthy"
	case aqi <= 300:
		return "very_unhealthy"
	default:
		return "hazardous"
	}
}

// AQIAdvice trả khuyến nghị tổng hợp (summary) và danh sách hành động (actions) tương ứng với từng cấp độ AQI.
func AQIAdvice(level string) Advice {
	switch level {
	case "good":
		return Advice{
			Summary: "Chất lượng không khí Tốt — an toàn cho mọi hoạt động ngoài trời.",
			Actions: []string{
				"Tận hưởng các hoạt động ngoài trời",
				"Mở cửa thông gió tự nhiên",
			},
		}
	case "moderate":
		return Advice{
			Summary: "Chất lượng không khí ở mức Trung bình — có thể ảnh hưởng nhẹ tới nhóm người cực kỳ nhạy cảm.",
			Actions: []string{
				"Nhóm cực kỳ nhạy cảm nên chú ý triệu chứng khó thở hoặc ho",
				"Người bình thường có thể duy trì hoạt động ngoài trời",
			},
		}
	case "unhealthy_sensitive":
		return Advice{
			Summary: "Chất lượng không khí ở mức Kém — nhóm nhạy cảm (trẻ em, người già, bệnh hô hấp) bắt đầu xuất hiện triệu chứng.",
			Actions: []string{
				"Nhóm nhạy cảm hạn chế vận động mạnh ngoài trời",
				"Đeo khẩu trang lọc bụi khi ra đường",
				"Theo dõi các triệu chứng hô hấp",
			},
		}
	case "unhealthy":
		return Advice{
			Summary: "Chất lượng không khí ở mức Xấu — bắt đầu ảnh hưởng tới toàn bộ người dân, nhóm nhạy cảm bị ảnh hưởng nghiêm trọng hơn.",
			Actions: []string{
				"Hạn chế ra ngoài khi không cần thiết",
				"Đeo khẩu trang N95 nếu phải ra đường",
				"Đóng cửa sổ và bật máy lọc không khí",
			},
		}
	case "very_unhealthy":
		return Advice{
			Summary: "Chất lượng không khí ở mức Rất xấu — cảnh báo khẩn cấp, mọi người đều bị ảnh hưởng xấu tới sức khỏe.",
			Actions: []string{
				"Tránh mọi hoạt động thể chất ngoài trời",
				"Luôn đeo khẩu trang N95 khi bắt buộc phải ra ngoài",
				"Đóng kín cửa và duy trì máy lọc không khí trong nhà",
			},
		}
	default: // hazardous
		return Advice{
			Summary: "Chất lượng không khí ở mức Nguy hiểm — cảnh báo y tế cao nhất, nguy cơ ảnh hưởng nghiêm trọng đến hệ hô hấp.",
			Actions: []string{
				"Ở trong nhà và đóng kín toàn bộ cửa sổ",
				"Bật máy lọc không khí ở công suất tối đa",
				"Tránh tuyệt đối các hoạt động ngoài trời",
			},
		}
	}
}
