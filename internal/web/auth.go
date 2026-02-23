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

	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
)

var (
	// Session store
	sessionStore *sessions.CookieStore
	sessionName  = "traffic-guard-session"

	// OAuth configs
	githubOAuthConfig *oauth2.Config
	googleOAuthConfig *oauth2.Config

	// Feature flag
	AuthEnabled bool
)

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

func InitAuth() {
	// Register types for session
	gob.Register(UserInfo{})

	// Check if auth is enabled
	githubClientID := os.Getenv("GITHUB_CLIENT_ID")
	githubClientSecret := os.Getenv("GITHUB_CLIENT_SECRET")
	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	googleClientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")

	if (githubClientID == "" || githubClientSecret == "") &&
		(googleClientID == "" || googleClientSecret == "") {
		log.Println("⚠️  No OAuth credentials configured - authentication disabled")
		log.Println("   To enable authentication, set:")
		log.Println("   - GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET, or")
		log.Println("   - GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET")
		AuthEnabled = false
		return
	}

	AuthEnabled = true

	// Generate random session key
	sessionKey := os.Getenv("SESSION_SECRET")
	if sessionKey == "" {
		// Generate random key for this session
		key := make([]byte, 32)
		rand.Read(key)
		sessionKey = base64.StdEncoding.EncodeToString(key)
		log.Println("⚠️  Using random session key (sessions will not persist across restarts)")
		log.Println("   Set SESSION_SECRET environment variable for persistent sessions")
	}

	sessionStore = sessions.NewCookieStore([]byte(sessionKey))
	sessionStore.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 7, // 7 days
		HttpOnly: true,
		Secure:   os.Getenv("SECURE_COOKIE") == "true", // Set to true in production with HTTPS
		SameSite: http.SameSiteLaxMode,
	}

	callbackURL := os.Getenv("CALLBACK_URL")
	if callbackURL == "" {
		callbackURL = "http://localhost:8080"
	}

	// Configure GitHub OAuth
	if githubClientID != "" && githubClientSecret != "" {
		githubOAuthConfig = &oauth2.Config{
			ClientID:     githubClientID,
			ClientSecret: githubClientSecret,
			RedirectURL:  callbackURL + "/auth/github/callback",
			Scopes:       []string{"user:email"},
			Endpoint:     github.Endpoint,
		}
		log.Println("✓ GitHub OAuth configured")
	}

	// Configure Google OAuth
	if googleClientID != "" && googleClientSecret != "" {
		googleOAuthConfig = &oauth2.Config{
			ClientID:     googleClientID,
			ClientSecret: googleClientSecret,
			RedirectURL:  callbackURL + "/auth/google/callback",
			Scopes: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: google.Endpoint,
		}
		log.Println("✓ Google OAuth configured")
	}

	log.Println("✓ Authentication enabled")
}

// Auth middleware
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !AuthEnabled {
			c.Next()
			return
		}

		session, _ := sessionStore.Get(c.Request, sessionName)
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

func RegisterAuthRoutes(r *gin.Engine) {
	r.GET("/login", serveLoginPage)
	r.GET("/auth/github/login", handleGitHubLogin)
	r.GET("/auth/github/callback", handleGitHubCallback)
	r.GET("/auth/google/login", handleGoogleLogin)
	r.GET("/auth/google/callback", handleGoogleCallback)
	r.GET("/logout", handleLogout)
}

