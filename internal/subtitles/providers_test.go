package subtitles

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGroqAdapterUsesConfiguredModelAndWordTimestamps(t *testing.T) {
	audio := filepath.Join(t.TempDir(), "audio.mp3")
	_ = os.WriteFile(audio, []byte("fixture audio"), 0600)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-test-key" {
			t.Error("missing credential")
		}
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.FormValue("model") != "whisper-large-v3" || r.FormValue("response_format") != "verbose_json" || r.FormValue("language") != "es" {
			t.Error("model/options not forwarded")
		}
		if len(r.MultipartForm.Value["timestamp_granularities[]"]) != 2 {
			t.Error("timestamps not requested")
		}
		_, file, err := r.FormFile("file")
		if err != nil || file.Filename != "audio.mp3" {
			t.Error("audio not forwarded")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"language": "Spanish", "words": []map[string]any{{"start": 0.0, "end": 0.8, "word": "Hola"}, {"start": 0.8, "end": 1.2, "word": "mundo."}}})
	}))
	defer upstream.Close()
	provider := GroqTranscriber{HTTPProvider{APIKey: "fake-test-key", Model: "whisper-large-v3", Endpoint: upstream.URL, Client: upstream.Client()}}
	result, err := provider.Transcribe(context.Background(), audio, TranscribeOptions{Language: "es", DurationMS: 2000})
	if err != nil || result.Language != "es" || len(result.Cues) != 1 || result.Cues[0].Text != "Hola mundo." {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	if _, err = provider.Transcribe(context.Background(), audio, TranscribeOptions{Diarization: true}); ErrorCode(err) != "diarization_unavailable" {
		t.Fatal(err)
	}
}
func TestOpenRouterSTTRequestsDiarizationAndPreservesSpeakers(t *testing.T) {
	audio := filepath.Join(t.TempDir(), "audio.wav")
	_ = os.WriteFile(audio, []byte("wav fixture"), 0600)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
			Audio struct {
				Data   string `json:"data"`
				Format string `json:"format"`
			} `json:"input_audio"`
			Provider struct {
				Options map[string]map[string]bool `json:"options"`
			} `json:"provider"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid JSON")
		}
		decoded, err := base64.StdEncoding.DecodeString(body.Audio.Data)
		if err != nil || string(decoded) != "wav fixture" || body.Audio.Format != "wav" || !body.Provider.Options["elevenlabs"]["diarize"] {
			t.Errorf("invalid audio/provider options: %+v", body)
		}
		_, _ = w.Write([]byte(`{"language":"eng","words":[{"start":0,"end":1,"word":"Hello","speaker":0},{"start":1,"end":2,"word":"there","speaker":1}]}`))
	}))
	defer upstream.Close()
	provider := OpenRouterTranscriber{HTTPProvider{Model: "elevenlabs/scribe-v2", Endpoint: upstream.URL, Client: upstream.Client()}}
	result, err := provider.Transcribe(context.Background(), audio, TranscribeOptions{Diarization: true, DurationMS: 2000})
	if err != nil || len(result.Cues) != 2 || result.Cues[0].SpeakerID != "speaker_0" || result.Cues[1].SpeakerID != "speaker_1" {
		t.Fatalf("%+v %v", result, err)
	}
	provider.Model = "unknown/stt"
	if _, err = provider.Transcribe(context.Background(), audio, TranscribeOptions{Diarization: true}); ErrorCode(err) != "diarization_unavailable" {
		t.Fatal(err)
	}
}
func TestNormalizeTranscriptRejectsMissingOrInvalidTimingAndSpeakers(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
		diarization      bool
	}{
		{"no speech", `{"text":"","segments":[]}`, "no_speech_detected", false},
		{"text only", `{"text":"Hello"}`, "transcription_timestamps_missing", false},
		{"start missing", `{"segments":[{"end":1,"text":"Hello"}]}`, "transcription_timestamps_invalid", false},
		{"negative", `{"segments":[{"start":-1,"end":1,"text":"Hello"}]}`, "transcription_timestamps_invalid", false},
		{"outside", `{"segments":[{"start":0,"end":5,"text":"Hello"}]}`, "transcription_timestamps_invalid", false},
		{"no speaker", `{"segments":[{"start":0,"end":1,"text":"Hello"}]}`, "diarization_unavailable", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeTranscript([]byte(tc.body), TranscribeOptions{Diarization: tc.diarization, DurationMS: 2000})
			if ErrorCode(err) != tc.code {
				t.Fatalf("code=%s,err=%v", ErrorCode(err), err)
			}
		})
	}
}
func TestNormalizeTranscriptHandlesRealOverlapAndRounding(t *testing.T) {
	result, err := NormalizeTranscript([]byte(`{"segments":[{"start":0,"end":1.8,"text":"One","speaker_id":"speaker_0"},{"start":1,"end":2.05,"text":"Two","speaker_id":"speaker_1"}]}`), TranscribeOptions{Diarization: true, DurationMS: 2000})
	if err != nil || len(result.Cues) != 2 || result.Cues[1].EndMS != 2000 {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestProviderErrorsDoNotExposeUpstreamBody(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{{401, "provider_authentication_failed"}, {429, "provider_rate_limited"}, {413, "audio_too_large"}, {502, "provider_error"}, {422, "provider_request_rejected"}} {
		t.Run(tc.code, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("sensitive provider details"))
			}))
			defer upstream.Close()
			_, err := (HTTPProvider{APIKey: "fake", Endpoint: upstream.URL, Client: upstream.Client()}).call(context.Background(), strings.NewReader("{}"), "application/json")
			if ErrorCode(err) != tc.code || strings.Contains(err.Error(), "sensitive") {
				t.Fatal(err)
			}
		})
	}
}
func TestProviderResponseLimitAndCancellation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/large" {
			_, _ = w.Write([]byte(strings.Repeat("x", MaxProviderResponseBytes+1)))
			return
		}
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer upstream.Close()
	_, err := (HTTPProvider{Endpoint: upstream.URL + "/large", Client: upstream.Client()}).call(context.Background(), strings.NewReader("{}"), "application/json")
	if ErrorCode(err) != "provider_response_too_large" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = (HTTPProvider{Endpoint: upstream.URL + "/cancel", Client: upstream.Client()}).call(ctx, strings.NewReader("{}"), "application/json")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
func TestOpenRouterTranslationSinglePromptAndCompletion(t *testing.T) {
	for _, reason := range []string{"stop", "length", "content_filter"} {
		t.Run(reason, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("bad JSON")
				}
				messages := body["messages"].([]any)
				if len(messages) != 2 || body["model"] != "operator/model" || body["max_tokens"] != float64(2000) || strings.Contains(messages[1].(map[string]any)["content"].(string), "Hablante") {
					t.Error("invalid translation contract")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": reason, "message": map[string]any{"content": "1\n00:00:00,000 --> 00:00:01,000\nHola.\n\n"}}}})
			}))
			defer upstream.Close()
			p := OpenRouterTranslator{HTTPProvider{Model: "operator/model", Endpoint: upstream.URL, Client: upstream.Client(), MaxOutputTokens: 2000}}
			result, err := p.Translate(context.Background(), "1\n00:00:00,000 --> 00:00:01,000\nHello.\n\n", "es")
			if reason == "stop" {
				if err != nil || !strings.Contains(result, "Hola.") {
					t.Fatalf("%q %v", result, err)
				}
			} else if reason == "length" {
				if ErrorCode(err) != "translation_truncated" {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("accepted incomplete translation")
			}
		})
	}
}
