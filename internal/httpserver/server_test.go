package httpserver

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrimTemplateRendersRemoteExportCodecMetadata(t *testing.T) {
	server := &Server{
		templates:      mustBuildTemplates(filepath.Join("..", "..", "web", "templates")),
		processingMode: ProcessingModeClient,
	}
	data := server.page("MediaFlow – Cortar")
	data.RemoteSource = &remoteSourceManifest{
		ExportOptions: []remoteExportOptionPlan{{
			OptionID: "mf1_test",
			Kind:     "video",
			Format:   "mp4",
			Tracks: []remoteExportTrackPlan{
				{Role: "video", VideoCodec: "h264"},
				{Role: "audio", AudioCodec: "aac"},
			},
		}},
	}

	var rendered bytes.Buffer
	if err := server.templates["trim"].ExecuteTemplate(&rendered, "content", data); err != nil {
		t.Fatalf("render remote trim: %v", err)
	}
	if body := rendered.String(); !strings.Contains(body, `data-video-codec="h264"`) || !strings.Contains(body, `data-audio-codec="aac"`) {
		t.Fatalf("remote codec metadata missing from trim template: %s", body)
	}
}

func TestTrimTemplateRendersSharedVideoAndAudioViewsOnlyForVideo(t *testing.T) {
	server := &Server{
		templates:      mustBuildTemplates(filepath.Join("..", "..", "web", "templates")),
		processingMode: ProcessingModeClient,
	}

	videoData := server.page("MediaFlow – Cortar")
	videoData.MediaURL = "/media/example.mp4"
	var videoRendered bytes.Buffer
	if err := server.templates["trim"].ExecuteTemplate(&videoRendered, "content", videoData); err != nil {
		t.Fatalf("render video trim: %v", err)
	}
	videoBody := videoRendered.String()
	for _, expected := range []string{`id="mediaViewToggle"`, `id="viewVideoBtn"`, `id="viewAudioBtn"`, `id="waveformView"`, `<video id="trimPlayer"`} {
		if !strings.Contains(videoBody, expected) {
			t.Fatalf("video trim is missing %q", expected)
		}
	}

	audioData := server.page("MediaFlow – Cortar")
	audioData.MediaURL = "/media/example.mp3"
	audioData.IsAudio = true
	var audioRendered bytes.Buffer
	if err := server.templates["trim"].ExecuteTemplate(&audioRendered, "content", audioData); err != nil {
		t.Fatalf("render audio trim: %v", err)
	}
	if body := audioRendered.String(); strings.Contains(body, `id="mediaViewToggle"`) || !strings.Contains(body, `<audio id="trimPlayer"`) {
		t.Fatalf("audio trim rendered an invalid view switcher: %s", body)
	}
}

func TestEnvEnabled(t *testing.T) {
	for _, value := range []string{"1", "true", "TRUE", "yes", "on"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("MEDIAFLOW_TEST_FLAG", value)
			if !envEnabled("MEDIAFLOW_TEST_FLAG") {
				t.Fatalf("envEnabled() = false for %q", value)
			}
		})
	}
	t.Setenv("MEDIAFLOW_TEST_FLAG", "false")
	if envEnabled("MEDIAFLOW_TEST_FLAG") {
		t.Fatal("envEnabled() = true for false")
	}
}

func TestFFmpegLabIsHiddenUnlessEnabled(t *testing.T) {
	server := &Server{ffmpegLab: false}
	request := httptest.NewRequest(http.MethodGet, "/internal/ffmpeg-lab", nil)
	response := httptest.NewRecorder()

	server.handleFFmpegLab(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestFFmpegLabResponseEnablesCrossOriginIsolation(t *testing.T) {
	server := &Server{mux: http.NewServeMux()}
	request := httptest.NewRequest(http.MethodGet, "/internal/ffmpeg-lab", nil)
	response := httptest.NewRecorder()

	server.ServeHTTP(response, request)

	if got := response.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
		t.Fatalf("COOP = %q, want same-origin", got)
	}
	if got := response.Header().Get("Cross-Origin-Embedder-Policy"); got != "require-corp" {
		t.Fatalf("COEP = %q, want require-corp", got)
	}
}

func TestClientModeEnablesCrossOriginIsolationOnApplicationPages(t *testing.T) {
	server := &Server{mux: http.NewServeMux(), processingMode: ProcessingModeClient}
	request := httptest.NewRequest(http.MethodGet, "/trim", nil)
	response := httptest.NewRecorder()

	server.ServeHTTP(response, request)

	if got := response.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
		t.Fatalf("COOP = %q, want same-origin", got)
	}
	if got := response.Header().Get("Cross-Origin-Embedder-Policy"); got != "require-corp" {
		t.Fatalf("COEP = %q, want require-corp", got)
	}
}

