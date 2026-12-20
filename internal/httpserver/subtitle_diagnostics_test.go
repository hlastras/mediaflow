package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"mediaflow/internal/subtitles"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const privateDiagnosticResponse = `{"language":"eng","words":[{"start":1,"end":0.9,"word":"PRIVATE_TRANSCRIPT_MARKER","speaker":0}]}`

func diagnosticFixtureError(t *testing.T, body string) *subtitles.ProviderError {
	t.Helper()
	_, err := subtitles.NormalizeTranscript([]byte(body), subtitles.TranscribeOptions{DurationMS: 2000, Diarization: true})
	var providerErr *subtitles.ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatal("invalid diagnostic fixture")
	}
	providerErr.RawResponse = make([]byte, len(body))
	copy(providerErr.RawResponse, body)
	return providerErr
}
func waitSubtitleDiagnostic(t *testing.T, service *subtitleService, id string) []byte {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(service.manifestPath("diagnostics", id))
		if err == nil {
			return data
		}
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("diagnostic was not stored")
	return nil
}
func startFailedDiagnosticJob(t *testing.T, server *Server, body string) subtitleJobStatus {
	t.Helper()
	providerErr := diagnosticFixtureError(t, body)
	server.subtitles.transcribers["openrouter"] = subtitleTranscriberFunc(func(context.Context, string, subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		return subtitles.Transcript{}, providerErr
	})
	request := subtitleFixtureRequest()
	request.Provider, request.Diarization = "openrouter", true
	response := httptest.NewRecorder()
	server.ServeHTTP(response, subtitleMultipartRequest(t, request, subtitleFixtureWAV(2000)))
	if response.Code != 202 {
		t.Fatal("diagnostic fixture job was not accepted")
	}
	var status subtitleJobStatus
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	return waitSubtitleJob(t, server.subtitles, status.ID)
}

