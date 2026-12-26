package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/dmingn/x-search-checkpoint/internal/store"
	"github.com/dmingn/x-search-checkpoint/internal/web"
)

func main() {
	addr := getenv("LISTEN_ADDR", "127.0.0.1:8083")
	dbPath := getenv("DATA_PATH", "checkpoints.db")
	importJSONPath := getenv("IMPORT_JSON_PATH", "checkpoints.json")

	st, err := store.Open(dbPath, importJSONPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	server := &http.Server{
		Addr:              addr,
		Handler:           web.NewServer(st, time.Now).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("listening on %s", addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
