package httpserver

import (
	"fmt"
	"os"
	"strings"
)

// ProcessingMode defines the only place where CPU-intensive media operations
// are allowed to run for a MediaFlow deployment.
type ProcessingMode string

const (
	ProcessingModeClient ProcessingMode = "client"
	ProcessingModeServer ProcessingMode = "server"
)

const processingModeEnv = "MEDIAFLOW_PROCESSING_MODE"

type RuntimeConfig struct {
	ProcessingMode ProcessingMode
}

func DefaultRuntimeConfig() RuntimeConfig {
	return RuntimeConfig{ProcessingMode: ProcessingModeServer}
}

func LoadRuntimeConfigFromEnv() (RuntimeConfig, error) {
	config := DefaultRuntimeConfig()
	value := strings.ToLower(strings.TrimSpace(os.Getenv(processingModeEnv)))
	if value == "" {
		return config, nil
	}
	mode := ProcessingMode(value)
	if !mode.Valid() {
		return RuntimeConfig{}, fmt.Errorf("%s debe ser client o server; recibido %q", processingModeEnv, value)
	}
	config.ProcessingMode = mode
	return config, nil
}

func (m ProcessingMode) Valid() bool {
	return m == ProcessingModeClient || m == ProcessingModeServer
}

func (m ProcessingMode) UsesClient() bool {
	return m == ProcessingModeClient
}