// Login page handler
func serveLoginPage(c *gin.Context) {
	html := `<!DOCTYPE html>
<html lang="ko">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Login - Traffic Guard</title>
    <style>
        * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
        }
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            display: flex;
            align-items: center;
            justify-content: center;
        }
        .login-container {
            background: white;
            border-radius: 16px;
            box-shadow: 0 20px 60px rgba(0,0,0,0.3);
            padding: 48px;
            max-width: 400px;
            width: 90%;
        }
        h1 {
            color: #2d3748;
            margin-bottom: 12px;
            font-size: 28px;
        }
        .subtitle {
            color: #718096;
            margin-bottom: 36px;
            font-size: 14px;
        }
        .login-btn {
            display: flex;
            align-items: center;
            justify-content: center;
            width: 100%;
            padding: 14px 24px;
            margin-bottom: 16px;
            border: none;
            border-radius: 8px;
            font-size: 15px;
            font-weight: 600;
            cursor: pointer;
            transition: all 0.2s;
            text-decoration: none;
            color: white;
        }
        .github-btn {
            background: #24292e;
        }
        .github-btn:hover {
            background: #1b1f23;
            transform: translateY(-2px);
            box-shadow: 0 4px 12px rgba(36, 41, 46, 0.3);
        }
        .google-btn {
            background: #4285f4;
        }
        .google-btn:hover {
            background: #357ae8;
            transform: translateY(-2px);
            box-shadow: 0 4px 12px rgba(66, 133, 244, 0.3);
        }
        .login-btn svg {
            margin-right: 10px;
        }
        .divider {
            text-align: center;
            margin: 24px 0;
            color: #a0aec0;
            font-size: 13px;
        }
        .info {
            background: #f7fafc;
            border-left: 4px solid #667eea;
            padding: 16px;
            margin-top: 24px;
            border-radius: 4px;
            font-size: 13px;
            color: #4a5568;
        }
    </style>
</head>
<body>
    <div class="login-container">
        <h1>🚦 Traffic Guard</h1>
        <p class="subtitle">Network Traffic Monitoring Dashboard</p>
        
        <div>`

	if githubOAuthConfig != nil {
		html += `
        <a href="/auth/github/login" class="login-btn github-btn">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
                <path d="M12 0C5.37 0 0 5.37 0 12c0 5.31 3.435 9.795 8.205 11.385.6.105.825-.255.825-.57 0-.285-.015-1.23-.015-2.235-3.015.555-3.795-.735-4.035-1.41-.135-.345-.72-1.41-1.23-1.695-.42-.225-1.02-.78-.015-.795.945-.015 1.62.87 1.845 1.23 1.08 1.815 2.805 1.305 3.495.99.105-.78.42-1.305.765-1.605-2.67-.3-5.46-1.335-5.46-5.925 0-1.305.465-2.385 1.23-3.225-.12-.3-.54-1.53.12-3.18 0 0 1.005-.315 3.3 1.23.96-.27 1.98-.405 3-.405s2.04.135 3 .405c2.295-1.56 3.3-1.23 3.3-1.23.66 1.65.24 2.88.12 3.18.765.84 1.23 1.905 1.23 3.225 0 4.605-2.805 5.625-5.475 5.925.435.375.81 1.095.81 2.22 0 1.605-.015 2.895-.015 3.3 0 .315.225.69.825.57A12.02 12.02 0 0024 12c0-6.63-5.37-12-12-12z"/>
            </svg>
            Continue with GitHub
        </a>`
	}

	if googleOAuthConfig != nil {
		html += `
        <a href="/auth/google/login" class="login-btn google-btn">
            <svg width="20" height="20" viewBox="0 0 24 24">
                <path fill="currentColor" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z"/>
                <path fill="currentColor" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"/>
                <path fill="currentColor" d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"/>
                <path fill="currentColor" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"/>
            </svg>
            Continue with Google
        </a>`
	}

	html += `
        </div>
        
        <div class="info">
            🔒 Secure OAuth 2.0 authentication<br>
            We only access your email and name
        </div>
    </div>
</body>
</html>`

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
}

// GitHub login handler
func handleGitHubLogin(c *gin.Context) {
	if githubOAuthConfig == nil {
		c.String(http.StatusNotFound, "GitHub OAuth not configured")
		return
	}

	state := generateStateToken()
	session, _ := sessionStore.Get(c.Request, sessionName)
	session.Values["state"] = state
	session.Save(c.Request, c.Writer)

	url := githubOAuthConfig.AuthCodeURL(state)
	c.Redirect(http.StatusFound, url)
}

