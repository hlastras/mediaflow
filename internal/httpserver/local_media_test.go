package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildUploadedMediaProbeClassifiesAudioAndOutputs(t *testing.T) {
	result := decodeProbeResult(t, `{
		"format":{"format_name":"wav","duration":"12.500","size":"2400044"},
		"streams":[{"codec_type":"audio","codec_name":"pcm_s16le"}]
	}`)

	probe, err := buildUploadedMediaProbe(result, "wav")
	if err != nil {
		t.Fatalf("buildUploadedMediaProbe() error = %v", err)
	}
	if probe.MediaType != "audio" || probe.Container != "wav" || probe.MIMEType != "audio/wav" {
		t.Fatalf("unexpected classification: %#v", probe)
	}
	if probe.DurationSeconds != 12.5 || probe.SizeBytes != 2400044 {
		t.Fatalf("unexpected measurements: %#v", probe)
	}
	wantOutputs := []string{"original", "mp3", "m4a", "opus"}
	if !reflect.DeepEqual(probe.AvailableOutputs, wantOutputs) {
		t.Fatalf("AvailableOutputs = %#v, want %#v", probe.AvailableOutputs, wantOutputs)
	}
}

func TestBuildUploadedMediaProbeClassifiesVideoAndIgnoresCoverArt(t *testing.T) {
	result := decodeProbeResult(t, `{
		"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration":"7.25","size":"9000"},
		"streams":[
			{"codec_type":"video","codec_name":"mjpeg","width":600,"height":600,"disposition":{"attached_pic":1}},
			{"codec_type":"video","codec_name":"h264","width":1920,"height":1080,"disposition":{"attached_pic":0}},
			{"codec_type":"audio","codec_name":"aac"}
		]
	}`)

	probe, err := buildUploadedMediaProbe(result, ".mp4")
	if err != nil {
		t.Fatalf("buildUploadedMediaProbe() error = %v", err)
	}
	if probe.MediaType != "video" || probe.Width != 1920 || probe.Height != 1080 || probe.VideoCodec != "h264" {
		t.Fatalf("unexpected video metadata: %#v", probe)
	}
	if !reflect.DeepEqual(probe.AvailableOutputs, []string{"original"}) {
		t.Fatalf("video outputs = %#v, want original only", probe.AvailableOutputs)
	}
}

func TestBuildUploadedMediaProbeRejectsExtensionMismatch(t *testing.T) {
	result := decodeProbeResult(t, `{
		"format":{"format_name":"wav","duration":"1","size":"100"},
		"streams":[{"codec_type":"audio","codec_name":"pcm_s16le"}]
	}`)

	if _, err := buildUploadedMediaProbe(result, "mp3"); err == nil {
		t.Fatal("expected mismatched extension and container to be rejected")
	}
}

func TestLocalMediaStorePersistsIdentity(t *testing.T) {
	store := newLocalMediaStore(t.TempDir())
	media := localMedia{
		MediaID:          "media_0123456789abcdef",
		OriginalName:     "Entrevista final.wav",
		StoredFile:       "mediaflow-0123456789abcdef.wav",
		SizeBytes:        1024,
		DurationSeconds:  3.5,
		MediaType:        "audio",
		Container:        "wav",
		MIMEType:         "audio/wav",
		AvailableOutputs: []string{"original", "mp3"},
	}
	if err := store.save(media); err != nil {
		t.Fatalf("save() error = %v", err)
	}
	loaded, err := store.load(media.MediaID)
	if err != nil {
		t.Fatalf("load() error = %v", err)
	}
	if !reflect.DeepEqual(loaded, media) {
		t.Fatalf("loaded manifest = %#v, want %#v", loaded, media)
	}
}

