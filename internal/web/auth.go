package web

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/dh-kam/traffic-guard/internal/i18n"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
)

const sessionName = "traffic-guard-session"

// Session configuration constants
const (
	sessionMaxAgeSeconds = 86400 * 7 // 7 days
	sessionKeySizeBytes  = 32        // 256 bits for session key
)

type AuthManager struct {
	enabled           bool
	sessionStore      *sessions.CookieStore
	githubOAuthConfig *oauth2.Config
	googleOAuthConfig *oauth2.Config
}

// User information
type UserInfo struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
}

// GitHub user response
type GitHubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Google user response
type GoogleUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func NewAuthManagerFromEnv() *AuthManager {
	gob.Register(UserInfo{})

	auth := &AuthManager{}

	githubClientID := os.Getenv("GITHUB_CLIENT_ID")
	githubClientSecret := os.Getenv("GITHUB_CLIENT_SECRET")
	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	googleClientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")

	if (githubClientID == "" || githubClientSecret == "") &&
		(googleClientID == "" || googleClientSecret == "") {
		log.Println(i18n.T("cmd.web.auth.no_oauth"))
		log.Println(i18n.T("cmd.web.auth.oauth_hint_title"))
		log.Println(i18n.T("cmd.web.auth.oauth_hint_github"))
		log.Println(i18n.T("cmd.web.auth.oauth_hint_google"))
		return auth
	}

	auth.enabled = true

	sessionKey := os.Getenv("SESSION_SECRET")
	if sessionKey == "" {
		sessionKey = loadOrGenerateSessionKey()
		log.Println(i18n.T("cmd.web.auth.random_session_key"))
		log.Println(i18n.T("cmd.web.auth.session_secret_hint"))
	}

	auth.sessionStore = sessions.NewCookieStore([]byte(sessionKey))
	auth.sessionStore.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   sessionMaxAgeSeconds,
		HttpOnly: true,
		Secure:   os.Getenv("SECURE_COOKIE") == "true",
		SameSite: http.SameSiteLaxMode,
	}

	callbackURL := os.Getenv("CALLBACK_URL")
	if callbackURL == "" {
		callbackURL = "http://localhost:8080"
	}

	if githubClientID != "" && githubClientSecret != "" {
		auth.githubOAuthConfig = &oauth2.Config{
			ClientID:     githubClientID,
			ClientSecret: githubClientSecret,
			RedirectURL:  callbackURL + "/auth/github/callback",
			Scopes:       []string{"user:email"},
			Endpoint:     github.Endpoint,
		}
		log.Println(i18n.T("cmd.web.auth.github_configured"))
	}

	if googleClientID != "" && googleClientSecret != "" {
		auth.googleOAuthConfig = &oauth2.Config{
			ClientID:     googleClientID,
			ClientSecret: googleClientSecret,
			RedirectURL:  callbackURL + "/auth/google/callback",
			Scopes: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: google.Endpoint,
		}
		log.Println(i18n.T("cmd.web.auth.google_configured"))
	}

	log.Println(i18n.T("cmd.web.auth.enabled"))
	return auth
}

func (a *AuthManager) Enabled() bool {
	return a != nil && a.enabled
}

func (a *AuthManager) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !a.Enabled() {
			c.Next()
			return
		}

		session, err := a.sessionStore.Get(c.Request, sessionName)
		if err != nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		userInfo, ok := session.Values["user"]
		if !ok || userInfo == nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		c.Set("user", userInfo)
		c.Next()
	}
}

func (a *AuthManager) RegisterRoutes(r *gin.Engine) {
	r.GET("/login", a.serveLoginPage)
	r.GET("/auth/github/login", a.handleGitHubLogin)
	r.GET("/auth/github/callback", a.handleGitHubCallback)
	r.GET("/auth/google/login", a.handleGoogleLogin)
	r.GET("/auth/google/callback", a.handleGoogleCallback)
	r.GET("/logout", a.handleLogout)
}

