package web

import "testing"

func TestNewAuthManagerFromEnvDisabledWithoutCredentials(t *testing.T) {
	t.Setenv("GITHUB_CLIENT_ID", "")
	t.Setenv("GITHUB_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_SECRET", "")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("CALLBACK_URL", "")

	auth := NewAuthManagerFromEnv()
	if auth == nil {
		t.Fatal("auth manager is nil")
	}
	if auth.Enabled() {
		t.Fatal("auth should be disabled without OAuth credentials")
	}
	if auth.sessionStore != nil {
		t.Fatal("session store should not be initialized when auth is disabled")
	}
}

func TestNewServerWithAuthUsesProvidedAuthManager(t *testing.T) {
	auth := &AuthManager{}
	server := NewServerWithAuth("data/traffic.json", "eth0", 0.8, 1024, true, auth)

	if server.auth != auth {
		t.Fatal("server did not keep the provided auth manager")
	}
}
