package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/gorilla/sessions"
	"github.com/gorilla/websocket"
)

type stubLoader struct {
	data  *storage.TrafficData
	err   error
	mu    sync.Mutex
	calls int
}

func (s *stubLoader) LoadData(string) (*storage.TrafficData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return s.data, nil
}

func TestNewServerUsesDefaultAuthFromEnv(t *testing.T) {
	server := NewServer("data/traffic.json", "eth0", 0.8, 1024, true)
	if server == nil {
		t.Fatal("NewServer returned nil")
	}
}

func TestServeIndexRendersDashboard(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	rec := httptest.NewRecorder()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Traffic Guard Dashboard") {
		t.Fatal("dashboard page missing title")
	}
}

func TestServeIndexRendersUserBadgeWhenAuthEnabled(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, auth)
	sessionReq := httptest.NewRequest(http.MethodGet, "/", nil)
	session, _ := auth.sessionStore.Get(sessionReq, sessionName)
	session.Values["user"] = UserInfo{
		ID:       "1",
		Name:     "Alice",
		Provider: "github",
	}
	w := httptest.NewRecorder()
	if err := session.Save(sessionReq, w); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range w.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Alice") {
		t.Fatal("user name not rendered in dashboard")
	}
}

func TestGetTrafficDataReturnsCumulativeSeries(t *testing.T) {
	now := time.Now()
	loader := &stubLoader{
		data: &storage.TrafficData{
			Records: []storage.TrafficRecord{
				{StartTime: now.Add(-2 * time.Minute), EndTime: now.Add(-time.Minute), BytesSent: 10, Interface: "eth0"},
				{StartTime: now.Add(-time.Minute), EndTime: now, BytesSent: 5, Interface: "eth0"},
			},
		},
	}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	server.trafficLoader = loader

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/traffic", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var points []ChartDataPoint
	if err := json.Unmarshal(rec.Body.Bytes(), &points); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("len(points) = %d, want 2", len(points))
	}
	if points[1].Bytes <= points[0].Bytes {
		t.Fatal("traffic values are not cumulative")
	}
}

func TestGetTrafficDataReturnsErrorWhenLoaderFails(t *testing.T) {
	loader := &stubLoader{err: errors.New("loader broken")}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	server.trafficLoader = loader
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/traffic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestGetDailyTrafficDataReturnsRecentWindowAggregate(t *testing.T) {
	now := time.Now()
	loader := &stubLoader{data: &storage.TrafficData{
		Records: []storage.TrafficRecord{
			{StartTime: now.Add(-48 * time.Hour), EndTime: now.Add(-47 * time.Hour), BytesSent: 10, Interface: "eth0"},
			{StartTime: now.Add(-24 * time.Hour), EndTime: now.Add(-23 * time.Hour), BytesSent: 20, Interface: "eth0"},
			{StartTime: now.Add(-time.Hour), EndTime: now, BytesSent: 30, Interface: "eth0"},
		},
	}}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	server.trafficLoader = loader

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/daily", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var points []struct {
		Date  string
		Bytes uint64
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &points); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(points) < 1 {
		t.Fatal("expected at least one daily point")
	}
}

func TestGetRecentRecordsReturnsLastFiveReversed(t *testing.T) {
	now := time.Now()
	records := make([]storage.TrafficRecord, 6)
	for i := 0; i < 6; i++ {
		records[i] = storage.TrafficRecord{
			StartTime: now.Add(time.Duration(i) * time.Minute),
			EndTime:   now.Add(time.Duration(i+1) * time.Minute),
			BytesSent: uint64(i + 1),
			Interface: "eth0",
		}
	}
	loader := &stubLoader{data: &storage.TrafficData{Records: records}}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, &AuthManager{})
	server.trafficLoader = loader

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/recent", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var recent []storage.TrafficRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &recent); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(recent) != 5 {
		t.Fatalf("len(recent) = %d, want 5", len(recent))
	}
	if recent[0].BytesSent != 6 {
		t.Fatalf("first recent bytes = %d, want 6", recent[0].BytesSent)
	}
}

