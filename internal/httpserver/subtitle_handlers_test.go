package httpserver

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"mediaflow/internal/subtitles"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type subtitleTranscriberFunc func(context.Context, string, subtitles.TranscribeOptions) (subtitles.Transcript, error)

func (f subtitleTranscriberFunc) Transcribe(c context.Context, p string, o subtitles.TranscribeOptions) (subtitles.Transcript, error) {
	return f(c, p, o)
}

type subtitleTranslatorFunc func(context.Context, string, string) (string, error)

func (f subtitleTranslatorFunc) Translate(c context.Context, s, l string) (string, error) {
	return f(c, s, l)
}
func newTestSubtitleServer(t *testing.T, mode ProcessingMode) *Server {
	t.Helper()
	config := DefaultRuntimeConfig()
	config.StagingDir = t.TempDir()
	config.ProcessingMode = mode
	server := &Server{mux: http.NewServeMux(), processingMode: mode}
	service, err := newSubtitleService(nil, config)
	if err != nil {
		t.Fatal(err)
	}
	server.subtitles = service
	server.registerSubtitleRoutes()
	return server
}
func subtitleFixtureWAV(durationMS int) []byte {
	dataSize := durationMS * 32
	data := make([]byte, 44+dataSize)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 16000)
	binary.LittleEndian.PutUint32(data[28:32], 32000)
	binary.LittleEndian.PutUint16(data[32:34], 2)
	binary.LittleEndian.PutUint16(data[34:36], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(dataSize))
	return data
}
func subtitleFixtureRequest() subtitleJobRequest {
	return subtitleJobRequest{Version: 1, Operation: "transcribe", Source: subtitles.Source{Kind: "local", Ref: "client-session-example", AudioTrackKey: "primary"}, Range: subtitles.Range{StartMS: 80000, EndMS: 82000}, Provider: "groq", SourceLanguage: "auto", RequestID: "test-request-1"}
}
func subtitleMultipartRequest(t *testing.T, metadata subtitleJobRequest, audio []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	data, _ := json.Marshal(metadata)
	_ = writer.WriteField("request", string(data))
	file, _ := writer.CreateFormFile("audio", "clip.wav")
	_, _ = file.Write(audio)
	_ = writer.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/subtitle-jobs", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	return r
}
func waitSubtitleJob(t *testing.T, service *subtitleService, id string) subtitleJobStatus {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status, err := service.getJob(id)
		if err != nil {
			t.Fatal(err)
		}
		if status.State == "done" || status.State == "error" || status.State == "cancelled" {
			return status
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("subtitle job did not finish")
	return subtitleJobStatus{}
}
func doSubtitleJSON(t *testing.T, server *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, _ := json.Marshal(body)
	request := httptest.NewRequest(method, path, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}
func createFixtureSubtitleDoc(t *testing.T, service *subtitleService) subtitles.Document {
	t.Helper()
	source := subtitleFixtureRequest().Source
	selected := subtitleFixtureRequest().Range
	now := time.Now().UTC()
	doc := subtitles.Document{Version: 1, ID: newOpaqueID("sub_"), Revision: 1, Source: source, Range: selected, RangeKey: subtitles.RangeKey(source, selected), Timeline: "clip", Language: "en", Diarization: true, Provider: "openrouter", Model: "elevenlabs/scribe-v2", Cues: []subtitles.Cue{{Index: 1, StartMS: 100, EndMS: 1100, Text: "Hello.", SpeakerID: "speaker_0"}}, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	service.mu.Lock()
	err := service.storeDocumentLocked(doc)
	service.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
func TestSubtitleCapabilitiesStartWithoutCredentials(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	response := doSubtitleJSON(t, server, http.MethodGet, "/api/subtitle-capabilities", nil)
	if response.Code != 200 || strings.Contains(response.Body.String(), "APIKey") {
		t.Fatal(response.Body.String())
	}
	var body struct {
		Providers []struct {
			Enabled bool `json:"enabled"`
		}
		Translation struct {
			Enabled bool `json:"enabled"`
		}
	}
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	if len(body.Providers) != 2 || body.Providers[0].Enabled || body.Providers[1].Enabled || body.Translation.Enabled {
		t.Fatal(response.Body.String())
	}
	response = doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-jobs", subtitleFixtureRequest())
	if response.Code != 400 {
		t.Fatal(response.Body.String())
	}
}
func TestClientSubtitleTranscriptionNeverRunsNativeAndReusesRequests(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	var native, calls atomic.Int32
	server.subtitles.prepareAudio = func(context.Context, subtitles.Source, subtitles.Range, string) error { native.Add(1); return nil }
	server.subtitles.transcribers["groq"] = subtitleTranscriberFunc(func(ctx context.Context, path string, options subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		calls.Add(1)
		if filepath.Ext(path) != ".wav" || options.DurationMS != 2000 {
			t.Error("wrong prepared audio or duration")
		}
		return subtitles.Transcript{Language: "en", Cues: []subtitles.Cue{{Index: 1, StartMS: 100, EndMS: 1000, Text: "Hello"}}}, nil
	})
	metadata := subtitleFixtureRequest()
	post := func(meta subtitleJobRequest, audio []byte) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, subtitleMultipartRequest(t, meta, audio))
		return response
	}
	response := post(metadata, subtitleFixtureWAV(2000))
	if response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	var job subtitleJobStatus
	_ = json.Unmarshal(response.Body.Bytes(), &job)
	status := waitSubtitleJob(t, server.subtitles, job.ID)
	if status.State != "done" || native.Load() != 0 || calls.Load() != 1 {
		t.Fatalf("status=%+v native=%d calls=%d", status, native.Load(), calls.Load())
	}
	doc, err := server.subtitles.loadDocument(status.SubtitleID)
	if err != nil || doc.Range.StartMS != 80000 || doc.Cues[0].StartMS != 100 || doc.Timeline != "clip" || doc.ContentHash == "" {
		t.Fatalf("doc=%+v err=%v", doc, err)
	}
	response = post(metadata, subtitleFixtureWAV(2000))
	if response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	var duplicate subtitleJobStatus
	_ = json.Unmarshal(response.Body.Bytes(), &duplicate)
	if duplicate.ID != job.ID || calls.Load() != 1 {
		t.Fatal("same request triggered a duplicate call")
	}
	changed := subtitleFixtureWAV(2000)
	changed[100] = 1
	response = post(metadata, changed)
	if response.Code != 409 {
		t.Fatalf("different payload=%d %s", response.Code, response.Body.String())
	}
	metadata.RequestID = "new-id-same-audio"
	response = post(metadata, subtitleFixtureWAV(2000))
	_ = json.Unmarshal(response.Body.Bytes(), &duplicate)
	if duplicate.State != "done" || duplicate.SubtitleID != status.SubtitleID || calls.Load() != 1 {
		t.Fatal("completed content was not reused")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(filepath.Join(server.subtitles.root, "audio"))
		if len(entries) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("prepared audio was not cleaned")
}
func TestSubtitleClientRejectsVideoWrongDurationAndOrigin(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	server.subtitles.transcribers["groq"] = subtitleTranscriberFunc(func(context.Context, string, subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		t.Error("should not call provider")
		return subtitles.Transcript{}, nil
	})
	for _, tc := range []struct {
		name   string
		audio  []byte
		origin string
		status int
	}{{"video", []byte("video/mp4 content"), "", 400}, {"duration", subtitleFixtureWAV(5000), "", 400}, {"origin", subtitleFixtureWAV(2000), "https://other.example", 403}} {
		t.Run(tc.name, func(t *testing.T) {
			request := subtitleMultipartRequest(t, subtitleFixtureRequest(), tc.audio)
			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}
			response := httptest.NewRecorder()
			server.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("%d %s", response.Code, response.Body.String())
			}
		})
	}
}
func TestSubtitleTranslationValidatesAndKeepsOriginalOnFailure(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	original := createFixtureSubtitleDoc(t, server.subtitles)
	var candidate = "1\n00:00:00,100 --> 00:00:01,100\nHola.\n\n"
	server.subtitles.translator = subtitleTranslatorFunc(func(ctx context.Context, srt, language string) (string, error) {
		if strings.Contains(srt, "Hablante") || (language != "es" && language != "fr") {
			t.Error("speaker labels leaked to LLM")
		}
		return candidate, nil
	})
	server.subtitles.config.OpenRouterTranslationModel = "operator/model"
	request := subtitleJobRequest{Version: 1, Operation: "translate", SubtitleID: original.ID, Revision: 1, TargetLanguage: "es", RequestID: "translate-1"}
	response := doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-jobs", request)
	if response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	var job subtitleJobStatus
	_ = json.Unmarshal(response.Body.Bytes(), &job)
	status := waitSubtitleJob(t, server.subtitles, job.ID)
	if status.State != "done" {
		t.Fatalf("%+v", status)
	}
	translated, err := server.subtitles.loadDocument(status.SubtitleID)
	if err != nil || translated.Cues[0].SpeakerID != "speaker_0" || translated.BaseSubtitleID != original.ID || translated.Range != original.Range || translated.PromptVersion != subtitles.TranslationPromptVersion {
		t.Fatalf("%+v %v", translated, err)
	}
	candidate = "1\n00:00:00,100 --> 00:00:01,101\nHola.\n\n"
	request.RequestID = "translate-bad"
	request.TargetLanguage = "fr"
	response = doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-jobs", request)
	_ = json.Unmarshal(response.Body.Bytes(), &job)
	status = waitSubtitleJob(t, server.subtitles, job.ID)
	if status.State != "error" || status.Error.Code != "translation_timestamp_mismatch" {
		t.Fatalf("%+v", status)
	}
	if _, err := server.subtitles.loadDocument(original.ID); err != nil {
		t.Fatal("failed translation deleted original")
	}
	response = doSubtitleJSON(t, server, http.MethodDelete, "/api/subtitles/"+original.ID, nil)
	if response.Code != 204 {
		t.Fatal(response.Body.String())
	}
	if _, err := server.subtitles.loadDocument(translated.ID); !errors.Is(err, errSubtitleNotFound) {
		t.Fatal("dependent translation survived original deletion")
	}
}
func TestSubtitleCancellationPropagatesAndCleansAudio(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	started := make(chan struct{})
	cancelled := make(chan struct{})
	server.subtitles.transcribers["groq"] = subtitleTranscriberFunc(func(ctx context.Context, path string, options subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return subtitles.Transcript{}, ctx.Err()
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, subtitleMultipartRequest(t, subtitleFixtureRequest(), subtitleFixtureWAV(2000)))
	var job subtitleJobStatus
	_ = json.Unmarshal(response.Body.Bytes(), &job)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("provider did not start")
	}
	response = doSubtitleJSON(t, server, http.MethodDelete, job.StatusURL, nil)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("provider cancellation did not propagate")
	}
	status := waitSubtitleJob(t, server.subtitles, job.ID)
	if status.State != "cancelled" {
		t.Fatalf("%+v", status)
	}
	if len(server.subtitles.documents) != 0 {
		t.Fatal("cancelled job published a document")
	}
}
func TestSubtitlePersistenceRecoversInterruptedJobsWithoutPaidCalls(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeServer)
	service := server.subtitles
	original := createFixtureSubtitleDoc(t, service)
	now := time.Now().UTC()
	id := newOpaqueID("subjob_")
	request := subtitleFixtureRequest()
	record := subtitleJobRecord{Status: subtitleJobStatus{ID: id, State: "running", Operation: "transcribe", RequestID: request.RequestID, CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour)}, Request: request, Fingerprint: "fixture"}
	service.mu.Lock()
	err := service.saveJSONLocked("jobs", id, record)
	service.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(service.root, "audio", "interrupted.mp3"), []byte("unused temporary audio"), 0600)
	recovered, err := newSubtitleService(nil, service.config)
	if err != nil {
		t.Fatal(err)
	}
	job, err := recovered.getJob(id)
	if err != nil || job.State != "error" || job.Error.Code != "job_interrupted" {
		t.Fatalf("%+v %v", job, err)
	}
	if _, err = recovered.loadDocument(original.ID); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(recovered.root, "audio"))
	if len(entries) != 0 {
		t.Fatal("recovery retained temporary audio")
	}
}
func TestSubtitleContentUsesClipSRTAndSourceVTT(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	for _, tc := range []struct{ query, expected string }{{"format=srt&speakers=1", "00:00:00,100 --> 00:00:01,100\nHablante 1: Hello."}, {"format=vtt&timeline=source", "00:01:20.100 --> 00:01:21.100"}, {"format=vtt&timeline=clip", "00:00:00.100 --> 00:00:01.100"}} {
		response := doSubtitleJSON(t, server, http.MethodGet, "/api/subtitles/"+doc.ID+"/content?"+tc.query, nil)
		if response.Code != 200 || !strings.Contains(response.Body.String(), tc.expected) {
			t.Fatal(response.Body.String())
		}
	}
}
func TestSubtitleRenderPlanRejectsStaleSourceAndUsesSharedASS(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	selection := subtitles.Selection{Delivery: "burn", Tracks: []subtitles.Track{{SubtitleID: doc.ID, Revision: 1, Position: "top"}}}
	request := map[string]any{"version": 1, "source": doc.Source, "range": doc.Range, "rangeKey": doc.RangeKey, "width": 640, "height": 360, "subtitles": selection}
	response := doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-render-plans", request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "assText") {
		t.Fatal(response.Body.String())
	}
	request["rangeKey"] = "stale"
	response = doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-render-plans", request)
	if response.Code != 400 {
		t.Fatal(response.Body.String())
	}
	selection.Tracks[0].Revision = 2
	if _, err := server.subtitles.validateSelection(selection, doc.Source, doc.Range); err == nil {
		t.Fatal("accepted stale revision")
	}
}
func TestSubtitleStoreTTLQuotaAndSafeIDs(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	service := server.subtitles
	if _, err := service.loadDocument("../../etc/passwd"); err == nil {
		t.Fatal("unsafe id accepted")
	}
	service.mu.Lock()
	doc.ExpiresAt = time.Now().Add(-time.Second)
	service.documents[doc.ID] = doc
	service.mu.Unlock()
	service.cleanup()
	if _, err := service.loadDocument(doc.ID); err == nil {
		t.Fatal("expired document survived")
	}
	if _, err := os.Stat(service.manifestPath("documents", doc.ID)); !os.IsNotExist(err) {
		t.Fatal("expired manifest survived")
	}
	service.config.StagingMaxBytes = 1024
	if err := service.reserveAudio(); err == nil {
		t.Fatal("quota was not enforced")
	}
}
func TestSubtitleServerRejectsClientAudioTransport(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeServer)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, subtitleMultipartRequest(t, subtitleFixtureRequest(), subtitleFixtureWAV(2000)))
	if response.Code != 400 || !strings.Contains(response.Body.String(), "subtitle_transport_invalid") {
		t.Fatal(response.Body.String())
	}
}

