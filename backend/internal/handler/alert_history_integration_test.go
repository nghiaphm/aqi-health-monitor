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
	"aqi-health-monitor/backend/internal/repository"
	"aqi-health-monitor/backend/internal/service"
)

// TestAlertHistory_HTTP_DBIntegration kiểm thử end-to-end GET /api/v1/alerts:
// CORS -> Auth (RS256 JWT/JWKS) -> AlertHandler -> AlertHistoryService -> AlertLogRepo -> PostgreSQL 16.
func TestAlertHistory_HTTP_DBIntegration(t *testing.T) {
	dsn := os.Getenv("AQI_TEST_DSN")
	if dsn == "" {
		t.Skip("AQI_TEST_DSN not set; skipping Alerts History HTTP + DB integration test")
	}

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(&privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk from pub: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "alerts-kid-1")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")
	jwksPayload, err := json.Marshal(map[string]any{"keys": []jwk.Key{pubJWK}})
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	const realmPath = "/realms/alerts-test"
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
		_ = privJWK.Set(jwk.KeyIDKey, "alerts-kid-1")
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
	alertLogRepo := repository.NewAlertLogRepo(db)
	syncer := service.NewUserSyncer(userRepo, profileRepo, thresholdRepo, locationRepo)

	userA, err := syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "alerts-int-user-a", Email: "a@example.com"})
	if err != nil {
		t.Fatalf("create userA: %v", err)
	}
	userB, err := syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "alerts-int-user-b", Email: "b@example.com"})
	if err != nil {
		t.Fatalf("create userB: %v", err)
	}
	_, err = syncer.FindOrCreate(ctx, authpkg.Claims{Sub: "alerts-int-user-empty", Email: "empty@example.com"})
	if err != nil {
		t.Fatalf("create userEmpty: %v", err)
	}

	hanoi := "Hà Nội"
	locA, err := locationRepo.UpsertByUserAndLabel(ctx, userA.ID, "current", 21.0285, 105.8542, &hanoi)
	if err != nil {
		t.Fatalf("upsert locA: %v", err)
	}
	st, err := stationRepo.UpsertByWAQIID(ctx, "9801", "Trạm Alerts Integration", 21.0290, 105.8545, &hanoi)
	if err != nil {
		t.Fatalf("upsert station: %v", err)
	}

	tOld := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	tMid := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

	// Seed 3 records cho userA (gồm sent + failed, web_push + email, có & không có location_id)
	// và 1 record cho userB để kiểm tra per-user isolation.
	seedQuery := `
		INSERT INTO alerts_log (user_id, station_id, location_id, aqi_value, channel, sent_at, status)
		VALUES
			($1, $2, $3, 172, 'web_push', $4, 'sent'),
			($1, $2, $3, 155, 'email',    $5, 'failed'),
			($1, $2, NULL, 120, 'email',  $6, 'sent'),
			($7, $2, NULL, 210, 'web_push', $4, 'sent')
	`
	if _, err := db.ExecContext(ctx, seedQuery, userA.ID, st.ID, locA.ID, tNew, tMid, tOld, userB.ID); err != nil {
		t.Fatalf("seed alerts_log: %v", err)
	}

	var countBefore int
	if err := db.GetContext(ctx, &countBefore, `SELECT COUNT(*) FROM alerts_log`); err != nil {
		t.Fatalf("count before: %v", err)
	}

	alertSvc := service.NewAlertHistoryService(syncer, alertLogRepo)
	alertHandler := handler.NewAlertHandler(alertSvc)

	verifier := authpkg.NewTokenVerifier(issuer, authpkg.NewJWKSClient(issuer+"/protocol/openid-connect/certs"))
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/alerts", mwpkg.Auth(verifier, http.HandlerFunc(alertHandler.List)))
	srv := httptest.NewServer(mwpkg.CORS("http://localhost:3000", mux))
	defer srv.Close()

	tokenA := signJWT("alerts-int-user-a", "a@example.com")
	tokenEmpty := signJWT("alerts-int-user-empty", "empty@example.com")

	doGet := func(path, token string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatalf("new req: %v", err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("do req %s: %v", path, err)
		}
		return resp
	}

	// 1. Unauthorized without token
	unauth := doGet("/api/v1/alerts", "")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.StatusCode)
	}

	// 2. UserA default: chỉ thấy 3 record của UserA (không thấy record AQI 210 của UserB), sắp xếp sent_at DESC
	respA := doGet("/api/v1/alerts", tokenA)
	defer respA.Body.Close()
	if respA.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", respA.StatusCode)
	}
	var bodyA struct {
		Items []struct {
			AQI      int    `json:"aqi"`
			Level    string `json:"level"`
			Channel  string `json:"channel"`
			Status   string `json:"status"`
			Location *struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"location"`
		} `json:"items"`
		Pagination struct {
			Total   int  `json:"total"`
			HasMore bool `json:"has_more"`
		} `json:"pagination"`
	}
	if err := json.NewDecoder(respA.Body).Decode(&bodyA); err != nil {
		t.Fatalf("decode bodyA: %v", err)
	}
	if bodyA.Pagination.Total != 3 || bodyA.Pagination.HasMore || len(bodyA.Items) != 3 {
		t.Fatalf("expected 3 isolated items for userA, got %+v", bodyA)
	}
	if bodyA.Items[0].AQI != 172 || bodyA.Items[0].Status != "sent" || bodyA.Items[0].Location == nil {
		t.Errorf("unexpected item 0: %+v", bodyA.Items[0])
	}
	if bodyA.Items[1].AQI != 155 || bodyA.Items[1].Status != "failed" || bodyA.Items[1].Channel != "email" {
		t.Errorf("unexpected item 1: %+v", bodyA.Items[1])
	}
	if bodyA.Items[2].AQI != 120 || bodyA.Items[2].Level != "unhealthy_sensitive" || bodyA.Items[2].Location != nil {
		t.Errorf("unexpected item 2 (expected null location): %+v", bodyA.Items[2])
	}

	// 3. Filter status=failed & pagination limit=1
	respFailed := doGet("/api/v1/alerts?status=failed&channel=email", tokenA)
	defer respFailed.Body.Close()
	var bodyFailed struct {
		Items      []map[string]any `json:"items"`
		Pagination struct {
			Total   int  `json:"total"`
			HasMore bool `json:"has_more"`
		} `json:"pagination"`
	}
	if err := json.NewDecoder(respFailed.Body).Decode(&bodyFailed); err != nil {
		t.Fatalf("decode failed filter: %v", err)
	}
	if bodyFailed.Pagination.Total != 1 || len(bodyFailed.Items) != 1 {
		t.Fatalf("expected 1 failed email alert, got %+v", bodyFailed)
	}

	respPage := doGet("/api/v1/alerts?limit=1&offset=0", tokenA)
	defer respPage.Body.Close()
	var bodyPage struct {
		Items      []map[string]any `json:"items"`
		Pagination struct {
			Total   int  `json:"total"`
			HasMore bool `json:"has_more"`
		} `json:"pagination"`
	}
	if err := json.NewDecoder(respPage.Body).Decode(&bodyPage); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if len(bodyPage.Items) != 1 || bodyPage.Pagination.Total != 3 || !bodyPage.Pagination.HasMore {
		t.Fatalf("expected paginated has_more=true, got %+v", bodyPage)
	}

	// 4. Empty user -> 200 OK with items: []
	respEmpty := doGet("/api/v1/alerts", tokenEmpty)
	defer respEmpty.Body.Close()
	if respEmpty.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for empty user, got %d", respEmpty.StatusCode)
	}
	var rawEmpty map[string]any
	if err := json.NewDecoder(respEmpty.Body).Decode(&rawEmpty); err != nil {
		t.Fatalf("decode empty: %v", err)
	}
	items, ok := rawEmpty["items"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("expected JSON items: [], got %#v", rawEmpty["items"])
	}

	// 5. Read-only guarantee: số bản ghi alerts_log không đổi sau khi đọc
	var countAfter int
	if err := db.GetContext(ctx, &countAfter, `SELECT COUNT(*) FROM alerts_log`); err != nil {
		t.Fatalf("count after: %v", err)
	}
	if countAfter != countBefore {
		t.Fatalf("expected read-only alerts_log count %d, got %d", countBefore, countAfter)
	}
}
