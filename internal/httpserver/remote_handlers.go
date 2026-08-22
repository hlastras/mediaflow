package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type remoteSourceDescriptor struct {
	SourceID          string    `json:"sourceId"`
	Title             string    `json:"title"`
	DurationSeconds   float64   `json:"durationSeconds"`
	MediaType         string    `json:"mediaType"`
	SourceName        string    `json:"sourceName"`
	Width             int       `json:"width,omitempty"`
	Height            int       `json:"height,omitempty"`
	PreviewJobID      string    `json:"previewJobId"`
	PreviewArtifactID string    `json:"previewArtifactId"`
	ExpiresAt         time.Time `json:"expiresAt"`
}

func newRemoteSourceDescriptor(source remoteSourceManifest) remoteSourceDescriptor {
	return remoteSourceDescriptor{
		SourceID:          source.ID,
		Title:             source.Title,
		DurationSeconds:   source.DurationSeconds,
		MediaType:         source.MediaType,
		SourceName:        source.SourceName,
		Width:             source.Width,
		Height:            source.Height,
		PreviewJobID:      source.PreviewJobID,
		PreviewArtifactID: source.PreviewArtifactID,
		ExpiresAt:         source.ExpiresAt,
	}
}

func (s *Server) createRemoteSource(rawURL string, metadata mediaMetadataVM, items []formatVM, outputs []outputOptionVM) (remoteSourceManifest, error) {
	if s.remote == nil || s.remoteRunner == nil {
		return remoteSourceManifest{}, errors.New("el staging remoto no está disponible")
	}
	preview, err := buildRemotePreviewPlan(items, metadata.MediaType, metadata.DurationSeconds)
	if err != nil {
		return remoteSourceManifest{}, err
	}
	if err := s.remote.ensureCapacity(preview.EstimatedSize); err != nil {
		return remoteSourceManifest{}, err
	}

	now := time.Now().UTC()
	expiresAt := now.Add(s.remote.ttl)
	sourceID := newOpaqueID("src_")
	jobID := newOpaqueID("job_")
	artifactID := newOpaqueID("artifact_")
	fileName := artifactID + "." + safePreviewContainer(preview.Container, "bin")
	optionIDs := make([]string, 0, len(outputs))
	for _, output := range outputs {
		if output.OptionID != "" {
			optionIDs = append(optionIDs, output.OptionID)
		}
	}
	source := remoteSourceManifest{
		Version:           remoteManifestVersion,
		ID:                sourceID,
		SourceURL:         rawURL,
		Title:             metadata.Title,
		DurationSeconds:   metadata.DurationSeconds,
		MediaType:         metadata.MediaType,
		SourceName:        metadata.SourceName,
		Width:             metadata.Width,
		Height:            metadata.Height,
		PreviewJobID:      jobID,
		PreviewArtifactID: artifactID,
		Preview:           preview,
		AllowedOptionIDs:  optionIDs,
		CreatedAt:         now,
		UpdatedAt:         now,
		ExpiresAt:         expiresAt,
	}
	artifact := remoteArtifactManifest{
		Version:    remoteManifestVersion,
		ID:         artifactID,
		SourceID:   sourceID,
		JobID:      jobID,
		Role:       "preview",
		State:      "preparing",
		FileName:   fileName,
		MIMEType:   preview.MIMEType,
		Container:  preview.Container,
		VideoCodec: preview.VideoCodec,
		AudioCodec: preview.AudioCodec,
		CreatedAt:  now,
		UpdatedAt:  now,
		ExpiresAt:  expiresAt,
	}
	job := jobStatus{
		ID:         jobID,
		Operation:  "preview_download",
		SourceID:   sourceID,
		ArtifactID: artifactID,
		State:      "pending",
		Percent:    0,
		Message:    "En cola para preparar una previsualización ligera…",
		MediaURL:   artifact.contentURL(),
		CreatedAt:  now,
		UpdatedAt:  now,
		ExpiresAt:  expiresAt,
	}
	if err := s.remote.saveSource(source); err != nil {
		return remoteSourceManifest{}, err
	}
	if err := s.remote.saveArtifact(artifact); err != nil {
		_ = os.Remove(s.remote.sourcePath(sourceID))
		return remoteSourceManifest{}, err
	}
	if err := s.remote.saveJob(job); err != nil {
		_ = os.Remove(s.remote.sourcePath(sourceID))
		_ = os.Remove(s.remote.artifactManifestPath(artifactID))
		return remoteSourceManifest{}, err
	}
	s.jobs.set(&job)
	s.startRemotePreview(source, artifact)
	return source, nil
}

