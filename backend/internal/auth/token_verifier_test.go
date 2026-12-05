package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

// TestTokenVerifier_ClerkWellKnownJWKS xác nhận JWKSClient & TokenVerifier xác thực
// chuẩn JWT RS256 từ endpoint /.well-known/jwks.json của Clerk.
func TestTokenVerifier_ClerkWellKnownJWKS(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk from pubkey: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "clerk-kid-1")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, "sig")

	set := jwk.NewSet()
	_ = set.AddKey(pubJWK)
	jwksJSON, err := json.Marshal(set)
	if err != nil {
		t.Fatalf("marshal jwks: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/jwks.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(jwksJSON)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	jwksURL := srv.URL + "/.well-known/jwks.json"
	issuer := srv.URL

	tok, err := jwt.NewBuilder().
		Issuer(issuer).
		Subject("user_2clerkTestSub123").
		IssuedAt(time.Now().Add(-time.Minute)).
		Expiration(time.Now().Add(time.Hour)).
		Claim("email", "clerk-user@example.com").
		Claim("name", "Clerk Tester").
		Build()
	if err != nil {
		t.Fatalf("build jwt: %v", err)
	}
	privJWK, err := jwk.FromRaw(privKey)
	if err != nil {
		t.Fatalf("jwk from privkey: %v", err)
	}
	_ = privJWK.Set(jwk.KeyIDKey, "clerk-kid-1")
	rawTok, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, privJWK))
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}

	verifier := NewTokenVerifier(issuer, NewJWKSClient(jwksURL))
	claims, err := verifier.VerifyAccessToken(context.Background(), string(rawTok))
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.Sub != "user_2clerkTestSub123" || claims.Email != "clerk-user@example.com" || claims.Name != "Clerk Tester" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
