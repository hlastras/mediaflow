package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const remoteManifestVersion = 1

type remotePreviewPlan struct {
	FormatID      string `json:"formatId,omitempty"`
	VideoID       string `json:"videoId,omitempty"`
	AudioID       string `json:"audioId,omitempty"`
	Container     string `json:"container"`
	MIMEType      string `json:"mimeType"`
	VideoCodec    string `json:"videoCodec,omitempty"`
	AudioCodec    string `json:"audioCodec,omitempty"`
	EstimatedSize int64  `json:"estimatedSize,omitempty"`
	NeedsMerge    bool   `json:"needsMerge,omitempty"`
}

type remoteExportTrackPlan struct {
	FormatID      string `json:"formatId"`
	Role          string `json:"role"`
	Container     string `json:"container"`
	MIMEType      string `json:"mimeType"`
	VideoCodec    string `json:"videoCodec,omitempty"`
	AudioCodec    string `json:"audioCodec,omitempty"`
	EstimatedSize int64  `json:"estimatedSize,omitempty"`
}

type remoteExportOptionPlan struct {
	OptionID       string                  `json:"optionId"`
	Kind           string                  `json:"kind"`
	Format         string                  `json:"format"`
	Resolution     string                  `json:"resolution,omitempty"`
	Quality        string                  `json:"quality,omitempty"`
	EstimatedBytes int64                   `json:"estimatedBytes,omitempty"`
	EstimatedSize  string                  `json:"estimatedSize"`
	Approximate    bool                    `json:"approximate,omitempty"`
	Recommended    bool                    `json:"recommended,omitempty"`
	TrackKey       string                  `json:"trackKey,omitempty"`
	Tracks         []remoteExportTrackPlan `json:"tracks"`
}

type remoteExportOptionDescriptor struct {
	OptionID       string `json:"optionId"`
	Kind           string `json:"kind"`
	Format         string `json:"format"`
	VideoCodec     string `json:"videoCodec,omitempty"`
	AudioCodec     string `json:"audioCodec,omitempty"`
	Resolution     string `json:"resolution,omitempty"`
	Quality        string `json:"quality,omitempty"`
	EstimatedBytes int64  `json:"estimatedBytes,omitempty"`
	EstimatedSize  string `json:"estimatedSize"`
	Approximate    bool   `json:"approximate,omitempty"`
	Recommended    bool   `json:"recommended,omitempty"`
	TrackKey       string `json:"trackKey,omitempty"`
}

func (p remoteExportOptionPlan) VideoCodec() string {
	videoCodec := codecNone
	for _, track := range p.Tracks {
		if track.VideoCodec != "" && track.VideoCodec != codecNone {
			videoCodec = track.VideoCodec
		}
	}
	return videoCodec
}

func (p remoteExportOptionPlan) AudioCodec() string {
	audioCodec := codecNone
	for _, track := range p.Tracks {
		if track.AudioCodec != "" && track.AudioCodec != codecNone {
			audioCodec = track.AudioCodec
		}
	}
	return audioCodec
}

func (p remoteExportOptionPlan) descriptor() remoteExportOptionDescriptor {
	return remoteExportOptionDescriptor{
		OptionID:       p.OptionID,
		Kind:           p.Kind,
		Format:         p.Format,
		VideoCodec:     p.VideoCodec(),
		AudioCodec:     p.AudioCodec(),
		Resolution:     p.Resolution,
		Quality:        p.Quality,
		EstimatedBytes: p.EstimatedBytes,
		EstimatedSize:  p.EstimatedSize,
		Approximate:    p.Approximate,
		Recommended:    p.Recommended,
		TrackKey:       p.TrackKey,
	}
}

type remoteMaterializationRef struct {
	OptionID    string   `json:"optionId"`
	JobID       string   `json:"jobId"`
	ArtifactIDs []string `json:"artifactIds"`
}

func (p remotePreviewPlan) selector() string {
	if p.FormatID != "" {
		return p.FormatID
	}
	if p.VideoID != "" && p.AudioID != "" {
		return p.VideoID + "+" + p.AudioID
	}
	return p.VideoID
}

