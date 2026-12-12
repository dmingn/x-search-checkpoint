package web

import (
	"embed"
	"log"
	"net/http"
)

//go:embed static/*
var staticFS embed.FS

func registerStatic(mux *http.ServeMux) {
	mux.HandleFunc("GET /manifest.webmanifest", staticFile("static/manifest.webmanifest", "application/manifest+json"))
	mux.HandleFunc("GET /icon-192.png", staticFile("static/icon-192.png", "image/png"))
	mux.HandleFunc("GET /icon-512.png", staticFile("static/icon-512.png", "image/png"))
}

func staticFile(name, contentType string) http.HandlerFunc {
	body, err := staticFS.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		if _, err := w.Write(body); err != nil {
			log.Printf("serve %s: %v", name, err)
		}
	}
}
