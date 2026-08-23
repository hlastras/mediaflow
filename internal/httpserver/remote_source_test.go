package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func remoteTestConfig(t *testing.T) RuntimeConfig {
	t.Helper()
	config := DefaultRuntimeConfig()
	config.ProcessingMode = ProcessingModeClient
	config.StagingDir = t.TempDir()
	config.RemoteTTL = time.Hour
	config.StagingMaxBytes = 64 << 20
	config.RemoteArtifactMaxBytes = 32 << 20
	config.RemoteMaxJobs = 1
	config.RemoteCleanupInterval = time.Hour
	return config
}

func TestBuildRemotePreviewPlanMatchesPreferredUITracks(t *testing.T) {
	items := []formatVM{
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", VCodec: "avc1.640028", TBR: "2500k", FileSizeBytes: 50 << 20},
		{ID: "134", Kind: "video", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.4d401e", TBR: "400k", FileSizeBytes: 8 << 20},
		{ID: "140-en", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "en", AutoDubbed: true},
		{ID: "233-es", Kind: "audio", Ext: "mp4", ABR: "48k", Language: "es", LanguagePreference: 10, Original: true},
		{ID: "140-es", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "128k", Language: "es", LanguagePreference: 5, Original: true},
	}

	plan, audioPlan, err := buildRemotePreviewPlans(items, "video", 180)
	if err != nil {
		t.Fatalf("buildRemotePreviewPlans() error = %v", err)
	}
	if plan.FormatID != "137" || plan.AudioCodec != "" || plan.NeedsMerge {
		t.Fatalf("unexpected preview plan: %#v", plan)
	}
	if plan.Container != "mp4" || plan.VideoCodec != "h264" {
		t.Fatalf("unexpected compatibility metadata: %#v", plan)
	}
	if audioPlan == nil || audioPlan.FormatID != "140-es" || audioPlan.Container != "m4a" || audioPlan.AudioCodec != "aac" {
		t.Fatalf("unexpected audio preview plan: %#v", audioPlan)
	}
	bestAudioID, bestVideoID := computeBestIDs(items)
	if bestVideoID != plan.FormatID || bestAudioID != audioPlan.FormatID {
		t.Fatalf("UI defaults %q/%q do not match preview tracks %q/%q", bestVideoID, bestAudioID, plan.FormatID, audioPlan.FormatID)
	}
}

func TestBuildRemotePreviewPlanPrefersSelectedVideoOnlyTrack(t *testing.T) {
	items := []formatVM{
		{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.42001e", ACodec: "mp4a.40.2", TBR: "600k"},
		{ID: "134", Kind: "video", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.4d401e"},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2"},
	}

	plan, audioPlan, err := buildRemotePreviewPlans(items, "video", 30)
	if err != nil {
		t.Fatalf("buildRemotePreviewPlan() error = %v", err)
	}
	if plan.FormatID != "134" || plan.NeedsMerge || plan.VideoID != "" || plan.AudioID != "" {
		t.Fatalf("unexpected selected preview plan: %#v", plan)
	}
	if audioPlan == nil || audioPlan.FormatID != "140" {
		t.Fatalf("unexpected separate audio plan: %#v", audioPlan)
	}
}

func TestBuildRemoteExportOptionsKeepsSeparateSourceTracks(t *testing.T) {
	items := []formatVM{
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", VCodec: "avc1.640028", FileSizeBytes: 58 << 20},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", FileSizeBytes: 3 << 20, Original: true},
	}
	outputs := buildOutputCatalog(items, 191)
	plans, err := buildRemoteExportOptions(items, outputs, 191)
	if err != nil {
		t.Fatal(err)
	}
	var video remoteExportOptionPlan
	for _, plan := range plans {
		if plan.Kind == "video" {
			video = plan
			break
		}
	}
	if len(video.Tracks) != 2 {
		t.Fatalf("video export tracks = %#v", video.Tracks)
	}
	if video.Tracks[0].Role != "video" || video.Tracks[0].FormatID != "137" || video.Tracks[0].VideoCodec != "h264" {
		t.Fatalf("unexpected video track: %#v", video.Tracks[0])
	}
	if video.Tracks[1].Role != "audio" || video.Tracks[1].FormatID != "140" || video.Tracks[1].AudioCodec != "aac" {
		t.Fatalf("unexpected audio track: %#v", video.Tracks[1])
	}
	descriptor := video.descriptor()
	if descriptor.VideoCodec != "h264" || descriptor.AudioCodec != "aac" {
		t.Fatalf("unexpected export descriptor codecs: %#v", descriptor)
	}
}

func TestRemoteSourceAndArtifactManifestsPersist(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	source := remoteSourceManifest{
		Version: remoteManifestVersion, ID: "src_0123456789abcdef", SourceURL: "https://example.test/watch/1",
		Title: "Prueba", PreviewJobID: "job_0123456789abcdef", PreviewArtifactID: "artifact_0123456789abcdef",
		CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	artifact := remoteArtifactManifest{
		Version: remoteManifestVersion, ID: source.PreviewArtifactID, SourceID: source.ID, JobID: source.PreviewJobID,
		Role: "preview", State: "ready", FileName: source.PreviewArtifactID + ".mp4", MIMEType: "video/mp4", Container: "mp4",
		CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if err := store.saveSource(source); err != nil {
		t.Fatal(err)
	}
	if err := store.saveArtifact(artifact); err != nil {
		t.Fatal(err)
	}

	reopened, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	loadedSource, err := reopened.loadSource(source.ID)
	if err != nil || loadedSource.SourceURL != source.SourceURL {
		t.Fatalf("loadSource() = %#v, %v", loadedSource, err)
	}
	loadedArtifact, err := reopened.loadArtifact(artifact.ID)
	if err != nil || loadedArtifact.FileName != artifact.FileName {
		t.Fatalf("loadArtifact() = %#v, %v", loadedArtifact, err)
	}
}

func TestRemoteStagingQuotaEvictsOldestCompletedSource(t *testing.T) {
	config := remoteTestConfig(t)
	config.StagingMaxBytes = 7 << 10
	config.RemoteArtifactMaxBytes = 5 << 10
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	create := func(suffix string, updated time.Time) remoteSourceManifest {
		source := remoteSourceManifest{
			Version: remoteManifestVersion, ID: "src_" + suffix, SourceURL: "https://example.test/watch/" + suffix,
			Title: suffix, PreviewJobID: "job_" + suffix, PreviewArtifactID: "artifact_" + suffix,
			CreatedAt: updated, UpdatedAt: updated, ExpiresAt: now.Add(time.Hour),
		}
		artifact := remoteArtifactManifest{
			Version: remoteManifestVersion, ID: source.PreviewArtifactID, SourceID: source.ID, JobID: source.PreviewJobID,
			Role: "preview", State: "ready", FileName: source.PreviewArtifactID + ".mp4", MIMEType: "video/mp4", Container: "mp4",
			SizeBytes: 3 << 10, CreatedAt: updated, UpdatedAt: updated, ExpiresAt: now.Add(time.Hour),
		}
		if err := store.saveSource(source); err != nil {
			t.Fatal(err)
		}
		if err := store.saveArtifact(artifact); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(store.artifactFilePath(artifact), make([]byte, artifact.SizeBytes), 0o600); err != nil {
			t.Fatal(err)
		}
		return source
	}
	oldest := create("0123456789abcdef", now.Add(-time.Minute))
	newest := create("fedcba9876543210", now)

	if err := store.cleanup(now, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.loadSource(oldest.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest source was not evicted: %v", err)
	}
	if _, err := store.loadSource(newest.ID); err != nil {
		t.Fatalf("newest source should remain: %v", err)
	}
}

func TestRemoteArtifactSupportsHeadAndByteRanges(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	artifact := remoteArtifactManifest{
		Version: remoteManifestVersion, ID: "artifact_0123456789abcdef", SourceID: "src_0123456789abcdef", JobID: "job_0123456789abcdef",
		Role: "preview", State: "ready", FileName: "artifact_0123456789abcdef.mp4", MIMEType: "video/mp4", Container: "mp4",
		SizeBytes: 10, CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if err := os.WriteFile(store.artifactFilePath(artifact), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.saveArtifact(artifact); err != nil {
		t.Fatal(err)
	}
	server := &Server{remote: store}

	request := httptest.NewRequest(http.MethodGet, "/api/artifacts/"+artifact.ID+"/content", nil)
	request.Header.Set("Range", "bytes=2-5")
	response := httptest.NewRecorder()
	server.handleRemoteArtifact(response, request)
	if response.Code != http.StatusPartialContent || response.Body.String() != "2345" {
		t.Fatalf("range response = %d %q", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("Accept-Ranges = %q", got)
	}
	if got := response.Header().Get("Content-Range"); got != "bytes 2-5/10" {
		t.Fatalf("Content-Range = %q", got)
	}
	if got := response.Header().Get("Cache-Control"); !strings.HasPrefix(got, "private, max-age=") || !strings.Contains(got, "immutable") {
		t.Fatalf("Cache-Control = %q", got)
	}

	head := httptest.NewRecorder()
	server.handleRemoteArtifact(head, httptest.NewRequest(http.MethodHead, "/api/artifacts/"+artifact.ID+"/content", nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != "10" {
		t.Fatalf("HEAD response = %d len=%d headers=%v", head.Code, head.Body.Len(), head.Header())
	}
}

func TestRemotePreviewJobCanBeCancelled(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	server := &Server{
		jobs:        newJobStore(),
		remote:      store,
		remoteSlots: make(chan struct{}, 1),
		remoteRunner: func(ctx context.Context, _ []string, _, _ io.Writer) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
	}
	items := []formatVM{{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "h264", ACodec: "aac", TBR: "500k"}}
	source, err := server.createRemoteSource("https://example.test/watch/1", mediaMetadataVM{Title: "Cancelación", MediaType: "video", DurationSeconds: 30}, items, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("remote runner did not start")
	}

	request := httptest.NewRequest(http.MethodDelete, "/api/jobs/"+source.PreviewJobID, nil)
	response := httptest.NewRecorder()
	server.handleRemoteJob(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancel status = %d body=%q", response.Code, response.Body.String())
	}
	waitForRemoteJobState(t, server.jobs, source.PreviewJobID, "cancelled")
	deadline := time.Now().Add(time.Second)
	for {
		artifact, loadErr := store.loadArtifact(source.PreviewArtifactID)
		if loadErr == nil && artifact.State == "cancelled" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("artifact after cancellation = %#v, %v", artifact, loadErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRemotePreviewCompletesWithOpaqueArtifact(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{jobs: newJobStore(), remote: store, remoteSlots: make(chan struct{}, 1)}
	server.remoteRunner = func(_ context.Context, args []string, stdout, _ io.Writer) error {
		output := ""
		for index := range args {
			if args[index] == "-o" && index+1 < len(args) {
				output = args[index+1]
			}
		}
		if output == "" || !strings.HasPrefix(filepath.Base(output), "artifact_") {
			t.Fatalf("runner received unsafe output path %q", output)
		}
		_, _ = io.WriteString(stdout, `download:{"event":"download","status":"downloading","percent":"50%","downloaded":"1MiB","total":"2MiB","speed":"1MiB/s","eta":"1"}`+"\n")
		return os.WriteFile(output, []byte("preview"), 0o600)
	}
	items := []formatVM{
		{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "h264", ACodec: "aac", TBR: "500k"},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "aac", ABR: "128k", Original: true},
	}
	source, err := server.createRemoteSource("https://example.test/watch/1", mediaMetadataVM{Title: "Finalización", MediaType: "video", DurationSeconds: 30}, items, nil)
	if err != nil {
		t.Fatal(err)
	}
	job := waitForRemoteJobState(t, server.jobs, source.PreviewJobID, "done")
	if len(job.Artifacts) != 1 || job.Artifacts[0].ID != source.PreviewArtifactID || !strings.Contains(job.Artifacts[0].URL, source.PreviewArtifactID) {
		t.Fatalf("unexpected artifact descriptor: %#v", job.Artifacts)
	}
	if strings.Contains(job.MediaURL, "example.test") {
		t.Fatalf("job leaked the source URL: %#v", job)
	}
	audioJob := waitForRemoteJobState(t, server.jobs, source.AudioPreviewJobID, "done")
	if len(audioJob.Artifacts) != 1 || audioJob.Artifacts[0].ID != source.AudioPreviewArtifactID || audioJob.Artifacts[0].Role != "preview_audio" {
		t.Fatalf("unexpected audio artifact descriptor: %#v", audioJob.Artifacts)
	}

	body, _ := json.Marshal(map[string]string{"purpose": "preview", "mediaType": "audio"})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/sources/"+source.ID+"/materializations", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	server.handleRemoteSource(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("audio preview response = %d %q", response.Code, response.Body.String())
	}
	var selected jobStatus
	if err := json.Unmarshal(response.Body.Bytes(), &selected); err != nil || selected.ID != source.AudioPreviewJobID {
		t.Fatalf("selected audio preview = %#v, %v", selected, err)
	}
}

func TestRemoteVideoAndAudioPreviewsDownloadIndependently(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan string, 2)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	server := &Server{jobs: newJobStore(), remote: store, remoteSlots: make(chan struct{}, 2)}
	server.remoteRunner = func(_ context.Context, args []string, _, _ io.Writer) error {
		selector := ""
		output := ""
		for index := range args {
			switch args[index] {
			case "-f":
				if index+1 < len(args) {
					selector = args[index+1]
				}
			case "-o":
				if index+1 < len(args) {
					output = args[index+1]
				}
			}
		}
		started <- selector
		<-release
		return os.WriteFile(output, []byte(selector), 0o600)
	}
	items := []formatVM{
		{ID: "134", Kind: "video", Ext: "mp4", Resolution: "640x360", VCodec: "h264", TBR: "400k"},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "aac", ABR: "128k", Original: true},
	}
	source, err := server.createRemoteSource("https://example.test/watch/1", mediaMetadataVM{Title: "Pistas", MediaType: "video", DurationSeconds: 30}, items, nil)
	if err != nil {
		t.Fatal(err)
	}
	selectors := map[string]bool{}
	for range 2 {
		select {
		case selector := <-started:
			selectors[selector] = true
		case <-time.After(time.Second):
			t.Fatal("las dos previsualizaciones no comenzaron en paralelo")
		}
	}
	if !selectors["134"] || !selectors["140"] || len(selectors) != 2 {
		t.Fatalf("selectores de previsualización = %#v", selectors)
	}
	close(release)
	waitForRemoteJobState(t, server.jobs, source.PreviewJobID, "done")
	waitForRemoteJobState(t, server.jobs, source.AudioPreviewJobID, "done")
	videoArtifact, err := store.loadArtifact(source.PreviewArtifactID)
	if err != nil || videoArtifact.Role != "preview_video" {
		t.Fatalf("artefacto de vídeo = %#v, %v", videoArtifact, err)
	}
	audioArtifact, err := store.loadArtifact(source.AudioPreviewArtifactID)
	if err != nil || audioArtifact.Role != "preview_audio" {
		t.Fatalf("artefacto de audio = %#v, %v", audioArtifact, err)
	}
}

func TestRemoteExportMaterializationDownloadsTracksWithoutMergingAndIsIdempotent(t *testing.T) {
	config := remoteTestConfig(t)
	store, err := newRemoteSourceStore(config)
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{jobs: newJobStore(), remote: store, remoteSlots: make(chan struct{}, 1)}
	var mu sync.Mutex
	selectors := make([]string, 0)
	server.remoteRunner = func(_ context.Context, args []string, stdout, _ io.Writer) error {
		selector := ""
		output := ""
		for index := range args {
			switch args[index] {
			case "-f":
				if index+1 < len(args) {
					selector = args[index+1]
				}
			case "-o":
				if index+1 < len(args) {
					output = args[index+1]
				}
			}
		}
		mu.Lock()
		selectors = append(selectors, selector)
		mu.Unlock()
		_, _ = io.WriteString(stdout, `download:{"event":"download","status":"downloading","percent":"75%","downloaded":"3MiB","total":"4MiB","speed":"2MiB/s","eta":"1"}`+"\n")
		return os.WriteFile(output, []byte("track-"+selector), 0o600)
	}
	items := []formatVM{
		{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.42001e", ACodec: "mp4a.40.2", TBR: "600k"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", VCodec: "avc1.640028", TBR: "2500k"},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "128k", Original: true},
	}
	outputs := buildOutputCatalog(items, 30)
	source, err := server.createRemoteSource("https://example.test/watch/1", mediaMetadataVM{Title: "Exportación", MediaType: "video", DurationSeconds: 30}, items, outputs)
	if err != nil {
		t.Fatal(err)
	}
	waitForRemoteJobState(t, server.jobs, source.PreviewJobID, "done")
	waitForRemoteJobState(t, server.jobs, source.AudioPreviewJobID, "done")
	var optionID string
	for _, option := range source.ExportOptions {
		if option.Kind == "video" && len(option.Tracks) == 2 {
			optionID = option.OptionID
			break
		}
	}
	if optionID == "" {
		t.Fatalf("source has no separate video export: %#v", source.ExportOptions)
	}

	requestBody, _ := json.Marshal(map[string]string{"purpose": "export", "optionId": optionID})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/sources/"+source.ID+"/materializations", strings.NewReader(string(requestBody)))
	request.Header.Set("Content-Type", "application/json")
	server.handleRemoteSource(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("materialization response = %d %q", response.Code, response.Body.String())
	}
	var created jobStatus
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	job := waitForRemoteJobState(t, server.jobs, created.ID, "done")
	if len(job.Artifacts) != 2 || job.Artifacts[0].Role != "video" || job.Artifacts[1].Role != "audio" {
		t.Fatalf("materialized artifacts = %#v", job.Artifacts)
	}

	mu.Lock()
	gotSelectors := append([]string(nil), selectors...)
	mu.Unlock()
	if len(gotSelectors) != 4 || countString(gotSelectors, "137") != 2 || countString(gotSelectors, "140") != 2 {
		t.Fatalf("yt-dlp selectors = %#v", gotSelectors)
	}

	second := httptest.NewRecorder()
	secondRequest := httptest.NewRequest(http.MethodPost, "/api/sources/"+source.ID+"/materializations", strings.NewReader(string(requestBody)))
	secondRequest.Header.Set("Content-Type", "application/json")
	server.handleRemoteSource(second, secondRequest)
	if second.Code != http.StatusOK {
		t.Fatalf("second materialization response = %d %q", second.Code, second.Body.String())
	}
	var reused jobStatus
	if err := json.Unmarshal(second.Body.Bytes(), &reused); err != nil {
		t.Fatal(err)
	}
	if reused.ID != created.ID {
		t.Fatalf("materialization was not reused: first=%s second=%s", created.ID, reused.ID)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(selectors) != 4 {
		t.Fatalf("idempotent request started extra downloads: %#v", selectors)
	}
}

func countString(values []string, target string) int {
	count := 0
	for _, value := range values {
		if value == target {
			count++
		}
	}
	return count
}

func waitForRemoteJobState(t *testing.T, jobs *jobStore, jobID, state string) *jobStatus {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := jobs.get(jobID)
		if ok && job.State == state {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	job, _ := jobs.get(jobID)
	t.Fatalf("job %s did not reach %s; last=%#v", jobID, state, job)
	return nil
}