type remoteSourceManifest struct {
	Version                int                        `json:"version"`
	ID                     string                     `json:"id"`
	SourceURL              string                     `json:"sourceUrl"`
	Title                  string                     `json:"title"`
	DurationSeconds        float64                    `json:"durationSeconds"`
	MediaType              string                     `json:"mediaType"`
	SourceName             string                     `json:"sourceName"`
	Width                  int                        `json:"width,omitempty"`
	Height                 int                        `json:"height,omitempty"`
	PreviewJobID           string                     `json:"previewJobId"`
	PreviewArtifactID      string                     `json:"previewArtifactId"`
	Preview                remotePreviewPlan          `json:"preview"`
	AudioPreviewJobID      string                     `json:"audioPreviewJobId,omitempty"`
	AudioPreviewArtifactID string                     `json:"audioPreviewArtifactId,omitempty"`
	AudioPreview           remotePreviewPlan          `json:"audioPreview,omitempty"`
	AllowedOptionIDs       []string                   `json:"allowedOptionIds,omitempty"`
	ExportOptions          []remoteExportOptionPlan   `json:"exportOptions,omitempty"`
	ExportJobs             []remoteMaterializationRef `json:"exportJobs,omitempty"`
	CreatedAt              time.Time                  `json:"createdAt"`
	UpdatedAt              time.Time                  `json:"updatedAt"`
	ExpiresAt              time.Time                  `json:"expiresAt"`
}

