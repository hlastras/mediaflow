package httpserver

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestBuildRemotePreviewPlanUsesLightweightCompatibleTracks(t *testing.T) {
	items := []formatVM{
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", VCodec: "avc1.640028", TBR: "2500k", FileSizeBytes: 50 << 20},
		{ID: "134", Kind: "video", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.4d401e", TBR: "400k", FileSizeBytes: 8 << 20},
		{ID: "140-en", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "en", AutoDubbed: true},
		{ID: "140-es", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "128k", Language: "es", Original: true},
	}

	plan, err := buildRemotePreviewPlan(items, "video", 180)
	if err != nil {
		t.Fatalf("buildRemotePreviewPlan() error = %v", err)
	}
	if plan.VideoID != "134" || plan.AudioID != "140-es" || !plan.NeedsMerge {
		t.Fatalf("unexpected preview plan: %#v", plan)
	}
	if plan.Container != "mp4" || plan.VideoCodec != "h264" || plan.AudioCodec != "aac" {
		t.Fatalf("unexpected compatibility metadata: %#v", plan)
	}
}

func TestBuildRemotePreviewPlanPrefersProgressiveCombinedMedia(t *testing.T) {
	items := []formatVM{
		{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.42001e", ACodec: "mp4a.40.2", TBR: "600k"},
		{ID: "134", Kind: "video", Ext: "mp4", Resolution: "640x360", VCodec: "avc1.4d401e"},
		{ID: "140", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2"},
	}

	plan, err := buildRemotePreviewPlan(items, "video", 30)
	if err != nil {
		t.Fatalf("buildRemotePreviewPlan() error = %v", err)
	}
	if plan.FormatID != "18" || plan.NeedsMerge || plan.VideoID != "" || plan.AudioID != "" {
		t.Fatalf("unexpected progressive preview plan: %#v", plan)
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
	items := []formatVM{{ID: "18", Kind: "av", Ext: "mp4", Resolution: "640x360", VCodec: "h264", ACodec: "aac", TBR: "500k"}}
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
