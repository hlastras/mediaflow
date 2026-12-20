package httpserver

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mediaflow/internal/subtitles"
)

func TestSubtitleAudioUsesOnlyConfiguredEngine(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &Server{stagingDir: root, media: newLocalMediaStore(root), processingMode: ProcessingModeServer}
	if err := s.media.save(localMedia{MediaID: "media_abcdef", StoredFile: "clip.mp4"}); err != nil {
		t.Fatal(err)
	}
	s.probeFile = func(context.Context, string, string) (uploadedMediaProbe, error) {
		return uploadedMediaProbe{DurationSeconds: 10, AudioCodec: "aac"}, nil
	}
	var args []string
	s.nativeFFmpegRunner = func(_ context.Context, a []string) error { args = a; return nil }
	selected := subtitles.Range{StartMS: 1250, EndMS: 4250}
	source := subtitles.Source{Kind: "local", Ref: "media_abcdef", AudioTrackKey: "primary"}
	if err := s.prepareSubtitleAudio(context.Background(), source, selected, filepath.Join(root, "audio.mp3")); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-ss 1.250") || !strings.Contains(joined, "-t 3.000") || !strings.Contains(joined, "-ar 16000 -ac 1") {
		t.Fatal(joined)
	}
	s.processingMode = ProcessingModeClient
	args = nil
	if err := s.prepareSubtitleAudio(context.Background(), source, selected, "audio.mp3"); err == nil || args != nil {
		t.Fatal("client executed native FFmpeg")
	}
	s.processingMode = ProcessingModeServer
	if err := s.prepareSubtitleAudio(context.Background(), source, subtitles.Range{StartMS: 0, EndMS: 11000}, "audio.mp3"); err == nil {
		t.Fatal("accepted range outside source")
	}
}

