package subtitles

import "context"

type GroqTranscriber struct{ HTTPProvider }

func (p GroqTranscriber) Transcribe(ctx context.Context, path string, options TranscribeOptions) (Transcript, error) {
	if options.Diarization {
		return Transcript{}, providerError("diarization_unavailable", "Groq no ofrece identificación de hablantes en esta integración.")
	}
	if p.Endpoint == "" {
		p.Endpoint = "https://api.groq.com/openai/v1/audio/transcriptions"
	}
	return p.multipartTranscribe(ctx, path, options, false)
}
