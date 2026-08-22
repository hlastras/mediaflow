package httpserver

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ProcessingMode defines the only place where CPU-intensive media operations
// are allowed to run for a MediaFlow deployment.
type ProcessingMode string

const (
	ProcessingModeClient ProcessingMode = "client"
	ProcessingModeServer ProcessingMode = "server"
)

const processingModeEnv = "MEDIAFLOW_PROCESSING_MODE"

const (
	remoteTTLDefault        = 2 * time.Hour
	stagingMaxBytesDefault  = int64(4 << 30)
	artifactMaxBytesDefault = int64(2 << 30)
	remoteMaxJobsDefault    = 2
	remoteCleanupDefault    = 5 * time.Minute
)

type RuntimeConfig struct {
	ProcessingMode         ProcessingMode
	StagingDir             string
	RemoteTTL              time.Duration
	StagingMaxBytes        int64
	RemoteArtifactMaxBytes int64
	RemoteMaxJobs          int
	RemoteCleanupInterval  time.Duration
}

func DefaultRuntimeConfig() RuntimeConfig {
	return RuntimeConfig{
		ProcessingMode:         ProcessingModeServer,
		StagingDir:             stagingRoot(),
		RemoteTTL:              remoteTTLDefault,
		StagingMaxBytes:        stagingMaxBytesDefault,
		RemoteArtifactMaxBytes: artifactMaxBytesDefault,
		RemoteMaxJobs:          remoteMaxJobsDefault,
		RemoteCleanupInterval:  remoteCleanupDefault,
	}
}

func LoadRuntimeConfigFromEnv() (RuntimeConfig, error) {
	config := DefaultRuntimeConfig()
	value := strings.ToLower(strings.TrimSpace(os.Getenv(processingModeEnv)))
	if value != "" {
		mode := ProcessingMode(value)
		if !mode.Valid() {
			return RuntimeConfig{}, fmt.Errorf("%s debe ser client o server; recibido %q", processingModeEnv, value)
		}
		config.ProcessingMode = mode
	}

	if value := strings.TrimSpace(os.Getenv("MEDIAFLOW_STAGING_DIR")); value != "" {
		absolute, err := filepath.Abs(value)
		if err != nil {
			return RuntimeConfig{}, fmt.Errorf("MEDIAFLOW_STAGING_DIR inválido: %w", err)
		}
		config.StagingDir = absolute
	}
	if err := loadDurationEnv("MEDIAFLOW_REMOTE_TTL", &config.RemoteTTL); err != nil {
		return RuntimeConfig{}, err
	}
	if err := loadDurationEnv("MEDIAFLOW_REMOTE_CLEANUP_INTERVAL", &config.RemoteCleanupInterval); err != nil {
		return RuntimeConfig{}, err
	}
	if err := loadPositiveInt64Env("MEDIAFLOW_STAGING_MAX_BYTES", &config.StagingMaxBytes); err != nil {
		return RuntimeConfig{}, err
	}
	if err := loadPositiveInt64Env("MEDIAFLOW_REMOTE_ARTIFACT_MAX_BYTES", &config.RemoteArtifactMaxBytes); err != nil {
		return RuntimeConfig{}, err
	}
	if value := strings.TrimSpace(os.Getenv("MEDIAFLOW_REMOTE_MAX_JOBS")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return RuntimeConfig{}, fmt.Errorf("MEDIAFLOW_REMOTE_MAX_JOBS debe ser un entero positivo")
		}
		config.RemoteMaxJobs = parsed
	}
	if config.RemoteArtifactMaxBytes > config.StagingMaxBytes {
		return RuntimeConfig{}, fmt.Errorf("MEDIAFLOW_REMOTE_ARTIFACT_MAX_BYTES no puede superar MEDIAFLOW_STAGING_MAX_BYTES")
	}
	return config, nil
}

func loadDurationEnv(name string, target *time.Duration) error {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fmt.Errorf("%s debe ser una duración positiva (por ejemplo, 2h)", name)
	}
	*target = parsed
	return nil
}

func loadPositiveInt64Env(name string, target *int64) error {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return fmt.Errorf("%s debe ser un número positivo de bytes", name)
	}
	*target = parsed
	return nil
}

func (m ProcessingMode) Valid() bool {
	return m == ProcessingModeClient || m == ProcessingModeServer
}

func (m ProcessingMode) UsesClient() bool {
	return m == ProcessingModeClient
}
