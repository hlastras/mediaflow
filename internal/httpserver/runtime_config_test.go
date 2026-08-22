package httpserver

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeConfigDefaultsToServerProcessing(t *testing.T) {
	t.Setenv(processingModeEnv, "")
	config, err := LoadRuntimeConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadRuntimeConfigFromEnv() error = %v", err)
	}
	if config.ProcessingMode != ProcessingModeServer {
		t.Fatalf("ProcessingMode = %q, want server", config.ProcessingMode)
	}
}

func TestRuntimeConfigAcceptsClientProcessing(t *testing.T) {
	t.Setenv(processingModeEnv, " CLIENT ")
	config, err := LoadRuntimeConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadRuntimeConfigFromEnv() error = %v", err)
	}
	if config.ProcessingMode != ProcessingModeClient {
		t.Fatalf("ProcessingMode = %q, want client", config.ProcessingMode)
	}
}

func TestRuntimeConfigRejectsUnknownProcessingMode(t *testing.T) {
	t.Setenv(processingModeEnv, "auto")
	if _, err := LoadRuntimeConfigFromEnv(); err == nil {
		t.Fatal("expected an invalid processing mode to fail startup configuration")
	}
}

func TestRuntimeConfigLoadsRemoteStagingLimits(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MEDIAFLOW_STAGING_DIR", root)
	t.Setenv("MEDIAFLOW_REMOTE_TTL", "45m")
	t.Setenv("MEDIAFLOW_REMOTE_CLEANUP_INTERVAL", "30s")
	t.Setenv("MEDIAFLOW_STAGING_MAX_BYTES", "104857600")
	t.Setenv("MEDIAFLOW_REMOTE_ARTIFACT_MAX_BYTES", "52428800")
	t.Setenv("MEDIAFLOW_REMOTE_MAX_JOBS", "3")

	config, err := LoadRuntimeConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.StagingDir != filepath.Clean(root) || config.RemoteTTL != 45*time.Minute || config.RemoteCleanupInterval != 30*time.Second {
		t.Fatalf("unexpected staging timing config: %#v", config)
	}
	if config.StagingMaxBytes != 104857600 || config.RemoteArtifactMaxBytes != 52428800 || config.RemoteMaxJobs != 3 {
		t.Fatalf("unexpected staging limit config: %#v", config)
	}
}

func TestRuntimeConfigRejectsArtifactLimitAboveQuota(t *testing.T) {
	t.Setenv("MEDIAFLOW_STAGING_MAX_BYTES", "1024")
	t.Setenv("MEDIAFLOW_REMOTE_ARTIFACT_MAX_BYTES", "2048")
	if _, err := LoadRuntimeConfigFromEnv(); err == nil {
		t.Fatal("expected inconsistent staging limits to fail")
	}
}