func (s *Server) updateRemoteJob(jobID string, mutate func(*jobStatus)) *jobStatus {
	job, ok := s.jobs.update(jobID, func(current *jobStatus) {
		mutate(current)
		current.UpdatedAt = time.Now().UTC()
	})
	if !ok {
		return nil
	}
	if err := s.remote.saveJob(*job); err != nil {
		log.Printf("remote job persist id=%s: %v", jobID, err)
	}
	return job
}

func (s *Server) startRemotePreview(source remoteSourceManifest, artifact remoteArtifactManifest) {
	s.remote.markBusy(source.PreviewJobID, true)
	go func() {
		defer func() {
			s.remote.markBusy(source.PreviewJobID, false)
			if persisted, err := s.remote.loadSource(source.ID); err != nil || !persisted.ExpiresAt.After(time.Now()) {
				_ = s.remote.deleteSource(source.ID)
			}
		}()
		timeout := 30 * time.Minute
		if s.remote.ttl < timeout {
			timeout = s.remote.ttl
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		if !s.jobs.registerCancel(source.PreviewJobID, cancel) {
			return
		}
		defer cancel()
		defer s.jobs.clearCancel(source.PreviewJobID)
		select {
		case s.remoteSlots <- struct{}{}:
			defer func() { <-s.remoteSlots }()
		case <-ctx.Done():
			s.finishRemotePreviewFailure(source, artifact, ctx.Err())
			return
		}
		if current, ok := s.jobs.get(source.PreviewJobID); !ok || current.State == "cancelled" {
			s.finishRemotePreviewFailure(source, artifact, context.Canceled)
			return
		}

		s.updateRemoteJob(source.PreviewJobID, func(job *jobStatus) {
			job.State = "running"
			job.Message = "Descargando una previsualización ligera…"
		})
		outputPath := s.remote.artifactFilePath(artifact)
		args := remoteDownloadArgs(source, outputPath, s.remote.maxArtifactSize)
		log.Printf("remote preview start source=%s job=%s artifact=%s selector=%q", source.ID, source.PreviewJobID, artifact.ID, source.Preview.selector())

		progressReader, progressWriter := io.Pipe()
		progressDone := make(chan struct{})
		go func() {
			defer close(progressDone)
			scanRemoteProgress(progressReader, func(percent float64, message string) {
				s.updateRemoteJob(source.PreviewJobID, func(job *jobStatus) {
					if job.State == "cancelled" {
						return
					}
					job.State = "running"
					if percent >= 0 && percent <= 100 {
						job.Percent = percent
					}
					if message != "" {
						job.Message = message
					}
				})
			})
		}()
		runErr := s.remoteRunner(ctx, args, progressWriter, logWriter{"yt-dlp-preview"})
		_ = progressWriter.Close()
		<-progressDone
		if runErr != nil {
			s.finishRemotePreviewFailure(source, artifact, runErr)
			return
		}
		if current, ok := s.jobs.get(source.PreviewJobID); !ok || current.State == "cancelled" {
			s.finishRemotePreviewFailure(source, artifact, context.Canceled)
			return
		}

		info, err := os.Stat(outputPath)
		if err != nil || !info.Mode().IsRegular() {
			s.finishRemotePreviewFailure(source, artifact, errors.New("yt-dlp no produjo el artefacto esperado"))
			return
		}
		if info.Size() > s.remote.maxArtifactSize {
			s.finishRemotePreviewFailure(source, artifact, fmt.Errorf("la previsualización supera el límite de %s", humanBytes(s.remote.maxArtifactSize)))
			return
		}
		if err := s.remote.ensureCapacity(0); err != nil {
			s.finishRemotePreviewFailure(source, artifact, err)
			return
		}

		artifact.State = "ready"
		artifact.SizeBytes = info.Size()
		artifact.UpdatedAt = time.Now().UTC()
		artifact.Error = ""
		if err := s.remote.saveArtifact(artifact); err != nil {
			s.finishRemotePreviewFailure(source, artifact, err)
			return
		}
		descriptor := newRemoteArtifactDescriptor(artifact)
		s.updateRemoteJob(source.PreviewJobID, func(job *jobStatus) {
			if job.State == "cancelled" {
				return
			}
			job.State = "done"
			job.Percent = 100
			job.Message = "Previsualización lista"
			job.FileName = artifact.FileName
			job.MediaURL = artifact.contentURL()
			job.Artifacts = []remoteArtifactDescriptor{descriptor}
		})
		source.UpdatedAt = time.Now().UTC()
		_ = s.remote.saveSource(source)
		log.Printf("remote preview done source=%s job=%s artifact=%s bytes=%d", source.ID, source.PreviewJobID, artifact.ID, info.Size())
	}()
}

func (s *Server) finishRemotePreviewFailure(source remoteSourceManifest, artifact remoteArtifactManifest, cause error) {
	current, _ := s.jobs.get(source.PreviewJobID)
	cancelled := errors.Is(cause, context.Canceled) || current != nil && current.State == "cancelled"
	message := "No se pudo preparar la previsualización."
	state := "error"
	if cancelled {
		state = "cancelled"
		message = "Preparación cancelada por el usuario."
	} else if errors.Is(cause, context.DeadlineExceeded) {
		message = "La preparación superó el tiempo máximo permitido."
	} else if cause != nil {
		message = "No se pudo preparar la previsualización: " + cause.Error()
	}
	s.remote.cleanupArtifactFiles(artifact.ID)
	artifact.State = state
	artifact.Error = message
	artifact.SizeBytes = 0
	artifact.UpdatedAt = time.Now().UTC()
	_ = s.remote.saveArtifact(artifact)
	s.updateRemoteJob(source.PreviewJobID, func(job *jobStatus) {
		job.State = state
		job.Message = message
		if state == "error" {
			job.Percent = 0
		}
	})
	log.Printf("remote preview %s source=%s job=%s artifact=%s", state, source.ID, source.PreviewJobID, artifact.ID)
}

func (s *Server) handleRemoteJob(w http.ResponseWriter, r *http.Request) {
	jobID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/jobs/"), "/")
	if !validOpaqueID(jobID, "job_") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		job, ok := s.jobs.get(jobID)
		if !ok || job.SourceID == "" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, job)
	case http.MethodDelete:
		job, ok := s.jobs.requestCancel(jobID)
		if !ok || job.SourceID == "" {
			http.NotFound(w, r)
			return
		}
		if err := s.remote.saveJob(*job); err != nil {
			log.Printf("remote job cancellation persist id=%s: %v", jobID, err)
		}
		writeJSON(w, http.StatusAccepted, job)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRemoteSource(w http.ResponseWriter, r *http.Request) {
	remainder := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/sources/"), "/")
	parts := strings.Split(remainder, "/")
	if len(parts) == 0 || !validOpaqueID(parts[0], "src_") {
		http.NotFound(w, r)
		return
	}
	source, err := s.remote.loadSource(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "materializations" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		purpose := ""
		if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			var body struct {
				Purpose string `json:"purpose"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body)
			purpose = body.Purpose
		} else {
			_ = r.ParseForm()
			purpose = r.Form.Get("purpose")
		}
		if purpose != "preview" {
			writeAPIError(w, http.StatusConflict, "remote_export_not_available", "La materialización de exportación se conectará en la fase 4.")
			return
		}
		job, ok := s.jobs.get(source.PreviewJobID)
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, job)
		return
	}
	if len(parts) != 1 {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, newRemoteSourceDescriptor(source))
	case http.MethodDelete:
		if job, ok := s.jobs.requestCancel(source.PreviewJobID); ok {
			_ = s.remote.saveJob(*job)
		}
		if !s.remote.isBusy(source.PreviewJobID) {
			_ = s.remote.deleteSource(source.ID)
		} else {
			source.ExpiresAt = time.Now().UTC()
			source.UpdatedAt = source.ExpiresAt
			_ = s.remote.saveSource(source)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRemoteArtifact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	remainder := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/artifacts/"), "/")
	parts := strings.Split(remainder, "/")
	if len(parts) != 2 || parts[1] != "content" || !validOpaqueID(parts[0], "artifact_") {
		http.NotFound(w, r)
		return
	}
	artifact, err := s.remote.loadArtifact(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if artifact.State != "ready" {
		writeAPIError(w, http.StatusConflict, "artifact_not_ready", "El artefacto todavía no está listo.")
		return
	}
	path := s.remote.artifactFilePath(artifact)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() != artifact.SizeBytes {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", artifact.MIMEType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", "mediaflow-preview."+artifact.Container))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("ETag", fmt.Sprintf("%q", artifact.ID+"-"+fmt.Sprint(artifact.SizeBytes)))
	http.ServeContent(w, r, filepath.Base(artifact.FileName), info.ModTime(), file)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("JSON response: %v", err)
	}
}
