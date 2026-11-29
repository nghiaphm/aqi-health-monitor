package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	mwpkg "aqi-health-monitor/backend/internal/middleware"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/internal/service"
)

// TestSecurity_MultiUserIsolation_HTTP kiểm thử cách ly dữ liệu đa người dùng (User A vs User B)
// qua full HTTP stack + PostgreSQL/PostGIS/TimescaleDB thật (S09-T03).
// Chạy khi đặt AQI_TEST_DSN; tự bỏ qua trong unit test offline.
func TestSecurity_MultiUserIsolation_HTTP(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	if dsn == "" {
		t.Skip("set AQI_TEST_DSN to run real PostgreSQL/PostGIS/TimescaleDB security isolation test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()

	oidc := newSecTestOIDC(t)
	defer oidc.cleanup()

	userRepo := repository.NewUserRepo(db)
	profileRepo := repository.NewHealthProfileRepo(db)
	thresholdRepo := repository.NewAlertThresholdRepo(db)
	locationRepo := repository.NewLocationRepo(db)
	stationRepo := repository.NewStationRepo(db)
	readingRepo := repository.NewAQIReadingRepo(db)
	pushRepo := repository.NewPushSubscriptionRepo(db)
	alertLogRepo := repository.NewAlertLogRepo(db)

	syncer := service.NewUserSyncer(userRepo, profileRepo, thresholdRepo, locationRepo)
	profileSvc := service.NewHealthProfileService(db, syncer, profileRepo, thresholdRepo)
	locationSvc := service.NewLocationService(syncer, locationRepo)
	aqiSvc := service.NewAQIService(nil, stationRepo, readingRepo, nil, syncer, locationRepo)
	pushSvc := service.NewPushSubscriptionService(syncer, pushRepo)
	alertHistorySvc := service.NewAlertHistoryService(syncer, alertLogRepo)

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/me", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewUserHandler(syncer).GetMe)))
	mux.Handle("POST /api/v1/health-profile", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewHealthProfileHandler(profileSvc).Upsert)))
	mux.Handle("POST /api/v1/locations", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewLocationHandler(locationSvc).Upsert)))
	mux.Handle("GET /api/v1/aqi/current", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAQIHandler(aqiSvc).GetCurrent)))
	mux.Handle("GET /api/v1/aqi/history", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAQIHandler(aqiSvc).GetHistory)))
	mux.Handle("POST /api/v1/push-subscriptions", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewPushHandler(pushSvc).Upsert)))
	mux.Handle("DELETE /api/v1/push-subscriptions", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewPushHandler(pushSvc).Deactivate)))
	mux.Handle("GET /api/v1/alerts", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAlertHandler(alertHistorySvc).List)))

	// Seed 1 active station + 2 readings để AQI current & history hoạt động bình thường.
	var stationID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO stations (waqi_station_id, name, geom, city, is_active, last_synced_at)
		VALUES ('sec-st-01', 'Trạm Bảo Mật S09', ST_SetSRID(ST_MakePoint(105.8545, 21.0290), 4326)::geography, 'hanoi', true, NOW())
		ON CONFLICT (waqi_station_id) DO UPDATE SET last_synced_at = NOW(), is_active = true
		RETURNING id
	`).Scan(&stationID); err != nil {
		t.Fatalf("seed station: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO aqi_readings (time, station_id, aqi, pm25, dominant_pollutant)
		VALUES (NOW() - INTERVAL '20 minutes', $1, 142, 62.5, 'pm25'),
		       (NOW() - INTERVAL '12 hours', $1, 95, 34.0, 'pm25')
		ON CONFLICT (station_id, time) DO NOTHING
	`, stationID); err != nil {
		t.Fatalf("seed readings: %v", err)
	}

	tokenA := oidc.signToken(t, oidc.privKey, oidc.issuer, "sec-iso-user-a", time.Now().Add(time.Hour))
	tokenB := oidc.signToken(t, oidc.privKey, oidc.issuer, "sec-iso-user-b", time.Now().Add(time.Hour))

	doReq := func(token, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Provision User A (profile + location + push subscription).
	if rec := doReq(tokenA, http.MethodPost, "/api/v1/health-profile", `{"condition_type":"asthma","age_group":"adult","sensitivity_level":"high"}`); rec.Code != http.StatusOK {
		t.Fatalf("userA health-profile: status %d (%s)", rec.Code, rec.Body.String())
	}
	locARec := doReq(tokenA, http.MethodPost, "/api/v1/locations", `{"label":"home","latitude":21.0285,"longitude":105.8544,"city":"hanoi"}`)
	if locARec.Code != http.StatusOK {
		t.Fatalf("userA location: status %d (%s)", locARec.Code, locARec.Body.String())
	}
	var locA struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(locARec.Body).Decode(&locA); err != nil || locA.ID == "" {
		t.Fatalf("decode locA: %v", err)
	}
	endpointA := "https://fcm.googleapis.com/fcm/send/sec-user-a-endpoint"
	if rec := doReq(tokenA, http.MethodPost, "/api/v1/push-subscriptions", `{"endpoint":"`+endpointA+`","p256dh_key":"BOr7_userA_key","auth_key":"auth_userA_key"}`); rec.Code != http.StatusOK {
		t.Fatalf("userA push: status %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Provision User B (profile + own location + own push subscription).
	if rec := doReq(tokenB, http.MethodPost, "/api/v1/health-profile", `{"condition_type":"none","age_group":"adult","sensitivity_level":"normal"}`); rec.Code != http.StatusOK {
		t.Fatalf("userB health-profile: status %d (%s)", rec.Code, rec.Body.String())
	}
	locBRec := doReq(tokenB, http.MethodPost, "/api/v1/locations", `{"label":"current","latitude":21.0288,"longitude":105.8542,"city":"hanoi"}`)
	if locBRec.Code != http.StatusOK {
		t.Fatalf("userB location: status %d (%s)", locBRec.Code, locBRec.Body.String())
	}
	var locB struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(locBRec.Body).Decode(&locB); err != nil || locB.ID == "" {
		t.Fatalf("decode locB: %v", err)
	}
	endpointB := "https://fcm.googleapis.com/fcm/send/sec-user-b-endpoint"
	if rec := doReq(tokenB, http.MethodPost, "/api/v1/push-subscriptions", `{"endpoint":"`+endpointB+`","p256dh_key":"BOr7_userB_key","auth_key":"auth_userB_key"}`); rec.Code != http.StatusOK {
		t.Fatalf("userB push: status %d (%s)", rec.Code, rec.Body.String())
	}

	// Seed 2 alerts for User A and 1 alert for User B.
	userAID := mustQueryUserID(t, db, "sec-iso-user-a")
	userBID := mustQueryUserID(t, db, "sec-iso-user-b")
	if _, err := db.ExecContext(ctx, `
		INSERT INTO alerts_log (user_id, station_id, location_id, aqi_value, channel, status, sent_at)
		VALUES ($1, $3, $4, 155, 'web_push', 'sent', NOW() - INTERVAL '10 minutes'),
		       ($1, $3, $4, 155, 'email',    'sent', NOW() - INTERVAL '10 minutes'),
		       ($2, $3, $5, 160, 'email',    'sent', NOW() - INTERVAL '5 minutes')
	`, userAID, userBID, stationID, locA.ID, locB.ID); err != nil {
		t.Fatalf("seed alerts_log: %v", err)
	}

	// 3. Negative HTTP Isolation: User B tries to read User A's location via /aqi/current.
	rec := doReq(tokenB, http.MethodGet, "/api/v1/aqi/current?location_id="+locA.ID, "")
	assertErrorJSON(t, rec, http.StatusNotFound, "LOCATION_NOT_FOUND")

	// 4. Negative HTTP Isolation: User B tries to read User A's location via /aqi/history.
	rec = doReq(tokenB, http.MethodGet, "/api/v1/aqi/history?location_id="+locA.ID+"&range=7d", "")
	assertErrorJSON(t, rec, http.StatusNotFound, "LOCATION_NOT_FOUND")

	// 5. Negative HTTP Isolation: User B calls GET /api/v1/me → must NOT see User A's location ID.
	meBRec := doReq(tokenB, http.MethodGet, "/api/v1/me", "")
	if meBRec.Code != http.StatusOK {
		t.Fatalf("userB /me: status %d", meBRec.Code)
	}
	var meB struct {
		Locations []struct {
			ID string `json:"id"`
		} `json:"locations"`
	}
	if err := json.NewDecoder(meBRec.Body).Decode(&meB); err != nil {
		t.Fatalf("decode userB /me: %v", err)
	}
	if len(meB.Locations) != 1 || meB.Locations[0].ID != locB.ID {
		t.Fatalf("userB /me locations leak: got %+v, want only %s", meB.Locations, locB.ID)
	}

	// 6. Negative HTTP Isolation: User B calls GET /api/v1/alerts → must see ONLY User B's 1 alert (AQI 160), never User A's 2 alerts (AQI 155).
	alertsBRec := doReq(tokenB, http.MethodGet, "/api/v1/alerts?limit=20&offset=0", "")
	if alertsBRec.Code != http.StatusOK {
		t.Fatalf("userB /alerts: status %d (%s)", alertsBRec.Code, alertsBRec.Body.String())
	}
	var alertsB alertListResponse
	if err := json.NewDecoder(alertsBRec.Body).Decode(&alertsB); err != nil {
		t.Fatalf("decode userB /alerts: %v", err)
	}
	if alertsB.Pagination.Total != 1 || len(alertsB.Items) != 1 || alertsB.Items[0].AQI != 160 {
		t.Fatalf("userB /alerts isolation failed: got total=%d items=%+v", alertsB.Pagination.Total, alertsB.Items)
	}

	// 7. Negative HTTP Isolation: User B attempts DELETE /api/v1/push-subscriptions on User A's endpoint.
	delRec := doReq(tokenB, http.MethodDelete, "/api/v1/push-subscriptions", `{"endpoint":"`+endpointA+`"}`)
	assertErrorJSON(t, delRec, http.StatusNotFound, "SUBSCRIPTION_NOT_FOUND")

	// Confirm in DB that User A's push subscription is STILL active.
	var isActiveA bool
	if err := db.QueryRowContext(ctx, `SELECT is_active FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2`, userAID, endpointA).Scan(&isActiveA); err != nil {
		t.Fatalf("query userA push_subscription: %v", err)
	}
	if !isActiveA {
		t.Fatalf("userA push subscription was unexpectedly deactivated by userB")
	}

	t.Logf("S09-T03 MultiUserIsolation verified: userA_loc=%s userB_loc=%s userB_alerts=%d userA_push_active=%v",
		locA.ID, locB.ID, alertsB.Pagination.Total, isActiveA)
}

func mustQueryUserID(t *testing.T, db *sqlx.DB, keycloakID string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT id FROM users WHERE keycloak_id = $1`, keycloakID).Scan(&id); err != nil {
		t.Fatalf("query user id %s: %v", keycloakID, err)
	}
	return id
}
