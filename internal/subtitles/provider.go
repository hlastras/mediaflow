package subtitles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxProviderResponseBytes = 8 << 20

// TranscriptErrorDetails contains only structural metadata. Transcript text and
// the HTTP body must never be included in a public error or log message.
type TranscriptErrorDetails struct {
	Source         string   `json:"source"`
	Index          *int     `json:"index,omitempty"`
	Reason         string   `json:"reason"`
	StartSeconds   *float64 `json:"startSeconds,omitempty"`
	EndSeconds     *float64 `json:"endSeconds,omitempty"`
	RoundedStartMS *int64   `json:"roundedStartMs,omitempty"`
	RoundedEndMS   *int64   `json:"roundedEndMs,omitempty"`
	DurationMS     int64    `json:"durationMs,omitempty"`
}

type ProviderError struct {
	Code        string                  `json:"code"`
	Message     string                  `json:"message"`
	Details     *TranscriptErrorDetails `json:"details,omitempty"`
	RawResponse []byte                  `json:"-"`
}

func (e *ProviderError) Error() string { return e.Message }
func (e ProviderError) String() string { return e.Message }

// GoString also protects diagnostic bodies when a caller formats an error with
// %#v. RawResponse is private even though it is available to the storage layer.
func (e ProviderError) GoString() string {
	return fmt.Sprintf("ProviderError{Code:%q, Message:%q, Details:%#v}", e.Code, e.Message, e.Details)
}
func providerError(code, message string) error {
	return &ProviderError{Code: code, Message: message}
}

// The HTTP adapters call this only after a bounded successful HTTP response.
// Keeping the failed normalization response is diagnostic data, never a fallback
// transcript, and must not change any validation or speaker rules.
func normalizeProviderTranscript(data []byte, options TranscribeOptions) (Transcript, error) {
	transcript, err := NormalizeTranscript(data, options)
	var providerErr *ProviderError
	if err != nil && errors.As(err, &providerErr) && len(data) <= MaxProviderResponseBytes {
		providerErr.RawResponse = make([]byte, len(data))
		copy(providerErr.RawResponse, data)
	}
	return transcript, err
}

func timestampFailure(source string, index int, entry timedEntry, durationMS int64, reason string, roundedStart, roundedEnd *int64) error {
	details := &TranscriptErrorDetails{Source: source, Index: &index, Reason: reason, DurationMS: durationMS, RoundedStartMS: roundedStart, RoundedEndMS: roundedEnd}
	seconds := func(value *float64) string {
		if value == nil {
			return "missing"
		}
		if math.IsNaN(*value) || math.IsInf(*value, 0) {
			return "non_finite"
		}
		return strconv.FormatFloat(*value, 'g', -1, 64)
	}
	if entry.Start != nil && !math.IsNaN(*entry.Start) && !math.IsInf(*entry.Start, 0) {
		details.StartSeconds = entry.Start
	}
	if entry.End != nil && !math.IsNaN(*entry.End) && !math.IsInf(*entry.End, 0) {
		details.EndSeconds = entry.End
	}
	message := fmt.Sprintf("El proveedor devolvió tiempos de subtítulos inválidos: %s[%d], %s (start=%s s, end=%s s", source, index, reason, seconds(entry.Start), seconds(entry.End))
	if roundedStart != nil && roundedEnd != nil {
		message += fmt.Sprintf("; startMs=%d, endMs=%d", *roundedStart, *roundedEnd)
	}
	message += fmt.Sprintf("; duración=%d ms).", durationMS)
	return &ProviderError{Code: "transcription_timestamps_invalid", Message: message, Details: details}
}
func ErrorCode(err error) string {
	var validation *ValidationError
	if errors.As(err, &validation) {
		return validation.Code
	}
	var e *ProviderError
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "provider_timeout"
	}
	return "subtitle_failed"
}

type TranscribeOptions struct {
	Language    string
	Diarization bool
	DurationMS  int64
}
type Transcript struct {
	Language string
	Cues     []Cue
}
type Transcriber interface {
	Transcribe(context.Context, string, TranscribeOptions) (Transcript, error)
}
type Translator interface {
	Translate(context.Context, string, string) (string, error)
}

// HTTPProvider deliberately permits injecting a URL/client in tests, but application
// configuration never accepts an arbitrary upstream URL from an HTTP request.
type HTTPProvider struct {
	APIKey          string
	Model           string
	Endpoint        string
	Client          *http.Client
	MaxOutputTokens int
}