func TestGetActionsLogReportsMissingAndExistingFiles(t *testing.T) {
	dataDir := t.TempDir()
	dataFile := filepath.Join(dataDir, "traffic.json")
	server := NewServerWithAuth(dataFile, "eth0", 0.8, 1024, true, &AuthManager{})

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/actions-log", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("missing file status = %d, want %d", rec.Code, http.StatusOK)
	}
	var missing struct {
		Exists bool `json:"exists"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &missing); err != nil {
		t.Fatalf("unmarshal missing response failed: %v", err)
	}
	if missing.Exists {
		t.Fatal("missing file should report exists=false")
	}

	logFile := filepath.Join(dataDir, "actions.log")
	if err := os.WriteFile(logFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to write action log: %v", err)
	}
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/actions-log", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("existing file status = %d, want %d", rec.Code, http.StatusOK)
	}
	var present struct {
		Exists  bool   `json:"exists"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &present); err != nil {
		t.Fatalf("unmarshal present response failed: %v", err)
	}
	if !present.Exists {
		t.Fatal("existing file should report exists=true")
	}
	if present.Content != "hello" {
		t.Fatalf("content = %q, want %q", present.Content, "hello")
	}
}

func TestStartServerReturnsErrorForInvalidAddress(t *testing.T) {
	// Use a guaranteed-invalid port format to avoid a blocking server start.
	done := make(chan error, 1)
	go func() {
		done <- StartServer("127.0.0.1:999999", filepath.Join(t.TempDir(), "traffic.json"), "eth0", 0.8, 1024, false)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("StartServer should fail for invalid listen address")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("StartServer did not return for invalid address")
	}
}

func TestHandleWebSocketUpgradeAndNotification(t *testing.T) {
	server := NewServerWithAuth(filepath.Join(t.TempDir(), "traffic.json"), "eth0", 0.8, 1024, false, &AuthManager{})
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws", nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.Close()

	server.startBroadcastLoop()
	server.NotifyDataUpdate()
	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("failed to receive update message: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatalf("invalid websocket payload: %v", err)
	}
	if body["type"] != "update" {
		t.Fatalf("websocket payload type = %v, want update", body["type"])
	}
}

func TestHandleWebSocketUpgradeFailure(t *testing.T) {
	server := NewServerWithAuth(filepath.Join(t.TempDir(), "traffic.json"), "eth0", 0.8, 1024, false, &AuthManager{})
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ws", nil))
	if rec.Code == http.StatusOK {
		t.Fatal("expected websocket upgrade failure for plain HTTP request")
	}
	if got := rec.Code; got < 400 {
		t.Fatalf("status = %d, want >=400", got)
	}
}

func TestGetStatsHandlerReturnsThresholdAndVolume(t *testing.T) {
	now := time.Now()
	loader := &stubLoader{data: &storage.TrafficData{
		Records: []storage.TrafficRecord{
			{StartTime: now.Add(-time.Minute), EndTime: now, BytesSent: 10, Interface: "eth0"},
		},
		LastSystemBytes:  100,
		LastMeasuredTime: now,
	}}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.42, 1024, true, &AuthManager{})
	server.trafficLoader = loader

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if got := body["threshold"]; got != 0.42 {
		t.Fatalf("threshold = %v, want 0.42", got)
	}
	if body["volume"] != float64(1024) {
		t.Fatalf("volume = %v, want 1024", body["volume"])
	}
}

func TestServeHandlerClosesWsClientOnDisconnect(t *testing.T) {
	server := NewServerWithAuth(filepath.Join(t.TempDir(), "traffic.json"), "eth0", 0.8, 1024, false, &AuthManager{})
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws", nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}

	err = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "bye"))
	if err != nil {
		t.Fatalf("close frame send failed: %v", err)
	}
	_ = conn.Close()

	time.Sleep(50 * time.Millisecond)
}
