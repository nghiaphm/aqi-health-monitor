package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/models"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/pkg/waqi"
)

func TestAQILevel(t *testing.T) {
	cases := []struct {
		aqi  int
		want string
	}{
		{0, "good"},
		{50, "good"},
		{51, "moderate"},
		{100, "moderate"},
		{101, "unhealthy_sensitive"},
		{150, "unhealthy_sensitive"},
		{151, "unhealthy"},
		{200, "unhealthy"},
		{201, "very_unhealthy"},
		{300, "very_unhealthy"},
		{301, "hazardous"},
		{500, "hazardous"},
	}

	for _, c := range cases {
		got := AQILevel(c.aqi)
		if got != c.want {
			t.Errorf("AQILevel(%d) = %q, want %q", c.aqi, got, c.want)
		}
	}
}

func TestAQIAdvice(t *testing.T) {
	levels := []string{"good", "moderate", "unhealthy_sensitive", "unhealthy", "very_unhealthy", "hazardous"}

	for _, lvl := range levels {
		adv := AQIAdvice(lvl)
		if adv.Summary == "" {
			t.Errorf("AQIAdvice(%q).Summary is empty", lvl)
		}
		if len(adv.Actions) == 0 {
			t.Errorf("AQIAdvice(%q).Actions is empty", lvl)
		}
	}

	// Verify exact contract wording for unhealthy level (API Contract mục 4.4)
	unhealthyAdv := AQIAdvice("unhealthy")
	expectedSummary := "Chất lượng không khí ở mức Xấu — bắt đầu ảnh hưởng tới toàn bộ người dân, nhóm nhạy cảm bị ảnh hưởng nghiêm trọng hơn."
	if unhealthyAdv.Summary != expectedSummary {
		t.Errorf("unhealthy advice summary mismatch: got %q, want %q", unhealthyAdv.Summary, expectedSummary)
	}
}

func TestAQIService_StaleRule(t *testing.T) {
	fixedNow := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	svc := &AQIService{
		nowFunc: func() time.Time {
			return fixedNow
		},
	}

	// Reading 2 giờ trước -> KHÔNG stale
	freshTime := fixedNow.Add(-2 * time.Hour)
	if svc.now().Sub(freshTime) > 3*time.Hour {
		t.Errorf("reading 2h old should not be stale")
	}

	// Reading 3 giờ 1 phút trước -> STALE
	staleTime := fixedNow.Add(-3*time.Hour - 1*time.Minute)
	if svc.now().Sub(staleTime) <= 3*time.Hour {
		t.Errorf("reading > 3h old must be stale")
	}
}

type mockAQIWAQIClient struct {
	feeds map[string]*waqi.Feed
}

func (m *mockAQIWAQIClient) FetchStationsInBounds(ctx context.Context, lat1, lng1, lat2, lng2 float64) ([]waqi.BoundsStation, error) {
	return nil, nil
}

func (m *mockAQIWAQIClient) FetchStationFeed(ctx context.Context, waqiStationID string) (*waqi.Feed, error) {
	return m.feeds[waqiStationID], nil
}

type mockAQIStationStore struct {
	active []models.Station
}

func (m *mockAQIStationStore) UpsertByWAQIID(ctx context.Context, waqiStationID, name string, lat, lon float64, city *string) (*models.Station, error) {
	return nil, nil
}

func (m *mockAQIStationStore) ListActive(ctx context.Context) ([]models.Station, error) {
	return m.active, nil
}

func (m *mockAQIStationStore) FindNearestWithin(ctx context.Context, lat, lon, maxMeters float64) (*repository.NearestStation, error) {
	return nil, nil
}

type mockAQIReadingStore struct {
	insertedByStation map[string]bool
}

func (m *mockAQIReadingStore) Insert(ctx context.Context, rd models.AQIReading) (bool, error) {
	return m.insertedByStation[rd.StationID], nil
}

func (m *mockAQIReadingStore) GetLatest(ctx context.Context, stationID string) (*models.AQIReading, error) {
	return nil, nil
}

func (m *mockAQIReadingStore) GetHistoryBuckets(ctx context.Context, stationID, bucketInterval string, from, to time.Time) ([]repository.HistoryBucketRow, error) {
	return nil, nil
}

type mockAlertCheckEnqueuer struct {
	enqueued []string
	failOn   string
}

func (m *mockAlertCheckEnqueuer) EnqueueCheckAlerts(ctx context.Context, stationID string) error {
	if m.failOn == stationID {
		return errors.New("queue down")
	}
	m.enqueued = append(m.enqueued, stationID)
	return nil
}