func (a *AuthManager) serveLoginPage(c *gin.Context) {
	content, err := renderTemplate("login.html", loginTemplateData{
		GitHubEnabled: a.githubOAuthConfig != nil,
		GoogleEnabled: a.googleOAuthConfig != nil,
	})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to render login page")
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
}

func (a *AuthManager) handleGitHubLogin(c *gin.Context) {
	if a.githubOAuthConfig == nil {
		c.String(http.StatusNotFound, "GitHub OAuth not configured")
		return
	}

	state := generateStateToken()
	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		log.Printf("Warning: failed to get session for OAuth login: %v", err)
		// Continue with a new session - CookieStore always returns a valid session
	}
	session.Values["state"] = state
	if err := session.Save(c.Request, c.Writer); err != nil {
		log.Printf("Warning: failed to save session state: %v", err)
	}

	c.Redirect(http.StatusFound, a.githubOAuthConfig.AuthCodeURL(state))
}

func (a *AuthManager) handleGitHubCallback(c *gin.Context) {
	if a.githubOAuthConfig == nil {
		c.String(http.StatusNotFound, "GitHub OAuth not configured")
		return
	}

	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		log.Printf("Warning: failed to get session for OAuth callback: %v", err)
		c.String(http.StatusBadRequest, "Invalid session")
		return
	}
	savedState, _ := session.Values["state"].(string)
	state := c.Query("state")
	if state != savedState {
		c.String(http.StatusBadRequest, "Invalid state token")
		return
	}

	code := c.Query("code")
	token, err := a.githubOAuthConfig.Exchange(context.Background(), code)
	if err != nil {
		log.Printf(i18n.T("cmd.web.auth.github_oauth_exchange_error"), err)
		c.String(http.StatusInternalServerError, "Failed to exchange token")
		return
	}

	client := a.githubOAuthConfig.Client(context.Background(), token)
	resp, err := client.Get("https://api.github.com/user")
	if err != nil {
		log.Printf(i18n.T("cmd.web.auth.github_user_failed"), err)
		c.String(http.StatusInternalServerError, "Failed to get user info")
		return
	}
	defer resp.Body.Close()

	var ghUser GitHubUser
	if err := json.NewDecoder(resp.Body).Decode(&ghUser); err != nil {
		log.Printf(i18n.T("cmd.web.auth.github_user_decode_failed"), err)
		c.String(http.StatusInternalServerError, "Failed to decode user info")
		return
	}

	userInfo := UserInfo{
		ID:       fmt.Sprintf("%d", ghUser.ID),
		Email:    ghUser.Email,
		Name:     ghUser.Name,
		Provider: "github",
	}
	if userInfo.Name == "" {
		userInfo.Name = ghUser.Login
	}

	session.Values["user"] = userInfo
	delete(session.Values, "state")
	if err := session.Save(c.Request, c.Writer); err != nil {
		log.Printf("Warning: failed to save GitHub user session: %v", err)
		// Continue anyway - session might still be usable
	}

	log.Printf(i18n.T("cmd.web.auth.user_logged_in"), userInfo.Name, userInfo.Email, "GitHub")
	c.Redirect(http.StatusFound, "/")
}

func (a *AuthManager) handleGoogleLogin(c *gin.Context) {
	if a.googleOAuthConfig == nil {
		c.String(http.StatusNotFound, "Google OAuth not configured")
		return
	}

	state := generateStateToken()
	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		log.Printf("Warning: failed to get session for OAuth login: %v", err)
		// Continue with a new session - CookieStore always returns a valid session
	}
	session.Values["state"] = state
	if err := session.Save(c.Request, c.Writer); err != nil {
		log.Printf("Warning: failed to save session state: %v", err)
	}

	c.Redirect(http.StatusFound, a.googleOAuthConfig.AuthCodeURL(state))
}

