package subtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscriptTimingFailuresContainOnlyStructuralDetails(t *testing.T) {
	for _, tc := range []struct {
		name, body, source, reason string
		index                      int
		diarization                bool
		rounded                    bool
	}{
		{"missing start", `{"words":[{"end":1,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "words", "missing_start", 0, false, false},
		{"missing end", `{"segments":[{"start":0,"end":0.5,"text":"OK"},{"start":1,"text":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "segments", "missing_end", 1, false, false},
		{"negative start", `{"words":[{"start":-1,"end":1,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "words", "negative_start", 0, false, false},
		{"inverted interval", `{"words":[{"start":1,"end":0.9,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "words", "end_not_after_start", 0, false, false},

		{"clip end", `{"words":[{"start":1,"end":2.3,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "words", "end_exceeds_duration_tolerance", 0, false, true},
		{"clip start", `{"words":[{"start":2,"end":2.1,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "words", "start_outside_clip", 0, false, true},
		{"segment fallback", `{"words":[{"start":0,"end":1,"word":"PRIVATE_TRANSCRIPT_MARKER"}],"segments":[{"start":1,"end":0.9,"text":"PRIVATE_TRANSCRIPT_MARKER","speaker":0}]}`, "segments", "end_not_after_start", 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeTranscript([]byte(tc.body), TranscribeOptions{DurationMS: 2000, Diarization: tc.diarization})
			var providerErr *ProviderError
			if !errors.As(err, &providerErr) || providerErr.Code != "transcription_timestamps_invalid" {
				t.Fatal("timestamp failure lost original code")
			}
			details := providerErr.Details
			if details == nil || details.Source != tc.source || details.Index == nil || *details.Index != tc.index || details.Reason != tc.reason || details.DurationMS != 2000 {
				t.Fatal("timestamp failure lacks precise metadata")
			}
			if tc.rounded && (details.RoundedStartMS == nil || details.RoundedEndMS == nil) {
				t.Fatal("rounding metadata missing")
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("%s[%d]", tc.source, tc.index)) || strings.Contains(err.Error(), "PRIVATE_TRANSCRIPT_MARKER") {
				t.Fatal("timestamp error message is imprecise or contains transcript text")
			}
			if providerErr.RawResponse != nil {
				t.Fatal("pure normalization captured an HTTP response")
			}
		})
	}
}

func TestTranscriptionAdaptersCaptureOnlyFailedBoundedSuccessfulResponses(t *testing.T) {
	for _, provider := range []string{"groq", "openrouter"} {
		for _, tc := range []struct {
			name, body, code string
			status           int
			capture          bool
		}{
			{"success", `{"segments":[{"start":0,"end":1,"text":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "", 200, false},
			{"bad timing", `{"words":[{"start":1,"end":0.9,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "transcription_timestamps_invalid", 200, true},
			{"bad json", "not JSON PRIVATE_TRANSCRIPT_MARKER", "provider_response_invalid", 200, true},
			{"empty body", "", "provider_response_invalid", 200, true},
			{"http error", `{"words":[{"start":1,"end":0.9,"word":"PRIVATE_TRANSCRIPT_MARKER"}]}`, "provider_rate_limited", 429, false},
			{"too large", strings.Repeat("x", MaxProviderResponseBytes+1), "provider_response_too_large", 200, false},
		} {
			t.Run(provider+"/"+tc.name, func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					w.Header().Set("X-Secret-Test-Header", "fake-private-header")
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
				}))
				defer upstream.Close()
				audioPath := filepath.Join(t.TempDir(), "audio.mp3")
				if err := os.WriteFile(audioPath, []byte("fake audio"), 0600); err != nil {
					t.Fatal(err)
				}
				base := HTTPProvider{APIKey: "fake-private-api-key", Model: "elevenlabs/scribe-v2", Endpoint: upstream.URL, Client: upstream.Client()}
				var adapter Transcriber = GroqTranscriber{base}
				if provider == "openrouter" {
					adapter = OpenRouterTranscriber{base}
				}
				_, err := adapter.Transcribe(context.Background(), audioPath, TranscribeOptions{DurationMS: 2000})
				if tc.code == "" {
					if err != nil {
						t.Fatal("valid transcript failed")
					}
					return
				}
				if ErrorCode(err) != tc.code {
					t.Fatal("original provider code changed")
				}
				var providerErr *ProviderError
				if !errors.As(err, &providerErr) {
					t.Fatal("missing provider error")
				}
				if tc.capture {
					if providerErr.RawResponse == nil || string(providerErr.RawResponse) != tc.body {
						t.Fatal("failed response was not captured exactly")
					}
				} else if providerErr.RawResponse != nil {
					t.Fatal("non-normalization response was captured")
				}
				encoded, marshalErr := json.Marshal(providerErr)
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				outputs := []string{string(encoded), fmt.Sprintf("%v", providerErr), fmt.Sprintf("%+v", providerErr), fmt.Sprintf("%#v", providerErr), fmt.Sprintf("%v", *providerErr), fmt.Sprintf("%+v", *providerErr), fmt.Sprintf("%#v", *providerErr)}
				for _, output := range outputs {
					if strings.Contains(output, "PRIVATE_TRANSCRIPT_MARKER") || strings.Contains(output, "fake-private-api-key") || strings.Contains(output, "fake-private-header") || strings.Contains(output, "RawResponse") {
						t.Fatal("diagnostic payload leaked through JSON or error formatting")
					}
				}
			})
		}
	}
}
