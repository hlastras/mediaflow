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

func TestRuntimeConfigLoadsSubtitleSettingsWithFakeCredentials(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "fake-groq-key")
	t.Setenv("OPENROUTER_API_KEY", "fake-openrouter-key")
	t.Setenv("MEDIAFLOW_GROQ_TRANSCRIPTION_MODEL", "whisper-large-v3")
	t.Setenv("MEDIAFLOW_OPENROUTER_TRANSCRIPTION_MODEL", "elevenlabs/scribe-v2-medical")
	t.Setenv("MEDIAFLOW_OPENROUTER_TRANSLATION_MODEL", "operator/model")
	t.Setenv("MEDIAFLOW_SUBTITLE_MAX_AUDIO_BYTES", "16000000")
	t.Setenv("MEDIAFLOW_SUBTITLE_MAX_JOBS", "3")
	t.Setenv("MEDIAFLOW_SUBTITLE_REQUEST_TIMEOUT", "45s")
	t.Setenv("MEDIAFLOW_SUBTITLE_TRANSLATION_MAX_OUTPUT_TOKENS", "16384")
	config, err := LoadRuntimeConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config.GroqAPIKey != "fake-groq-key" || config.OpenRouterAPIKey != "fake-openrouter-key" || config.GroqTranscriptionModel != "whisper-large-v3" || config.OpenRouterTranscriptionModel != "elevenlabs/scribe-v2-medical" || config.OpenRouterTranslationModel != "operator/model" || config.SubtitleMaxAudioBytes != 16000000 || config.SubtitleMaxJobs != 3 || config.SubtitleRequestTimeout != 45*time.Second || config.SubtitleTranslationMaxOutputTokens != 16384 {
		t.Fatal("subtitle settings not loaded")
	}
}
func TestRuntimeConfigRejectsInvalidSubtitleSettings(t *testing.T) {
	for name, value := range map[string]string{"MEDIAFLOW_SUBTITLE_MAX_AUDIO_BYTES": "25000000", "MEDIAFLOW_SUBTITLE_MAX_JOBS": "0", "MEDIAFLOW_SUBTITLE_REQUEST_TIMEOUT": "-1s", "MEDIAFLOW_SUBTITLE_TRANSLATION_MAX_OUTPUT_TOKENS": "bad"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GROQ_API_KEY", "")
			t.Setenv("OPENROUTER_API_KEY", "")
			t.Setenv(name, value)
			if _, err := LoadRuntimeConfigFromEnv(); err == nil {
				t.Fatal("invalid subtitle setting accepted")
			}
		})
	}
}
