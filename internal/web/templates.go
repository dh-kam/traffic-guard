package web

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
)

//go:embed templates/*.html static/* resources/*
var templateFS embed.FS

var htmlTemplates = template.Must(template.ParseFS(templateFS, "templates/*.html"))
var staticFS = mustSubFS(templateFS, "static")
var resourcesFS = mustSubFS(templateFS, "resources")

type dashboardTemplateData struct {
	User *dashboardUserView
}

type dashboardUserView struct {
	Name         string
	ProviderIcon string
}

type loginTemplateData struct {
	GitHubEnabled bool
	GoogleEnabled bool
}

func renderTemplate(name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := htmlTemplates.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func mustSubFS(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}

	return sub
}
