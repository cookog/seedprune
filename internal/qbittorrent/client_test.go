package qbittorrent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

// --- Incremental sync (rid) tests ---

func TestGetServerState_FirstCallReturnsFullState(t *testing.T) {
	rid := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"rid":%d,"full_update":true,"server_state":{"free_space_on_disk":50000000000}}`, rid)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	state, err := client.GetServerState()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.FreeSpaceOnDisk != 50000000000 {
		t.Fatalf("expected 50000000000, got %d", state.FreeSpaceOnDisk)
	}
	if client.lastRid != 1 {
		t.Fatalf("expected lastRid=1, got %d", client.lastRid)
	}
}

func TestGetServerState_SecondCallNoChangesUsesCache(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if callCount == 1 {
			// First call: full update with server_state.
			json.NewEncoder(w).Encode(map[string]interface{}{
				"rid":          callCount,
				"full_update":  true,
				"server_state": map[string]interface{}{"free_space_on_disk": 10000000000},
			})
		} else {
			// Subsequent call: no changes, just rid.
			fmt.Fprintf(w, `{"rid":%d}`, callCount)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	// First call — should get the server state.
	state, err := client.GetServerState()
	if err != nil {
		t.Fatalf("first call: unexpected error: %v", err)
	}
	if state.FreeSpaceOnDisk != 10000000000 {
		t.Fatalf("first call: expected 10000000000, got %d", state.FreeSpaceOnDisk)
	}

	// Second call — server returns no changes, cached state returned.
	state, err = client.GetServerState()
	if err != nil {
		t.Fatalf("second call: unexpected error: %v", err)
	}
	if state.FreeSpaceOnDisk != 10000000000 {
		t.Fatalf("second call: expected cached 10000000000, got %d", state.FreeSpaceOnDisk)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls, got %d", callCount)
	}
}

func TestGetServerState_ChangedStateUpdatesCache(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if callCount == 1 {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"rid":          callCount,
				"full_update":  true,
				"server_state": map[string]interface{}{"free_space_on_disk": 10000000000},
			})
		} else {
			// Incremental update: only server_state changed.
			json.NewEncoder(w).Encode(map[string]interface{}{
				"rid":          callCount,
				"server_state": map[string]interface{}{"free_space_on_disk": 5000000000},
			})
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	// First call.
	state, _ := client.GetServerState()
	if state.FreeSpaceOnDisk != 10000000000 {
		t.Fatalf("first call: expected 10000000000, got %d", state.FreeSpaceOnDisk)
	}

	// Second call — server_state changed.
	state, err := client.GetServerState()
	if err != nil {
		t.Fatalf("second call: unexpected error: %v", err)
	}
	if state.FreeSpaceOnDisk != 5000000000 {
		t.Fatalf("second call: expected updated 5000000000, got %d", state.FreeSpaceOnDisk)
	}
}

func TestGetServerState_BeforeFirstCallReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return just rid, no server_state — simulating a call where
		// server_state was never sent (edge case).
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"rid":1}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	_, err := client.GetServerState()
	if err == nil {
		t.Fatal("expected error when no server state available")
	}
}

// --- 403 re-login tests ---

func TestRetry_403TriggersReLogin(t *testing.T) {
	const freshSID = "fresh-sid-123"
	infoCalls, loginCalls := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			loginCalls++
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: freshSID})
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "Ok.")
		case "/api/v2/torrents/info":
			infoCalls++
			c, _ := r.Cookie("SID")
			if c == nil || c.Value != freshSID {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode([]Torrent{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "admin", "pass", false, 30*time.Second, 2)
	client.retryWait = time.Nanosecond
	client.sid = "stale-sid" // simulate an existing (now stale) session

	_, err := client.GetTorrents("all")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if infoCalls != 2 {
		t.Errorf("expected 2 info calls (403 then success), got %d", infoCalls)
	}
	if loginCalls != 1 {
		t.Errorf("expected exactly 1 re-login, got %d", loginCalls)
	}
	if client.sid != freshSID {
		t.Errorf("expected sid=%q after re-login, got %q", freshSID, client.sid)
	}
}

func TestRetry_403AfterReLoginStillFails(t *testing.T) {
	infoCalls, loginCalls := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			loginCalls++
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "another-sid"})
			w.WriteHeader(http.StatusOK)
		default:
			infoCalls++
			w.WriteHeader(http.StatusForbidden) // always unauthorized
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "admin", "pass", false, 30*time.Second, 2)
	client.retryWait = time.Nanosecond
	client.sid = "stale-sid"

	_, err := client.GetTorrents("all")
	if err == nil {
		t.Fatal("expected error when 403 persists after re-login")
	}
	if infoCalls != 2 {
		t.Errorf("expected 2 info calls, got %d", infoCalls)
	}
	if loginCalls != 1 {
		t.Errorf("expected exactly 1 re-login (no repeated logins), got %d", loginCalls)
	}
}

func TestRetry_5xxExhausted(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 2)
	client.bypassAuth = true
	client.retryWait = time.Nanosecond

	_, err := client.GetTorrents("all")
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts (1 + 2 retries), got %d", attempts)
	}
	if !strings.Contains(err.Error(), "after 2 retries") {
		t.Errorf("expected error to mention exhausted retries, got: %v", err)
	}
}

// TestGetServerState_RidIncrements verifies the incremental-sync rid is sent
// as a query parameter and advances with each response.
func TestGetServerState_RidIncrements(t *testing.T) {
	rids := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rids = append(rids, r.URL.Query().Get("rid"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"rid":1,"full_update":true,"server_state":{"free_space_on_disk":42}}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "", false, 30*time.Second, 0)
	client.bypassAuth = true

	if _, err := client.GetServerState(); err != nil {
		t.Fatalf("first call: %v", err)
	}
	if _, err := client.GetServerState(); err != nil {
		t.Fatalf("second call: %v", err)
	}

	if len(rids) != 2 || rids[0] != "0" || rids[1] != "1" {
		t.Errorf("expected rid sequence [0 1], got %v", rids)
	}
}
