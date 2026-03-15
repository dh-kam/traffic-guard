package web

import (
	"encoding/gob"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"golang.org/x/oauth2"
)

func init() {
	gob.Register(UserInfo{})
}

func TestAuthMiddlewareAllowsRequestWhenSessionHasUser(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	router.Use(auth.Middleware())
	router.GET("/protected", func(c *gin.Context) { c.Status(200) })

	sessionReq := httptest.NewRequest("GET", "/protected", nil)
	session, _ := auth.sessionStore.Get(sessionReq, sessionName)
	session.Values["user"] = UserInfo{
		ID:       "1",
		Name:     "Alice",
		Provider: "github",
		Email:    "alice@example.com",
	}
	sessW := httptest.NewRecorder()
	if err := session.Save(sessionReq, sessW); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}

	req := httptest.NewRequest("GET", "/protected", nil)
	for _, cookie := range sessW.Result().Cookies() {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestAuthMiddlewareRedirectsWhenUserMissing(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}
	router := gin.New()
	router.Use(auth.Middleware())
	router.GET("/protected", func(c *gin.Context) { c.Status(200) })

	req := httptest.NewRequest("GET", "/protected", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
}

func TestServeLoginPageRendersConfiguredProviders(t *testing.T) {
	auth := &AuthManager{
		sessionStore:      sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{},
	}

	router := gin.New()
	auth.RegisterRoutes(router)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/login", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "/auth/github/login") {
		t.Fatal("login page does not contain GitHub button")
	}
}

func TestHandleGitHubLoginReturnsNotFoundWithoutConfig(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}
	router := gin.New()
	auth.RegisterRoutes(router)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/auth/github/login", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleGitHubCallbackRejectsInvalidState(t *testing.T) {
	auth := &AuthManager{
		enabled:           true,
		sessionStore:      sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{},
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/auth/github/callback?code=abc&state=bad", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleGoogleLoginRedirectsToOAuthURLWhenConfigured(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{
			ClientID:     "google-id",
			ClientSecret: "google-secret",
			RedirectURL:  "http://localhost:8080",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
		},
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/auth/google/login", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	location := rec.Header().Get("Location")
	if location == "" || !strings.Contains(location, "accounts.google.com") {
		t.Fatalf("missing google auth redirect: %q", location)
	}
}

func TestHandleGoogleCallbackRejectsInvalidState(t *testing.T) {
	auth := &AuthManager{
		enabled:           true,
		sessionStore:      sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{},
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/auth/google/callback?code=abc&state=bad", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleGoogleCallbackFailsOnExchangeError(t *testing.T) {
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(func() {
		tokenServer.Close()
	})

	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{
			ClientID:     "google-id",
			ClientSecret: "google-secret",
			RedirectURL:  "http://localhost:8080/auth/google/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: tokenServer.URL + "/token",
			},
		},
	}

	req := httptest.NewRequest("GET", "/auth/google/callback?code=abc&state=same", nil)
	session, _ := auth.sessionStore.Get(req, sessionName)
	session.Values["state"] = "same"
	sessW := httptest.NewRecorder()
	if err := session.Save(req, sessW); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}
	for _, cookie := range sessW.Result().Cookies() {
		req.AddCookie(cookie)
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleLogoutRedirectsWhenAuthDisabled(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "/logout", nil)
	auth.handleLogout(c)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
}

func TestHandleLogoutClearsSessionWhenEnabled(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	req := httptest.NewRequest("GET", "/logout", nil)
	session, _ := auth.sessionStore.Get(req, sessionName)
	session.Values["user"] = UserInfo{
		ID:       "1",
		Name:     "Alice",
		Provider: "github",
	}
	sessW := httptest.NewRecorder()
	if err := session.Save(req, sessW); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}
	for _, cookie := range sessW.Result().Cookies() {
		req.AddCookie(cookie)
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if rec.Header().Get("Location") != "/login" {
		t.Fatalf("unexpected redirect destination: %s", rec.Header().Get("Location"))
	}
}

func TestGetCurrentUserReturnsNilForInvalidSessionValue(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	req := httptest.NewRequest("GET", "/", nil)
	session, _ := auth.sessionStore.Get(req, sessionName)
	session.Values["user"] = "invalid"
	sessW := httptest.NewRecorder()
	if err := session.Save(req, sessW); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}
	for _, cookie := range sessW.Result().Cookies() {
		req.AddCookie(cookie)
	}

	c := &gin.Context{Request: req}
	c.Request = req
	if user := auth.GetCurrentUser(c); user != nil {
		t.Fatalf("GetCurrentUser() = %#v, want nil", user)
	}
}

func TestGenerateStateTokenReturnsRandomishValue(t *testing.T) {
	first := generateStateToken()
	second := generateStateToken()
	if len(first) <= 20 || len(second) <= 20 {
		t.Fatalf("unexpected short token: %q, %q", first, second)
	}
	if first == second {
		t.Fatal("expected different state tokens for consecutive calls")
	}
}

func TestGetCurrentUserReturnsNilWhenAuthDisabled(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}
	c := &gin.Context{Request: httptest.NewRequest("GET", "/", nil)}
	if user := auth.GetCurrentUser(c); user != nil {
		t.Fatalf("GetCurrentUser() = %#v, want nil", user)
	}
}

func TestNewAuthManagerFromEnvEnablesWithCredentials(t *testing.T) {
	t.Setenv("GITHUB_CLIENT_ID", "github-id")
	t.Setenv("GITHUB_CLIENT_SECRET", "github-secret")
	t.Setenv("SESSION_SECRET", "test-session-key-should-be-32-bytes!")
	t.Setenv("CALLBACK_URL", "http://localhost:8080")

	auth := NewAuthManagerFromEnv()
	if !auth.Enabled() {
		t.Fatal("auth should be enabled with github credentials")
	}
	if auth.githubOAuthConfig == nil {
		t.Fatal("github oauth config is nil")
	}
}

func TestNewAuthManagerFromEnvFallsBackToRandomSessionKey(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "google-id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "google-secret")
	t.Setenv("CALLBACK_URL", "http://localhost:8080")
	t.Setenv("SESSION_SECRET", "")

	auth := NewAuthManagerFromEnv()
	if !auth.Enabled() {
		t.Fatal("auth should be enabled with google credentials")
	}
	if auth.googleOAuthConfig == nil {
		t.Fatal("google oauth config is nil")
	}
}
