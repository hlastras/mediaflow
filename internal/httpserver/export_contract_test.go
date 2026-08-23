package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTrimExportContractParsesSharedFields(t *testing.T) {
	request, err := parseTrimExportRequest(url.Values{
		"media_id":  {"media_0123456789abcdef"},
		"start":     {"1.250"},
		"end":       {"9.500"},
		"output":    {"mp4-compatible"},
		"precision": {"precise"},
	})
	if err != nil {
		t.Fatalf("parseTrimExportRequest() error = %v", err)
	}
	if request.MediaRef != "media_0123456789abcdef" || request.Output != "mp4-compatible" {
		t.Fatalf("unexpected request identity: %#v", request)
	}
	if request.Start != 1.25 || request.End != 9.5 || request.Precision != ExportPrecisionPrecise {
		t.Fatalf("unexpected request range: %#v", request)
	}
}

func TestNativeExportPlansUseSharedOperations(t *testing.T) {
	fastRequest := trimExportRequest{Output: "original", Start: 2, End: 12, Precision: ExportPrecisionFast}
	fast, err := buildNativeExportPlan("input.mp4", "output.mp4", "mp4", false, fastRequest)
	if err != nil {
		t.Fatalf("fast plan error = %v", err)
	}
	if fast.Operation != ExportOperationFastCut || !slices.Contains(fast.Args, "copy") || slices.Contains(fast.Args, "libx264") {
		t.Fatalf("unexpected fast plan: %#v", fast)
	}

	preciseRequest := trimExportRequest{Start: 2, End: 12, Precision: ExportPrecisionPrecise}
	precise, err := buildNativeExportPlan("input.webm", "output.mp4", "mp4", false, preciseRequest)
	if err != nil {
		t.Fatalf("precise plan error = %v", err)
	}
	if precise.Operation != ExportOperationExactCut || !slices.Contains(precise.Args, "libx264") || !slices.Contains(precise.Args, "aac") {
		t.Fatalf("unexpected precise plan: %#v", precise)
	}

	audioRequest := trimExportRequest{Output: "mp3", Start: 2, End: 12, Precision: ExportPrecisionFast}
	audio, err := buildNativeExportPlan("input.wav", "output.mp3", "mp3", true, audioRequest)
	if err != nil {
		t.Fatalf("audio plan error = %v", err)
	}
	if audio.Operation != ExportOperationAudioConvert || !slices.Contains(audio.Args, "libmp3lame") {
		t.Fatalf("unexpected audio plan: %#v", audio)
	}
	originalAudio, err := buildNativeExportPlan("input.wav", "output.wav", "wav", true, fastRequest)
	if err != nil {
		t.Fatalf("original audio plan error = %v", err)
	}
	if originalAudio.Operation != ExportOperationAudioConvert || !slices.Contains(originalAudio.Args, "pcm_s16le") || slices.Contains(originalAudio.Args, "copy") {
		t.Fatalf("unexpected original audio plan: %#v", originalAudio)
	}
}

func TestServerModeForcesCompatiblePreciseExportForVP9(t *testing.T) {
	store := newLocalMediaStore(t.TempDir())
	media := localMedia{
		MediaID:          "media_0123456789abcdef",
		OriginalName:     "entrada.webm",
		StoredFile:       "mediaflow-0123456789abcdef.webm",
		MediaType:        "video",
		Container:        "webm",
		MIMEType:         "video/webm",
		VideoCodec:       "vp9",
		AudioCodec:       "opus",
		AvailableOutputs: []string{"original", "mp4-compatible"},
	}
	if err := os.WriteFile(filepath.Join(store.root, media.StoredFile), []byte("input"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.save(media); err != nil {
		t.Fatal(err)
	}

	called := false
	server := &Server{
		media:          store,
		processingMode: ProcessingModeServer,
		nativeFFmpegRunner: func(_ context.Context, args []string) error {
			called = true
			if !slices.Contains(args, "libx264") {
				t.Fatalf("precise server export did not select libx264: %#v", args)
			}
			return os.WriteFile(args[len(args)-1], []byte("result"), 0o600)
		},
	}
	form := url.Values{
		"media_id":  {media.MediaID},
		"start":     {"1"},
		"end":       {"4"},
		"output":    {"mp4-compatible"},
		"precision": {"fast"},
	}
	request := httptest.NewRequest(http.MethodPost, "/api/trim", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	server.handleTrimCut(response, request)

	if !called {
		t.Fatal("server mode did not execute the native FFmpeg runner")
	}
	if response.Code != http.StatusOK || response.Header().Get("X-MediaFlow-Operation") != string(ExportOperationExactCut) {
		t.Fatalf("status/operation = %d/%q; body=%q", response.Code, response.Header().Get("X-MediaFlow-Operation"), response.Body.String())
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "video/mp4") {
		t.Fatalf("Content-Type = %q, want video/mp4", contentType)
	}
}

func TestTrimValidationErrorsUseStableJSONContract(t *testing.T) {
	server := &Server{processingMode: ProcessingModeServer}
	request := httptest.NewRequest(http.MethodPost, "/api/trim", strings.NewReader("start=0&end=1"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	server.handleTrimCut(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("Content-Type = %q, want JSON", contentType)
	}
	if body := response.Body.String(); !strings.Contains(body, `"code":"media_required"`) {
		t.Fatalf("body = %q, want stable media_required code", body)
	}
}
