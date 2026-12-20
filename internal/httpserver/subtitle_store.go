package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"mediaflow/internal/subtitles"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errSubtitleNotFound = errors.New("subtítulos no disponibles o caducados")

func (s *subtitleService) manifestPath(kind, id string) string {
	return filepath.Join(s.root, kind, id+".json")
}
func (s *subtitleService) saveJSONLocked(kind, id string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > subtitles.MaxProviderResponseBytes {
		return errors.New("el manifiesto de subtítulos supera el límite")
	}
	reserve := int64(len(data))
	if info, statErr := os.Stat(s.manifestPath(kind, id)); statErr == nil {
		reserve -= info.Size()
	}
	if reserve < 0 {
		reserve = 0
	}
	if err = s.ensureCapacityLocked(reserve); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Join(s.root, kind), ".manifest-")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, s.manifestPath(kind, id))
}
func (s *subtitleService) ensureCapacityLocked(reserve int64) error {
	size, err := directorySize(s.config.StagingDir)
	if err != nil {
		return err
	}
	if reserve < 0 || size+s.reservedBytes+reserve > s.config.StagingMaxBytes {
		return &subtitleAPIError{"staging_quota_exceeded", "El almacenamiento temporal está lleno; espera a su limpieza o reduce el fragmento."}
	}
	return nil
}
func (s *subtitleService) loadDocument(id string) (subtitles.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadDocumentLocked(id)
}
func (s *subtitleService) loadDocumentLocked(id string) (subtitles.Document, error) {
	if !validOpaqueID(id, "sub_") {
		return subtitles.Document{}, errSubtitleNotFound
	}
	doc, ok := s.documents[id]
	if !ok || !doc.ExpiresAt.After(time.Now()) {
		return subtitles.Document{}, errSubtitleNotFound
	}
	doc.Cues = append([]subtitles.Cue(nil), doc.Cues...)
	return doc, nil
}
func (s *subtitleService) storeDocumentLocked(doc subtitles.Document) error {
	if err := subtitles.ValidateDocument(doc); err != nil {
		return err
	}
	if err := s.saveJSONLocked("documents", doc.ID, doc); err != nil {
		return err
	}
	s.documents[doc.ID] = doc
	return nil
}
func (s *subtitleService) recover() error {
	for _, kind := range []string{"documents", "jobs", "audio", "diagnostics"} {
		if err := os.MkdirAll(filepath.Join(s.root, kind), 0700); err != nil {
			return err
		}
		if kind == "diagnostics" {
			if err := os.Chmod(filepath.Join(s.root, kind), 0700); err != nil {
				return err
			}
		}
	}
	// A restart never resumes billable calls. Prepared audio was temporary and is
	// removed even when an interrupted job's manifest is retained for diagnostics.
	entries, err := os.ReadDir(filepath.Join(s.root, "audio"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			_ = os.Remove(filepath.Join(s.root, "audio", entry.Name()))
		}
	}
	now := time.Now().UTC()
	for _, kind := range []string{"documents", "jobs"} {
		if kind == "jobs" {
			// A translation cannot outlive or survive deletion of its original.
			for id, doc := range s.documents {
				if doc.BaseSubtitleID != "" {
					if _, ok := s.documents[doc.BaseSubtitleID]; !ok {
						delete(s.documents, id)
						_ = os.Remove(s.manifestPath("documents", id))
					}
				}
			}
		}
		entries, err := os.ReadDir(filepath.Join(s.root, kind))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				if !entry.IsDir() && strings.HasPrefix(entry.Name(), ".manifest-") {
					_ = os.Remove(filepath.Join(s.root, kind, entry.Name()))
				}
				continue
			}
			path := filepath.Join(s.root, kind, entry.Name())
			info, err := entry.Info()
			if err != nil || info.Size() > subtitles.MaxProviderResponseBytes {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if kind == "documents" {
				var doc subtitles.Document
				if json.Unmarshal(data, &doc) != nil || !validOpaqueID(doc.ID, "sub_") || doc.ID+".json" != entry.Name() || subtitles.ValidateDocument(doc) != nil {
					continue
				}
				if !doc.ExpiresAt.After(now) {
					_ = os.Remove(path)
					continue
				}
				s.documents[doc.ID] = doc
				continue
			}
			var record subtitleJobRecord
			if json.Unmarshal(data, &record) != nil || !validOpaqueID(record.Status.ID, "subjob_") || record.Status.ID+".json" != entry.Name() {
				continue
			}
			if !record.Status.ExpiresAt.After(now) {
				_ = os.Remove(path)
				continue
			}
			if record.Status.State == "pending" || record.Status.State == "running" {
				if doc, exists := s.documents[record.Status.SubtitleID]; exists &&
					((record.Request.Operation == "transcribe" && doc.Source == record.Request.Source && doc.Range == record.Request.Range && doc.Provider == record.Request.Provider && doc.Diarization == record.Request.Diarization) ||
						(record.Request.Operation == "translate" && doc.BaseSubtitleID == record.Request.SubtitleID && doc.Language == record.Request.TargetLanguage)) {
					record.Status.State, record.Status.Phase = "done", "done"
					record.Status.Message, record.Status.Error = "Subtítulos disponibles.", nil
					record.Status.UpdatedAt = now
					if err := s.saveJSONLocked("jobs", record.Status.ID, record); err != nil {
						return err
					}
					s.jobs[record.Status.ID] = record
					s.requestIDs[record.Request.RequestID] = record.Status.ID
					continue
				}
				record.Status.SubtitleID = ""
				record.Status.State = "error"
				record.Status.Phase = "done"
				record.Status.Error = &subtitleAPIError{"job_interrupted", "El servidor se reinició durante el trabajo; vuelve a generarlo."}
				record.Status.Message = record.Status.Error.Message
				record.Status.UpdatedAt = now
				if err := s.saveJSONLocked("jobs", record.Status.ID, record); err != nil {
					return err
				}
			}
			if record.Status.State == "done" {
				if _, exists := s.documents[record.Status.SubtitleID]; !exists {
					record.Status.State, record.Status.SubtitleID = "error", ""
					record.Status.Error = &subtitleAPIError{"subtitle_not_found", "El resultado de subtítulos ya no está disponible."}
					record.Status.Message, record.Status.UpdatedAt = record.Status.Error.Message, now
					if err := s.saveJSONLocked("jobs", record.Status.ID, record); err != nil {
						return err
					}
				}
			}
			s.jobs[record.Status.ID] = record
			s.requestIDs[record.Request.RequestID] = record.Status.ID
		}
	}
	// Diagnostic bodies stay private on disk and are not read into the job API.
	// Recovery removes expired/orphan files but retains live failed-job captures.
	s.cleanupDiagnosticsLocked(now)
	return nil
}
func (s *subtitleService) deleteDocument(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.loadDocumentLocked(id); err != nil {
		return err
	}
	return s.deleteDocumentLocked(id)
}
func (s *subtitleService) deleteDocumentLocked(id string) error {
	for child, doc := range s.documents {
		if doc.BaseSubtitleID == id {
			if err := s.deleteDocumentLocked(child); err != nil {
				return err
			}
		}
	}
	for jobID, record := range s.jobs {
		if record.Status.State == "done" && record.Status.SubtitleID == id {
			record.Status.State, record.Status.SubtitleID = "error", ""
			record.Status.Error = &subtitleAPIError{"subtitle_not_found", "El resultado de subtítulos se eliminó o ha caducado."}
			record.Status.Message, record.Status.UpdatedAt = record.Status.Error.Message, time.Now().UTC()
			s.jobs[jobID] = record
			_ = s.saveJSONLocked("jobs", jobID, record)
		}
		if record.Request.SubtitleID == id && (record.Status.State == "pending" || record.Status.State == "running") {
			s.cancelLocked(jobID)
		}
	}
	delete(s.documents, id)
	err := os.Remove(s.manifestPath("documents", id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (s *subtitleService) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, doc := range s.documents {
		if !doc.ExpiresAt.After(now) {
			_ = s.deleteDocumentLocked(id)
		}
	}
	for id, record := range s.jobs {
		if !record.Status.ExpiresAt.After(now) {
			s.cancelLocked(id)
			delete(s.jobs, id)
			delete(s.requestIDs, record.Request.RequestID)
			_ = os.Remove(s.manifestPath("jobs", id))
			_ = os.Remove(s.manifestPath("diagnostics", id))
		}
	}
	s.cleanupDiagnosticsLocked(now)
}
func (s *subtitleService) collect() {
	ticker := time.NewTicker(s.config.RemoteCleanupInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.cleanup()
	}
}
func (s *subtitleService) validateSelection(selection subtitles.Selection, source subtitles.Source, r subtitles.Range) ([]subtitles.Document, error) {
	if err := subtitles.ValidateSpeakerNames(selection.SpeakerNames); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if selection.Delivery == "none" || selection.Delivery == "" {
		if len(selection.Tracks) > 0 {
			return nil, errors.New("sin subtítulos no debe incluir pistas")
		}
		return nil, nil
	}
	if selection.Delivery != "burn" && selection.Delivery != "sidecar" {
		return nil, errors.New("entrega de subtítulos inválida")
	}
	if len(selection.Tracks) < 1 || len(selection.Tracks) > 2 {
		return nil, errors.New("selecciona una o dos pistas de subtítulos")
	}
	seen := map[string]bool{}
	positions := map[string]bool{}
	documents := []subtitles.Document{}
	for _, track := range selection.Tracks {
		doc, err := s.loadDocumentLocked(track.SubtitleID)
		if err != nil {
			return nil, err
		}
		if doc.Revision != track.Revision {
			return nil, errors.New("la revisión de subtítulos está desactualizada")
		}
		if doc.Source != source || doc.Range != r || doc.RangeKey != subtitles.RangeKey(source, r) {
			return nil, errors.New("los subtítulos no corresponden al origen, pista y fragmento seleccionados")
		}
		if seen[doc.ID] {
			return nil, errors.New("una pista de subtítulos está duplicada")
		}
		seen[doc.ID] = true
		if selection.Delivery == "burn" {
			if track.Position != "top" && track.Position != "bottom" {
				return nil, errors.New("posición de subtítulos inválida")
			}
			if positions[track.Position] {
				return nil, errors.New("dos pistas necesitan posiciones diferentes")
			}
			positions[track.Position] = true
		}
		documents = append(documents, doc)
	}
	if len(documents) == 2 {
		a, b := documents[0], documents[1]
		if a.BaseSubtitleID != b.ID && b.BaseSubtitleID != a.ID {
			return nil, fmt.Errorf("las dos pistas deben ser original y su traducción")
		}
	}
	return documents, nil
}

// subtitleDiagnosticRecord is private diagnostic data; it is never returned by
// an HTTP handler or formatted into logs. No request headers or API keys enter it.
type subtitleDiagnosticOptions struct {
	DurationMS     int64  `json:"durationMs"`
	Diarization    bool   `json:"diarization"`
	SourceLanguage string `json:"sourceLanguage"`
}

type subtitleDiagnosticRecord struct {
	Version      int                               `json:"version"`
	JobID        string                            `json:"jobId"`
	Provider     string                            `json:"provider"`
	Model        string                            `json:"model"`
	Code         string                            `json:"code"`
	Details      *subtitles.TranscriptErrorDetails `json:"details,omitempty"`
	Response     json.RawMessage                   `json:"response"`
	CreatedAt    time.Time                         `json:"createdAt"`
	ExpiresAt    time.Time                         `json:"expiresAt"`
	Range        subtitles.Range                   `json:"range"`
	Options      subtitleDiagnosticOptions         `json:"options"`
	ResponseText *string                           `json:"responseText,omitempty"`
}

func (s *subtitleService) saveDiagnostic(id string, providerErr *subtitles.ProviderError) error {
	if providerErr == nil || providerErr.RawResponse == nil {
		return nil
	}
	if !validOpaqueID(id, "subjob_") || len(providerErr.RawResponse) > subtitles.MaxProviderResponseBytes {
		return errors.New("invalid subtitle diagnostic")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.jobs[id]
	if !exists || record.Request.Operation != "transcribe" || record.Status.State != "error" || !record.Status.ExpiresAt.After(time.Now()) {
		return nil
	}
	response := json.RawMessage(providerErr.RawResponse)
	var responseText *string
	// HTTP 200 can still contain malformed JSON. Keep the exact text separately
	// in this private artifact, and leave response null for machine-readable JSON.
	if !json.Valid(response) {
		text := string(response)
		responseText = &text
		response = nil
	}
	diagnostic := subtitleDiagnosticRecord{Version: 1, JobID: id, Provider: record.Request.Provider, Model: s.model(record.Request), Code: providerErr.Code, Details: providerErr.Details, Response: response, ResponseText: responseText, Range: record.Request.Range, Options: subtitleDiagnosticOptions{DurationMS: record.Request.Range.EndMS - record.Request.Range.StartMS, Diarization: record.Request.Diarization, SourceLanguage: record.Request.SourceLanguage}, CreatedAt: time.Now().UTC(), ExpiresAt: record.Status.ExpiresAt}
	return s.saveJSONLocked("diagnostics", id, diagnostic)
}

func (s *subtitleService) cleanupDiagnosticsLocked(now time.Time) {
	entries, err := os.ReadDir(filepath.Join(s.root, "diagnostics"))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(s.root, "diagnostics", entry.Name())
		if strings.HasPrefix(entry.Name(), ".manifest-") {
			_ = os.Remove(path)
			continue
		}
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		job, exists := s.jobs[id]
		if !validOpaqueID(id, "subjob_") || !exists || !job.Status.ExpiresAt.After(now) {
			_ = os.Remove(path)
		}
	}
}