// GitHub callback handler
func handleGitHubCallback(c *gin.Context) {
	if githubOAuthConfig == nil {
		c.String(http.StatusNotFound, "GitHub OAuth not configured")
		return
	}

	session, _ := sessionStore.Get(c.Request, sessionName)
	savedState, _ := session.Values["state"].(string)
	state := c.Query("state")

	if state != savedState {
		c.String(http.StatusBadRequest, "Invalid state token")
		return
	}

	code := c.Query("code")
	token, err := githubOAuthConfig.Exchange(context.Background(), code)
	if err != nil {
		log.Printf("GitHub OAuth exchange error: %v", err)
		c.String(http.StatusInternalServerError, "Failed to exchange token")
		return
	}

	// Get user info
	client := githubOAuthConfig.Client(context.Background(), token)
	resp, err := client.Get("https://api.github.com/user")
	if err != nil {
		log.Printf("Failed to get GitHub user: %v", err)
		c.String(http.StatusInternalServerError, "Failed to get user info")
		return
	}
	defer resp.Body.Close()

	var ghUser GitHubUser
	if err := json.NewDecoder(resp.Body).Decode(&ghUser); err != nil {
		log.Printf("Failed to decode GitHub user: %v", err)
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
	session.Save(c.Request, c.Writer)

	log.Printf("✓ User logged in: %s (%s) via GitHub", userInfo.Name, userInfo.Email)
	c.Redirect(http.StatusFound, "/")
}

// Google login handler
func handleGoogleLogin(c *gin.Context) {
	if googleOAuthConfig == nil {
		c.String(http.StatusNotFound, "Google OAuth not configured")
		return
	}

	state := generateStateToken()
	session, _ := sessionStore.Get(c.Request, sessionName)
	session.Values["state"] = state
	session.Save(c.Request, c.Writer)

	url := googleOAuthConfig.AuthCodeURL(state)
	c.Redirect(http.StatusFound, url)
}

// Google callback handler
func handleGoogleCallback(c *gin.Context) {
	if googleOAuthConfig == nil {
		c.String(http.StatusNotFound, "Google OAuth not configured")
		return
	}

	session, _ := sessionStore.Get(c.Request, sessionName)
	savedState, _ := session.Values["state"].(string)
	state := c.Query("state")

	if state != savedState {
		c.String(http.StatusBadRequest, "Invalid state token")
		return
	}

	code := c.Query("code")
	token, err := googleOAuthConfig.Exchange(context.Background(), code)
	if err != nil {
		log.Printf("Google OAuth exchange error: %v", err)
		c.String(http.StatusInternalServerError, "Failed to exchange token")
		return
	}

	// Get user info
	client := googleOAuthConfig.Client(context.Background(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		log.Printf("Failed to get Google user: %v", err)
		c.String(http.StatusInternalServerError, "Failed to get user info")
		return
	}
	defer resp.Body.Close()

	var gUser GoogleUser
	if err := json.NewDecoder(resp.Body).Decode(&gUser); err != nil {
		log.Printf("Failed to decode Google user: %v", err)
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
	session.Save(c.Request, c.Writer)

	log.Printf("✓ User logged in: %s (%s) via Google", userInfo.Name, userInfo.Email)
	c.Redirect(http.StatusFound, "/")
}

// Logout handler
func handleLogout(c *gin.Context) {
	session, _ := sessionStore.Get(c.Request, sessionName)
	session.Values["user"] = nil
	session.Options.MaxAge = -1
	session.Save(c.Request, c.Writer)

	c.Redirect(http.StatusFound, "/login")
}

// Generate random state token
func generateStateToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

// GetCurrentUser returns the current logged in user or nil
func GetCurrentUser(c *gin.Context) *UserInfo {
	if !AuthEnabled {
		return nil
	}

	session, _ := sessionStore.Get(c.Request, sessionName)
	userInfo, ok := session.Values["user"].(UserInfo)
	if !ok {
		return nil
	}
	return &userInfo
}