func TestSubtitleAudioPreservesSourceSilenceBeforeVoice(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg unavailable")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	root := t.TempDir()
	input := filepath.Join(root, "offset.mp4")
	output := filepath.Join(root, "audio.mp3")
	data, err := exec.Command(ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=320x180:r=10:d=4", "-itsoffset", "0.5", "-f", "lavfi", "-i", "sine=frequency=440:duration=3.5", "-c:v", "libx264", "-threads", "1", "-c:a", "aac", input).CombinedOutput()
	if err != nil {
		t.Fatalf("fixture: %v %s", err, data)
	}
	s := &Server{stagingDir: root, media: newLocalMediaStore(root), processingMode: ProcessingModeServer, probeFile: probeUploadedMedia}
	if err := s.media.save(localMedia{MediaID: "media_abcdef", StoredFile: "offset.mp4"}); err != nil {
		t.Fatal(err)
	}
	if err := s.prepareSubtitleAudio(context.Background(), subtitles.Source{Kind: "local", Ref: "media_abcdef", AudioTrackKey: "primary"}, subtitles.Range{StartMS: 0, EndMS: 3000}, output); err != nil {
		t.Fatal(err)
	}
	pcm, err := exec.Command(ffmpeg, "-v", "error", "-i", output, "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) < 95000 || len(pcm) > 97000 {
		t.Fatalf("audio length changed: %d bytes", len(pcm))
	}
	energy := func(start, end int) int64 {
		var sum int64
		for index := start; index < end; index++ {
			sample := int64(int16(binary.LittleEndian.Uint16(pcm[index*2 : index*2+2])))
			if sample < 0 {
				sample = -sample
			}
			sum += sample
		}
		return sum / int64(end-start)
	}
	if energy(0, 6400) > 30 || energy(12800, 16000) < 300 {
		t.Fatal("transcription audio lost the source's initial silence")
	}
}

func TestStagedSubtitlesUseOpaqueManifest(t *testing.T) {
	root := t.TempDir()
	s := &Server{stagingDir: root, media: newLocalMediaStore(root)}
	if err := os.WriteFile(filepath.Join(root, "legacy-stage.mp4"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := s.registerStagedSubtitleSource("legacy-stage.mp4")
	if err != nil || !validLocalMediaID(id) {
		t.Fatal(id, err)
	}
	second, err := s.registerStagedSubtitleSource("legacy-stage.mp4")
	if err != nil || second != id {
		t.Fatal("unstable identity", err)
	}
	path, err := s.resolveSubtitleInput(subtitles.Source{Kind: "staged", Ref: id})
	if err != nil || filepath.Base(path) != "legacy-stage.mp4" {
		t.Fatal(path, err)
	}
	if _, err = s.resolveSubtitleInput(subtitles.Source{Kind: "staged", Ref: "legacy-stage.mp4"}); err == nil {
		t.Fatal("filename accepted as source ID")
	}
	if _, err = s.registerStagedSubtitleSource("../secret.mp4"); err == nil {
		t.Fatal("traversal accepted")
	}
}

func TestNativeSidecarBundleContainsIndependentSubtitles(t *testing.T) {
	root := t.TempDir()
	media := filepath.Join(root, "input.mp4")
	bundle := filepath.Join(root, "output.zip")
	if err := os.WriteFile(media, []byte("video-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	docs := []subtitles.Document{{Language: "en", Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "Hello"}}}, {Language: "es", Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "Hola"}}}}
	if err := createSubtitleBundle(media, bundle, "charla.mp4", docs, false); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(bundle)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if len(reader.File) != 3 {
		t.Fatal("missing ZIP entries")
	}
	for _, file := range reader.File {
		if file.Method != zip.Store || strings.Contains(file.Name, "/") {
			t.Fatal("unsafe/compressed ZIP entry")
		}
		stream, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == "charla.mp4" && string(data) != "video-bytes" {
			t.Fatal("media changed")
		}
		if strings.HasSuffix(file.Name, ".es.srt") && !strings.Contains(string(data), "Hola") {
			t.Fatal("missing translated SRT")
		}
	}
}

func TestNativeSubtitleExportHandlerValidatesAndBundles(t *testing.T) {
	root := t.TempDir()
	s := &Server{stagingDir: root, media: newLocalMediaStore(root), processingMode: ProcessingModeServer}
	input := filepath.Join(root, "clip.mp4")
	if err := os.WriteFile(input, []byte("video-input"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.media.save(localMedia{MediaID: "media_abcdef", StoredFile: "clip.mp4", Container: "mp4", MediaType: "video", AvailableOutputs: []string{"original"}}); err != nil {
		t.Fatal(err)
	}
	config := DefaultRuntimeConfig()
	config.StagingDir = root
	service, err := newSubtitleService(s, config)
	if err != nil {
		t.Fatal(err)
	}
	s.subtitles = service
	s.probeFile = func(context.Context, string, string) (uploadedMediaProbe, error) {
		return uploadedMediaProbe{DurationSeconds: 15, Width: 320, Height: 180, SizeBytes: 10, MediaType: "video", AudioCodec: "aac"}, nil
	}
	nativeCalls := 0
	s.nativeFFmpegRunner = func(_ context.Context, args []string) error {
		nativeCalls++
		return os.WriteFile(args[len(args)-1], []byte("encoded-video"), 0600)
	}
	source := subtitles.Source{Kind: "local", Ref: "media_abcdef", AudioTrackKey: "primary"}
	selected := subtitles.Range{StartMS: 1250, EndMS: 2750}
	doc := subtitles.Document{Version: 1, ID: newOpaqueID("sub_"), Revision: 1, Source: source, Range: selected, RangeKey: subtitles.RangeKey(source, selected), Timeline: "clip", Language: "en", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour), Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "Hello", SpeakerID: "speaker_0"}}}
	service.mu.Lock()
	err = service.storeDocumentLocked(doc)
	service.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	selection := subtitles.Selection{Delivery: "sidecar", Tracks: []subtitles.Track{{SubtitleID: doc.ID, Revision: 1, Position: "bottom"}}, ShowSpeakerLabels: true, SpeakerNames: map[string]string{"speaker_0": "Ana"}}
	selectionJSON, _ := json.Marshal(selection)
	sourceJSON, _ := json.Marshal(source)
	fields := url.Values{"media_id": {source.Ref}, "output": {"original"}, "start": {"1.250"}, "end": {"2.750"}, "precision": {"fast"}, "subtitles": {string(selectionJSON)}, "source": {string(sourceJSON)}, "range_key": {doc.RangeKey}}
	post := func(values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest("POST", "/api/trim", strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		s.handleTrimCut(response, request)
		return response
	}
	response := post(fields)
	if response.Code != 200 || response.Header().Get("Content-Type") != "application/zip" || nativeCalls != 1 {
		t.Fatalf("export failed %d %s", response.Code, response.Body.String())
	}
	reader, err := zip.NewReader(strings.NewReader(response.Body.String()), int64(response.Body.Len()))
	if err != nil || len(reader.File) != 2 {
		t.Fatal("invalid bundle", err)
	}
	for _, entry := range reader.File {
		if !strings.HasSuffix(entry.Name, ".srt") {
			continue
		}
		stream, openErr := entry.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		content, readErr := io.ReadAll(stream)
		_ = stream.Close()
		if readErr != nil || !strings.Contains(string(content), "Ana: Hello") {
			t.Fatal("native handler did not pass speaker names into the bundle")
		}
	}
	fields.Set("start", "1.251")
	response = post(fields)
	if response.Code != 409 || nativeCalls != 1 {
		t.Fatal("stale export reached FFmpeg", response.Code)
	}
	fields.Set("start", "1.250")
	source.Ref = "media_deadbeef"
	sourceJSON, _ = json.Marshal(source)
	fields.Set("source", string(sourceJSON))
	response = post(fields)
	if response.Code != 400 || nativeCalls != 1 {
		t.Fatal("foreign source reached FFmpeg", response.Code)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "mediaflow-trim-") {
			t.Fatal("export temporary files leaked")
		}
	}
}

// Exercises timestamps and both subtitle positions against real libass when
// the development machine has FFmpeg. Provider APIs are never involved.
func TestNativeBurnKeepsClipTimelineAndTwoPositions(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg unavailable")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}
	root := t.TempDir()
	input := filepath.Join(root, "input.mp4")
	output := filepath.Join(root, "output.mp4")
	run := func(args ...string) []byte {
		t.Helper()
		data, err := exec.Command(ffmpeg, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("FFmpeg: %v %s", err, data)
		}
		return data
	}
	run("-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=320x180:r=10:d=4", "-f", "lavfi", "-i", "sine=frequency=440:duration=4", "-c:v", "libx264", "-threads", "1", "-g", "30", "-c:a", "aac", input)
	source := subtitles.Source{Kind: "local", Ref: "media_fixture", AudioTrackKey: "primary"}
	selected := subtitles.Range{StartMS: 1250, EndMS: 2750}
	doc := subtitles.Document{Version: 1, ID: "sub_original", Revision: 1, Source: source, Range: selected, RangeKey: subtitles.RangeKey(source, selected), Timeline: "clip", Language: "en", Cues: []subtitles.Cue{{Index: 1, StartMS: 300, EndMS: 1000, Text: "ORIGINAL"}}}
	translated := doc
	translated.ID = "sub_translation"
	translated.Language = "es"
	translated.BaseSubtitleID = doc.ID
	translated.Cues = []subtitles.Cue{{Index: 1, StartMS: 300, EndMS: 1000, Text: "TRADUCCION"}}
	selection := subtitles.Selection{Delivery: "burn", Tracks: []subtitles.Track{{SubtitleID: doc.ID, Revision: 1, Position: "bottom"}, {SubtitleID: translated.ID, Revision: 1, Position: "top"}}}
	ass, err := subtitles.BuildASS([]subtitles.Document{doc, translated}, selection, 320, 180)
	if err != nil {
		t.Fatal(err)
	}
	assPath := filepath.Join(root, "render.ass")
	if err := os.WriteFile(assPath, []byte(ass), 0600); err != nil {
		t.Fatal(err)
	}
	fonts, err := filepath.Abs(filepath.Join("..", "..", "web", "static", "vendor", "fonts", "notosans"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildNativeExportPlan(input, output, "mp4", false, trimExportRequest{Start: 1.25, End: 2.75, Subtitles: selection, SubtitleASSPath: assPath, SubtitleFontsDir: fonts})
	if err != nil {
		t.Fatal(err)
	}
	run(plan.Args...)
	data, err := exec.Command(ffprobe, "-v", "error", "-show_entries", "format=duration:stream=codec_type", "-of", "json", output).Output()
	if err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			Kind string `json:"codec_type"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Fatal(err)
	}
	duration, _ := strconv.ParseFloat(metadata.Format.Duration, 64)
	if duration < 1.45 || duration > 1.65 || len(metadata.Streams) != 2 {
		t.Fatalf("wrong duration/audio: %s", data)
	}
	frame := func(at string) []byte {
		t.Helper()
		data, err := exec.Command(ffmpeg, "-v", "error", "-i", output, "-ss", at, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "gray", "-threads", "1", "pipe:1").Output()
		if err != nil || len(data) != 320*180 {
			t.Fatal("cannot read output frame", err)
		}
		return data
	}
	active := frame("0.5")
	inactive := frame("1.3")
	count := func(data []byte, first, last int) int {
		total := 0
		for _, pixel := range data[first*320 : last*320] {
			if pixel > 80 {
				total++
			}
		}
		return total
	}
	if count(active, 5, 75) < 20 || count(active, 105, 179) < 20 || count(inactive, 0, 180) > 10 {
		t.Fatal("subtitle positions or clip-relative cue times are wrong")
	}
}
