package main

import (
	"log"
	"net/http"
	"os"

	"mediaflow/internal/httpserver"
)

func main() {
	addr := getEnv("ADDR", ":8080")
	config, err := httpserver.LoadRuntimeConfigFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	srv := httpserver.NewServerWithConfig(config)

	log.Printf("mediaflow listening on %s (processing=%s)", addr, config.ProcessingMode)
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