func (p HTTPProvider) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return &http.Client{Timeout: 3 * time.Minute}
}
func (p HTTPProvider) call(ctx context.Context, body io.Reader, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, body)
	if err != nil {
		return nil, providerError("provider_request_invalid", "No se pudo preparar la petición al proveedor.")
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", contentType)
	response, err := p.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return nil, providerError("provider_timeout", "El proveedor agotó el tiempo de la petición.")
		}
		return nil, providerError("provider_unavailable", "No se pudo contactar con el proveedor.")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		code, message := "provider_error", "El proveedor rechazó la petición."
		switch response.StatusCode {
		case 401, 403:
			code, message = "provider_authentication_failed", "El proveedor rechazó las credenciales configuradas."
		case 429:
			code, message = "provider_rate_limited", "El proveedor ha alcanzado su límite de peticiones; vuelve a intentarlo más tarde."
		case 408, 504:
			code, message = "provider_timeout", "El proveedor agotó el tiempo de la petición."
		case 413:
			code, message = "audio_too_large", "El proveedor rechazó el tamaño del audio."
		case 400, 404, 422:
			code, message = "provider_request_rejected", "El modelo o las opciones configuradas no son compatibles con la petición."
		}
		return nil, providerError(code, message)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxProviderResponseBytes+1))
	if err != nil {
		return nil, providerError("provider_response_invalid", "No se pudo leer la respuesta del proveedor.")
	}
	if len(data) > MaxProviderResponseBytes {
		return nil, providerError("provider_response_too_large", "La respuesta del proveedor supera el límite permitido.")
	}
	return data, nil
}
func (p HTTPProvider) multipartTranscribe(ctx context.Context, path string, options TranscribeOptions, diarization bool) (Transcript, error) {
	file, err := os.Open(path)
	if err != nil {
		return Transcript{}, providerError("audio_unavailable", "El audio preparado ya no está disponible.")
	}
	defer file.Close()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	fields := map[string]string{"model": p.Model, "response_format": "verbose_json"}
	if options.Language != "" && options.Language != "auto" {
		fields["language"] = options.Language
	}
	if diarization {
		fields["provider"] = `{"options":{"elevenlabs":{"diarize":true}}}`
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return Transcript{}, err
		}
	}
	_ = writer.WriteField("timestamp_granularities[]", "word")
	_ = writer.WriteField("timestamp_granularities[]", "segment")
	part, err := writer.CreateFormFile("file", "audio"+filepath.Ext(path))
	if err != nil {
		return Transcript{}, err
	}
	if _, err = io.Copy(part, file); err != nil {
		return Transcript{}, err
	}
	if err = writer.Close(); err != nil {
		return Transcript{}, err
	}
	data, err := p.call(ctx, body, writer.FormDataContentType())
	if err != nil {
		return Transcript{}, err
	}
	return normalizeProviderTranscript(data, options)
}

type timedEntry struct {
	Start     *float64        `json:"start"`
	End       *float64        `json:"end"`
	Text      string          `json:"text"`
	Word      string          `json:"word"`
	Speaker   json.RawMessage `json:"speaker"`
	SpeakerID json.RawMessage `json:"speaker_id"`
	Type      string          `json:"type"`
}

func speakerLabel(e timedEntry) string {
	value := e.Speaker
	if len(value) == 0 || string(value) == "null" {
		value = e.SpeakerID
	}
	if len(value) == 0 || string(value) == "null" {
		return ""
	}
	var name string
	if json.Unmarshal(value, &name) == nil {
		if len(name) > 80 {
			return ""
		}
		return name
	}
	var n json.Number
	if json.Unmarshal(value, &n) == nil {
		if _, err := strconv.Atoi(n.String()); err == nil {
			return "speaker_" + n.String()
		}
	}
	return ""
}

