package web

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

type failingSubFS struct{}

func (failingSubFS) Open(name string) (fs.File, error) {
	return nil, os.ErrNotExist
}

func (failingSubFS) Sub(dir string) (fs.FS, error) {
	return nil, os.ErrInvalid
}

func TestRenderDashboardTemplateIncludesUser(t *testing.T) {
	content, err := renderTemplate("dashboard.html", dashboardTemplateData{
		User: &dashboardUserView{
			Name:         "Alice",
			ProviderIcon: "🐙",
		},
	})
	if err != nil {
		t.Fatalf("renderTemplate failed: %v", err)
	}

	html := string(content)
	if !strings.Contains(html, "Alice") {
		t.Fatal("dashboard template did not render user name")
	}
	if !strings.Contains(html, "/logout") {
		t.Fatal("dashboard template did not render logout link")
	}
	if !strings.Contains(html, "/assets/dashboard.css") {
		t.Fatal("dashboard template did not reference dashboard.css")
	}
	if !strings.Contains(html, "/assets/dashboard.js") {
		t.Fatal("dashboard template did not reference dashboard.js")
	}
}

func TestRenderLoginTemplateRespectsProviderFlags(t *testing.T) {
	content, err := renderTemplate("login.html", loginTemplateData{
		GitHubEnabled: true,
		GoogleEnabled: false,
	})
	if err != nil {
		t.Fatalf("renderTemplate failed: %v", err)
	}

	html := string(content)
	if !strings.Contains(html, "/auth/github/login") {
		t.Fatal("login template did not render GitHub button")
	}
	if strings.Contains(html, "/auth/google/login") {
		t.Fatal("login template rendered Google button unexpectedly")
	}
	if !strings.Contains(html, "/assets/login.css") {
		t.Fatal("login template did not reference login.css")
	}
}

func TestRenderTemplateReturnsErrorForMissingTemplate(t *testing.T) {
	if _, err := renderTemplate("missing.html", nil); err == nil {
		t.Fatal("expected renderTemplate to fail for missing template")
	}
}

func TestMustSubFSPanicsForMissingDirectory(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected mustSubFS to panic")
		}
	}()

	var fsys fs.FS = failingSubFS{}
	_ = mustSubFS(fsys, "missing")
}