func (a *AuthManager) handleGoogleCallback(c *gin.Context) {
	if a.googleOAuthConfig == nil {
		c.String(http.StatusNotFound, "Google OAuth not configured")
		return
	}

	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		log.Printf("Warning: failed to get session for OAuth callback: %v", err)
		c.String(http.StatusBadRequest, "Invalid session")
		return
	}
	savedState, _ := session.Values["state"].(string)
	state := c.Query("state")
	if state != savedState {
		c.String(http.StatusBadRequest, "Invalid state token")
		return
	}

	code := c.Query("code")
	token, err := a.googleOAuthConfig.Exchange(context.Background(), code)
	if err != nil {
		log.Printf(i18n.T("cmd.web.auth.google_oauth_exchange_error"), err)
		c.String(http.StatusInternalServerError, "Failed to exchange token")
		return
	}

	client := a.googleOAuthConfig.Client(context.Background(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		log.Printf(i18n.T("cmd.web.auth.google_user_failed"), err)
		c.String(http.StatusInternalServerError, "Failed to get user info")
		return
	}
	defer resp.Body.Close()

	var gUser GoogleUser
	if err := json.NewDecoder(resp.Body).Decode(&gUser); err != nil {
		log.Printf(i18n.T("cmd.web.auth.google_user_decode_failed"), err)
		c.String(http.StatusInternalServerError, "Failed to decode user info")
		return
	}

	userInfo := UserInfo{
		ID:       gUser.ID,
		Email:    gUser.Email,
		Name:     gUser.Name,
		Provider: "google",
	}

	session.Values["user"] = userInfo
	delete(session.Values, "state")
	if err := session.Save(c.Request, c.Writer); err != nil {
		log.Printf("Warning: failed to save Google user session: %v", err)
		// Continue anyway - session might still be usable
	}

	log.Printf(i18n.T("cmd.web.auth.user_logged_in"), userInfo.Name, userInfo.Email, "Google")
	c.Redirect(http.StatusFound, "/")
}

func (a *AuthManager) handleLogout(c *gin.Context) {
	if !a.Enabled() {
		c.Redirect(http.StatusFound, "/login")
		return
	}

	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		log.Printf("Warning: failed to get session for logout: %v", err)
		// Continue with redirect anyway
	}
	session.Values["user"] = nil
	session.Options.MaxAge = -1
	if err := session.Save(c.Request, c.Writer); err != nil {
		log.Printf("Warning: failed to save logout session: %v", err)
	}

	c.Redirect(http.StatusFound, "/login")
}

func generateStateToken() string {
	b := make([]byte, sessionKeySizeBytes)
	_, _ = rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

const sessionKeyFile = ".session_key"

func loadOrGenerateSessionKey() string {
	// Try to load existing key from file
	if data, err := os.ReadFile(sessionKeyFile); err == nil && len(data) > 0 {
		key := strings.TrimSpace(string(data))
		if len(key) >= sessionKeySizeBytes*2 { // Base64 encoding doubles size
			return key
		}
	}

	// Generate new key
	key := make([]byte, sessionKeySizeBytes)
	if _, err := rand.Read(key); err != nil {
		// Fallback to panic in crypto failure
		panic(fmt.Sprintf("failed to generate session key: %v", err))
	}
	sessionKey := base64.StdEncoding.EncodeToString(key)

	// Persist to file for reuse across restarts
	if err := os.WriteFile(sessionKeyFile, []byte(sessionKey), 0600); err != nil {
		log.Printf("Warning: failed to persist session key to %s: %v (will regenerate on restart)", sessionKeyFile, err)
	}

	return sessionKey
}

func (a *AuthManager) GetCurrentUser(c *gin.Context) *UserInfo {
	if !a.Enabled() {
		return nil
	}

	session, err := a.sessionStore.Get(c.Request, sessionName)
	if err != nil {
		return nil
	}

	userInfo, ok := session.Values["user"].(UserInfo)
	if !ok {
		return nil
	}
	return &userInfo
}