type remoteArtifactManifest struct {
	Version    int       `json:"version"`
	ID         string    `json:"id"`
	SourceID   string    `json:"sourceId"`
	JobID      string    `json:"jobId"`
	Role       string    `json:"role"`
	State      string    `json:"state"`
	FileName   string    `json:"fileName"`
	MIMEType   string    `json:"mimeType"`
	Container  string    `json:"container"`
	VideoCodec string    `json:"videoCodec,omitempty"`
	AudioCodec string    `json:"audioCodec,omitempty"`
	SizeBytes  int64     `json:"sizeBytes,omitempty"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

func (a remoteArtifactManifest) contentURL() string {
	return "/api/artifacts/" + a.ID + "/content"
}

type remoteArtifactDescriptor struct {
	ID         string `json:"id"`
	Role       string `json:"role"`
	URL        string `json:"url"`
	MIMEType   string `json:"mimeType"`
	SizeBytes  int64  `json:"sizeBytes"`
	Container  string `json:"container"`
	VideoCodec string `json:"videoCodec,omitempty"`
	AudioCodec string `json:"audioCodec,omitempty"`
}

func newRemoteArtifactDescriptor(artifact remoteArtifactManifest) remoteArtifactDescriptor {
	return remoteArtifactDescriptor{
		ID:         artifact.ID,
		Role:       artifact.Role,
		URL:        artifact.contentURL(),
		MIMEType:   artifact.MIMEType,
		SizeBytes:  artifact.SizeBytes,
		Container:  artifact.Container,
		VideoCodec: artifact.VideoCodec,
		AudioCodec: artifact.AudioCodec,
	}
}

type remoteSourceStore struct {
	stagingRoot     string
	root            string
	sourcesDir      string
	artifactsDir    string
	jobsDir         string
	ttl             time.Duration
	maxBytes        int64
	maxArtifactSize int64
	cleanupInterval time.Duration

	mu   sync.Mutex
	busy map[string]struct{}
}

func newRemoteSourceStore(config RuntimeConfig) (*remoteSourceStore, error) {
	root := filepath.Join(config.StagingDir, "remote")
	store := &remoteSourceStore{
		stagingRoot:     config.StagingDir,
		root:            root,
		sourcesDir:      filepath.Join(root, "sources"),
		artifactsDir:    filepath.Join(root, "artifacts"),
		jobsDir:         filepath.Join(root, "jobs"),
		ttl:             config.RemoteTTL,
		maxBytes:        config.StagingMaxBytes,
		maxArtifactSize: config.RemoteArtifactMaxBytes,
		cleanupInterval: config.RemoteCleanupInterval,
		busy:            make(map[string]struct{}),
	}
	for _, directory := range []string{store.stagingRoot, store.root, store.sourcesDir, store.artifactsDir, store.jobsDir} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *remoteSourceStore) saveSource(source remoteSourceManifest) error {
	if s == nil || !validOpaqueID(source.ID, "src_") || source.Version != remoteManifestVersion {
		return errors.New("manifiesto de fuente remota inválido")
	}
	return writeJSONAtomic(s.sourcePath(source.ID), source)
}

func (s *remoteSourceStore) loadSource(sourceID string) (remoteSourceManifest, error) {
	if s == nil || !validOpaqueID(sourceID, "src_") {
		return remoteSourceManifest{}, os.ErrNotExist
	}
	var source remoteSourceManifest
	if err := readJSON(s.sourcePath(sourceID), &source); err != nil {
		return remoteSourceManifest{}, err
	}
	if source.Version != remoteManifestVersion || source.ID != sourceID || source.SourceURL == "" ||
		!validOpaqueID(source.PreviewJobID, "job_") || !validOpaqueID(source.PreviewArtifactID, "artifact_") ||
		!validOptionalPreview(source.AudioPreviewJobID, source.AudioPreviewArtifactID, source.AudioPreview) {
		return remoteSourceManifest{}, errors.New("manifiesto de fuente remota inválido")
	}
	if !source.ExpiresAt.After(time.Now()) {
		return remoteSourceManifest{}, os.ErrNotExist
	}
	return source, nil
}

func validOptionalPreview(jobID, artifactID string, plan remotePreviewPlan) bool {
	if jobID == "" && artifactID == "" && plan.FormatID == "" && plan.VideoID == "" && plan.AudioID == "" {
		return true
	}
	return validOpaqueID(jobID, "job_") && validOpaqueID(artifactID, "artifact_") && plan.selector() != ""
}

func (s *remoteSourceStore) saveArtifact(artifact remoteArtifactManifest) error {
	if s == nil || !validOpaqueID(artifact.ID, "artifact_") || !validOpaqueID(artifact.SourceID, "src_") ||
		filepath.Base(artifact.FileName) != artifact.FileName || artifact.FileName == "" {
		return errors.New("manifiesto de artefacto inválido")
	}
	return writeJSONAtomic(s.artifactManifestPath(artifact.ID), artifact)
}

func (s *remoteSourceStore) loadArtifact(artifactID string) (remoteArtifactManifest, error) {
	if s == nil || !validOpaqueID(artifactID, "artifact_") {
		return remoteArtifactManifest{}, os.ErrNotExist
	}
	var artifact remoteArtifactManifest
	if err := readJSON(s.artifactManifestPath(artifactID), &artifact); err != nil {
		return remoteArtifactManifest{}, err
	}
	if artifact.Version != remoteManifestVersion || artifact.ID != artifactID ||
		filepath.Base(artifact.FileName) != artifact.FileName || artifact.FileName == "" ||
		!validOpaqueID(artifact.SourceID, "src_") || !artifact.ExpiresAt.After(time.Now()) {
		return remoteArtifactManifest{}, os.ErrNotExist
	}
	return artifact, nil
}

func (s *remoteSourceStore) saveJob(job jobStatus) error {
	if s == nil || !validOpaqueID(job.ID, "job_") || !validOpaqueID(job.SourceID, "src_") {
		return errors.New("trabajo remoto inválido")
	}
	return writeJSONAtomic(s.jobPath(job.ID), job)
}

func (s *remoteSourceStore) loadJobs(now time.Time) ([]jobStatus, error) {
	entries, err := os.ReadDir(s.jobsDir)
	if err != nil {
		return nil, err
	}
	jobs := make([]jobStatus, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "job_") || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var job jobStatus
		if err := readJSON(filepath.Join(s.jobsDir, entry.Name()), &job); err != nil || !validOpaqueID(job.ID, "job_") {
			continue
		}
		if !job.ExpiresAt.IsZero() && !job.ExpiresAt.After(now) {
			continue
		}
		if job.State == "pending" || job.State == "running" {
			job.State = "error"
			job.Message = "La preparación se interrumpió al reiniciarse el servidor. Vuelve a analizar el enlace."
			job.UpdatedAt = now
			_ = s.saveJob(job)
			artifacts, _ := s.listArtifactsForSource(job.SourceID)
			for _, artifact := range artifacts {
				if artifact.JobID != job.ID {
					continue
				}
				artifact.State = "error"
				artifact.Error = job.Message
				artifact.UpdatedAt = now
				_ = s.saveArtifact(artifact)
				s.cleanupArtifactFiles(artifact.ID)
			}
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (s *remoteSourceStore) sourcePath(id string) string {
	return filepath.Join(s.sourcesDir, id+".json")
}

func (s *remoteSourceStore) artifactManifestPath(id string) string {
	return filepath.Join(s.artifactsDir, id+".json")
}

func (s *remoteSourceStore) artifactFilePath(artifact remoteArtifactManifest) string {
	return filepath.Join(s.artifactsDir, filepath.Base(artifact.FileName))
}

func (s *remoteSourceStore) jobPath(id string) string {
	return filepath.Join(s.jobsDir, id+".json")
}

func (s *remoteSourceStore) markBusy(jobID string, busy bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if busy {
		s.busy[jobID] = struct{}{}
	} else {
		delete(s.busy, jobID)
	}
}

func (s *remoteSourceStore) isBusy(jobID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.busy[jobID]
	return ok
}

func (s *remoteSourceStore) startCollector() {
	if s == nil || s.cleanupInterval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(s.cleanupInterval)
		defer ticker.Stop()
		for now := range ticker.C {
			if err := s.cleanup(now, 0); err != nil {
				log.Printf("remote staging cleanup: %v", err)
			}
		}
	}()
}

func (s *remoteSourceStore) ensureCapacity(reserve int64) error {
	return s.ensureCapacityForArtifacts(reserve)
}

func (s *remoteSourceStore) ensureCapacityForArtifacts(reserves ...int64) error {
	total := int64(0)
	for _, reserve := range reserves {
		if reserve > s.maxArtifactSize {
			return fmt.Errorf("el artefacto estimado supera el límite de %s", humanBytes(s.maxArtifactSize))
		}
		total += max(reserve, 0)
	}
	return s.cleanup(time.Now(), total)
}

func (s *remoteSourceStore) ensureExportCapacity(sourceID string, tracks []remoteExportTrackPlan) error {
	var reserve int64
	for _, track := range tracks {
		if track.EstimatedSize > s.maxArtifactSize {
			return fmt.Errorf("una pista estimada supera el límite de %s", humanBytes(s.maxArtifactSize))
		}
		reserve += max(track.EstimatedSize, 0)
	}
	return s.cleanupProtected(time.Now(), reserve, sourceID)
}

func (s *remoteSourceStore) cleanup(now time.Time, reserve int64) error {
	return s.cleanupProtected(now, reserve, "")
}

func (s *remoteSourceStore) cleanupProtected(now time.Time, reserve int64, protectedSourceID string) error {
	sources, err := s.listSources()
	if err != nil {
		return err
	}
	for _, source := range sources {
		if source.ID == protectedSourceID {
			continue
		}
		if !source.ExpiresAt.After(now) && !s.sourceBusy(source.ID) {
			_ = s.deleteSource(source.ID)
		}
	}

	usage, err := directorySize(s.stagingRoot)
	if err != nil {
		return err
	}
	if usage+reserve <= s.maxBytes {
		return nil
	}
	sources, err = s.listSources()
	if err != nil {
		return err
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].UpdatedAt.Before(sources[j].UpdatedAt) })
	for _, source := range sources {
		if source.ID == protectedSourceID {
			continue
		}
		if s.sourceBusy(source.ID) {
			continue
		}
		_ = s.deleteSource(source.ID)
		usage, err = directorySize(s.stagingRoot)
		if err != nil {
			return err
		}
		if usage+reserve <= s.maxBytes {
			return nil
		}
	}
	return fmt.Errorf("la cuota de staging de %s está completa", humanBytes(s.maxBytes))
}

func (s *remoteSourceStore) listSources() ([]remoteSourceManifest, error) {
	entries, err := os.ReadDir(s.sourcesDir)
	if err != nil {
		return nil, err
	}
	sources := make([]remoteSourceManifest, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var source remoteSourceManifest
		if err := readJSON(filepath.Join(s.sourcesDir, entry.Name()), &source); err == nil && validOpaqueID(source.ID, "src_") {
			sources = append(sources, source)
		}
	}
	return sources, nil
}

func (s *remoteSourceStore) deleteSource(sourceID string) error {
	if !validOpaqueID(sourceID, "src_") {
		return os.ErrNotExist
	}
	if s.sourceBusy(sourceID) {
		return errors.New("la fuente remota todavía tiene trabajos activos")
	}
	sources, _ := s.listArtifactsForSource(sourceID)
	for _, artifact := range sources {
		if s.isBusy(artifact.JobID) {
			continue
		}
		s.cleanupArtifactFiles(artifact.ID)
		_ = os.Remove(s.artifactManifestPath(artifact.ID))
		if validOpaqueID(artifact.JobID, "job_") {
			_ = os.Remove(s.jobPath(artifact.JobID))
		}
	}
	return os.Remove(s.sourcePath(sourceID))
}

func (s *remoteSourceStore) sourceBusy(sourceID string) bool {
	artifacts, err := s.listArtifactsForSource(sourceID)
	if err != nil {
		return false
	}
	for _, artifact := range artifacts {
		if s.isBusy(artifact.JobID) {
			return true
		}
	}
	return false
}

func (s *remoteSourceStore) listArtifactsForSource(sourceID string) ([]remoteArtifactManifest, error) {
	entries, err := os.ReadDir(s.artifactsDir)
	if err != nil {
		return nil, err
	}
	artifacts := make([]remoteArtifactManifest, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var artifact remoteArtifactManifest
		if err := readJSON(filepath.Join(s.artifactsDir, entry.Name()), &artifact); err == nil && artifact.SourceID == sourceID {
			artifacts = append(artifacts, artifact)
		}
	}
	return artifacts, nil
}

func (s *remoteSourceStore) cleanupArtifactFiles(artifactID string) {
	if !validOpaqueID(artifactID, "artifact_") {
		return
	}
	entries, err := os.ReadDir(s.artifactsDir)
	if err != nil {
		return
	}
	prefix := artifactID + "."
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) || strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.artifactsDir, entry.Name())
		if info, err := os.Lstat(path); err == nil && !info.IsDir() {
			_ = os.Remove(path)
		}
	}
}

func writeJSONAtomic(path string, value any) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".mediaflow-*.json")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if err := json.NewEncoder(temporary).Encode(value); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, path)
}

func readJSON(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return json.NewDecoder(file).Decode(target)
}

func directorySize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

func validOpaqueID(value, prefix string) bool {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+16 {
		return false
	}
	for _, character := range strings.TrimPrefix(value, prefix) {
		if (character < 'a' || character > 'f') && (character < '0' || character > '9') {
			return false
		}
	}
	return true
}

func newOpaqueID(prefix string) string {
	return prefix + newID()
}

func buildRemotePreviewPlan(items []formatVM, mediaType string, durationSeconds float64) (remotePreviewPlan, error) {
	if mediaType == "audio" {
		return buildAudioPreviewPlan(items, durationSeconds)
	}

	combined := choosePreviewVideo(items, "av")
	if combined.ID != "" {
		size, _, _ := estimateFormatBytes(combined, durationSeconds)
		container := safePreviewContainer(combined.Ext, "mp4")
		return remotePreviewPlan{
			FormatID:      combined.ID,
			Container:     container,
			MIMEType:      contentTypeFor(container),
			VideoCodec:    normalizeVideoCodec(combined.VCodec),
			AudioCodec:    normalizeAudioCodec(combined.ACodec),
			EstimatedSize: size,
		}, nil
	}

	video := choosePreviewVideo(items, "video")
	if video.ID == "" {
		return remotePreviewPlan{}, errors.New("no hay una pista de vídeo compatible para la previsualización")
	}
	videoSize, _, _ := estimateFormatBytes(video, durationSeconds)
	container := safePreviewContainer(video.Ext, "mp4")
	return remotePreviewPlan{
		FormatID:      video.ID,
		Container:     container,
		MIMEType:      contentTypeFor(container),
		VideoCodec:    normalizeVideoCodec(video.VCodec),
		EstimatedSize: videoSize,
	}, nil
}

func buildAudioPreviewPlan(items []formatVM, durationSeconds float64) (remotePreviewPlan, error) {
	return buildAudioPreviewPlanForTarget(items, durationSeconds, "m4a")
}

func buildAudioPreviewPlanForTarget(items []formatVM, durationSeconds float64, target string) (remotePreviewPlan, error) {
	audioItems := make([]formatVM, 0)
	for _, item := range items {
		if item.Kind == "audio" || item.Kind == "av" {
			audioItems = append(audioItems, item)
		}
	}
	if len(audioItems) == 0 {
		return remotePreviewPlan{}, errors.New("no hay una pista de audio para la previsualización")
	}
	audio, ok := bestAudioForTarget(audioItems, target)
	if !ok {
		audio = audioItems[0]
	}
	size, _, _ := estimateFormatBytes(audio, durationSeconds)
	container := safePreviewContainer(audio.Ext, "m4a")
	return remotePreviewPlan{
		FormatID:      audio.ID,
		Container:     container,
		MIMEType:      contentTypeFor(container),
		AudioCodec:    normalizeAudioCodec(audio.ACodec),
		EstimatedSize: size,
	}, nil
}

func buildRemotePreviewPlans(items []formatVM, mediaType string, durationSeconds float64) (remotePreviewPlan, *remotePreviewPlan, error) {
	primary, err := buildRemotePreviewPlan(items, mediaType, durationSeconds)
	if err != nil {
		return remotePreviewPlan{}, nil, err
	}
	if mediaType == "audio" {
		return primary, nil, nil
	}
	audioOnly := make([]formatVM, 0)
	for _, item := range items {
		if item.Kind == "audio" {
			audioOnly = append(audioOnly, item)
		}
	}
	if len(audioOnly) == 0 {
		if primary.AudioCodec != "" {
			return primary, nil, nil
		}
		return remotePreviewPlan{}, nil, errors.New("no hay una pista de audio compatible para la previsualización")
	}
	target := "m4a"
	if primary.AudioCodec == "" && primary.Container == "webm" {
		target = "opus"
	}
	audio, err := buildAudioPreviewPlanForTarget(audioOnly, durationSeconds, target)
	if err != nil {
		return remotePreviewPlan{}, nil, err
	}
	return primary, &audio, nil
}

func buildRemoteExportOptions(items []formatVM, outputs []outputOptionVM, durationSeconds float64) ([]remoteExportOptionPlan, error) {
	formats := make(map[string]formatVM, len(items))
	for _, item := range items {
		formats[item.ID] = item
	}
	plans := make([]remoteExportOptionPlan, 0, len(outputs))
	for _, output := range outputs {
		selection, err := decodeOutputOption(output.OptionID)
		if err != nil {
			return nil, err
		}
		plan := remoteExportOptionPlan{
			OptionID:       output.OptionID,
			Kind:           output.Kind,
			Format:         output.Format,
			Resolution:     output.Resolution,
			Quality:        output.Quality,
			EstimatedBytes: output.EstimatedBytes,
			EstimatedSize:  output.EstimatedSize,
			Approximate:    output.Approximate,
			Recommended:    output.Recommended,
			TrackKey:       output.TrackKey,
		}
		appendTrack := func(formatID, role string) error {
			item, ok := formats[formatID]
			if !ok {
				return fmt.Errorf("la opción de salida referencia un formato desconocido")
			}
			size, _, _ := estimateFormatBytes(item, durationSeconds)
			container := safeRemoteContainer(item.Ext, role)
			plan.Tracks = append(plan.Tracks, remoteExportTrackPlan{
				FormatID:      item.ID,
				Role:          role,
				Container:     container,
				MIMEType:      remoteTrackMIMEType(container, role),
				VideoCodec:    normalizeVideoCodec(item.VCodec),
				AudioCodec:    normalizeAudioCodec(item.ACodec),
				EstimatedSize: size,
			})
			return nil
		}
		switch {
		case selection.FormatID != "":
			role := "audio"
			if selection.Kind == "video" {
				role = "media"
			}
			if err := appendTrack(selection.FormatID, role); err != nil {
				return nil, err
			}
		case selection.VideoID != "" && selection.AudioID != "":
			if err := appendTrack(selection.VideoID, "video"); err != nil {
				return nil, err
			}
			if err := appendTrack(selection.AudioID, "audio"); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("opción de exportación remota inválida")
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func safeRemoteContainer(container, role string) string {
	container = strings.ToLower(strings.TrimSpace(container))
	switch container {
	case "mp4", "m4a", "webm", "mp3", "aac", "opus", "ogg", "wav", "flac":
		return container
	}
	if role == "audio" {
		return "m4a"
	}
	return "mp4"
}

func remoteTrackMIMEType(container, role string) string {
	if role == "audio" && container == "mp4" {
		return "audio/mp4"
	}
	return contentTypeFor(container)
}

func (s remoteSourceManifest) exportOption(optionID string) (remoteExportOptionPlan, bool) {
	for _, option := range s.ExportOptions {
		if option.OptionID == optionID {
			return option, true
		}
	}
	return remoteExportOptionPlan{}, false
}

func (s remoteSourceManifest) exportDescriptors() []remoteExportOptionDescriptor {
	result := make([]remoteExportOptionDescriptor, 0, len(s.ExportOptions))
	for _, option := range s.ExportOptions {
		result = append(result, option.descriptor())
	}
	return result
}

func (s remoteSourceManifest) previewFor(mediaType string) (remotePreviewPlan, string, string) {
	if mediaType == "audio" && s.AudioPreviewJobID != "" && s.AudioPreviewArtifactID != "" {
		return s.AudioPreview, s.AudioPreviewJobID, s.AudioPreviewArtifactID
	}
	return s.Preview, s.PreviewJobID, s.PreviewArtifactID
}

func (s remoteSourceManifest) previewJobIDs() []string {
	result := []string{s.PreviewJobID}
	if s.AudioPreviewJobID != "" && s.AudioPreviewJobID != s.PreviewJobID {
		result = append(result, s.AudioPreviewJobID)
	}
	return result
}

func previewArtifactRole(plan remotePreviewPlan) string {
	if plan.VideoCodec != "" && plan.AudioCodec != "" {
		return "preview_media"
	}
	if plan.VideoCodec != "" {
		return "preview_video"
	}
	return "preview_audio"
}

func choosePreviewVideo(items []formatVM, kind string) formatVM {
	candidates := make([]formatVM, 0)
	for _, item := range items {
		if item.Kind != kind {
			continue
		}
		_, height := parseResolution(item.Resolution)
		if height <= 0 {
			continue
		}
		candidates = append(candidates, item)
	}
	if len(candidates) == 0 {
		return formatVM{}
	}
	sort.Slice(candidates, func(i, j int) bool {
		_, leftHeight := parseResolution(candidates[i].Resolution)
		_, rightHeight := parseResolution(candidates[j].Resolution)
		leftWithin, rightWithin := leftHeight <= 480, rightHeight <= 480
		if leftWithin != rightWithin {
			return leftWithin
		}
		if leftWithin && leftHeight != rightHeight {
			return leftHeight > rightHeight
		}
		if !leftWithin && leftHeight != rightHeight {
			return leftHeight < rightHeight
		}
		if leftCompatibility, rightCompatibility := videoMP4Compatibility(candidates[i]), videoMP4Compatibility(candidates[j]); leftCompatibility != rightCompatibility {
			return leftCompatibility > rightCompatibility
		}
		if leftProtocol, rightProtocol := directProtocolPreference(candidates[i].Protocol), directProtocolPreference(candidates[j].Protocol); leftProtocol != rightProtocol {
			return leftProtocol > rightProtocol
		}
		return parseRate(candidates[i].TBR) < parseRate(candidates[j].TBR)
	})
	return candidates[0]
}

func safePreviewContainer(container, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "mp4", "m4a", "webm", "mp3", "opus", "ogg", "wav":
		return strings.ToLower(strings.TrimSpace(container))
	default:
		return fallback
	}
}

type remoteDownloadRunner func(context.Context, []string, io.Writer, io.Writer) error

func runRemoteYtDlp(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	command := exec.CommandContext(ctx, "yt-dlp", args...)
	command.Stdout = stdout
	command.Stderr = stderr
	return command.Run()
}

func remoteDownloadArgs(sourceURL string, preview remotePreviewPlan, outputPath string, maxBytes int64) []string {
	args := []string{
		"--no-config", "--no-playlist", "--newline", "--quiet", "--no-warnings", "--progress",
		"--progress-delta", "0.5",
		"--progress-template", `download:{"event":"download","status":"%(progress.status)s","percent":"%(progress._percent_str)s","downloaded":"%(progress._downloaded_bytes_str)s","total":"%(progress._total_bytes_str)s","speed":"%(progress._speed_str)s","eta":"%(progress._eta_str)s"}`,
		"--progress-template", `postprocess:{"event":"postprocess","action":"%(progress.action)s","status":"%(progress.status)s"}`,
		"--max-filesize", strconv.FormatInt(maxBytes, 10),
		"-f", preview.selector(),
	}
	if preview.NeedsMerge {
		args = append(args, videoContainerArgs(preview.Container)...)
	}
	args = append(args, "--force-overwrites", "-o", outputPath, sourceURL)
	return args
}

func remoteTrackDownloadArgs(source remoteSourceManifest, track remoteExportTrackPlan, outputPath string, maxBytes int64) []string {
	return []string{
		"--no-config", "--no-playlist", "--newline", "--quiet", "--no-warnings", "--progress",
		"--progress-delta", "0.5",
		"--progress-template", `download:{"event":"download","status":"%(progress.status)s","percent":"%(progress._percent_str)s","downloaded":"%(progress._downloaded_bytes_str)s","total":"%(progress._total_bytes_str)s","speed":"%(progress._speed_str)s","eta":"%(progress._eta_str)s"}`,
		"--max-filesize", strconv.FormatInt(maxBytes, 10),
		"-f", track.FormatID,
		"--force-overwrites", "-o", outputPath, source.SourceURL,
	}
}

type remoteProgressEvent struct {
	Event      string `json:"event"`
	Status     string `json:"status"`
	Percent    string `json:"percent"`
	Downloaded string `json:"downloaded"`
	Total      string `json:"total"`
	Speed      string `json:"speed"`
	ETA        string `json:"eta"`
	Action     string `json:"action"`
}

func scanRemoteProgress(reader io.Reader, update func(float64, string)) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		index := bytes.IndexByte(line, '{')
		if index < 0 {
			continue
		}
		var event remoteProgressEvent
		if json.Unmarshal(line[index:], &event) != nil {
			continue
		}
		switch event.Event {
		case "download":
			percent, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(event.Percent), "%"), 64)
			message := strings.Trim(strings.Join([]string{event.Downloaded + "/" + event.Total, event.Speed, event.ETA}, " • "), " •/")
			update(percent, message)
		case "postprocess":
			update(99, "Combinando las pistas sin recodificar…")
		}
	}
}
