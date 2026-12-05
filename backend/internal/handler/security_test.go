package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"

	authpkg "aqi-health-monitor/backend/internal/auth"
	mwpkg "aqi-health-monitor/backend/internal/middleware"
)

type secTestOIDC struct {
	issuer   string
	privKey  *rsa.PrivateKey
	kid      string
	verifier *authpkg.TokenVerifier
	cleanup  func()
}

func newSecTestOIDC(t *testing.T) *secTestOIDC {
	t.Helper()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk from pubkey: %v", err)
	}
	const kid = "s09-t03-kid"
	_ = pubJWK.Set(jwk.KeyIDKey, kid)
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")

	set := jwk.NewSet()
	_ = set.AddKey(pubJWK)
	jwksJSON, err := json.Marshal(set)
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	var issuer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/s09-sec/protocol/openid-connect/certs" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(jwksJSON)
			return
		}
		http.NotFound(w, r)
	}))
	issuer = srv.URL + "/realms/s09-sec"

	jwksClient := authpkg.NewJWKSClient(issuer + "/protocol/openid-connect/certs")
	verifier := authpkg.NewTokenVerifier(issuer, jwksClient)

	return &secTestOIDC{
		issuer:   issuer,
		privKey:  privKey,
		kid:      kid,
		verifier: verifier,
		cleanup:  srv.Close,
	}
}

func (o *secTestOIDC) signToken(t *testing.T, key *rsa.PrivateKey, iss, sub string, exp time.Time) string {
	t.Helper()
	b := jwt.NewBuilder().
		Issuer(iss).
		IssuedAt(time.Now().Add(-1*time.Minute)).
		Expiration(exp).
		Claim("email", "sec@example.com").
		Claim("name", "Security Tester")
	if sub != "" {
		b = b.Subject(sub)
	}
	tok, err := b.Build()
	if err != nil {
		t.Fatalf("build jwt: %v", err)
	}
	privJWK, err := jwk.FromRaw(key)
	if err != nil {
		t.Fatalf("jwk from privkey: %v", err)
	}
	_ = privJWK.Set(jwk.KeyIDKey, o.kid)
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, privJWK))
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return string(signed)
}

func assertErrorJSON(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body.String())
	}
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode error json: %v (raw: %s)", err, rec.Body.String())
	}
	if env.Error.Code != wantCode {
		t.Fatalf("error.code = %q, want %q", env.Error.Code, wantCode)
	}
	if strings.TrimSpace(env.Error.Message) == "" {
		t.Fatalf("error.message must not be empty")
	}
}

// TestSecurity_JWTAuthMatrix_AllEndpoints kiểm tra đủ 8 endpoint bảo vệ trong cmd/api
// trước các trường hợp thiếu/sai/hết hạn/sai-issuer/sai-chữ-ký/thiếu-sub JWT (S09-T03).
func TestSecurity_JWTAuthMatrix_AllEndpoints(t *testing.T) {
	oidc := newSecTestOIDC(t)
	defer oidc.cleanup()

	untrustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate untrusted key: %v", err)
	}

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux := http.NewServeMux()
	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/me"},
		{http.MethodPost, "/api/v1/health-profile"},
		{http.MethodPost, "/api/v1/locations"},
		{http.MethodGet, "/api/v1/aqi/current"},
		{http.MethodGet, "/api/v1/aqi/history"},
		{http.MethodPost, "/api/v1/push-subscriptions"},
		{http.MethodDelete, "/api/v1/push-subscriptions"},
		{http.MethodGet, "/api/v1/alerts"},
	}
	for _, ep := range endpoints {
		mux.Handle(ep.method+" "+ep.path, mwpkg.Auth(oidc.verifier, okHandler))
	}

	authCases := []struct {
		name   string
		header string
	}{
		{name: "missing_header", header: ""},
		{name: "basic_scheme", header: "Basic dXNlcjpwYXNz"},
		{name: "empty_bearer", header: "Bearer "},
		{name: "malformed_jwt", header: "Bearer not-a-valid-jwt"},
		{name: "untrusted_rsa_key", header: "Bearer " + oidc.signToken(t, untrustedKey, oidc.issuer, "user-1", time.Now().Add(time.Hour))},
		{name: "expired_jwt", header: "Bearer " + oidc.signToken(t, oidc.privKey, oidc.issuer, "user-1", time.Now().Add(-5*time.Minute))},
		{name: "wrong_issuer", header: "Bearer " + oidc.signToken(t, oidc.privKey, "http://evil.issuer/realms/fake", "user-1", time.Now().Add(time.Hour))},
		{name: "missing_sub", header: "Bearer " + oidc.signToken(t, oidc.privKey, oidc.issuer, "", time.Now().Add(time.Hour))},
	}

	for _, ep := range endpoints {
		for _, tc := range authCases {
			t.Run(ep.method+"_"+ep.path+"_"+tc.name, func(t *testing.T) {
				req := httptest.NewRequest(ep.method, ep.path, nil)
				if tc.header != "" {
					req.Header.Set("Authorization", tc.header)
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				assertErrorJSON(t, rec, http.StatusUnauthorized, "UNAUTHORIZED")
			})
		}
	}
}