func NormalizeTranscript(data []byte, options TranscribeOptions) (Transcript, error) {
	var raw struct {
		Text     string       `json:"text"`
		Language string       `json:"language"`
		Segments []timedEntry `json:"segments"`
		Words    []timedEntry `json:"words"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return Transcript{}, providerError("provider_response_invalid", "El proveedor devolvió una respuesta inválida.")
	}
	entries := raw.Words
	words := len(entries) > 0
	if !words {
		entries = raw.Segments
	}
	// Some verbose providers put real diarization labels on segments only.
	// Prefer those segments over unlabelled words instead of inventing speakers.
	if words && options.Diarization && len(raw.Segments) > 0 {
		missing := false
		for _, entry := range entries {
			if strings.TrimSpace(entry.Word+entry.Text) != "" && entry.Type != "spacing" && entry.Type != "audio_event" && speakerLabel(entry) == "" {
				missing = true
				break
			}
		}
		if missing {
			entries, words = raw.Segments, false
		}
	}
	if len(entries) == 0 {
		if strings.TrimSpace(raw.Text) == "" {
			return Transcript{}, providerError("no_speech_detected", "No se detectó voz en el fragmento.")
		}
		return Transcript{}, providerError("transcription_timestamps_missing", "El modelo no devolvió tiempos para generar subtítulos.")
	}
	cues := []Cue{}
	var current Cue
	flush := func() {
		if strings.TrimSpace(current.Text) != "" {
			// Instantaneous words still carry text (for example "a" or "O").
			// Normally adjacent words give their shared cue a duration. A group
			// containing only instantaneous tokens gets the minimum 1 ms; the
			// preceding range guard guarantees this remains inside the clip.
			if current.EndMS == current.StartMS {
				current.EndMS = current.StartMS + 1
			}
			current.Index = len(cues) + 1
			current.Text = wrapCue(current.Text)
			cues = append(cues, current)
		}
		current = Cue{}
	}
	source := "segments"
	if words {
		source = "words"
	}
	for index, e := range entries {
		text := e.Text
		if words && e.Word != "" {
			text = e.Word
		}
		text = strings.TrimSpace(text)
		if strings.ContainsRune(text, '\x00') {
			return Transcript{}, providerError("provider_response_invalid", "El proveedor devolvió texto inválido.")
		}
		if text == "" || e.Type == "spacing" || e.Type == "audio_event" {
			continue
		}
		if e.Start == nil || e.End == nil || math.IsNaN(*e.Start) || math.IsNaN(*e.End) || math.IsInf(*e.Start, 0) || math.IsInf(*e.End, 0) || *e.Start < 0 || *e.End < *e.Start {
			reason := "end_not_after_start"
			switch {
			case e.Start == nil:
				reason = "missing_start"
			case e.End == nil:
				reason = "missing_end"
			case math.IsNaN(*e.Start) || math.IsNaN(*e.End) || math.IsInf(*e.Start, 0) || math.IsInf(*e.End, 0):
				reason = "non_finite_timestamp"
			case *e.Start < 0:
				reason = "negative_start"
			}
			return Transcript{}, timestampFailure(source, index, e, options.DurationMS, reason, nil, nil)
		}
		start, end := int64(math.Round(*e.Start*1000)), int64(math.Round(*e.End*1000))
		if end < start || start < 0 {
			reason := "empty_after_rounding"
			if start < 0 {
				reason = "negative_after_rounding"
			}
			return Transcript{}, timestampFailure(source, index, e, options.DurationMS, reason, &start, &end)
		}
		if options.DurationMS > 0 {
			if end > options.DurationMS+250 || start >= options.DurationMS {
				reason := "end_exceeds_duration_tolerance"
				if start >= options.DurationMS {
					reason = "start_outside_clip"
				}
				return Transcript{}, timestampFailure(source, index, e, options.DurationMS, reason, &start, &end)
			}
			if end > options.DurationMS {
				end = options.DurationMS
			}
		}
		speaker := speakerLabel(e)
		if options.Diarization && speaker == "" {
			return Transcript{}, providerError("diarization_unavailable", "El modelo no devolvió hablantes; desactiva su identificación o utiliza Scribe compatible.")
		}
		if !options.Diarization {
			speaker = ""
		}
		if !words {
			flush()
			current = Cue{StartMS: start, EndMS: end, Text: text, SpeakerID: speaker}
			flush()
			continue
		}
		if current.Text != "" && (speaker != current.SpeakerID || start-current.EndMS > 700 || end-current.StartMS > 6000 || utf8.RuneCountInString(current.Text)+utf8.RuneCountInString(text)+1 > 84) {
			flush()
		}
		if current.Text == "" {
			current = Cue{StartMS: start, EndMS: end, Text: text, SpeakerID: speaker}
		} else {
			current.Text += " " + text
			if end > current.EndMS {
				current.EndMS = end
			}
		}
		if current.EndMS > current.StartMS && (strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!")) {
			flush()
		}
	}
	flush()
	if len(cues) == 0 {
		return Transcript{}, providerError("no_speech_detected", "No se detectó voz en el fragmento.")
	}
	return Transcript{Language: normalizeLanguage(raw.Language), Cues: cues}, nil
}
func normalizeLanguage(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if code, ok := map[string]string{"eng": "en", "english": "en", "spa": "es", "spanish": "es", "fra": "fr", "fre": "fr", "french": "fr", "deu": "de", "ger": "de", "german": "de", "ita": "it", "italian": "it", "por": "pt", "portuguese": "pt"}[value]; ok {
		return code
	}
	return value
}
func wrapCue(text string) string {
	words := strings.Fields(text)
	if utf8.RuneCountInString(text) <= 42 {
		return strings.Join(words, " ")
	}
	best := -1
	distance := utf8.RuneCountInString(text)
	for i := 1; i < len(words); i++ {
		a, b := utf8.RuneCountInString(strings.Join(words[:i], " ")), utf8.RuneCountInString(strings.Join(words[i:], " "))
		d := a - b
		if d < 0 {
			d = -d
		}
		if d < distance {
			distance = d
			best = i
		}
	}
	if best < 0 {
		return text
	}
	return strings.Join(words[:best], " ") + "\n" + strings.Join(words[best:], " ")
}
