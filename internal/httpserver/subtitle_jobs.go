package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mediaflow/internal/subtitles"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type subtitleAPIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *subtitleAPIError) Error() string { return e.Message }

type subtitleJobRequest struct {
	Version        int              `json:"version"`
	Operation      string           `json:"operation"`
	Source         subtitles.Source `json:"source"`
	Range          subtitles.Range  `json:"range"`
	Provider       string           `json:"provider,omitempty"`
	Diarization    bool             `json:"diarization,omitempty"`
	SourceLanguage string           `json:"sourceLanguage,omitempty"`
	SubtitleID     string           `json:"subtitleId,omitempty"`
	Revision       int              `json:"revision,omitempty"`
	TargetLanguage string           `json:"targetLanguage,omitempty"`
	RequestID      string           `json:"requestId"`
}
type subtitleJobStatus struct {
	ID           string                            `json:"id"`
	JobID        string                            `json:"jobId"`
	StatusURL    string                            `json:"statusUrl"`
	RequestID    string                            `json:"requestId"`
	Operation    string                            `json:"operation"`
	State        string                            `json:"state"`
	Phase        string                            `json:"phase"`
	Message      string                            `json:"message"`
	SubtitleID   string                            `json:"subtitleId,omitempty"`
	Error        *subtitleAPIError                 `json:"error,omitempty"`
	ErrorDetails *subtitles.TranscriptErrorDetails `json:"errorDetails,omitempty"`
	CreatedAt    time.Time                         `json:"createdAt"`
	UpdatedAt    time.Time                         `json:"updatedAt"`
	ExpiresAt    time.Time                         `json:"expiresAt"`
}
type subtitleJobRecord struct {
	Status      subtitleJobStatus  `json:"status"`
	Request     subtitleJobRequest `json:"request"`
	Fingerprint string             `json:"fingerprint"`
}
type subtitleService struct {
	server        *Server
	config        RuntimeConfig
	root          string
	mu            sync.Mutex
	documents     map[string]subtitles.Document
	jobs          map[string]subtitleJobRecord
	requestIDs    map[string]string
	cancels       map[string]context.CancelFunc
	slots         chan struct{}
	reservedBytes int64
	transcribers  map[string]subtitles.Transcriber
	translator    subtitles.Translator
	prepareAudio  func(context.Context, subtitles.Source, subtitles.Range, string) error
}