// TestSecurity_InputValidationBoundaries kiểm tra biên validation trên các handler chính
// (không cần DB vì lỗi biên phải bị chặn trước khi xuống service/repository).
func TestSecurity_InputValidationBoundaries(t *testing.T) {
	oidc := newSecTestOIDC(t)
	defer oidc.cleanup()
	validToken := oidc.signToken(t, oidc.privKey, oidc.issuer, "sec-boundary-user", time.Now().Add(time.Hour))

	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/health-profile", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewHealthProfileHandler(nil).Upsert)))
	mux.Handle("POST /api/v1/locations", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewLocationHandler(nil).Upsert)))
	mux.Handle("GET /api/v1/aqi/current", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAQIHandler(nil).GetCurrent)))
	mux.Handle("GET /api/v1/aqi/history", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAQIHandler(nil).GetHistory)))
	mux.Handle("POST /api/v1/push-subscriptions", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewPushHandler(nil).Upsert)))
	mux.Handle("DELETE /api/v1/push-subscriptions", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewPushHandler(nil).Deactivate)))
	mux.Handle("GET /api/v1/alerts", mwpkg.Auth(oidc.verifier, http.HandlerFunc(NewAlertHandler(nil).List)))

	cases := []struct {
		name       string
		method     string
		target     string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "health_profile_invalid_json",
			method:     http.MethodPost,
			target:     "/api/v1/health-profile",
			body:       "{bad",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "health_profile_threshold_49_rejected_not_clamped",
			method:     http.MethodPost,
			target:     "/api/v1/health-profile",
			body:       `{"condition_type":"asthma","age_group":"adult","sensitivity_level":"high","custom_threshold_aqi":49}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "THRESHOLD_TOO_LOW",
		},
		{
			name:       "health_profile_threshold_0_rejected",
			method:     http.MethodPost,
			target:     "/api/v1/health-profile",
			body:       `{"condition_type":"none","age_group":"adult","custom_threshold_aqi":0}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "THRESHOLD_TOO_LOW",
		},
		{
			name:       "health_profile_threshold_501_rejected",
			method:     http.MethodPost,
			target:     "/api/v1/health-profile",
			body:       `{"condition_type":"none","age_group":"adult","custom_threshold_aqi":501}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "health_profile_threshold_negative_rejected",
			method:     http.MethodPost,
			target:     "/api/v1/health-profile",
			body:       `{"condition_type":"none","age_group":"adult","custom_threshold_aqi":-1}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "location_invalid_label",
			method:     http.MethodPost,
			target:     "/api/v1/locations",
			body:       `{"label":"work","latitude":21.02,"longitude":105.85}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "location_lat_out_of_range",
			method:     http.MethodPost,
			target:     "/api/v1/locations",
			body:       `{"label":"home","latitude":90.01,"longitude":105.85}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "location_lng_out_of_range",
			method:     http.MethodPost,
			target:     "/api/v1/locations",
			body:       `{"label":"home","latitude":21.02,"longitude":-180.01}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "location_city_too_long",
			method:     http.MethodPost,
			target:     "/api/v1/locations",
			body:       `{"label":"home","latitude":21.02,"longitude":105.85,"city":"` + strings.Repeat("a", 101) + `"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "aqi_current_sqli_location_id",
			method:     http.MethodGet,
			target:     "/api/v1/aqi/current?location_id='OR1=1--",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "aqi_history_invalid_range",
			method:     http.MethodGet,
			target:     "/api/v1/aqi/history?range=365d",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "push_upsert_http_not_https",
			method:     http.MethodPost,
			target:     "/api/v1/push-subscriptions",
			body:       `{"endpoint":"http://insecure.push/sub","p256dh_key":"BOr7_valid","auth_key":"auth_valid"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "push_delete_http_not_https",
			method:     http.MethodDelete,
			target:     "/api/v1/push-subscriptions",
			body:       `{"endpoint":"http://insecure.push/sub"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "alerts_limit_zero",
			method:     http.MethodGet,
			target:     "/api/v1/alerts?limit=0",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "alerts_limit_exceeds_max",
			method:     http.MethodGet,
			target:     "/api/v1/alerts?limit=101",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
		{
			name:       "alerts_negative_offset",
			method:     http.MethodGet,
			target:     "/api/v1/alerts?offset=-1",
			wantStatus: http.StatusBadRequest,
			wantCode:   "VALIDATION_ERROR",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+validToken)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			assertErrorJSON(t, rec, tc.wantStatus, tc.wantCode)
		})
	}
}

// TestSecurity_CORS_BlocksDisallowedOrigin xác nhận CORS không phát Access-Control-Allow-Origin
// cho origin ngoài whitelist.
func TestSecurity_CORS_BlocksDisallowedOrigin(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := mwpkg.CORS("http://localhost:3000", inner)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/me", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}
}