func TestClientModeRefusesNativeTrimFallback(t *testing.T) {
	called := false
	server := &Server{
		processingMode: ProcessingModeClient,
		nativeFFmpegRunner: func(context.Context, []string) error {
			called = true
			return nil
		},
	}
	request := httptest.NewRequest(http.MethodPost, "/api/trim", nil)
	response := httptest.NewRecorder()

	server.handleTrimCut(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
	if body := response.Body.String(); !strings.Contains(body, "client_processing_required") {
		t.Fatalf("body = %q, want typed client-processing error", body)
	}
	if called {
		t.Fatal("client mode invoked the native FFmpeg runner")
	}
}

func TestClientModeRefusesNativeAudioConversion(t *testing.T) {
	server := &Server{processingMode: ProcessingModeClient}
	form := strings.NewReader("url=https%3A%2F%2Fexample.test%2Faudio&format_id=140&container=mp3")
	request := httptest.NewRequest(http.MethodPost, "/api/download/start", form)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	server.handleDownloadStart(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body = %q", response.Code, http.StatusConflict, response.Body.String())
	}
	if body := response.Body.String(); !strings.Contains(body, "client_processing_required") {
		t.Fatalf("body = %q, want typed client-processing error", body)
	}
}

func TestFFmpegAssetsHaveWASMAndWorkerHeaders(t *testing.T) {
	header := make(http.Header)
	setStaticAssetHeaders(header, "/static/vendor/ffmpeg/core-0.12.10/ffmpeg-core.wasm")

	if got := header.Get("Content-Type"); got != "application/wasm" {
		t.Fatalf("Content-Type = %q, want application/wasm", got)
	}
	if got := header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := header.Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
		t.Fatalf("CORP = %q, want same-origin", got)
	}
	if got := header.Get("Cross-Origin-Embedder-Policy"); got != "require-corp" {
		t.Fatalf("COEP = %q, want require-corp", got)
	}
}

func TestApplicationAssetsMustRevalidate(t *testing.T) {
	header := make(http.Header)
	setStaticAssetHeaders(header, "/static/js/app.js")

	if got := header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
}

func TestBuildMediaMetadataUsesExtractorData(t *testing.T) {
	result := ytDlpResult{
		ID:           "video-123",
		Title:        "Una prueba completa",
		Thumbnail:    "https://i.example.test/thumb.jpg",
		Duration:     191.564,
		ExtractorKey: "Youtube",
		Width:        1920,
		Height:       1080,
	}
	formats := []formatVM{{ID: "137", Kind: "video", Resolution: "1920x1080"}}

	got := buildMediaMetadata(result, "https://www.youtube.com/watch?v=video-123", formats)

	if got.SourceID != "video-123" || got.Title != "Una prueba completa" {
		t.Fatalf("unexpected identity metadata: %#v", got)
	}
	if got.ThumbnailURL != result.Thumbnail {
		t.Fatalf("ThumbnailURL = %q, want %q", got.ThumbnailURL, result.Thumbnail)
	}
	if got.DurationSeconds != result.Duration {
		t.Fatalf("DurationSeconds = %v, want %v", got.DurationSeconds, result.Duration)
	}
	if got.MediaType != "video" || got.SourceName != "YouTube" {
		t.Fatalf("unexpected media classification: %#v", got)
	}
	if got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("unexpected dimensions: %dx%d", got.Width, got.Height)
	}
}

func TestBuildMediaMetadataFallsBackSafely(t *testing.T) {
	result := ytDlpResult{
		ID:         "audio-123",
		Thumbnail:  "javascript:alert(1)",
		Thumbnails: []ytDlpThumbnail{{URL: "not-a-url"}, {URL: "https://cdn.example.test/audio.jpg"}},
		Duration:   -3,
		WebpageURL: "https://soundcloud.com/example/audio-123",
	}
	formats := []formatVM{{ID: "140", Kind: "audio", Resolution: "audio only"}}

	got := buildMediaMetadata(result, "https://fallback.invalid/audio", formats)

	if got.Title != "audio-123" {
		t.Fatalf("Title = %q, want source id fallback", got.Title)
	}
	if got.ThumbnailURL != "https://cdn.example.test/audio.jpg" {
		t.Fatalf("ThumbnailURL = %q, want safe fallback thumbnail", got.ThumbnailURL)
	}
	if got.DurationSeconds != 0 {
		t.Fatalf("DurationSeconds = %v, want zero for invalid duration", got.DurationSeconds)
	}
	if got.MediaType != "audio" || got.SourceName != "SoundCloud" {
		t.Fatalf("unexpected fallback classification: %#v", got)
	}
}

func TestBuildMediaMetadataInfersDimensionsFromFormats(t *testing.T) {
	formats := []formatVM{
		{ID: "136", Kind: "video", Resolution: "1280x720"},
		{ID: "137", Kind: "video", Resolution: "1920x1080"},
	}

	got := buildMediaMetadata(ytDlpResult{Title: "Vídeo"}, "https://media.example.test/watch/1", formats)

	if got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("dimensions = %dx%d, want 1920x1080", got.Width, got.Height)
	}
	if got.SourceName != "media.example.test" {
		t.Fatalf("SourceName = %q, want hostname fallback", got.SourceName)
	}
}

