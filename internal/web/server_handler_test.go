package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/sessions"
)

func TestServerHandlerServesStatsWithoutAuth(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	server := NewServerWithAuth(dataFile, "eth0", 0.8, 1024, true, &AuthManager{})
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if body["threshold"] != 0.8 {
		t.Fatalf("threshold = %v, want 0.8", body["threshold"])
	}
	if body["volume"] != float64(1024) {
		t.Fatalf("volume = %v, want 1024", body["volume"])
	}
}

func TestServerHandlerRedirectsToLoginWhenAuthEnabled(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "traffic.json")
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}
	server := NewServerWithAuth(dataFile, "eth0", 0.8, 1024, true, auth)
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if location := rec.Header().Get("Location"); location != "/login" {
		t.Fatalf("redirect location = %q, want %q", location, "/login")
	}
}

func TestServerCloseIsSafeBeforeAndAfterBroadcastStart(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})

	done := make(chan struct{})
	go func() {
		server.Close()
		server.startBroadcastLoop()
		server.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("server.Close blocked")
	}
}

func TestServerHandlerServesEmbeddedAssets(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/assets/login.css", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/css") {
		t.Fatalf("content-type = %q, want css", got)
	}
}

func TestServerHandlerServesEmbeddedResources(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/resources/site.webmanifest", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("resource response body is empty")
	}
}
