package qbittorrent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRetry_5xxSuccess(t *testing.T) {
	// Server that returns 503 twice then 200.
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]Torrent{})
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 3)
	client.bypassAuth = true

	_, err := client.GetTorrents("all")
	if err != nil {
		t.Fatalf("unexpected error after retries: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
}

func TestRetry_4xxNotRetried(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 3)
	client.bypassAuth = true

	_, err := client.GetTorrents("all")
	if err == nil {
		t.Fatal("expected an error for 403")
	}
	if attempts != 1 {
		t.Fatalf("expected 1 attempt (no retry on 4xx), got %d", attempts)
	}
}

func TestRetry_ZeroRetries(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	_, err := client.GetTorrents("all")
	if err == nil {
		t.Fatal("expected an error with 0 retries")
	}
	if attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", attempts)
	}
}

// TestRetry_NetworkErrorWithRecovery uses a custom transport that
// fails the first N calls, then delegates to the real server.
func TestRetry_NetworkErrorWithRecovery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]Torrent{})
	}))
	defer srv.Close()

	failCount := 0
	failingRT := &failRoundTripper{
		fails:     2,
		failCount: &failCount,
		real:      srv.Client().Transport,
	}

	client := &Client{
		baseURL:    srv.URL,
		bypassAuth: true,
		httpClient: &http.Client{Transport: failingRT},
		retry:      2,
		retryWait:  1, // nanoseconds — effectively instant
	}

	_, err := client.GetTorrents("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if failCount != 3 { // 2 failures + 1 success
		t.Fatalf("expected 3 RT calls (2 fails + 1 success), got %d", failCount)
	}
}

// failRoundTripper returns a transport error for the first `fails` calls,
// then delegates to the real transport.
type failRoundTripper struct {
	fails     int
	failCount *int
	real      http.RoundTripper
}

func (rt *failRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	*rt.failCount++
	if *rt.failCount <= rt.fails {
		return nil, &testNetworkError{}
	}
	return rt.real.RoundTrip(req)
}

type testNetworkError struct{}

func (e *testNetworkError) Error() string   { return "simulated network error" }
func (e *testNetworkError) Timeout() bool   { return false }
func (e *testNetworkError) Temporary() bool { return true }