func TestBestAudioPrefersOriginalTrackBeforeBitrate(t *testing.T) {
	items := []formatVM{
		{ID: "251-0", Kind: "audio", ABR: "141k", Language: "en-US", AutoDubbed: true, LanguagePreference: -1},
		{ID: "251-1", Kind: "audio", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "251-1" {
		t.Fatalf("bestAudio() = %q, want original track 251-1", got)
	}
}

func TestBestAudioUsesBitrateWithinSameTrackPreference(t *testing.T) {
	items := []formatVM{
		{ID: "139-1", Kind: "audio", ABR: "49k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "251-1", Kind: "audio", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "251-1" {
		t.Fatalf("bestAudio() = %q, want highest-quality original track 251-1", got)
	}
}

func TestBestAudioPrefersMP4CompatibleOriginalTrack(t *testing.T) {
	items := []formatVM{
		{ID: "251-1", Kind: "audio", Ext: "webm", ACodec: "opus", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "140-1" {
		t.Fatalf("bestAudio() = %q, want MP4-compatible original track 140-1", got)
	}
}

func TestBestAudioDoesNotLetSameLanguagePreferenceSelectLowQualityHLS(t *testing.T) {
	items := []formatVM{
		{ID: "233-1", Kind: "audio", Ext: "mp4", ABR: "48k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, LanguagePreference: 5},
	}

	if got := bestAudio(items); got != "140-1" {
		t.Fatalf("bestAudio() = %q, want high-quality original M4A track 140-1", got)
	}
}

func TestBestVideoPrefersDirectMP4AtHighestResolution(t *testing.T) {
	items := []formatVM{
		{ID: "136", Kind: "video", Ext: "mp4", Resolution: "1280x720", FPS: "30", TBR: "1439k", Protocol: "https", VCodec: "avc1.64001f"},
		{ID: "270", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "4191k", Protocol: "m3u8", VCodec: "avc1.640028"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "2551k", Protocol: "https", VCodec: "avc1.640028"},
	}

	if got := bestVideo(items, "video"); got != "137" {
		t.Fatalf("bestVideo() = %q, want direct highest-resolution MP4 137", got)
	}
}

func TestBestVideoPrefersCompatibleH264OverHigherResolutionVP9(t *testing.T) {
	items := []formatVM{
		{ID: "313", Kind: "video", Ext: "webm", Resolution: "3840x2160", FPS: "30", TBR: "12000k", Protocol: "https", VCodec: "vp9"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "2551k", Protocol: "https", VCodec: "avc1.640028"},
	}

	if got := bestVideo(items, "video"); got != "137" {
		t.Fatalf("bestVideo() = %q, want broadly compatible H.264 format 137", got)
	}
}

func TestBestVideoCapsAutomaticSelectionAt1080p(t *testing.T) {
	items := []formatVM{
		{ID: "401", Kind: "video", Ext: "mp4", Resolution: "3840x2160", FPS: "30", TBR: "12000k", Protocol: "https", VCodec: "avc1.640033"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "2551k", Protocol: "https", VCodec: "avc1.640028"},
		{ID: "136", Kind: "video", Ext: "mp4", Resolution: "1280x720", FPS: "30", TBR: "1439k", Protocol: "https", VCodec: "avc1.64001f"},
	}

	if got := bestVideo(items, "video"); got != "137" {
		t.Fatalf("bestVideo() = %q, want preferred 1080p format 137", got)
	}
}

func TestBestAudioPrefersAACLCOverHEAAC(t *testing.T) {
	items := []formatVM{
		{ID: "139-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.5", ABR: "160k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "140-1" {
		t.Fatalf("bestAudio() = %q, want broadly compatible AAC-LC format 140-1", got)
	}
}

func TestVideoContainerArgsNeverReencode(t *testing.T) {
	for _, arg := range videoContainerArgs("mp4") {
		if arg == "--recode-video" {
			t.Fatal("videoContainerArgs must not request a full re-encode")
		}
	}
}

func TestOriginalAudioDetectionRejectsAutomaticDub(t *testing.T) {
	original := ytDlpFormat{VCodec: "none", ACodec: "opus", Language: "es-US", LanguagePreference: 10, FormatNote: "Spanish original"}
	autoDub := ytDlpFormat{VCodec: "none", ACodec: "opus", Language: "en-US", LanguagePreference: 10, FormatNote: "American English - dubbed-auto"}

	if !isOriginalAudioFormat(original, "es-US") {
		t.Fatal("expected the source-language track to be marked original")
	}
	if isOriginalAudioFormat(autoDub, "es-US") {
		t.Fatal("automatic dub must never be marked original")
	}
}
