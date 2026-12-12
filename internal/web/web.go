// Package web serves the server-rendered application shell and embedded assets.
package web

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
)

//go:embed assets/*
var assets embed.FS

// Server renders the single-page application shell.
type Server struct {
	cfg   *config.Config
	tmpl  *template.Template
	files fs.FS
}

// New builds the web server.
func New(cfg *config.Config) (*Server, error) {
	tmpl, err := template.ParseFS(assets, "assets/shell.html")
	if err != nil {
		return nil, err
	}
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, tmpl: tmpl, files: sub}, nil
}

type shellData struct {
	AppName   string
	Version   string
	AppURL    string
	Route     string
	Share     string
	ShareTkn  string
	Bootstrap string
}

// Handler serves pages and static assets.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/", s.serveStatic)
	mux.HandleFunc("GET /favicon.ico", s.favicon)
	mux.HandleFunc("GET /", s.page)
	return mux
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/static/")
	if name == "" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.files, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func contentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(name, ".json"):
		return "application/json; charset=utf-8"
	}
	return "application/octet-stream"
}

func (s *Server) favicon(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.files, "favicon.svg")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

// page renders the app shell for any HTML route.
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	data := shellData{
		AppName: s.cfg.AppName,
		Version: s.cfg.Version,
		AppURL:  strings.TrimRight(s.cfg.AppURL, "/"),
		Route:   r.URL.Path,
	}
	if strings.HasPrefix(r.URL.Path, "/share/") {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/share/"), "/")
		if len(parts) >= 2 {
			data.Share = parts[0]
			data.ShareTkn = parts[1]
		}
	}
	var buf bytes.Buffer
	if err := s.tmpl.Execute(&buf, data); err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: blob: https:; style-src 'self' 'unsafe-inline'; "+
			"script-src 'self' 'unsafe-inline'; connect-src 'self'; font-src 'self' data:; frame-src https:")
	_, _ = w.Write(buf.Bytes())
}