func TestHandleUploadReturnsValidatedLocalMediaContract(t *testing.T) {
	store := newLocalMediaStore(t.TempDir())
	server := &Server{
		media: store,
		probeFile: func(_ context.Context, path, extension string) (uploadedMediaProbe, error) {
			if extension != "wav" {
				t.Fatalf("extension = %q, want wav", extension)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("uploaded file is not available to probe: %v", err)
			}
			return uploadedMediaProbe{
				SizeBytes:        4096,
				DurationSeconds:  8.25,
				MediaType:        "audio",
				Container:        "wav",
				MIMEType:         "audio/wav",
				AudioCodec:       "pcm_s16le",
				AvailableOutputs: []string{"original", "mp3", "m4a", "opus"},
			}, nil
		},
	}

	request := newUploadRequest(t, "Mi entrevista final.wav", []byte("fake wav contents"))
	responseRecorder := httptest.NewRecorder()
	server.handleUpload(responseRecorder, request)

	if responseRecorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %q", responseRecorder.Code, responseRecorder.Body.String())
	}
	var response uploadResponse
	if err := json.NewDecoder(responseRecorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !validLocalMediaID(response.MediaID) || response.MediaURL != "/media/"+response.MediaID {
		t.Fatalf("unexpected opaque identity: %#v", response)
	}
	if response.OriginalName != "Mi entrevista final.wav" || response.MediaType != "audio" || response.SizeBytes != 4096 {
		t.Fatalf("unexpected upload metadata: %#v", response)
	}
	if response.Width != nil || response.Height != nil {
		t.Fatalf("audio dimensions must be null: %#v", response)
	}
	if response.File != response.MediaID {
		t.Fatalf("legacy aliases must not expose a physical filename: %#v", response)
	}
	manifest, err := store.load(response.MediaID)
	if err != nil {
		t.Fatalf("load stored manifest: %v", err)
	}
	if manifest.OriginalName != response.OriginalName || filepath.Ext(manifest.StoredFile) != ".wav" {
		t.Fatalf("unexpected stored manifest: %#v", manifest)
	}
}

func TestClientModeRejectsAV1UploadBeforeCreatingManifest(t *testing.T) {
	store := newLocalMediaStore(t.TempDir())
	server := &Server{
		media:          store,
		processingMode: ProcessingModeClient,
		probeFile: func(_ context.Context, _, _ string) (uploadedMediaProbe, error) {
			return uploadedMediaProbe{
				SizeBytes:        4096,
				DurationSeconds:  12,
				MediaType:        "video",
				Container:        "mp4",
				MIMEType:         "video/mp4",
				VideoCodec:       "av1",
				AudioCodec:       "aac",
				AvailableOutputs: []string{"original"},
			}, nil
		},
	}

	request := newUploadRequest(t, "video-av1.mp4", []byte("fake mp4 contents"))
	response := httptest.NewRecorder()
	server.handleUpload(response, request)

	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "unsupported_input_codec") {
		t.Fatalf("body = %q, want typed codec error", response.Body.String())
	}
	entries, err := os.ReadDir(store.root)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("rejected upload left %d staging entries", len(entries))
	}
}

func TestHandleTrimRejectsOutputNotAdvertisedByManifest(t *testing.T) {
	store := newLocalMediaStore(t.TempDir())
	media := localMedia{
		MediaID:          "media_abcdef0123456789",
		OriginalName:     "Audio original.wav",
		StoredFile:       "mediaflow-abcdef0123456789.wav",
		MediaType:        "audio",
		Container:        "wav",
		AvailableOutputs: []string{"original", "mp3"},
	}
	if err := store.save(media); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	server := &Server{media: store}
	form := url.Values{
		"media_id": {media.MediaID},
		"start":    {"0"},
		"end":      {"1"},
		"output":   {"opus"},
	}
	request := httptest.NewRequest(http.MethodPost, "/api/trim", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	responseRecorder := httptest.NewRecorder()

	server.handleTrimCut(responseRecorder, request)

	if responseRecorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %q", responseRecorder.Code, http.StatusBadRequest, responseRecorder.Body.String())
	}
}

func decodeProbeResult(t *testing.T, raw string) ffprobeResult {
	t.Helper()
	var result ffprobeResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("decode ffprobe fixture: %v", err)
	}
	return result
}

func newUploadRequest(t *testing.T, name string, contents []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(contents); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}
