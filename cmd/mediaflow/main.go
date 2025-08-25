package main

import (
	"log"
	"net/http"
	"os"

	"mediaflow/internal/httpserver"
)

func main() {
	addr := getEnv("ADDR", ":8080")
	srv := httpserver.NewServer()

	log.Printf("mediaflow listening on %s", addr)
	if err := http.ListenAndServe(addr, srv); err != nil {
		log.Fatal(err)
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
