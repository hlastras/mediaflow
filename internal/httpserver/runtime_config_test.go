package httpserver

import "testing"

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