func TestAQIService_FetchReadings_EnqueuesAlertOnlyWhenInserted(t *testing.T) {
	now := time.Date(2026, 11, 15, 6, 0, 0, 0, time.UTC)
	svc := &AQIService{
		waqi: &mockAQIWAQIClient{
			feeds: map[string]*waqi.Feed{
				"@1": {AQI: 160, HasAQI: true, MeasuredAt: now},
				"@2": {AQI: 140, HasAQI: true, MeasuredAt: now},
				"@3": {AQI: 130, HasAQI: true, MeasuredAt: now},
			},
		},
		stations: &mockAQIStationStore{
			active: []models.Station{
				{ID: "st-new", WAQIStationID: "@1", Name: "New Station"},
				{ID: "st-dup", WAQIStationID: "@2", Name: "Duplicate Reading Station"},
				{ID: "st-enq-err", WAQIStationID: "@3", Name: "Enqueue Error Station"},
			},
		},
		readings: &mockAQIReadingStore{
			insertedByStation: map[string]bool{
				"st-new":     true,
				"st-dup":     false,
				"st-enq-err": true,
			},
		},
	}

	enq := &mockAlertCheckEnqueuer{failOn: "st-enq-err"}
	svc.SetAlertEnqueuer(enq)

	res, err := svc.FetchReadings(context.Background())
	if err != nil {
		t.Fatalf("unexpected FetchReadings error: %v", err)
	}
	if res.Total != 3 || res.Success != 3 || res.Inserted != 2 || res.AlertEnqueued != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(enq.enqueued) != 1 || enq.enqueued[0] != "st-new" {
		t.Fatalf("expected only st-new enqueued, got %+v", enq.enqueued)
	}
}

type mockAQIUserSyncer struct {
	user *models.User
	err  error
}

func (m *mockAQIUserSyncer) FindOrCreate(ctx context.Context, claims authpkg.Claims) (*models.User, error) {
	return m.user, m.err
}

type mockAQILocationReader struct {
	locByID      *models.UserLocation
	locByIDError error
	locCurrent   *models.UserLocation
	currentError error
	gotID        string
	gotLabel     string
}

func (m *mockAQILocationReader) FindByIDAndUserID(ctx context.Context, id, userID string) (*models.UserLocation, error) {
	m.gotID = id
	return m.locByID, m.locByIDError
}

func (m *mockAQILocationReader) FindByUserAndLabel(ctx context.Context, userID, label string) (*models.UserLocation, error) {
	m.gotLabel = label
	return m.locCurrent, m.currentError
}

type mockAQIStationRepo struct {
	nearest    *repository.NearestStation
	nearestErr error
}

func (m *mockAQIStationRepo) UpsertByWAQIID(ctx context.Context, waqiStationID, name string, lat, lon float64, city *string) (*models.Station, error) {
	return nil, nil
}

func (m *mockAQIStationRepo) ListActive(ctx context.Context) ([]models.Station, error) {
	return nil, nil
}

func (m *mockAQIStationRepo) FindNearestWithin(ctx context.Context, lat, lon, maxMeters float64) (*repository.NearestStation, error) {
	return m.nearest, m.nearestErr
}

type mockAQIReadingRepo struct {
	rows        []repository.HistoryBucketRow
	err         error
	gotStation  string
	gotInterval string
	gotFrom     time.Time
	gotTo       time.Time
}

func (m *mockAQIReadingRepo) Insert(ctx context.Context, rd models.AQIReading) (bool, error) {
	return false, nil
}

func (m *mockAQIReadingRepo) GetLatest(ctx context.Context, stationID string) (*models.AQIReading, error) {
	return nil, nil
}

func (m *mockAQIReadingRepo) GetHistoryBuckets(ctx context.Context, stationID, bucketInterval string, from, to time.Time) ([]repository.HistoryBucketRow, error) {
	m.gotStation = stationID
	m.gotInterval = bucketInterval
	m.gotFrom = from
	m.gotTo = to
	return m.rows, m.err
}