func newSubtitleService(server *Server, config RuntimeConfig) (*subtitleService, error) {
	defaults := DefaultRuntimeConfig()
	if strings.TrimSpace(config.StagingDir) == "" {
		config.StagingDir = defaults.StagingDir
	}
	if config.SubtitleMaxJobs <= 0 {
		config.SubtitleMaxJobs = defaults.SubtitleMaxJobs
	}
	if config.SubtitleMaxAudioBytes <= 0 {
		config.SubtitleMaxAudioBytes = defaults.SubtitleMaxAudioBytes
	}
	if config.SubtitleRequestTimeout <= 0 {
		config.SubtitleRequestTimeout = defaults.SubtitleRequestTimeout
	}
	if config.RemoteTTL <= 0 {
		config.RemoteTTL = defaults.RemoteTTL
	}
	if config.RemoteCleanupInterval <= 0 {
		config.RemoteCleanupInterval = defaults.RemoteCleanupInterval
	}
	if config.StagingMaxBytes <= 0 {
		config.StagingMaxBytes = defaults.StagingMaxBytes
	}
	if config.GroqTranscriptionModel == "" {
		config.GroqTranscriptionModel = defaults.GroqTranscriptionModel
	}
	if config.OpenRouterTranscriptionModel == "" {
		config.OpenRouterTranscriptionModel = defaults.OpenRouterTranscriptionModel
	}
	s := &subtitleService{server: server, config: config, root: filepath.Join(config.StagingDir, "subtitles"), documents: map[string]subtitles.Document{}, jobs: map[string]subtitleJobRecord{}, requestIDs: map[string]string{}, cancels: map[string]context.CancelFunc{}, slots: make(chan struct{}, config.SubtitleMaxJobs), transcribers: map[string]subtitles.Transcriber{}}
	client := &http.Client{Timeout: config.SubtitleRequestTimeout}
	if config.GroqAPIKey != "" {
		s.transcribers["groq"] = subtitles.GroqTranscriber{HTTPProvider: subtitles.HTTPProvider{APIKey: config.GroqAPIKey, Model: config.GroqTranscriptionModel, Client: client}}
	}
	if config.OpenRouterAPIKey != "" {
		s.transcribers["openrouter"] = subtitles.OpenRouterTranscriber{HTTPProvider: subtitles.HTTPProvider{APIKey: config.OpenRouterAPIKey, Model: config.OpenRouterTranscriptionModel, Client: client}}
		if config.OpenRouterTranslationModel != "" {
			s.translator = subtitles.OpenRouterTranslator{HTTPProvider: subtitles.HTTPProvider{APIKey: config.OpenRouterAPIKey, Model: config.OpenRouterTranslationModel, Client: client, MaxOutputTokens: config.SubtitleTranslationMaxOutputTokens}}
		}
	}
	if server != nil {
		s.prepareAudio = server.prepareSubtitleAudio
	}
	if err := s.recover(); err != nil {
		return nil, err
	}
	go s.collect()
	return s, nil
}
func subtitleRequestFingerprint(request subtitleJobRequest, audioHash, model string) string {
	request.RequestID = ""
	data, _ := json.Marshal(request)
	digest := sha256.Sum256(append(data, []byte("\n"+audioHash+"\n"+model)...))
	return hex.EncodeToString(digest[:])
}
func (s *subtitleService) model(request subtitleJobRequest) string {
	if request.Operation == "translate" {
		return s.config.OpenRouterTranslationModel + "/" + subtitles.TranslationPromptVersion
	}
	if request.Provider == "groq" {
		return s.config.GroqTranscriptionModel
	}
	return s.config.OpenRouterTranscriptionModel
}
func (s *subtitleService) validateRequest(request subtitleJobRequest) error {
	if request.Version != 1 || len(request.RequestID) < 1 || len(request.RequestID) > 128 {
		return &subtitleAPIError{"subtitle_request_invalid", "Petición o identificador de subtítulos inválido."}
	}
	switch request.Operation {
	case "transcribe":
		if s.transcribers[request.Provider] == nil {
			return &subtitleAPIError{"provider_not_configured", "El proveedor de transcripción no está configurado."}
		}
		if request.Diarization && (request.Provider != "openrouter" || !subtitles.SupportsDiarization(s.config.OpenRouterTranscriptionModel)) {
			return &subtitleAPIError{"diarization_unavailable", "La identificación de hablantes requiere OpenRouter con Scribe compatible."}
		}
		if request.Range.StartMS < 0 || request.Range.EndMS <= request.Range.StartMS || request.Range.EndMS-request.Range.StartMS > 24*60*60*1000 || strings.TrimSpace(request.Source.Ref) == "" || len(request.Source.Ref) > 256 || len(request.Source.AudioTrackKey) > 256 {
			return &subtitleAPIError{"subtitle_request_invalid", "El origen o fragmento de subtítulos es inválido."}
		}
		if request.Source.Kind != "local" && request.Source.Kind != "staged" && request.Source.Kind != "remote" && request.Source.Kind != "client-local" {
			return &subtitleAPIError{"subtitle_source_invalid", "Tipo de origen no válido."}
		}
		if s.server != nil && !s.server.processingMode.UsesClient() {
			if request.Source.AudioTrackKey != "primary" {
				return &subtitleAPIError{"subtitle_source_invalid", "La pista de audio del servidor no está disponible."}
			}
			if _, err := s.server.resolveSubtitleInput(request.Source); err != nil {
				return &subtitleAPIError{"subtitle_source_invalid", "El medio original no está disponible; vuelve a cargarlo."}
			}
		}
		if request.SourceLanguage != "" && request.SourceLanguage != "auto" && !validSubtitleLanguage(request.SourceLanguage) {
			return &subtitleAPIError{"subtitle_language_invalid", "Código de idioma original inválido."}
		}
	case "translate":
		if s.translator == nil {
			return &subtitleAPIError{"translation_not_configured", "Configura OpenRouter y un modelo de traducción para traducir."}
		}
		if !supportedSubtitleLanguage(request.TargetLanguage) {
			return &subtitleAPIError{"subtitle_language_invalid", "Idioma de destino no admitido."}
		}
		doc, err := s.loadDocument(request.SubtitleID)
		if err != nil {
			return &subtitleAPIError{"subtitle_not_found", "El subtítulo original no está disponible."}
		}
		if request.Revision != doc.Revision || doc.BaseSubtitleID != "" {
			return &subtitleAPIError{"subtitle_revision_invalid", "Selecciona la revisión vigente del subtítulo original."}
		}
	default:
		return &subtitleAPIError{"subtitle_operation_invalid", "Operación de subtítulos inválida."}
	}
	return nil
}
func validSubtitleLanguage(value string) bool {
	if len(value) < 2 || len(value) > 3 {
		return false
	}
	for _, r := range value {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}
func supportedSubtitleLanguage(value string) bool {
	return value == "es" || value == "en" || value == "fr" || value == "de" || value == "it" || value == "pt"
}
func (s *subtitleService) createJob(request subtitleJobRequest, audioPath, audioHash string) (subtitleJobStatus, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fingerprint := subtitleRequestFingerprint(request, audioHash, s.model(request))
	if id, ok := s.requestIDs[request.RequestID]; ok && s.jobs[id].Status.ExpiresAt.After(time.Now()) {
		record := s.jobs[id]
		if record.Fingerprint != fingerprint {
			return subtitleJobStatus{}, false, &subtitleAPIError{"request_id_conflict", "Este identificador ya se utilizó con otra petición."}
		}
		return record.Status, false, nil
	}
	active := 0
	for _, record := range s.jobs {
		if record.Status.ExpiresAt.After(time.Now()) && (record.Status.State == "running" || record.Status.State == "pending") {
			active++
		}
	}
	if active >= s.config.SubtitleMaxJobs*4 {
		return subtitleJobStatus{}, false, &subtitleAPIError{"subtitle_queue_full", "La cola de subtítulos está llena; espera a que termine otro trabajo."}
	}
	now := time.Now().UTC()
	id := newOpaqueID("subjob_")
	status := subtitleJobStatus{ID: id, JobID: id, StatusURL: "/api/subtitle-jobs/" + id, RequestID: request.RequestID, Operation: request.Operation, State: "pending", Phase: "queued", Message: "Esperando para procesar subtítulos.", CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(s.config.RemoteTTL)}
	// Matching audio hashes are part of the fingerprint in client mode: a reused
	// tab identity alone must never substitute subtitles from different audio.
	for _, previous := range s.jobs {
		if previous.Fingerprint != fingerprint || previous.Status.State != "done" {
			continue
		}
		doc, err := s.loadDocumentLocked(previous.Status.SubtitleID)
		if err != nil {
			continue
		}
		status.State, status.Phase = "done", "done"
		status.Message, status.SubtitleID = "Subtítulos disponibles.", doc.ID
		if doc.ExpiresAt.Before(status.ExpiresAt) {
			status.ExpiresAt = doc.ExpiresAt
		}
		break
	}
	record := subtitleJobRecord{Status: status, Request: request, Fingerprint: fingerprint}
	if err := s.saveJSONLocked("jobs", id, record); err != nil {
		return subtitleJobStatus{}, false, err
	}
	s.jobs[id] = record
	s.requestIDs[request.RequestID] = id
	if status.State == "done" {
		return status, false, nil
	}
	ctx, cancel := context.WithDeadline(context.Background(), status.ExpiresAt)
	s.cancels[id] = cancel
	go s.runJob(ctx, id, audioPath)
	return status, true, nil
}
func (s *subtitleService) getJob(id string) (subtitleJobStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.jobs[id]
	if !ok || !record.Status.ExpiresAt.After(time.Now()) {
		return subtitleJobStatus{}, errSubtitleNotFound
	}
	return record.Status, nil
}
func (s *subtitleService) updateJob(id, state, phase, message string, apiError *subtitleAPIError, subtitleID string, details ...*subtitles.TranscriptErrorDetails) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.jobs[id]
	if !ok || record.Status.State == "cancelled" {
		return
	}
	record.Status.State = state
	record.Status.Phase = phase
	record.Status.Message = message
	record.Status.Error = apiError
	record.Status.ErrorDetails = nil
	if len(details) > 0 {
		record.Status.ErrorDetails = details[0]
	}
	record.Status.SubtitleID = subtitleID
	record.Status.UpdatedAt = time.Now().UTC()
	s.jobs[id] = record
	_ = s.saveJSONLocked("jobs", id, record)
}
func (s *subtitleService) cancelLocked(id string) {
	record, ok := s.jobs[id]
	if !ok {
		return
	}
	if cancel := s.cancels[id]; cancel != nil {
		cancel()
	}
	if record.Status.State == "pending" || record.Status.State == "running" {
		record.Status.State = "cancelled"
		record.Status.Phase = "done"
		record.Status.Message = "Generación cancelada."
		record.Status.UpdatedAt = time.Now().UTC()
		s.jobs[id] = record
		_ = s.saveJSONLocked("jobs", id, record)
	}
}
func (s *subtitleService) cancelJob(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[id]; !ok {
		return errSubtitleNotFound
	}
	s.cancelLocked(id)
	return nil
}
func (s *subtitleService) runJob(ctx context.Context, id, audioPath string) {
	defer func() {
		if audioPath != "" {
			_ = os.Remove(audioPath)
		}
		s.mu.Lock()
		if cancel := s.cancels[id]; cancel != nil {
			cancel()
		}
		delete(s.cancels, id)
		s.mu.Unlock()
	}()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.SubtitleRequestTimeout)
	defer cancel()
	s.mu.Lock()
	record, ok := s.jobs[id]
	s.mu.Unlock()
	if !ok || ctx.Err() != nil {
		return
	}
	request := record.Request
	s.updateJob(id, "running", "preparing-audio", "Preparando audio del fragmento.", nil, "")
	var doc subtitles.Document
	var err error
	if request.Operation == "transcribe" {
		if audioPath == "" {
			reserved := false
			if err = s.reserveAudio(); err == nil {
				reserved = true
			}
			audioPath = filepath.Join(s.root, "audio", newOpaqueID("audio_")+".mp3")
			if err != nil {
				err = &subtitleAPIError{"staging_quota_exceeded", "No queda espacio temporal para preparar el audio."}
			} else if s.prepareAudio == nil {
				err = &subtitleAPIError{"audio_preparation_unavailable", "La preparación de audio no está disponible."}
			} else {
				err = s.prepareAudio(ctx, request.Source, request.Range, audioPath)
			}
			if reserved {
				s.releaseAudioReservation()
			}
		}
		if err == nil {
			info, statErr := os.Stat(audioPath)
			if statErr != nil || info.Size() <= 0 {
				err = &subtitleAPIError{"audio_unavailable", "No se pudo preparar el audio del fragmento."}
			} else if info.Size() > s.config.SubtitleMaxAudioBytes {
				err = &subtitleAPIError{"audio_too_large", "El audio del fragmento supera el límite; selecciona un fragmento más corto."}
			}
		}
		if err == nil {
			s.mu.Lock()
			err = s.ensureCapacityLocked(0)
			s.mu.Unlock()
		}
		if err == nil {
			err = validateSubtitleAudio(audioPath, request.Range.EndMS-request.Range.StartMS)
		}
		if err == nil {
			s.updateJob(id, "running", "transcribing", "Transcribiendo con el proveedor seleccionado.", nil, "")
			var transcript subtitles.Transcript
			transcript, err = s.transcribers[request.Provider].Transcribe(ctx, audioPath, subtitles.TranscribeOptions{Language: request.SourceLanguage, Diarization: request.Diarization, DurationMS: request.Range.EndMS - request.Range.StartMS})
			if err == nil {
				now := time.Now().UTC()
				doc = subtitles.Document{Version: 1, ID: newOpaqueID("sub_"), Revision: 1, Source: request.Source, Range: request.Range, RangeKey: subtitles.RangeKey(request.Source, request.Range), Timeline: "clip", Language: transcript.Language, Diarization: request.Diarization, Provider: request.Provider, Model: s.model(request), Cues: transcript.Cues, CreatedAt: now, ExpiresAt: record.Status.ExpiresAt}
			}
		}
	} else {
		doc, err = s.loadDocument(request.SubtitleID)
		if err == nil {
			s.updateJob(id, "running", "translating", "Traduciendo el SRT completo.", nil, "")
			var candidate string
			candidate, err = s.translator.Translate(ctx, subtitles.SRT(doc, false), request.TargetLanguage)
			if err == nil {
				s.updateJob(id, "running", "validating", "Validando bloques y tiempos de la traducción.", nil, "")
				var cues []subtitles.Cue
				cues, err = subtitles.ValidateTranslation(doc.Cues, candidate)
				if err != nil {
					err = &subtitleAPIError{subtitles.ErrorCode(err), "La traducción no conserva todos los bloques y tiempos originales."}
				} else {
					doc.BaseSubtitleID = doc.ID
					doc.ID = newOpaqueID("sub_")
					doc.Revision = 1
					doc.Language = request.TargetLanguage
					doc.Provider = "openrouter"
					doc.Model = s.config.OpenRouterTranslationModel
					doc.PromptVersion = subtitles.TranslationPromptVersion
					doc.Cues = cues
					doc.CreatedAt = time.Now().UTC()
					if doc.ExpiresAt.After(record.Status.ExpiresAt) {
						doc.ExpiresAt = record.Status.ExpiresAt
					}
				}
			}
		}
	}
	if err == nil {
		digest := sha256.Sum256([]byte(subtitles.SRT(doc, false)))
		doc.ContentHash = hex.EncodeToString(digest[:])
		err = s.commitDocument(ctx, id, doc)
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			_ = s.cancelJob(id)
			return
		}
		var providerErr *subtitles.ProviderError
		errors.As(err, &providerErr)
		var apiError *subtitleAPIError
		if !errors.As(err, &apiError) {
			code := subtitles.ErrorCode(err)
			message := "No se pudo completar el trabajo de subtítulos."
			if providerErr != nil {
				message = providerErr.Message
			}
			if code == "provider_timeout" {
				message = "El trabajo agotó el tiempo disponible; prueba un fragmento más corto."
			}
			apiError = &subtitleAPIError{Code: code, Message: message}
		}
		var details *subtitles.TranscriptErrorDetails
		if providerErr != nil {
			details = providerErr.Details
		}
		s.updateJob(id, "error", "done", apiError.Message, apiError, "", details)
		// The original job outcome is durable before diagnostic storage. A quota
		// or filesystem failure here must not replace its provider error code.
		if request.Operation == "transcribe" && providerErr != nil {
			_ = s.saveDiagnostic(id, providerErr)
		}
		return
	}
}

