package web

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dh-kam/traffic-guard/internal/storage"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"github.com/gorilla/websocket"
)

func waitForClientCount(t *testing.T, server *Server, want int) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		server.wsClientsMu.Lock()
		got := len(server.wsClients)
		server.wsClientsMu.Unlock()
		if got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for ws client count %d", want)
}

func TestNewServerWithDepsUsesDefaultsForNilDependencies(t *testing.T) {
	server := NewServerWithDeps("traffic.json", "eth0", 0.8, 1024, false, nil, nil)
	if server.auth == nil {
		t.Fatal("auth should default to non-nil")
	}
	if server.trafficLoader == nil {
		t.Fatal("trafficLoader should default to non-nil")
	}
	if server.actionsLogFile != filepath.Join("data", "actions.log") {
		t.Fatalf("actionsLogFile = %q, want %q", server.actionsLogFile, filepath.Join("data", "actions.log"))
	}
}

func TestServeIndexReturnsServerErrorWhenTemplateRenderingFails(t *testing.T) {
	previous := htmlTemplates
	htmlTemplates = template.Must(template.New("empty").Parse(``))
	t.Cleanup(func() {
		htmlTemplates = previous
	})

	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, false, &AuthManager{})
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestGetStatsReturnsNAWhenNoRecordsExist(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, false, &AuthManager{})
	server.trafficLoader = &stubLoader{data: &storage.TrafficData{}}

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["last_update"] != "N/A" {
		t.Fatalf("last_update = %v, want N/A", body["last_update"])
	}
}

func TestGetActionsLogReturnsServerErrorWhenReadFails(t *testing.T) {
	dataDir := t.TempDir()
	logDir := filepath.Join(dataDir, "actions.log")
	if err := os.Mkdir(logDir, 0o755); err != nil {
		t.Fatalf("Mkdir failed: %v", err)
	}

	server := NewServerWithAuth(filepath.Join(dataDir, "traffic.json"), "eth0", 0.8, 1024, false, &AuthManager{})
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/actions-log", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestSendPingSendsControlFrameToConnectedClient(t *testing.T) {
	server := NewServerWithAuth(filepath.Join(t.TempDir(), "traffic.json"), "eth0", 0.8, 1024, false, &AuthManager{})
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws", nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.Close()

	waitForClientCount(t, server, 1)

	pingReceived := make(chan struct{}, 1)
	conn.SetPingHandler(func(appData string) error {
		select {
		case pingReceived <- struct{}{}:
		default:
		}
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
	})

	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	server.sendPing()

	select {
	case <-pingReceived:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for websocket ping")
	}
}

func TestNotifyDataUpdateReturnsImmediatelyAfterClose(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, false, &AuthManager{})
	server.startBroadcastLoop()
	server.Close()

	done := make(chan struct{})
	go func() {
		server.NotifyDataUpdate()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("NotifyDataUpdate blocked after Close")
	}
}

func TestGetRecentRecordsReturnsLoaderError(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, false, &AuthManager{})
	server.trafficLoader = &stubLoader{err: os.ErrPermission}

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/recent", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestRunReturnsListenErrorWhenAuthEnabled(t *testing.T) {
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, false, &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	})

	if err := server.Run("127.0.0.1:999999"); err == nil {
		t.Fatal("Run should fail for invalid listen address")
	}
}

func TestIsAllowedWebSocketOriginRejectsUnsupportedScheme(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Host = "localhost:8080"
	req.Header.Set("Origin", "ftp://localhost:8080")

	if isAllowedWebSocketOrigin(req) {
		t.Fatal("expected unsupported origin scheme to be rejected")
	}
}

func TestIsPublicBindAddressTreatsNamedHostsAsPublic(t *testing.T) {
	if !isPublicBindAddress("dashboard.internal:8080") {
		t.Fatal("named hosts should be treated as public bind addresses")
	}
}

func TestAuthMiddlewareAllowsRequestWhenAuthManagerIsNil(t *testing.T) {
	router := gin.New()
	var auth *AuthManager
	router.Use(auth.Middleware())
	router.GET("/", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}