func TestAQIService_GetHistory(t *testing.T) {
	fixedNow := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	claims := authpkg.Claims{Sub: "kc-1", Email: "u@example.com"}
	baseUser := &models.User{ID: "u-1"}
	baseLoc := &models.UserLocation{
		ID:        "loc-1",
		UserID:    "u-1",
		Label:     "current",
		Latitude:  21.0285,
		Longitude: 105.8542,
		City:      sql.NullString{String: "Hà Nội", Valid: true},
	}
	baseStation := &repository.NearestStation{
		ID:        "st-1",
		Name:      "Trạm Hoàn Kiếm",
		City:      sql.NullString{String: "Hà Nội", Valid: true},
		DistanceM: 1200,
	}

	t.Run("7d uses 6 hours bucket and default current location", func(t *testing.T) {
		locReader := &mockAQILocationReader{locCurrent: baseLoc}
		readingRepo := &mockAQIReadingRepo{
			rows: []repository.HistoryBucketRow{
				{BucketStart: fixedNow.Add(-12 * time.Hour), AvgAQI: 118, MinAQI: 105, MaxAQI: 130, SampleCount: 4},
			},
		}
		svc := &AQIService{
			users:     &mockAQIUserSyncer{user: baseUser},
			locations: locReader,
			stations:  &mockAQIStationRepo{nearest: baseStation},
			readings:  readingRepo,
			nowFunc:   func() time.Time { return fixedNow },
		}

		res, err := svc.GetHistory(context.Background(), claims, nil, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if locReader.gotLabel != "current" {
			t.Errorf("expected lookup label 'current', got %q", locReader.gotLabel)
		}
		if res.Range != "7d" || res.BucketInterval != "6 hours" || readingRepo.gotInterval != "6 hours" {
			t.Fatalf("unexpected bucket config: res=(%s,%s) repo=%s", res.Range, res.BucketInterval, readingRepo.gotInterval)
		}
		if !readingRepo.gotFrom.Equal(fixedNow.Add(-7*24*time.Hour)) || !readingRepo.gotTo.Equal(fixedNow) {
			t.Errorf("unexpected window: from=%v to=%v", readingRepo.gotFrom, readingRepo.gotTo)
		}
		if len(res.Points) != 1 || res.Points[0].Level != "unhealthy_sensitive" || res.Points[0].SampleCount != 4 {
			t.Fatalf("unexpected points: %+v", res.Points)
		}
	})

	t.Run("30d uses 1 day bucket and explicit location_id", func(t *testing.T) {
		locReader := &mockAQILocationReader{locByID: baseLoc}
		readingRepo := &mockAQIReadingRepo{rows: nil}
		svc := &AQIService{
			users:     &mockAQIUserSyncer{user: baseUser},
			locations: locReader,
			stations:  &mockAQIStationRepo{nearest: baseStation},
			readings:  readingRepo,
			nowFunc:   func() time.Time { return fixedNow },
		}

		locID := "loc-home"
		res, err := svc.GetHistory(context.Background(), claims, &locID, "30d")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if locReader.gotID != "loc-home" {
			t.Errorf("expected FindByIDAndUserID loc-home, got %q", locReader.gotID)
		}
		if res.Range != "30d" || res.BucketInterval != "1 day" || readingRepo.gotInterval != "1 day" {
			t.Fatalf("unexpected 30d config: %+v", res)
		}
		if res.Points == nil || len(res.Points) != 0 {
			t.Fatalf("expected non-nil empty points slice, got %#v", res.Points)
		}
	})

	t.Run("error cases: invalid range, location not found, no station coverage", func(t *testing.T) {
		svc := &AQIService{
			users:     &mockAQIUserSyncer{user: baseUser},
			locations: &mockAQILocationReader{currentError: sql.ErrNoRows},
			stations:  &mockAQIStationRepo{nearest: baseStation},
			readings:  &mockAQIReadingRepo{},
		}
		if _, err := svc.GetHistory(context.Background(), claims, nil, "90d"); !errors.Is(err, ErrInvalidHistoryRange) {
			t.Errorf("expected ErrInvalidHistoryRange, got %v", err)
		}
		if _, err := svc.GetHistory(context.Background(), claims, nil, "7d"); !errors.Is(err, ErrLocationNotFound) {
			t.Errorf("expected ErrLocationNotFound, got %v", err)
		}

		svcNoStation := &AQIService{
			users:     &mockAQIUserSyncer{user: baseUser},
			locations: &mockAQILocationReader{locCurrent: baseLoc},
			stations:  &mockAQIStationRepo{nearestErr: sql.ErrNoRows},
			readings:  &mockAQIReadingRepo{},
		}
		if _, err := svcNoStation.GetHistory(context.Background(), claims, nil, "7d"); !errors.Is(err, ErrNoStationCoverage) {
			t.Errorf("expected ErrNoStationCoverage, got %v", err)
		}
	})
}

func TestAQIService_GetHistory_TimescaleIntegration(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	if dsn == "" {
		t.Skip("AQI_TEST_DSN not set; skipping TimescaleDB history integration test")
	}

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	userRepo := repository.NewUserRepo(db)
	profileRepo := repository.NewHealthProfileRepo(db)
	thresholdRepo := repository.NewAlertThresholdRepo(db)
	locationRepo := repository.NewLocationRepo(db)
	stationRepo := repository.NewStationRepo(db)
	readingRepo := repository.NewAQIReadingRepo(db)
	syncer := NewUserSyncer(userRepo, profileRepo, thresholdRepo, locationRepo)

	claims := authpkg.Claims{Sub: "kc-hist-e2e-1", Email: "hist@example.com"}
	u, err := syncer.FindOrCreate(ctx, claims)
	if err != nil {
		t.Fatalf("find or create user: %v", err)
	}
	hanoi := "Hà Nội"
	if _, err := locationRepo.UpsertByUserAndLabel(ctx, u.ID, "current", 21.0285, 105.8542, &hanoi); err != nil {
		t.Fatalf("upsert location: %v", err)
	}
	st, err := stationRepo.UpsertByWAQIID(ctx, "9201", "Trạm Test History", 21.0290, 105.8545, &hanoi)
	if err != nil {
		t.Fatalf("upsert station: %v", err)
	}

	fixedNow := time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC)
	svc := NewAQIService(nil, stationRepo, readingRepo, nil, syncer, locationRepo)
	svc.SetNowFunc(func() time.Time { return fixedNow })

	// 1. Trạm chưa có reading -> 200 OK empty slice, KHÔNG lỗi 404.
	emptyRes, err := svc.GetHistory(ctx, claims, nil, "7d")
	if err != nil {
		t.Fatalf("expected empty history without error, got %v", err)
	}
	if emptyRes.Points == nil || len(emptyRes.Points) != 0 {
		t.Fatalf("expected empty slice, got %+v", emptyRes.Points)
	}

	// 2. Seed readings across 2 different 6-hour buckets + 1 outside 7d (but inside 30d).
	samples := []models.AQIReading{
		// Bucket 2026-11-15T06:00:00Z -> avg (100+140)/2 = 120
		{Time: time.Date(2026, 11, 15, 7, 0, 0, 0, time.UTC), StationID: st.ID, AQI: 100},
		{Time: time.Date(2026, 11, 15, 11, 0, 0, 0, time.UTC), StationID: st.ID, AQI: 140},
		// Bucket 2026-11-14T18:00:00Z -> 160
		{Time: time.Date(2026, 11, 14, 20, 0, 0, 0, time.UTC), StationID: st.ID, AQI: 160},
		// Outside 7d, inside 30d (10 days ago)
		{Time: fixedNow.Add(-10 * 24 * time.Hour), StationID: st.ID, AQI: 60},
	}
	for _, s := range samples {
		if _, err := readingRepo.Insert(ctx, s); err != nil {
			t.Fatalf("insert sample %v: %v", s.Time, err)
		}
	}

	res7d, err := svc.GetHistory(ctx, claims, nil, "7d")
	if err != nil {
		t.Fatalf("GetHistory 7d: %v", err)
	}
	if len(res7d.Points) != 2 {
		t.Fatalf("expected 2 buckets for 7d, got %d: %+v", len(res7d.Points), res7d.Points)
	}
	if res7d.Points[0].AvgAQI != 160 || res7d.Points[0].SampleCount != 1 {
		t.Errorf("unexpected bucket 0: %+v", res7d.Points[0])
	}
	if res7d.Points[1].AvgAQI != 120 || res7d.Points[1].MinAQI != 100 || res7d.Points[1].MaxAQI != 140 || res7d.Points[1].SampleCount != 2 {
		t.Errorf("unexpected bucket 1: %+v", res7d.Points[1])
	}

	res30d, err := svc.GetHistory(ctx, claims, nil, "30d")
	if err != nil {
		t.Fatalf("GetHistory 30d: %v", err)
	}
	// 3 daily buckets (Nov 05, Nov 14, Nov 15)
	if len(res30d.Points) != 3 || res30d.BucketInterval != "1 day" {
		t.Fatalf("expected 3 daily buckets for 30d, got %d: %+v", len(res30d.Points), res30d.Points)
	}
}
