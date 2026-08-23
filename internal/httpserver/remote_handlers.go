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
	SourceID               string                         `json:"sourceId"`
	Title                  string                         `json:"title"`
	DurationSeconds        float64                        `json:"durationSeconds"`
	MediaType              string                         `json:"mediaType"`
	SourceName             string                         `json:"sourceName"`
	Width                  int                            `json:"width,omitempty"`
	Height                 int                            `json:"height,omitempty"`
	PreviewJobID           string                         `json:"previewJobId"`
	PreviewArtifactID      string                         `json:"previewArtifactId"`
	AudioPreviewJobID      string                         `json:"audioPreviewJobId,omitempty"`
	AudioPreviewArtifactID string                         `json:"audioPreviewArtifactId,omitempty"`
	PreviewHasAudio        bool                           `json:"previewHasAudio"`
	Outputs                []remoteExportOptionDescriptor `json:"outputs"`
	ExpiresAt              time.Time                      `json:"expiresAt"`
}

func newRemoteSourceDescriptor(source remoteSourceManifest) remoteSourceDescriptor {
	return remoteSourceDescriptor{
		SourceID:               source.ID,
		Title:                  source.Title,
		DurationSeconds:        source.DurationSeconds,
		MediaType:              source.MediaType,
		SourceName:             source.SourceName,
		Width:                  source.Width,
		Height:                 source.Height,
		PreviewJobID:           source.PreviewJobID,
		PreviewArtifactID:      source.PreviewArtifactID,
		AudioPreviewJobID:      source.AudioPreviewJobID,
		AudioPreviewArtifactID: source.AudioPreviewArtifactID,
		PreviewHasAudio:        source.Preview.AudioCodec != "",
		Outputs:                source.exportDescriptors(),
		ExpiresAt:              source.ExpiresAt,
	}
}

func (s *Server) createRemoteSource(rawURL string, metadata mediaMetadataVM, items []formatVM, outputs []outputOptionVM) (remoteSourceManifest, error) {
	if s.remote == nil || s.remoteRunner == nil {
		return remoteSourceManifest{}, errors.New("el staging remoto no está disponible")
	}
	preview, audioPreview, err := buildRemotePreviewPlans(items, metadata.MediaType, metadata.DurationSeconds)
	if err != nil {
		return remoteSourceManifest{}, err
	}
	reserves := []int64{preview.EstimatedSize}
	if audioPreview != nil {
		reserves = append(reserves, audioPreview.EstimatedSize)
	}
	if err := s.remote.ensureCapacityForArtifacts(reserves...); err != nil {
		return remoteSourceManifest{}, err
	}
	exportOptions, err := buildRemoteExportOptions(items, outputs, metadata.DurationSeconds)
	if err != nil {
		return remoteSourceManifest{}, err
	}

	now := time.Now().UTC()
	expiresAt := now.Add(s.remote.ttl)
	sourceID := newOpaqueID("src_")
	jobID := newOpaqueID("job_")
	artifactID := newOpaqueID("artifact_")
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
		ExportOptions:     exportOptions,
		CreatedAt:         now,
		UpdatedAt:         now,
		ExpiresAt:         expiresAt,
	}
	previews := []pendingRemotePreview{newPendingRemotePreview(sourceID, jobID, artifactID, preview, now, expiresAt)}
	if audioPreview != nil {
		audioJobID := newOpaqueID("job_")
		audioArtifactID := newOpaqueID("artifact_")
		source.AudioPreviewJobID = audioJobID
		source.AudioPreviewArtifactID = audioArtifactID
		source.AudioPreview = *audioPreview
		previews = append(previews, newPendingRemotePreview(sourceID, audioJobID, audioArtifactID, *audioPreview, now, expiresAt))
	}
	if err := s.remote.saveSource(source); err != nil {
		return remoteSourceManifest{}, err
	}
	for _, pending := range previews {
		if err := s.remote.saveArtifact(pending.artifact); err != nil {
			_ = s.remote.deleteSource(sourceID)
			return remoteSourceManifest{}, err
		}
		if err := s.remote.saveJob(pending.job); err != nil {
			_ = s.remote.deleteSource(sourceID)
			return remoteSourceManifest{}, err
		}
	}
	for _, pending := range previews {
		job := pending.job
		s.jobs.set(&job)
		s.startRemotePreview(source, pending.plan, pending.artifact, pending.job.ID)
	}
	return source, nil
}