// Publishing the document and finishing its job share one lock. Cancellation
// cannot leave a published but orphaned result between these two transitions.
func (s *subtitleService) commitDocument(ctx context.Context, id string, doc subtitles.Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.jobs[id]
	if !exists || record.Status.State == "cancelled" {
		return context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if doc.BaseSubtitleID != "" {
		if _, err := s.loadDocumentLocked(doc.BaseSubtitleID); err != nil {
			return err
		}
	}
	// Journal the result identity before writing it. On restart a completed
	// document can finish this job without repeating its billable provider call.
	record.Status.SubtitleID = doc.ID
	if err := s.saveJSONLocked("jobs", id, record); err != nil {
		return err
	}
	if err := s.storeDocumentLocked(doc); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = s.deleteDocumentLocked(doc.ID)
		return err
	}
	record.Status.State, record.Status.Phase = "done", "done"
	record.Status.Message, record.Status.SubtitleID = "Subtítulos disponibles.", doc.ID
	record.Status.Error, record.Status.UpdatedAt = nil, time.Now().UTC()
	if err := s.saveJSONLocked("jobs", id, record); err != nil {
		_ = s.deleteDocumentLocked(doc.ID)
		return err
	}
	s.jobs[id] = record
	return nil
}
func (s *subtitleService) reserveAudio() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCapacityLocked(s.config.SubtitleMaxAudioBytes); err != nil {
		return fmt.Errorf("%w", err)
	}
	s.reservedBytes += s.config.SubtitleMaxAudioBytes
	return nil
}
func (s *subtitleService) releaseAudioReservation() {
	s.mu.Lock()
	s.reservedBytes -= s.config.SubtitleMaxAudioBytes
	s.mu.Unlock()
}