func TestSubtitleDiagnosticPrivateCapturePublicMetadataAndRecovery(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	job := startFailedDiagnosticJob(t, server, privateDiagnosticResponse)
	if job.State != "error" || job.Error.Code != "transcription_timestamps_invalid" || job.ErrorDetails == nil || job.ErrorDetails.Reason != "end_not_after_start" {
		t.Fatal("diagnostic changed job failure")
	}
	data := waitSubtitleDiagnostic(t, server.subtitles, job.ID)
	var diagnostic subtitleDiagnosticRecord
	if err := json.Unmarshal(data, &diagnostic); err != nil {
		t.Fatal(err)
	}
	if diagnostic.Version != 1 || diagnostic.JobID != job.ID || diagnostic.Provider != "openrouter" || diagnostic.Model != "elevenlabs/scribe-v2" || diagnostic.Code != job.Error.Code || diagnostic.Options.DurationMS != 2000 || !diagnostic.Options.Diarization || diagnostic.Options.SourceLanguage != "auto" || diagnostic.Range.StartMS != 80000 || !diagnostic.ExpiresAt.Equal(job.ExpiresAt) || !strings.Contains(string(diagnostic.Response), "PRIVATE_TRANSCRIPT_MARKER") {
		t.Fatal("private diagnostic lacks reproduction metadata")
	}
	if strings.Contains(string(data), "Authorization") || strings.Contains(string(data), "APIKey") {
		t.Fatal("diagnostic included request credentials")
	}
	for path, want := range map[string]os.FileMode{filepath.Join(server.subtitles.root, "diagnostics"): 0700, server.subtitles.manifestPath("diagnostics", job.ID): 0600} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != want {
			t.Fatal("diagnostic permissions are not private")
		}
	}
	response := doSubtitleJSON(t, server, http.MethodGet, job.StatusURL, nil)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "errorDetails") || strings.Contains(response.Body.String(), "PRIVATE_TRANSCRIPT_MARKER") || strings.Contains(response.Body.String(), "RawResponse") || strings.Contains(response.Body.String(), `"response"`) {
		t.Fatal("public job response leaked diagnostic payload")
	}
	recordData, err := os.ReadFile(server.subtitles.manifestPath("jobs", job.ID))
	if err != nil || strings.Contains(string(recordData), "PRIVATE_TRANSCRIPT_MARKER") {
		t.Fatal("job manifest contained private diagnostic payload")
	}
	response = doSubtitleJSON(t, server, http.MethodGet, "/api/subtitle-diagnostics/"+job.ID, nil)
	if response.Code != 404 {
		t.Fatal("diagnostics were exposed through HTTP")
	}
	recovered, err := newSubtitleService(nil, server.subtitles.config)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := recovered.getJob(job.ID)
	if err != nil || retained.Error.Code != job.Error.Code || retained.ErrorDetails == nil {
		t.Fatal("recovery lost safe error metadata")
	}
	if _, err := os.Stat(recovered.manifestPath("diagnostics", job.ID)); err != nil {
		t.Fatal("recovery discarded live diagnostic")
	}
	recovered.mu.Lock()
	record := recovered.jobs[job.ID]
	record.Status.ExpiresAt = time.Now().Add(-time.Second)
	recovered.jobs[job.ID] = record
	recovered.mu.Unlock()
	recovered.cleanup()
	if _, err := os.Stat(recovered.manifestPath("diagnostics", job.ID)); !os.IsNotExist(err) {
		t.Fatal("expired diagnostic survived job cleanup")
	}
}
func TestSubtitleDiagnosticInvalidAndEmptyJSONCapture(t *testing.T) {
	for _, body := range []string{"not JSON PRIVATE_TRANSCRIPT_MARKER", ""} {
		t.Run("invalid-json", func(t *testing.T) {
			server := newTestSubtitleServer(t, ProcessingModeClient)
			job := startFailedDiagnosticJob(t, server, body)
			var diagnostic subtitleDiagnosticRecord
			if err := json.Unmarshal(waitSubtitleDiagnostic(t, server.subtitles, job.ID), &diagnostic); err != nil {
				t.Fatal(err)
			}
			if diagnostic.ResponseText == nil || *diagnostic.ResponseText != body || string(diagnostic.Response) != "null" || job.Error.Code != "provider_response_invalid" {
				t.Fatal("malformed HTTP 200 response was not preserved privately")
			}
		})
	}
}
func TestSubtitleDiagnosticWriteFailurePreservesOriginalJobCode(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	dir := filepath.Join(server.subtitles.root, "diagnostics")
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("blocked directory fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	job := startFailedDiagnosticJob(t, server, privateDiagnosticResponse)
	if job.State != "error" || job.Error.Code != "transcription_timestamps_invalid" {
		t.Fatal("diagnostic write failure replaced original error")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		server.subtitles.mu.Lock()
		_, active := server.subtitles.cancels[job.ID]
		server.subtitles.mu.Unlock()
		if !active {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	data, err := os.ReadFile(server.subtitles.manifestPath("jobs", job.ID))
	if err != nil {
		t.Fatal(err)
	}
	var record subtitleJobRecord
	if json.Unmarshal(data, &record) != nil || record.Status.Error == nil || record.Status.Error.Code != job.Error.Code {
		t.Fatal("job outcome was not durable after diagnostic write failure")
	}
}
func TestSubtitleDiagnosticQuotaAndResponseLimitAreBestEffort(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	service := server.subtitles
	request := subtitleFixtureRequest()
	request.Provider = "openrouter"
	id := newOpaqueID("subjob_")
	now := time.Now().UTC()
	record := subtitleJobRecord{Request: request, Status: subtitleJobStatus{ID: id, State: "error", Error: &subtitleAPIError{Code: "transcription_timestamps_invalid", Message: "timing failed"}, ExpiresAt: now.Add(time.Hour)}}
	service.mu.Lock()
	err := service.saveJSONLocked("jobs", id, record)
	service.jobs[id] = record
	service.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	original := diagnosticFixtureError(t, privateDiagnosticResponse)
	usage, err := directorySize(service.config.StagingDir)
	if err != nil {
		t.Fatal(err)
	}
	service.config.StagingMaxBytes = usage + 16
	if err := service.saveDiagnostic(id, original); err == nil {
		t.Fatal("diagnostic bypassed global quota")
	}
	if _, err := os.Stat(service.manifestPath("diagnostics", id)); !os.IsNotExist(err) {
		t.Fatal("quota failure left diagnostic file")
	}
	oversized := *original
	oversized.RawResponse = make([]byte, subtitles.MaxProviderResponseBytes+1)
	if err := service.saveDiagnostic(id, &oversized); err == nil {
		t.Fatal("oversized diagnostic was accepted")
	}
	status, err := service.getJob(id)
	if err != nil || status.Error.Code != "transcription_timestamps_invalid" {
		t.Fatal("best-effort diagnostic failure changed job outcome")
	}
}
func TestSubtitleDiagnosticsRecoveryRemovesOrphansAndTightensPermissions(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	service := server.subtitles
	dir := filepath.Join(service.root, "diagnostics")
	id := newOpaqueID("subjob_")
	path := service.manifestPath("diagnostics", id)
	if err := os.WriteFile(path, []byte(`{"response":"PRIVATE_TRANSCRIPT_MARKER"}`), 0600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(dir, ".manifest-interrupted")
	_ = os.WriteFile(temp, []byte("private interrupted write"), 0600)
	_ = os.Chmod(dir, 0777)
	recovered, err := newSubtitleService(nil, service.config)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, temp} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("recovery retained orphan diagnostic")
		}
	}
	info, err := os.Stat(filepath.Join(recovered.root, "diagnostics"))
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("recovery did not restrict diagnostic directory")
	}
}
func TestSubtitleSuccessfulJobsDoNotCreateDiagnostics(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	server.subtitles.transcribers["groq"] = subtitleTranscriberFunc(func(context.Context, string, subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		return subtitles.Transcript{Language: "en", Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "OK"}}}, nil
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, subtitleMultipartRequest(t, subtitleFixtureRequest(), subtitleFixtureWAV(2000)))
	var status subtitleJobStatus
	_ = json.Unmarshal(response.Body.Bytes(), &status)
	job := waitSubtitleJob(t, server.subtitles, status.ID)
	if job.State != "done" {
		t.Fatal("valid fixture failed")
	}
	entries, err := os.ReadDir(filepath.Join(server.subtitles.root, "diagnostics"))
	if err != nil || len(entries) != 0 {
		t.Fatal("successful job captured a diagnostic")
	}
}
