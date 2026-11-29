package worker_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	authpkg "aqi-health-monitor/backend/internal/auth"
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/internal/service"
	"aqi-health-monitor/backend/pkg/waqi"
)

type spyEnqueuer struct {
	mu         sync.Mutex
	stationIDs []string
}

func (s *spyEnqueuer) EnqueueCheckAlerts(_ context.Context, stationID string) error {
	s.mu.Lock()
	s.stationIDs = append(s.stationIDs, stationID)
	s.mu.Unlock()
	return nil
}

func (s *spyEnqueuer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.stationIDs)
}

func genPushKeys(t *testing.T) (p256dh, authKey string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen p256: %v", err)
	}
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatalf("gen auth bytes: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(authBytes)
}

// TestS09_T04_DBIntegrity_WorkerReliability_And_FailureRecovery kiểm chứng toàn bộ
// bất biến DB, Worker & Failure Recovery của S09-T04 trên Docker PostgreSQL 16 + Redis 7 thật:
//  1. Transaction health_profiles + alert_thresholds
//  2. Atomic concurrent upsert user_locations (UNIQUE user_id, label)
//  3. Idempotency aqi_readings + cô lập lỗi ingestion (500 / missing AQI "-")
//  4. Cooldown 6h (user_id, station_id) + Redis distributed lock dedup
//  5. Retry 1 lần cho lỗi tạm thời, partial failure đa kênh (web_push vs email), soft-disable 410
func TestS09_T04_DBIntegrity_WorkerReliability_And_FailureRecovery(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	redisAddr := os.Getenv("AQI_TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("AQI_TEST_DSN or AQI_TEST_REDIS_ADDR not set; skipping S09-T04 reliability integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	db, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer func() { _ = rdb.Close() }()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping redis: %v", err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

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
	pushSvc := service.NewPushSubscriptionService(syncer, pushRepo)

	// -------------------------------------------------------------------------
	// 1. Transaction health_profiles + alert_thresholds
	// -------------------------------------------------------------------------
	user1Claims := authpkg.Claims{Sub: "rel-user-1", Email: "rel1@example.com", Name: "Rel User 1"}
	res1, err := healthSvc.UpsertProfile(ctx, user1Claims, service.UpsertHealthProfileInput{
		ConditionType:    "asthma",
		AgeGroup:         "adult",
		SensitivityLevel: "high",
	})
	if err != nil {
		t.Fatalf("upsert profile 1: %v", err)
	}
	if res1.Threshold.ThresholdAQI != 80 || res1.Threshold.IsCustom {
		t.Fatalf("unexpected initial threshold: %+v", res1.Threshold)
	}

	custom120 := 120
	res2, err := healthSvc.UpsertProfile(ctx, user1Claims, service.UpsertHealthProfileInput{
		ConditionType:      "none",
		AgeGroup:           "adult",
		SensitivityLevel:   "normal",
		CustomThresholdAQI: &custom120,
	})
	if err != nil {
		t.Fatalf("upsert profile 2: %v", err)
	}
	if res2.Threshold.ThresholdAQI != 120 || !res2.Threshold.IsCustom {
		t.Fatalf("unexpected updated threshold: %+v", res2.Threshold)
	}
	var hpCount, atCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM health_profiles WHERE user_id = $1`, res2.Profile.UserID).Scan(&hpCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_thresholds WHERE user_id = $1`, res2.Profile.UserID).Scan(&atCount)
	if hpCount != 1 || atCount != 1 {
		t.Fatalf("expected 1 health_profile and 1 alert_threshold row, got hp=%d at=%d", hpCount, atCount)
	}

	// -------------------------------------------------------------------------
	// 2. Atomic concurrent upsert user_locations (UNIQUE user_id, label)
	// -------------------------------------------------------------------------
	hanoi := "hanoi"
	var wg sync.WaitGroup
	errCh := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, uErr := locSvc.UpsertByUserAndLabel(ctx, user1Claims, service.UpsertLocationInput{
				Label:     "home",
				Latitude:  21.0285 + float64(idx)*0.0001,
				Longitude: 105.8544,
				City:      &hanoi,
			})
			if uErr != nil {
				errCh <- uErr
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for uErr := range errCh {
		t.Fatalf("concurrent location upsert failed: %v", uErr)
	}
	var locCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_locations WHERE user_id = $1 AND label = 'home'`, res2.Profile.UserID).Scan(&locCount)
	if locCount != 1 {
		t.Fatalf("expected exactly 1 row for (user_id, 'home'), got %d", locCount)
	}

	// -------------------------------------------------------------------------
	// 3. Idempotency aqi_readings + cô lập lỗi ingestion
	// -------------------------------------------------------------------------
	stFail, err := stationRepo.UpsertByWAQIID(ctx, "relfail", "Trạm Lỗi 500", 21.0500, 105.8500, &hanoi)
	if err != nil {
		t.Fatalf("seed stFail: %v", err)
	}
	stDash, err := stationRepo.UpsertByWAQIID(ctx, "reldash", "Trạm Thiếu AQI", 21.0600, 105.8500, &hanoi)
	if err != nil {
		t.Fatalf("seed stDash: %v", err)
	}
	stOK, err := stationRepo.UpsertByWAQIID(ctx, "relok", "Trạm Hợp Lệ", 21.0290, 105.8545, &hanoi)
	if err != nil {
		t.Fatalf("seed stOK: %v", err)
	}

	fixedTS := time.Now().UTC().Add(-15 * time.Minute).Truncate(time.Second)
	waqiClient := waqi.NewClient("rel-token", "https://waqi.rel.test")
	waqiClient.SetHTTPClient(inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "@relfail"):
			w.WriteHeader(http.StatusInternalServerError)
		case strings.Contains(r.URL.Path, "@reldash"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"status":"ok","data":{"aqi":"-","time":{"v":%d}}}`, fixedTS.Unix())
		case strings.Contains(r.URL.Path, "@relok"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"status":"ok","data":{"aqi":145,"dominentpol":"pm25","iaqi":{"pm25":{"v":55.2}},"time":{"v":%d}}}`, fixedTS.Unix())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})))

	enq := &spyEnqueuer{}
	aqiSvc := service.NewAQIService(waqiClient, stationRepo, readingRepo, rdb, syncer, locationRepo)
	aqiSvc.SetAlertEnqueuer(enq)

	// Run 1: stFail (500) và stDash ("-") bị cô lập, stOK vẫn ingest thành công.
	if _, err := aqiSvc.FetchReadings(ctx); err != nil {
		t.Fatalf("FetchReadings run 1 returned error: %v", err)
	}
	// Run 2 với cùng fixedTS: idempotent, không lỗi, không duplicate row.
	if _, err := aqiSvc.FetchReadings(ctx); err != nil {
		t.Fatalf("FetchReadings run 2 (idempotency) returned error: %v", err)
	}

	var okReadings, failReadings, dashReadings int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM aqi_readings WHERE station_id = $1`, stOK.ID).Scan(&okReadings)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM aqi_readings WHERE station_id = $1`, stFail.ID).Scan(&failReadings)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM aqi_readings WHERE station_id = $1`, stDash.ID).Scan(&dashReadings)
	if okReadings != 1 || failReadings != 0 || dashReadings != 0 {
		t.Fatalf("unexpected reading counts: ok=%d fail=%d dash=%d (want 1,0,0)", okReadings, failReadings, dashReadings)
	}
	if enq.count() < 1 {
		t.Fatalf("expected check_alerts enqueued for stOK, got %d", enq.count())
	}

	// -------------------------------------------------------------------------
	// 4. Cooldown 6h + Redis distributed lock dedup (User 1)
	// -------------------------------------------------------------------------
	p1, a1 := genPushKeys(t)
	if _, err := pushSvc.UpsertSubscription(ctx, user1Claims, service.UpsertPushSubscriptionInput{
		Endpoint:  "https://push.rel.test/u1-ok",
		P256dhKey: p1,
		AuthKey:   a1,
	}); err != nil {
		t.Fatalf("upsert u1 push: %v", err)
	}

	vapidPriv, vapidPub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("gen vapid: %v", err)
	}

	var u1PushCalls, u1EmailCalls atomic.Int32
	pushSender1 := service.NewVAPIDWebPushSender(vapidPub, vapidPriv, "mailto:rel@example.com", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u1PushCalls.Add(1)
		w.WriteHeader(http.StatusCreated)
	})))
	emailSender1 := service.NewResendEmailSender("re_rel", "AQI <alerts@example.com>", "https://resend.rel.test", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u1EmailCalls.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"ok"}`))
	})))

	lock := service.NewRedisAlertLock(rdb)
	notifSvc1 := service.NewNotificationService(pushRepo, alertLogRepo, pushSender1, emailSender1)
	alertSvc1 := service.NewAlertService(stationRepo, readingRepo, locationRepo, alertLogRepo, lock, notifSvc1)

	// 4a. Lock đang bị giữ -> CheckAlerts phải bỏ qua (SkippedLock=true, 0 gửi).
	lockKey := "alert:eval:lock:" + stOK.ID
	held, err := lock.AcquireLock(ctx, lockKey, "s09-pre-lock", 30*time.Second)
	if err != nil || !held {
		t.Fatalf("pre-acquire lock failed: held=%v err=%v", held, err)
	}
	lockedRes, err := alertSvc1.CheckAlerts(ctx, stOK.ID)
	if err != nil {
		t.Fatalf("CheckAlerts while locked: %v", err)
	}
	if !lockedRes.SkippedLock || u1PushCalls.Load() != 0 || u1EmailCalls.Load() != 0 {
		t.Fatalf("expected SkippedLock=true & 0 dispatches while lock held, got res=%+v push=%d email=%d", lockedRes, u1PushCalls.Load(), u1EmailCalls.Load())
	}
	if err := lock.ReleaseLock(ctx, lockKey, "s09-pre-lock"); err != nil {
		t.Fatalf("release lock: %v", err)
	}

	// 4b. Chạy lần 1 -> gửi cả push & email (2 dòng alerts_log).
	if _, err := alertSvc1.CheckAlerts(ctx, stOK.ID); err != nil {
		t.Fatalf("CheckAlerts run 1: %v", err)
	}
	if u1PushCalls.Load() != 1 || u1EmailCalls.Load() != 1 {
		t.Fatalf("expected 1 push & 1 email on run 1, got push=%d email=%d", u1PushCalls.Load(), u1EmailCalls.Load())
	}

	// 4c. Chạy lần 2 ngay lập tức -> bị chặn bởi cooldown 6h (SkippedCooldown=1, vẫn 1 push, 1 email).
	cdRes, err := alertSvc1.CheckAlerts(ctx, stOK.ID)
	if err != nil {
		t.Fatalf("CheckAlerts run 2 (cooldown): %v", err)
	}
	if cdRes.SkippedCooldown != 1 || u1PushCalls.Load() != 1 || u1EmailCalls.Load() != 1 {
		t.Fatalf("cooldown 6h violated: res=%+v push=%d email=%d (want SkippedCooldown=1, 1, 1)", cdRes, u1PushCalls.Load(), u1EmailCalls.Load())
	}

	// -------------------------------------------------------------------------
	// 5. Soft-disable 410 (không retry) + Email retry 1 lần thành công + Partial failure
	// -------------------------------------------------------------------------
	// User 2: Push 410 Gone (soft-disable ngay, 1 attempt) + Email lỗi 500 lần 1, thành công 200 lần 2 (2 attempts).
	user2Claims := authpkg.Claims{Sub: "rel-user-2", Email: "rel2@example.com", Name: "Rel User 2"}
	u2Res, err := healthSvc.UpsertProfile(ctx, user2Claims, service.UpsertHealthProfileInput{
		ConditionType: "asthma", AgeGroup: "adult", SensitivityLevel: "high",
	})
	if err != nil {
		t.Fatalf("upsert u2 profile: %v", err)
	}
	if _, err := locSvc.UpsertByUserAndLabel(ctx, user2Claims, service.UpsertLocationInput{
		Label: "home", Latitude: 21.0289, Longitude: 105.8546, City: &hanoi,
	}); err != nil {
		t.Fatalf("upsert u2 location: %v", err)
	}
	p2, a2 := genPushKeys(t)
	endpointGone := "https://push.rel.test/u2-gone"
	if _, err := pushSvc.UpsertSubscription(ctx, user2Claims, service.UpsertPushSubscriptionInput{
		Endpoint: endpointGone, P256dhKey: p2, AuthKey: a2,
	}); err != nil {
		t.Fatalf("upsert u2 push: %v", err)
	}

	// User 3: Push thành công 201 + Email thất bại cả 2 lần (500, 500) -> partial failure.
	user3Claims := authpkg.Claims{Sub: "rel-user-3", Email: "rel3@example.com", Name: "Rel User 3"}
	u3Res, err := healthSvc.UpsertProfile(ctx, user3Claims, service.UpsertHealthProfileInput{
		ConditionType: "asthma", AgeGroup: "adult", SensitivityLevel: "high",
	})
	if err != nil {
		t.Fatalf("upsert u3 profile: %v", err)
	}
	if _, err := locSvc.UpsertByUserAndLabel(ctx, user3Claims, service.UpsertLocationInput{
		Label: "home", Latitude: 21.0291, Longitude: 105.8543, City: &hanoi,
	}); err != nil {
		t.Fatalf("upsert u3 location: %v", err)
	}
	p3, a3 := genPushKeys(t)
	endpointU3 := "https://push.rel.test/u3-ok"
	if _, err := pushSvc.UpsertSubscription(ctx, user3Claims, service.UpsertPushSubscriptionInput{
		Endpoint: endpointU3, P256dhKey: p3, AuthKey: a3,
	}); err != nil {
		t.Fatalf("upsert u3 push: %v", err)
	}

	var u2GoneCalls, u3PushCalls, u2EmailCalls, u3EmailCalls atomic.Int32
	pushSender2 := service.NewVAPIDWebPushSender(vapidPub, vapidPriv, "mailto:rel@example.com", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/u2-gone") {
			u2GoneCalls.Add(1)
			w.WriteHeader(http.StatusGone)
			return
		}
		u3PushCalls.Add(1)
		w.WriteHeader(http.StatusCreated)
	})))
	emailSender2 := service.NewResendEmailSender("re_rel", "AQI <alerts@example.com>", "https://resend.rel.test", inMemoryHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			To []string `json:"to"`
		}
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		body := string(buf[:n])
		_ = payload
		if strings.Contains(body, "rel2@example.com") {
			attempt := u2EmailCalls.Add(1)
			if attempt == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"u2-retry-ok"}`))
			return
		}
		if strings.Contains(body, "rel3@example.com") {
			u3EmailCalls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})))

	notifSvc2 := service.NewNotificationService(pushRepo, alertLogRepo, pushSender2, emailSender2)
	alertSvc2 := service.NewAlertService(stationRepo, readingRepo, locationRepo, alertLogRepo, lock, notifSvc2)

	// User 1 vẫn đang trong cooldown 6h, nên chỉ User 2 và User 3 được xử lý.
	if _, err := alertSvc2.CheckAlerts(ctx, stOK.ID); err != nil {
		t.Fatalf("CheckAlerts recovery run: %v", err)
	}

	// Verify User 2: Push 410 gọi đúng 1 lần (no retry) & soft-disabled trong DB; Email gọi đúng 2 lần (retry 1 lần thành công).
	if u2GoneCalls.Load() != 1 {
		t.Fatalf("u2 410 push calls = %d, want 1 (no retry on 410)", u2GoneCalls.Load())
	}
	if u2EmailCalls.Load() != 2 {
		t.Fatalf("u2 email calls = %d, want 2 (1 retry after 500)", u2EmailCalls.Load())
	}
	var u2PushActive bool
	var u2LastFailed *time.Time
	if err := db.QueryRowContext(ctx, `SELECT is_active, last_failed_at FROM push_subscriptions WHERE endpoint = $1`, endpointGone).Scan(&u2PushActive, &u2LastFailed); err != nil {
		t.Fatalf("query u2 push sub: %v", err)
	}
	if u2PushActive || u2LastFailed == nil {
		t.Fatalf("expected u2 push subscription soft-disabled (is_active=false, last_failed_at!=nil), got active=%v last_failed=%v", u2PushActive, u2LastFailed)
	}

	// Verify User 3: Push thành công (1 call), Email thất bại cả 2 lần (2 calls) -> partial failure logs: web_push=sent, email=failed.
	if u3PushCalls.Load() != 1 || u3EmailCalls.Load() != 2 {
		t.Fatalf("u3 calls: push=%d email=%d (want 1, 2)", u3PushCalls.Load(), u3EmailCalls.Load())
	}
	var u2EmailStatus, u3PushStatus, u3EmailStatus string
	_ = db.QueryRowContext(ctx, `SELECT status FROM alerts_log WHERE user_id = $1 AND channel = 'email'`, u2Res.Profile.UserID).Scan(&u2EmailStatus)
	_ = db.QueryRowContext(ctx, `SELECT status FROM alerts_log WHERE user_id = $1 AND channel = 'web_push'`, u3Res.Profile.UserID).Scan(&u3PushStatus)
	_ = db.QueryRowContext(ctx, `SELECT status FROM alerts_log WHERE user_id = $1 AND channel = 'email'`, u3Res.Profile.UserID).Scan(&u3EmailStatus)
	if u2EmailStatus != "sent" || u3PushStatus != "sent" || u3EmailStatus != "failed" {
		t.Fatalf("unexpected alert statuses: u2_email=%q u3_push=%q u3_email=%q (want sent, sent, failed)",
			u2EmailStatus, u3PushStatus, u3EmailStatus)
	}

	t.Logf("S09-T04 Reliability verified: tx_ok=true concurrent_loc=1 reading_idempotent=1 u1_cooldown_ok=true u2_410_disabled=true u2_email_retry_sent=true u3_partial_push_sent_email_failed=true")
}