type pendingRemotePreview struct {
	plan     remotePreviewPlan
	artifact remoteArtifactManifest
	job      jobStatus
}

func newPendingRemotePreview(sourceID, jobID, artifactID string, plan remotePreviewPlan, now, expiresAt time.Time) pendingRemotePreview {
	artifact := remoteArtifactManifest{
		Version:    remoteManifestVersion,
		ID:         artifactID,
		SourceID:   sourceID,
		JobID:      jobID,
		Role:       previewArtifactRole(plan),
		State:      "preparing",
		FileName:   artifactID + "." + safePreviewContainer(plan.Container, "bin"),
		MIMEType:   plan.MIMEType,
		Container:  plan.Container,
		VideoCodec: plan.VideoCodec,
		AudioCodec: plan.AudioCodec,
		CreatedAt:  now,
		UpdatedAt:  now,
		ExpiresAt:  expiresAt,
	}
	label := "previsualización de vídeo"
	if artifact.Role == "preview_audio" {
		label = "previsualización de audio"
	}
	return pendingRemotePreview{
		plan:     plan,
		artifact: artifact,
		job: jobStatus{
			ID:         jobID,
			Operation:  "preview_download",
			SourceID:   sourceID,
			ArtifactID: artifactID,
			State:      "pending",
			Percent:    0,
			Message:    "En cola para preparar la " + label + "…",
			MediaURL:   artifact.contentURL(),
			CreatedAt:  now,
			UpdatedAt:  now,
			ExpiresAt:  expiresAt,
		},
	}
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

func (s *Server) touchRemoteSource(sourceID string) {
	s.remoteMaterializations.Lock()
	defer s.remoteMaterializations.Unlock()
	source, err := s.remote.loadSource(sourceID)
	if err != nil {
		return
	}
	source.UpdatedAt = time.Now().UTC()
	if err := s.remote.saveSource(source); err != nil {
		log.Printf("remote source touch id=%s: %v", sourceID, err)
	}
}

func (s *Server) startRemotePreview(source remoteSourceManifest, preview remotePreviewPlan, artifact remoteArtifactManifest, jobID string) {
	s.remote.markBusy(jobID, true)
	go func() {
		defer func() {
			s.remote.markBusy(jobID, false)
			if persisted, err := s.remote.loadSource(source.ID); err != nil || !persisted.ExpiresAt.After(time.Now()) {
				if !s.remote.sourceBusy(source.ID) {
					_ = s.remote.deleteSource(source.ID)
				}
			}
		}()
		timeout := 30 * time.Minute
		if s.remote.ttl < timeout {
			timeout = s.remote.ttl
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		if !s.jobs.registerCancel(jobID, cancel) {
			return
		}
		defer cancel()
		defer s.jobs.clearCancel(jobID)
		select {
		case s.remoteSlots <- struct{}{}:
			defer func() { <-s.remoteSlots }()
		case <-ctx.Done():
			s.finishRemotePreviewFailure(source, artifact, jobID, ctx.Err())
			return
		}
		if current, ok := s.jobs.get(jobID); !ok || current.State == "cancelled" {
			s.finishRemotePreviewFailure(source, artifact, jobID, context.Canceled)
			return
		}

		s.updateRemoteJob(jobID, func(job *jobStatus) {
			job.State = "running"
			if artifact.Role == "preview_audio" {
				job.Message = "Descargando el audio para la onda…"
			} else {
				job.Message = "Descargando una previsualización ligera de vídeo…"
			}
		})
		outputPath := s.remote.artifactFilePath(artifact)
		args := remoteDownloadArgs(source.SourceURL, preview, outputPath, s.remote.maxArtifactSize)
		log.Printf("remote preview start source=%s job=%s artifact=%s role=%s selector=%q", source.ID, jobID, artifact.ID, artifact.Role, preview.selector())

		progressReader, progressWriter := io.Pipe()
		progressDone := make(chan struct{})
		go func() {
			defer close(progressDone)
			scanRemoteProgress(progressReader, func(percent float64, message string) {
				s.updateRemoteJob(jobID, func(job *jobStatus) {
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
			s.finishRemotePreviewFailure(source, artifact, jobID, runErr)
			return
		}
		if current, ok := s.jobs.get(jobID); !ok || current.State == "cancelled" {
			s.finishRemotePreviewFailure(source, artifact, jobID, context.Canceled)
			return
		}

		info, err := os.Stat(outputPath)
		if err != nil || !info.Mode().IsRegular() {
			s.finishRemotePreviewFailure(source, artifact, jobID, errors.New("yt-dlp no produjo el artefacto esperado"))
			return
		}
		if info.Size() > s.remote.maxArtifactSize {
			s.finishRemotePreviewFailure(source, artifact, jobID, fmt.Errorf("la previsualización supera el límite de %s", humanBytes(s.remote.maxArtifactSize)))
			return
		}
		if err := s.remote.ensureCapacity(0); err != nil {
			s.finishRemotePreviewFailure(source, artifact, jobID, err)
			return
		}

		artifact.State = "ready"
		artifact.SizeBytes = info.Size()
		artifact.UpdatedAt = time.Now().UTC()
		artifact.Error = ""
		if err := s.remote.saveArtifact(artifact); err != nil {
			s.finishRemotePreviewFailure(source, artifact, jobID, err)
			return
		}
		descriptor := newRemoteArtifactDescriptor(artifact)
		s.updateRemoteJob(jobID, func(job *jobStatus) {
			if job.State == "cancelled" {
				return
			}
			job.State = "done"
			job.Percent = 100
			if artifact.Role == "preview_audio" {
				job.Message = "Audio para la onda listo"
			} else {
				job.Message = "Previsualización de vídeo lista"
			}
			job.FileName = artifact.FileName
			job.MediaURL = artifact.contentURL()
			job.Artifacts = []remoteArtifactDescriptor{descriptor}
		})
		s.touchRemoteSource(source.ID)
		log.Printf("remote preview done source=%s job=%s artifact=%s role=%s bytes=%d", source.ID, jobID, artifact.ID, artifact.Role, info.Size())
	}()
}

func (s *Server) finishRemotePreviewFailure(source remoteSourceManifest, artifact remoteArtifactManifest, jobID string, cause error) {
	current, _ := s.jobs.get(jobID)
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
	s.updateRemoteJob(jobID, func(job *jobStatus) {
		job.State = state
		job.Message = message
		if state == "error" {
			job.Percent = 0
		}
	})
	log.Printf("remote preview %s source=%s job=%s artifact=%s role=%s", state, source.ID, jobID, artifact.ID, artifact.Role)
}

func (s *Server) createRemoteExportMaterialization(sourceID, optionID string) (*jobStatus, error) {
	s.remoteMaterializations.Lock()
	defer s.remoteMaterializations.Unlock()

	source, err := s.remote.loadSource(sourceID)
	if err != nil {
		return nil, os.ErrNotExist
	}
	option, ok := source.exportOption(optionID)
	if !ok {
		return nil, errors.New("la opción de exportación no pertenece a esta fuente")
	}
	refIndex := -1
	for index, ref := range source.ExportJobs {
		if ref.OptionID != optionID {
			continue
		}
		refIndex = index
		if job, found := s.jobs.get(ref.JobID); found && (job.State == "pending" || job.State == "running" || job.State == "done") {
			return job, nil
		}
		break
	}
	if err := s.remote.ensureExportCapacity(source.ID, option.Tracks); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	jobID := newOpaqueID("job_")
	artifacts := make([]remoteArtifactManifest, 0, len(option.Tracks))
	artifactIDs := make([]string, 0, len(option.Tracks))
	for _, track := range option.Tracks {
		artifactID := newOpaqueID("artifact_")
		artifact := remoteArtifactManifest{
			Version:    remoteManifestVersion,
			ID:         artifactID,
			SourceID:   source.ID,
			JobID:      jobID,
			Role:       track.Role,
			State:      "preparing",
			FileName:   artifactID + "." + safeRemoteContainer(track.Container, track.Role),
			MIMEType:   track.MIMEType,
			Container:  track.Container,
			VideoCodec: track.VideoCodec,
			AudioCodec: track.AudioCodec,
			CreatedAt:  now,
			UpdatedAt:  now,
			ExpiresAt:  source.ExpiresAt,
		}
		if err := s.remote.saveArtifact(artifact); err != nil {
			for _, created := range artifacts {
				_ = os.Remove(s.remote.artifactManifestPath(created.ID))
			}
			return nil, err
		}
		artifacts = append(artifacts, artifact)
		artifactIDs = append(artifactIDs, artifactID)
	}
	job := &jobStatus{
		ID:         jobID,
		Operation:  "source_download",
		SourceID:   source.ID,
		OptionID:   optionID,
		ArtifactID: artifactIDs[0],
		State:      "pending",
		Percent:    0,
		Message:    "En cola para preparar la calidad final…",
		CreatedAt:  now,
		UpdatedAt:  now,
		ExpiresAt:  source.ExpiresAt,
	}
	if err := s.remote.saveJob(*job); err != nil {
		for _, artifact := range artifacts {
			_ = os.Remove(s.remote.artifactManifestPath(artifact.ID))
		}
		return nil, err
	}
	ref := remoteMaterializationRef{OptionID: optionID, JobID: jobID, ArtifactIDs: artifactIDs}
	if refIndex >= 0 {
		source.ExportJobs[refIndex] = ref
	} else {
		source.ExportJobs = append(source.ExportJobs, ref)
	}
	source.UpdatedAt = now
	if err := s.remote.saveSource(source); err != nil {
		_ = os.Remove(s.remote.jobPath(jobID))
		for _, artifact := range artifacts {
			_ = os.Remove(s.remote.artifactManifestPath(artifact.ID))
		}
		return nil, err
	}
	responseJob := *job
	s.jobs.set(job)
	s.startRemoteExportMaterialization(source, option, *job, artifacts)
	return &responseJob, nil
}

func (s *Server) startRemoteExportMaterialization(source remoteSourceManifest, option remoteExportOptionPlan, job jobStatus, artifacts []remoteArtifactManifest) {
	s.remote.markBusy(job.ID, true)
	go func() {
		defer func() {
			s.remote.markBusy(job.ID, false)
			if persisted, err := s.remote.loadSource(source.ID); err != nil || !persisted.ExpiresAt.After(time.Now()) {
				if !s.remote.sourceBusy(source.ID) {
					_ = s.remote.deleteSource(source.ID)
				}
			}
		}()
		timeout := 60 * time.Minute
		if s.remote.ttl < timeout {
			timeout = s.remote.ttl
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		if !s.jobs.registerCancel(job.ID, cancel) {
			return
		}
		defer cancel()
		defer s.jobs.clearCancel(job.ID)
		select {
		case s.remoteSlots <- struct{}{}:
			defer func() { <-s.remoteSlots }()
		case <-ctx.Done():
			s.finishRemoteExportFailure(source, job, artifacts, ctx.Err())
			return
		}
		if current, ok := s.jobs.get(job.ID); !ok || current.State == "cancelled" {
			s.finishRemoteExportFailure(source, job, artifacts, context.Canceled)
			return
		}

		s.updateRemoteJob(job.ID, func(current *jobStatus) {
			current.State = "running"
			current.Message = "Descargando la calidad final sin recodificar…"
		})
		descriptors := make([]remoteArtifactDescriptor, 0, len(artifacts))
		for index, artifact := range artifacts {
			track := option.Tracks[index]
			outputPath := s.remote.artifactFilePath(artifact)
			args := remoteTrackDownloadArgs(source, track, outputPath, s.remote.maxArtifactSize)
			log.Printf("remote export start source=%s job=%s artifact=%s role=%s format=%q", source.ID, job.ID, artifact.ID, track.Role, track.FormatID)

			progressReader, progressWriter := io.Pipe()
			progressDone := make(chan struct{})
			go func(trackIndex int, role string) {
				defer close(progressDone)
				scanRemoteProgress(progressReader, func(percent float64, message string) {
					overall := (float64(trackIndex) + max(percent, 0)/100) / float64(len(artifacts)) * 100
					s.updateRemoteJob(job.ID, func(current *jobStatus) {
						if current.State == "cancelled" {
							return
						}
						current.State = "running"
						current.Percent = min(overall, 99)
						if message != "" {
							current.Message = fmt.Sprintf("Descargando %s: %s", remoteRoleLabel(role), message)
						}
					})
				})
			}(index, track.Role)
			runErr := s.remoteRunner(ctx, args, progressWriter, logWriter{"yt-dlp-export"})
			_ = progressWriter.Close()
			<-progressDone
			if runErr != nil {
				s.finishRemoteExportFailure(source, job, artifacts, runErr)
				return
			}
			if current, ok := s.jobs.get(job.ID); !ok || current.State == "cancelled" {
				s.finishRemoteExportFailure(source, job, artifacts, context.Canceled)
				return
			}
			info, err := os.Stat(outputPath)
			if err != nil || !info.Mode().IsRegular() {
				s.finishRemoteExportFailure(source, job, artifacts, errors.New("yt-dlp no produjo una de las pistas esperadas"))
				return
			}
			if info.Size() > s.remote.maxArtifactSize {
				s.finishRemoteExportFailure(source, job, artifacts, fmt.Errorf("una pista supera el límite de %s", humanBytes(s.remote.maxArtifactSize)))
				return
			}
			artifact.State = "ready"
			artifact.SizeBytes = info.Size()
			artifact.UpdatedAt = time.Now().UTC()
			artifact.Error = ""
			if err := s.remote.saveArtifact(artifact); err != nil {
				s.finishRemoteExportFailure(source, job, artifacts, err)
				return
			}
			artifacts[index] = artifact
			descriptors = append(descriptors, newRemoteArtifactDescriptor(artifact))
		}
		if err := s.remote.ensureCapacity(0); err != nil {
			s.finishRemoteExportFailure(source, job, artifacts, err)
			return
		}
		s.updateRemoteJob(job.ID, func(current *jobStatus) {
			if current.State == "cancelled" {
				return
			}
			current.State = "done"
			current.Percent = 100
			current.Message = "Origen de máxima calidad listo"
			current.Artifacts = descriptors
			if len(descriptors) > 0 {
				current.MediaURL = descriptors[0].URL
			}
		})
		s.touchRemoteSource(source.ID)
		log.Printf("remote export done source=%s job=%s artifacts=%d", source.ID, job.ID, len(descriptors))
	}()
}

func (s *Server) finishRemoteExportFailure(source remoteSourceManifest, job jobStatus, artifacts []remoteArtifactManifest, cause error) {
	current, _ := s.jobs.get(job.ID)
	cancelled := errors.Is(cause, context.Canceled) || current != nil && current.State == "cancelled"
	state := "error"
	message := "No se pudo preparar la calidad final."
	if cancelled {
		state = "cancelled"
		message = "Preparación de la calidad final cancelada por el usuario."
	} else if errors.Is(cause, context.DeadlineExceeded) {
		message = "La preparación de la calidad final superó el tiempo máximo permitido."
	} else if cause != nil {
		message = "No se pudo preparar la calidad final: " + cause.Error()
	}
	for _, artifact := range artifacts {
		s.remote.cleanupArtifactFiles(artifact.ID)
		artifact.State = state
		artifact.Error = message
		artifact.SizeBytes = 0
		artifact.UpdatedAt = time.Now().UTC()
		_ = s.remote.saveArtifact(artifact)
	}
	s.updateRemoteJob(job.ID, func(current *jobStatus) {
		current.State = state
		current.Message = message
		current.Artifacts = nil
		if state == "error" {
			current.Percent = 0
		}
	})
	log.Printf("remote export %s source=%s job=%s", state, source.ID, job.ID)
}

func remoteRoleLabel(role string) string {
	switch role {
	case "video":
		return "vídeo"
	case "audio":
		return "audio"
	default:
		return "medio"
	}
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
		optionID := ""
		mediaType := ""
		if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			var body struct {
				Purpose   string `json:"purpose"`
				OptionID  string `json:"optionId"`
				MediaType string `json:"mediaType"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil {
				writeAPIError(w, http.StatusBadRequest, "invalid_request", "La solicitud de materialización no es válida.")
				return
			}
			purpose = body.Purpose
			optionID = body.OptionID
			mediaType = body.MediaType
		} else {
			_ = r.ParseForm()
			purpose = r.Form.Get("purpose")
			optionID = r.Form.Get("option_id")
			mediaType = r.Form.Get("media_type")
		}
		switch purpose {
		case "preview":
			_, previewJobID, _ := source.previewFor(mediaType)
			job, ok := s.jobs.get(previewJobID)
			if !ok {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, http.StatusOK, job)
		case "export":
			if strings.TrimSpace(optionID) == "" {
				writeAPIError(w, http.StatusBadRequest, "option_required", "Selecciona una calidad de exportación.")
				return
			}
			job, err := s.createRemoteExportMaterialization(source.ID, optionID)
			if errors.Is(err, os.ErrNotExist) {
				http.NotFound(w, r)
				return
			}
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, "invalid_export_option", err.Error())
				return
			}
			status := http.StatusAccepted
			if job.State == "done" {
				status = http.StatusOK
			}
			writeJSON(w, status, job)
		default:
			writeAPIError(w, http.StatusBadRequest, "invalid_purpose", "El propósito de materialización no es válido.")
		}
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
		jobIDs := source.previewJobIDs()
		for _, ref := range source.ExportJobs {
			jobIDs = append(jobIDs, ref.JobID)
		}
		for _, jobID := range jobIDs {
			if job, ok := s.jobs.requestCancel(jobID); ok {
				_ = s.remote.saveJob(*job)
			}
		}
		if !s.remote.sourceBusy(source.ID) {
			_ = s.remote.deleteSource(source.ID)
		} else {
			s.remoteMaterializations.Lock()
			if current, err := s.remote.loadSource(source.ID); err == nil {
				current.ExpiresAt = time.Now().UTC()
				current.UpdatedAt = current.ExpiresAt
				_ = s.remote.saveSource(current)
			}
			s.remoteMaterializations.Unlock()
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
	fileStem := "mediaflow-preview"
	if artifact.Role != "preview" {
		fileStem = "mediaflow-source-" + artifact.Role
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", fileStem+"."+artifact.Container))
	maxAge := max(int(time.Until(artifact.ExpiresAt).Seconds()), 0)
	w.Header().Set("Cache-Control", fmt.Sprintf("private, max-age=%d, immutable", maxAge))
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