func TestSubtitleRecoveryCompletesJournaledResultWithoutAnotherProviderCall(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeServer)
	service := server.subtitles
	doc := createFixtureSubtitleDoc(t, service)
	request := subtitleFixtureRequest()
	request.Provider, request.Diarization = "openrouter", true
	now := time.Now().UTC()
	id := newOpaqueID("subjob_")
	record := subtitleJobRecord{Status: subtitleJobStatus{ID: id, State: "running", SubtitleID: doc.ID, CreatedAt: now, UpdatedAt: now, ExpiresAt: doc.ExpiresAt}, Request: request, Fingerprint: subtitleRequestFingerprint(request, "", service.model(request))}
	service.mu.Lock()
	err := service.saveJSONLocked("jobs", id, record)
	service.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := newSubtitleService(nil, service.config)
	if err != nil {
		t.Fatal(err)
	}
	job, err := recovered.getJob(id)
	if err != nil || job.State != "done" || job.SubtitleID != doc.ID {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	repeated, launched, err := recovered.createJob(request, "", "")
	if err != nil || launched || repeated.ID != id {
		t.Fatalf("recovery repeated provider request: %+v %v", repeated, err)
	}
}
func TestSubtitleCommitCancellationCannotPublishOrphanDocument(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	service := server.subtitles
	doc := createFixtureSubtitleDoc(t, service)
	service.mu.Lock()
	delete(service.documents, doc.ID)
	_ = os.Remove(service.manifestPath("documents", doc.ID))
	id := newOpaqueID("subjob_")
	service.jobs[id] = subtitleJobRecord{Status: subtitleJobStatus{ID: id, State: "cancelled", ExpiresAt: time.Now().Add(time.Hour)}}
	service.mu.Unlock()
	if err := service.commitDocument(context.Background(), id, doc); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := service.loadDocument(doc.ID); err == nil {
		t.Fatal("cancelled result was published")
	}
	service.mu.Lock()
	record := service.jobs[id]
	record.Status.State = "running"
	service.jobs[id] = record
	service.mu.Unlock()
	if err := service.commitDocument(context.Background(), id, doc); err != nil {
		t.Fatal(err)
	}
	if err := service.cancelJob(id); err != nil {
		t.Fatal(err)
	}
	status, _ := service.getJob(id)
	if status.State != "done" || status.SubtitleID != doc.ID {
		t.Fatal("cancel after completion orphaned result")
	}
}
func TestSubtitleExpiryCancelsPaidCallAndRemovesPreparedAudio(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	server.subtitles.config.RemoteTTL = 200 * time.Millisecond
	cancelled := make(chan struct{})
	server.subtitles.transcribers["groq"] = subtitleTranscriberFunc(func(ctx context.Context, path string, options subtitles.TranscribeOptions) (subtitles.Transcript, error) {
		<-ctx.Done()
		close(cancelled)
		return subtitles.Transcript{}, ctx.Err()
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, subtitleMultipartRequest(t, subtitleFixtureRequest(), subtitleFixtureWAV(2000)))
	if response.Code != 202 {
		t.Fatal(response.Body.String())
	}
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("expired job kept calling provider")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(filepath.Join(server.subtitles.root, "audio"))
		if len(entries) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("expired job retained temporary audio")
}
