package waqi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type failingRoundTripper struct {
	err error
}

func (f failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

// TestClient_TransportErrorDoesNotLeakToken đảm bảo lỗi HTTP transport không làm rò rỉ
// WAQI_API_TOKEN (nằm trên query string) vào chuỗi error khi worker ghi log.
func TestClient_TransportErrorDoesNotLeakToken(t *testing.T) {
	const secretToken = "super-secret-waqi-token-999"
	c := NewClient(secretToken, "https://api.waqi.info")
	c.SetHTTPClient(&http.Client{
		Transport: failingRoundTripper{err: errors.New("dial tcp: connection refused")},
	})

	if _, err := c.FetchStationFeed(context.Background(), "12345"); err == nil {
		t.Fatalf("expected error from FetchStationFeed")
	} else if strings.Contains(err.Error(), secretToken) {
		t.Fatalf("FetchStationFeed error leaked raw WAQI token: %v", err)
	}

	if _, err := c.FetchStationsInBounds(context.Background(), 20.8, 105.6, 21.2, 106.0); err == nil {
		t.Fatalf("expected error from FetchStationsInBounds")
	} else if strings.Contains(err.Error(), secretToken) {
		t.Fatalf("FetchStationsInBounds error leaked raw WAQI token: %v", err)
	}
}
