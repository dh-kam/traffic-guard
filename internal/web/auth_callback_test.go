package web

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"golang.org/x/oauth2"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func withMockDefaultTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()

	previous := http.DefaultTransport
	http.DefaultTransport = fn
	t.Cleanup(func() {
		http.DefaultTransport = previous
	})
}

func requestWithSavedState(t *testing.T, auth *AuthManager, rawURL, state string) *http.Request {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, rawURL, nil)
	session, _ := auth.sessionStore.Get(req, sessionName)
	session.Values["state"] = state
	w := httptest.NewRecorder()
	if err := session.Save(req, w); err != nil {
		t.Fatalf("failed to save session: %v", err)
	}
	for _, cookie := range w.Result().Cookies() {
		req.AddCookie(cookie)
	}
	return req
}

func sessionUserFromResponse(t *testing.T, auth *AuthManager, resp *httptest.ResponseRecorder) UserInfo {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range resp.Result().Cookies() {
		req.AddCookie(cookie)
	}
	session, err := auth.sessionStore.Get(req, sessionName)
	if err != nil {
		t.Fatalf("failed to load session: %v", err)
	}
	user, ok := session.Values["user"].(UserInfo)
	if !ok {
		t.Fatalf("session user = %#v, want UserInfo", session.Values["user"])
	}
	return user
}

func TestHandleGitHubLoginRedirectsWhenConfigured(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{
			ClientID:     "github-id",
			ClientSecret: "github-secret",
			RedirectURL:  "http://localhost:8080/auth/github/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL: "https://github.com/login/oauth/authorize",
			},
		},
	}

	router := gin.New()
	auth.RegisterRoutes(router)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/github/login", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "github.com/login/oauth/authorize") {
		t.Fatalf("unexpected redirect location: %q", location)
	}
}

func TestHandleGitHubCallbackStoresUserOnSuccess(t *testing.T) {
	tokenURL := "https://oauth.example.test/token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{
			ClientID:     "github-id",
			ClientSecret: "github-secret",
			RedirectURL:  "http://localhost:8080/auth/github/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://github.com/login/oauth/authorize",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"github-token","token_type":"Bearer"}`), nil
		case "https://api.github.com/user":
			return jsonResponse(http.StatusOK, `{"id":7,"login":"octocat","email":"octo@example.com","name":""}`), nil
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/github/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if rec.Header().Get("Location") != "/" {
		t.Fatalf("unexpected redirect location: %q", rec.Header().Get("Location"))
	}

	user := sessionUserFromResponse(t, auth, rec)
	if user.Name != "octocat" || user.Provider != "github" {
		t.Fatalf("unexpected user info: %#v", user)
	}
}

func TestHandleGitHubCallbackFailsOnDecodeError(t *testing.T) {
	tokenURL := "https://oauth.example.test/token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{
			ClientID:     "github-id",
			ClientSecret: "github-secret",
			RedirectURL:  "http://localhost:8080/auth/github/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://github.com/login/oauth/authorize",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"github-token","token_type":"Bearer"}`), nil
		case "https://api.github.com/user":
			return jsonResponse(http.StatusOK, `not-json`), nil
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/github/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleGitHubCallbackFailsOnExchangeError(t *testing.T) {
	tokenURL := "https://oauth.example.test/token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{
			ClientID:     "github-id",
			ClientSecret: "github-secret",
			RedirectURL:  "http://localhost:8080/auth/github/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://github.com/login/oauth/authorize",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == tokenURL {
			return &http.Response{
				StatusCode: http.StatusBadGateway,
				Body:       io.NopCloser(strings.NewReader("bad gateway")),
				Header:     http.Header{},
			}, nil
		}
		return nil, nil
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/github/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleGitHubCallbackFailsWhenUserRequestFails(t *testing.T) {
	tokenURL := "https://oauth.example.test/token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		githubOAuthConfig: &oauth2.Config{
			ClientID:     "github-id",
			ClientSecret: "github-secret",
			RedirectURL:  "http://localhost:8080/auth/github/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://github.com/login/oauth/authorize",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"github-token","token_type":"Bearer"}`), nil
		case "https://api.github.com/user":
			return nil, io.EOF
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/github/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleGoogleCallbackStoresUserOnSuccess(t *testing.T) {
	tokenURL := "https://oauth.example.test/google-token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{
			ClientID:     "google-id",
			ClientSecret: "google-secret",
			RedirectURL:  "http://localhost:8080/auth/google/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"google-token","token_type":"Bearer"}`), nil
		case "https://www.googleapis.com/oauth2/v2/userinfo":
			body, _ := json.Marshal(GoogleUser{
				ID:    "42",
				Email: "user@example.com",
				Name:  "Example User",
			})
			return jsonResponse(http.StatusOK, string(body)), nil
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/google/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}

	user := sessionUserFromResponse(t, auth, rec)
	if user.Name != "Example User" || user.Provider != "google" {
		t.Fatalf("unexpected user info: %#v", user)
	}
}

func TestHandleGoogleCallbackFailsOnDecodeError(t *testing.T) {
	tokenURL := "https://oauth.example.test/google-token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{
			ClientID:     "google-id",
			ClientSecret: "google-secret",
			RedirectURL:  "http://localhost:8080/auth/google/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"google-token","token_type":"Bearer"}`), nil
		case "https://www.googleapis.com/oauth2/v2/userinfo":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewBufferString(`{`)),
			}, nil
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/google/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleGoogleCallbackFailsWhenUserRequestFails(t *testing.T) {
	tokenURL := "https://oauth.example.test/google-token"
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
		googleOAuthConfig: &oauth2.Config{
			ClientID:     "google-id",
			ClientSecret: "google-secret",
			RedirectURL:  "http://localhost:8080/auth/google/callback",
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/auth",
				TokenURL: tokenURL,
			},
		},
	}

	withMockDefaultTransport(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case tokenURL:
			return jsonResponse(http.StatusOK, `{"access_token":"google-token","token_type":"Bearer"}`), nil
		case "https://www.googleapis.com/oauth2/v2/userinfo":
			return nil, io.EOF
		default:
			return nil, nil
		}
	})

	router := gin.New()
	auth.RegisterRoutes(router)
	req := requestWithSavedState(t, auth, "/auth/google/callback?code=abc&state=same", "same")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleGoogleLoginReturnsNotFoundWithoutConfig(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google/login", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleGitHubCallbackReturnsNotFoundWithoutConfig(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=abc&state=same", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleGoogleCallbackReturnsNotFoundWithoutConfig(t *testing.T) {
	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=abc&state=same", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestServeLoginPageReturnsServerErrorWhenTemplateRenderingFails(t *testing.T) {
	previous := htmlTemplates
	htmlTemplates = template.Must(template.New("empty").Parse(``))
	t.Cleanup(func() {
		htmlTemplates = previous
	})

	auth := &AuthManager{
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	auth.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestAuthMiddlewareRedirectsWhenSessionCookieIsInvalid(t *testing.T) {
	auth := &AuthManager{
		enabled:      true,
		sessionStore: sessions.NewCookieStore([]byte("01234567890123456789012345678901")),
	}

	router := gin.New()
	router.Use(auth.Middleware())
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name: sessionName, Value: "not-a-valid-session"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
}
