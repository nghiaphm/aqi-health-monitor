package handler_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/handler"
	mwpkg "aqi-health-monitor/backend/internal/middleware"
	"aqi-health-monitor/backend/internal/models"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/internal/service"
)

// TestAQIHistory_HTTP_TimescaleIntegration kiểm thử luồng HTTP end-to-end:
// CORS -> Auth (JWT/JWKS thật) -> AQIHandler.GetHistory -> AQIService -> TimescaleDB/PostGIS.
func TestAQIHistory_HTTP_TimescaleIntegration(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	if dsn == "" {
		t.Skip("AQI_TEST_DSN not set; skipping HTTP + TimescaleDB integration test")
	}

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	// Tạo cặp khóa RSA + server JWKS giả lập Keycloak chuẩn OIDC.
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(&privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk from pub: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "test-kid-1")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")
	jwksPayload, err := json.Marshal(map[string]any{"keys": []jwk.Key{pubJWK}})
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	const realmPath = "/realms/aqi-test"
	oidcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != realmPath+"/protocol/openid-connect/certs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwksPayload)
	}))
	defer oidcSrv.Close()

	issuer := oidcSrv.URL + realmPath
	signJWT := func(sub, email string) string {
		t.Helper()
		tok, err := jwt.NewBuilder().
			Issuer(issuer).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Claim("email", email).
			Build()
		if err != nil {
			t.Fatalf("build jwt: %v", err)
		}
		privJWK, err := jwk.FromRaw(privKey)
		if err != nil {
			t.Fatalf("jwk from priv: %v", err)
		}
		_ = privJWK.Set(jwk.KeyIDKey, "test-kid-1")
		signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, privJWK))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return string(signed)
	}

	ctx := context.Background()
	userRepo := repository.NewUserRepo(db)
	profileRepo := repository.NewHealthProfileRepo(db)
	thresholdRepo := repository.NewAlertThresholdRepo(db)
	locationRepo := repository.NewLocationRepo(db)
	stationRepo := repository.NewStationRepo(db)
	readingRepo := repository.NewAQIReadingRepo(db)
	syncer := service.NewUserSyncer(userRepo, profileRepo, thresholdRepo, locationRepo)

	// Seed 3 users + locations + 2 stations + TimescaleDB readings.
	userA, err := syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "http-int-user-a", Email: "a@example.com"})
	if err != nil {
		t.Fatalf("create userA: %v", err)
	}
	userB, err := syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "http-int-user-b", Email: "b@example.com"})
	if err != nil {
		t.Fatalf("create userB: %v", err)
	}
	_, err = syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "http-int-user-far", Email: "far@example.com"})
	if err != nil {
		t.Fatalf("create userFar: %v", err)
	}

	haiphong := "Hải Phòng"
	danang := "Đà Nẵng"
	locACurrent, err := locationRepo.UpsertByUserAndLabel(ctx, userA.ID, "current", 20.8449, 106.6881, &haiphong)
	if err != nil {
		t.Fatalf("upsert locACurrent: %v", err)
	}
	locAHome, err := locationRepo.UpsertByUserAndLabel(ctx, userA.ID, "home", 16.0544, 108.2022, &danang)
	if err != nil {
		t.Fatalf("upsert locAHome: %v", err)
	}
	locBHome, err := locationRepo.UpsertByUserAndLabel(ctx, userB.ID, "home", 20.8450, 106.6890, &haiphong)
	if err != nil {
		t.Fatalf("upsert locBHome: %v", err)
	}
	// userFar đặt ở Phú Quốc (~10.22, 103.96), cách cả Hải Phòng lẫn Đà Nẵng > 20km.
	userFarRow, err := userRepo.FindByKeycloakID(ctx, "http-int-user-far")
	if err != nil {
		t.Fatalf("lookup userFar: %v", err)
	}
	phuQuoc := "Phú Quốc"
	if _, err := locationRepo.UpsertByUserAndLabel(ctx, userFarRow.ID, "current", 10.2270, 103.9670, &phuQuoc); err != nil {
		t.Fatalf("upsert locFar: %v", err)
	}

	stHaiphong, err := stationRepo.UpsertByWAQIID(ctx, "9901", "Trạm Hải Phòng HTTP", 20.8455, 106.6885, &haiphong)
	if err != nil {
		t.Fatalf("upsert stHaiphong: %v", err)
	}
	if _, err := stationRepo.UpsertByWAQIID(ctx, "9902", "Trạm Đà Nẵng Trống", 16.0550, 108.2025, &danang); err != nil {
		t.Fatalf("upsert stDanang: %v", err)
	}

	fixedNow := time.Date(2026, 11, 15, 14, 0, 0, 0, time.UTC)
	samples := []models.AQIReading{
		{Time: time.Date(2026, 11, 14, 19, 0, 0, 0, time.UTC), StationID: stHaiphong.ID, AQI: 85},
		{Time: time.Date(2026, 11, 15, 7, 0, 0, 0, time.UTC), StationID: stHaiphong.ID, AQI: 110},
		{Time: time.Date(2026, 11, 15, 11, 0, 0, 0, time.UTC), StationID: stHaiphong.ID, AQI: 150},
		// Chỉ nằm trong 30d (cách 12 ngày)
		{Time: fixedNow.Add(-12 * 24 * time.Hour), StationID: stHaiphong.ID, AQI: 45},
	}
	for _, s := range samples {
		if _, err := readingRepo.Insert(ctx, s); err != nil {
			t.Fatalf("insert reading: %v", err)
		}
	}

	aqiSvc := service.NewAQIService(nil, stationRepo, readingRepo, nil, syncer, locationRepo)
	aqiSvc.SetNowFunc(func() time.Time { return fixedNow })
	aqiHandler := handler.NewAQIHandler(aqiSvc)

	verifier := authpkg.NewTokenVerifier(issuer, authpkg.NewJWKSClient(issuer+"/protocol/openid-connect/certs"))
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/aqi/history", mwpkg.Auth(verifier, http.HandlerFunc(aqiHandler.GetHistory)))
	srv := httptest.NewServer(mwpkg.CORS("http://localhost:3000", mux))
	defer srv.Close()

	tokenA := signJWT("http-int-user-a", "a@example.com")
	tokenFar := signJWT("http-int-user-far", "far@example.com")

	doReq := func(method, path, token, origin string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			t.Fatalf("new req: %v", err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("do req %s %s: %v", method, path, err)
		}
		return resp
	}

	// 1. CORS preflight
	preflight := doReq(http.MethodOptions, "/api/v1/aqi/history", "", "http://localhost:3000")
	preflight.Body.Close()
	if preflight.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 for preflight, got %d", preflight.StatusCode)
	}
	if got := preflight.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("expected Allow-Origin http://localhost:3000, got %q", got)
	}

	// 2. Unauthorized without token
	unauth := doReq(http.MethodGet, "/api/v1/aqi/history", "", "http://localhost:3000")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.StatusCode)
	}

	// 3. Default range=7d & default current location
	resp7d := doReq(http.MethodGet, "/api/v1/aqi/history", tokenA, "http://localhost:3000")
	defer resp7d.Body.Close()
	if resp7d.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for 7d history, got %d", resp7d.StatusCode)
	}
	var payload7d struct {
		Location struct {
			ID string `json:"id"`
		} `json:"location"`
		Station struct {
			Name string `json:"name"`
		} `json:"station"`
		Range          string `json:"range"`
		BucketInterval string `json:"bucket_interval"`
		Points         []struct {
			AvgAQI      int    `json:"avg_aqi"`
			MinAQI      int    `json:"min_aqi"`
			MaxAQI      int    `json:"max_aqi"`
			Level       string `json:"level"`
			SampleCount int    `json:"sample_count"`
		} `json:"points"`
	}
	if err := json.NewDecoder(resp7d.Body).Decode(&payload7d); err != nil {
		t.Fatalf("decode 7d response: %v", err)
	}
	if payload7d.Location.ID != locACurrent.ID || payload7d.Range != "7d" || payload7d.BucketInterval != "6 hours" {
		t.Fatalf("unexpected 7d metadata: %+v", payload7d)
	}
	if len(payload7d.Points) != 2 || payload7d.Points[1].AvgAQI != 130 || payload7d.Points[1].MinAQI != 110 || payload7d.Points[1].MaxAQI != 150 {
		t.Fatalf("unexpected 7d points: %+v", payload7d.Points)
	}

	// 4. Range=30d returns 3 daily buckets (includes reading from 12 days ago)
	resp30d := doReq(http.MethodGet, "/api/v1/aqi/history?range=30d", tokenA, "http://localhost:3000")
	defer resp30d.Body.Close()
	if resp30d.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for 30d history, got %d", resp30d.StatusCode)
	}
	var payload30d struct {
		Range          string `json:"range"`
		BucketInterval string `json:"bucket_interval"`
		Points         []any  `json:"points"`
	}
	if err := json.NewDecoder(resp30d.Body).Decode(&payload30d); err != nil {
		t.Fatalf("decode 30d response: %v", err)
	}
	if payload30d.Range != "30d" || payload30d.BucketInterval != "1 day" || len(payload30d.Points) != 3 {
		t.Fatalf("unexpected 30d payload: %+v", payload30d)
	}

	// 5. Switch to UserA's home location (active station with zero readings) -> 200 OK with empty points array
	respEmpty := doReq(http.MethodGet, "/api/v1/aqi/history?location_id="+locAHome.ID, tokenA, "")
	defer respEmpty.Body.Close()
	if respEmpty.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 empty points, got %d", respEmpty.StatusCode)
	}
	var rawEmpty map[string]any
	if err := json.NewDecoder(respEmpty.Body).Decode(&rawEmpty); err != nil {
		t.Fatalf("decode empty response: %v", err)
	}
	pts, ok := rawEmpty["points"].([]any)
	if !ok || len(pts) != 0 {
		t.Fatalf("expected JSON points: [] array, got %#v", rawEmpty["points"])
	}

	// 6. IDOR: UserA requesting UserB's location_id -> 404 LOCATION_NOT_FOUND
	respIDOR := doReq(http.MethodGet, "/api/v1/aqi/history?location_id="+locBHome.ID, tokenA, "")
	defer respIDOR.Body.Close()
	if respIDOR.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-user location_id, got %d", respIDOR.StatusCode)
	}

	// 7. No station coverage (>20km) -> 404 NO_STATION_COVERAGE
	respFar := doReq(http.MethodGet, "/api/v1/aqi/history", tokenFar, "")
	defer respFar.Body.Close()
	if respFar.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 NO_STATION_COVERAGE, got %d", respFar.StatusCode)
	}
	var farErr struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(respFar.Body).Decode(&farErr); err != nil {
		t.Fatalf("decode far err: %v", err)
	}
	if farErr.Error.Code != "NO_STATION_COVERAGE" {
		t.Fatalf("expected NO_STATION_COVERAGE, got %q", farErr.Error.Code)
	}

	// 8. Invalid range -> 400 VALIDATION_ERROR
	respBadRange := doReq(http.MethodGet, "/api/v1/aqi/history?range=14d", tokenA, "")
	respBadRange.Body.Close()
	if respBadRange.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 VALIDATION_ERROR, got %d", respBadRange.StatusCode)
	}
}
