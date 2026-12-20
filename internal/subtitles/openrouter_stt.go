package subtitles

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type OpenRouterTranscriber struct{ HTTPProvider }

func SupportsDiarization(model string) bool {
	return model == "elevenlabs/scribe-v2" || model == "elevenlabs/scribe-v2-medical"
}
func (p OpenRouterTranscriber) Transcribe(ctx context.Context, path string, options TranscribeOptions) (Transcript, error) {
	if options.Diarization && !SupportsDiarization(p.Model) {
		return Transcript{}, providerError("diarization_unavailable", "El modelo configurado no garantiza identificación de hablantes.")
	}
	if p.Endpoint == "" {
		p.Endpoint = "https://openrouter.ai/api/v1/audio/transcriptions"
	}
	audio, err := os.ReadFile(path)
	if err != nil {
		return Transcript{}, providerError("audio_unavailable", "El audio preparado ya no está disponible.")
	}
	body := map[string]any{"model": p.Model, "input_audio": map[string]string{"data": base64.StdEncoding.EncodeToString(audio), "format": strings.TrimPrefix(filepath.Ext(path), ".")}, "response_format": "verbose_json", "timestamp_granularities": []string{"segment", "word"}}
	if options.Language != "" && options.Language != "auto" {
		body["language"] = options.Language
	}
	if options.Diarization {
		body["provider"] = map[string]any{"options": map[string]any{"elevenlabs": map[string]bool{"diarize": true}}}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return Transcript{}, err
	}
	data, err := p.call(ctx, bytes.NewReader(encoded), "application/json")
	if err != nil {
		return Transcript{}, err
	}
	return normalizeProviderTranscript(data, options)
}
