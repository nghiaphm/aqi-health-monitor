package worker_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/hibiken/asynq"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"github.com/redis/go-redis/v9"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/handler"
	mwpkg "aqi-health-monitor/backend/internal/middleware"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/internal/service"
	"aqi-health-monitor/backend/internal/worker"
	"aqi-health-monitor/backend/pkg/waqi"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func inMemoryHTTPClient(h http.Handler) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}
}

// TestCrossFeature_E2E_AllJourneys kiểm thử liên tính năng S09-T02 trên Docker PostgreSQL 16 + Redis 7 thật:
// 1) auth -> onboarding (profile+location) -> Dashboard (GET /aqi/current)
// 2) push registration (POST /push-subscriptions) -> push delivery
// 3) threshold edit -> alert evaluation (skip khi AQI <= threshold, trigger khi hạ threshold)
// 4) ingestion -> Asynq Redis enqueue/dequeue -> notification -> alerts_log
// 5) readings -> AQI History (GET /aqi/history)
// 6) alerts_log (S08-FG-02) -> Alerts History (GET /api/v1/alerts)
func TestCrossFeature_E2E_AllJourneys(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	redisAddr := os.Getenv("AQI_TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("AQI_TEST_DSN or AQI_TEST_REDIS_ADDR not set; skipping S09-T02 cross-feature E2E test")
	}

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping redis %s: %v", redisAddr, err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

	// OIDC JWKS + RS256 signer (harness)
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(&privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk from pub: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "s09-kid-1")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")
	jwksPayload, _ := json.Marshal(map[string]any{"keys": []jwk.Key{pubJWK}})

	const realmPath = "/realms/aqi-s09"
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
		tok, _ := jwt.NewBuilder().
			Issuer(issuer).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Claim("email", email).
			Build()
		privJWK, _ := jwk.FromRaw(privKey)
		_ = privJWK.Set(jwk.KeyIDKey, "s09-kid-1")
		signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, privJWK))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return string(signed)
	}

	// WAQI, Push, Email transport harness
	var mu sync.Mutex
	currentReadingAQI := 115
	currentReadingTime := time.Now().UTC().Add(-20 * time.Minute).Truncate(time.Minute)
	pushHits := 0
	emailHits := 0

	waqiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/feed/@s0901/" {
			mu.Lock()
			aqiVal := currentReadingAQI
			tsStr := currentReadingTime.Format(time.RFC3339)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"data": map[string]any{
					"aqi":         aqiVal,
					"dominentpol": "pm25",
					"iaqi":        map[string]any{"pm25": map[string]any{"v": 41.2}},
					"time":        map[string]any{"iso": tsStr},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer waqiSrv.Close()
	waqiClient := waqi.NewClient("s09-token", waqiSrv.URL)

	vapidPriv, vapidPub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("generate vapid keys: %v", err)
	}
	webPushSender := service.NewVAPIDWebPushSender(vapidPub, vapidPriv, "mailto:s09@example.com", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pushHits++
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	})))
	emailSender := service.NewResendEmailSender("re_s09", "AQI <alerts@example.com>", "https://resend.example.test", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		emailHits++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_s09"}`))
	})))

	// Wire real repositories, services, handlers, worker
	userRepo := repository.NewUserRepo(db)
	profileRepo := repository.NewHealthProfileRepo(db)
	thresholdRepo := repository.NewAlertThresholdRepo(db)
	locationRepo := repository.NewLocationRepo(db)
	stationRepo := repository.NewStationRepo(db)
	readingRepo := repository.NewAQIReadingRepo(db)
	pushRepo := repository.NewPushSubscriptionRepo(db)
	alertLogRepo := repository.NewAlertLogRepo(db)

	syncer := service.NewUserSyncer(userRepo, profileRepo, thresholdRepo, locationRepo)
	healthSvc := service.NewHealthProfileService(db, syncer, profileRepo, thresholdRepo)
	locSvc := service.NewLocationService(syncer, locationRepo)
	aqiSvc := service.NewAQIService(waqiClient, stationRepo, readingRepo, rdb, syncer, locationRepo)
	pushSvc := service.NewPushSubscriptionService(syncer, pushRepo)
	alertHistSvc := service.NewAlertHistoryService(syncer, alertLogRepo)

	notifSvc := service.NewNotificationService(pushRepo, alertLogRepo, webPushSender, emailSender)
	alertSvc := service.NewAlertService(stationRepo, readingRepo, locationRepo, alertLogRepo, service.NewRedisAlertLock(rdb), notifSvc)

	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr})
	defer asynqClient.Close()
	aqiSvc.SetAlertEnqueuer(worker.NewAsynqAlertEnqueuer(asynqClient))

	// Start real Asynq worker server consuming check_alerts from Docker Redis
	checkHandler := worker.NewCheckAlertsHandler(alertSvc)
	asynqMux := asynq.NewServeMux()
	asynqMux.Handle(worker.TypeCheckAlerts, checkHandler)
	asynqSrv := asynq.NewServer(asynq.RedisClientOpt{Addr: redisAddr}, asynq.Config{
		Concurrency: 2,
		Queues:      map[string]int{"default": 1},
	})
	if err := asynqSrv.Start(asynqMux); err != nil {
		t.Fatalf("start asynq server: %v", err)
	}
	defer asynqSrv.Shutdown()

	// Seed 1 active station in Hanoi
	hanoi := "Hà Nội"
	st, err := stationRepo.UpsertByWAQIID(ctx, "s0901", "Trạm S09 Hoàn Kiếm", 21.0290, 105.8545, &hanoi)
	if err != nil {
		t.Fatalf("seed station: %v", err)
	}

	// Build HTTP API server
	verifier := authpkg.NewTokenVerifier(issuer, authpkg.NewJWKSClient(issuer+"/protocol/openid-connect/certs"))
	userH := handler.NewUserHandler(syncer)
	hpH := handler.NewHealthProfileHandler(healthSvc)
	locH := handler.NewLocationHandler(locSvc)
	aqiH := handler.NewAQIHandler(aqiSvc)
	pushH := handler.NewPushHandler(pushSvc)
	alertH := handler.NewAlertHandler(alertHistSvc)

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/me", mwpkg.Auth(verifier, http.HandlerFunc(userH.GetMe)))
	mux.Handle("POST /api/v1/health-profile", mwpkg.Auth(verifier, http.HandlerFunc(hpH.Upsert)))
	mux.Handle("POST /api/v1/locations", mwpkg.Auth(verifier, http.HandlerFunc(locH.Upsert)))
	mux.Handle("GET /api/v1/aqi/current", mwpkg.Auth(verifier, http.HandlerFunc(aqiH.GetCurrent)))
	mux.Handle("GET /api/v1/aqi/history", mwpkg.Auth(verifier, http.HandlerFunc(aqiH.GetHistory)))
	mux.Handle("POST /api/v1/push-subscriptions", mwpkg.Auth(verifier, http.HandlerFunc(pushH.Upsert)))
	mux.Handle("GET /api/v1/alerts", mwpkg.Auth(verifier, http.HandlerFunc(alertH.List)))

	apiSrv := httptest.NewServer(mwpkg.CORS("http://localhost:3000", mux))
	defer apiSrv.Close()

	token := signJWT("s09-journey-user", "s09-user@example.com")
	doAPI := func(method, path string, body any) (int, []byte) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, err := http.NewRequest(method, apiSrv.URL+path, &buf)
		if err != nil {
			t.Fatalf("new req: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := apiSrv.Client().Do(req)
		if err != nil {
			t.Fatalf("do %s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		_, _ = out.ReadFrom(resp.Body)
		return resp.StatusCode, out.Bytes()
	}

	// === Journey 1: auth -> onboarding (profile + location) -> Dashboard ===
	if code, _ := doAPI(http.MethodGet, "/api/v1/me", nil); code != http.StatusOK {
		t.Fatalf("GET /me expected 200, got %d", code)
	}
	// Set initial custom threshold = 130 (higher than first reading 115)
	code, _ := doAPI(http.MethodPost, "/api/v1/health-profile", map[string]any{
		"condition_type":       "asthma",
		"age_group":            "adult",
		"sensitivity_level":    "high",
		"custom_threshold_aqi": 130,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /health-profile expected 200, got %d", code)
	}
	code, _ = doAPI(http.MethodPost, "/api/v1/locations", map[string]any{
		"label":     "current",
		"latitude":  21.0285,
		"longitude": 105.8542,
		"city":      "Hà Nội",
	})
	if code != http.StatusOK {
		t.Fatalf("POST /locations expected 200, got %d", code)
	}

	// === Journey 4 (part 1): Push registration via POST /api/v1/push-subscriptions ===
	curveKey, _ := ecdh.P256().GenerateKey(rand.Reader)
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)
	code, body := doAPI(http.MethodPost, "/api/v1/push-subscriptions", map[string]any{
		"endpoint":   "https://push.example.test/sub/s09-user",
		"p256dh_key": base64.RawURLEncoding.EncodeToString(curveKey.PublicKey().Bytes()),
		"auth_key":   base64.RawURLEncoding.EncodeToString(authSecret),
	})
	if code != http.StatusOK {
		t.Fatalf("POST /push-subscriptions expected 200, got %d: %s", code, string(body))
	}

	// === Journey 2 (part 1) + Ingestion: AQI=115 <= threshold 130 => no alert ===
	res1, err := aqiSvc.FetchReadings(ctx)
	if err != nil {
		t.Fatalf("FetchReadings #1: %v", err)
	}
	if res1.Inserted != 1 || res1.AlertEnqueued != 1 {
		t.Fatalf("expected 1 inserted & 1 enqueued, got %+v", res1)
	}

	// Dashboard check right after ingestion
	code, curBody := doAPI(http.MethodGet, "/api/v1/aqi/current", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /aqi/current expected 200, got %d: %s", code, string(curBody))
	}
	var curResp struct {
		Reading struct {
			AQI int `json:"aqi"`
		} `json:"reading"`
	}
	_ = json.Unmarshal(curBody, &curResp)
	if curResp.Reading.AQI != 115 {
		t.Fatalf("expected current AQI 115, got %d", curResp.Reading.AQI)
	}

	// Wait briefly for Asynq worker to process reading #1 (should NOT send any alert because 115 <= 130)
	time.Sleep(1500 * time.Millisecond)
	mu.Lock()
	p1, e1 := pushHits, emailHits
	mu.Unlock()
	if p1 != 0 || e1 != 0 {
		t.Fatalf("expected 0 alerts when AQI 115 <= threshold 130, got push=%d email=%d", p1, e1)
	}

	// === Journey 2 (part 2) + Journey 3 + Journey 4 (part 2): lower threshold -> 90, ingest new reading 116 -> triggers real Asynq worker + Push + Email + alerts_log ===
	code, _ = doAPI(http.MethodPost, "/api/v1/health-profile", map[string]any{
		"condition_type":       "asthma",
		"age_group":            "adult",
		"sensitivity_level":    "high",
		"custom_threshold_aqi": 90,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /health-profile update expected 200, got %d", code)
	}

	// Mô phỏng chu kỳ fetch tiếp theo sau cửa sổ Asynq Unique(10m)
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis before second cycle: %v", err)
	}

	mu.Lock()
	currentReadingAQI = 116
	currentReadingTime = time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Minute)
	mu.Unlock()

	res2, err := aqiSvc.FetchReadings(ctx)
	if err != nil {
		t.Fatalf("FetchReadings #2: %v", err)
	}
	if res2.Inserted != 1 {
		t.Fatalf("expected second reading inserted, got %+v", res2)
	}

	// Poll GET /api/v1/alerts until Asynq worker finishes CheckAlerts + NotificationService
	var alertsResp struct {
		Items []struct {
			AQI     int    `json:"aqi"`
			Level   string `json:"level"`
			Channel string `json:"channel"`
			Status  string `json:"status"`
			Station struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"station"`
			Location *struct {
				Label string `json:"label"`
			} `json:"location"`
		} `json:"items"`
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		c, b := doAPI(http.MethodGet, "/api/v1/alerts", nil)
		if c == http.StatusOK {
			_ = json.Unmarshal(b, &alertsResp)
			if alertsResp.Pagination.Total >= 2 {
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}

	// === Journey 6: alert log (S08-FG-02) -> Alerts History (S08-FG-04) ===
	if alertsResp.Pagination.Total != 2 || len(alertsResp.Items) != 2 {
		t.Fatalf("expected 2 alerts (web_push + email) from real Asynq worker, got %+v", alertsResp)
	}
	channels := map[string]bool{}
	for _, it := range alertsResp.Items {
		channels[it.Channel] = true
		if it.AQI != 116 || it.Level != "unhealthy_sensitive" || it.Status != "sent" {
			t.Errorf("unexpected alert item: %+v", it)
		}
		if it.Station.ID != st.ID || it.Location == nil || it.Location.Label != "current" {
			t.Errorf("unexpected station/location on alert item: %+v", it)
		}
	}
	if !channels["web_push"] || !channels["email"] {
		t.Fatalf("expected both web_push and email in alerts_log, got %+v", channels)
	}
	mu.Lock()
	p2, e2 := pushHits, emailHits
	mu.Unlock()
	if p2 != 1 || e2 != 1 {
		t.Fatalf("expected pushHits=1 emailHits=1, got push=%d email=%d", p2, e2)
	}

	// === Journey 5: readings -> AQI History (GET /api/v1/aqi/history) ===
	code, histBody := doAPI(http.MethodGet, "/api/v1/aqi/history?range=7d", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /aqi/history expected 200, got %d: %s", code, string(histBody))
	}
	var histResp struct {
		BucketInterval string `json:"bucket_interval"`
		Points         []struct {
			AvgAQI      int `json:"avg_aqi"`
			MinAQI      int `json:"min_aqi"`
			MaxAQI      int `json:"max_aqi"`
			SampleCount int `json:"sample_count"`
		} `json:"points"`
	}
	if err := json.Unmarshal(histBody, &histResp); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if histResp.BucketInterval != "6 hours" || len(histResp.Points) == 0 {
		t.Fatalf("expected non-empty 7d history points, got %+v", histResp)
	}
	totalSamples := 0
	for _, p := range histResp.Points {
		totalSamples += p.SampleCount
	}
	if totalSamples != 2 {
		t.Fatalf("expected total 2 ingested samples across history buckets, got %d (%+v)", totalSamples, histResp.Points)
	}
	fmt.Printf("S09-T02 CrossFeature E2E verified: push=%d email=%d alerts=%d history_samples=%d\n", p2, e2, alertsResp.Pagination.Total, totalSamples)
}
