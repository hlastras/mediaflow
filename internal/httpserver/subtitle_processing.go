package httpserver

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"mediaflow/internal/subtitles"
)

// registerStagedSubtitleSource gives legacy staging a persisted opaque identity
// while its playback URL and existing export API remain compatible.
func (s *Server) registerStagedSubtitleSource(ref string) (string, error) {
	if filepath.Base(ref) != ref || ref == "." || ref == "" || validLocalMediaID(ref) {
		return "", os.ErrNotExist
	}
	info, err := os.Lstat(filepath.Join(s.stagingRootPath(), ref))
	if err != nil || !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", ref, info.Size(), info.ModTime().UnixNano())))
	id := "media_" + hex.EncodeToString(digest[:16])
	if _, err := s.media.load(id); err == nil {
		return id, nil
	}
	container := strings.ToLower(strings.TrimPrefix(filepath.Ext(ref), "."))
	kind := "video"
	if isAudioExt(container) {
		kind = "audio"
	}
	media := localMedia{MediaID: id, OriginalName: ref, StoredFile: ref, SizeBytes: info.Size(), MediaType: kind, Container: container, MIMEType: contentTypeFor(container), AvailableOutputs: []string{"original"}}
	if err := s.media.save(media); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Server) resolveSubtitleInput(source subtitles.Source) (string, error) {
	if (source.Kind != "local" && source.Kind != "staged") || !validLocalMediaID(source.Ref) {
		return "", fmt.Errorf("invalid_subtitle_source")
	}
	media, err := s.media.load(source.Ref)
	if err != nil {
		return "", err
	}
	path := s.media.storedPath(media)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	return path, nil
}

func (s *Server) prepareSubtitleAudio(ctx context.Context, source subtitles.Source, selected subtitles.Range, outPath string) error {
	if s.processingMode.UsesClient() {
		return fmt.Errorf("client_processing_required")
	}
	if selected.StartMS < 0 || selected.EndMS <= selected.StartMS {
		return fmt.Errorf("invalid_range")
	}
	inputPath, err := s.resolveSubtitleInput(source)
	if err != nil {
		return err
	}
	probe := s.probeFile
	if probe == nil {
		probe = probeUploadedMedia
	}
	metadata, err := probe(ctx, inputPath, strings.TrimPrefix(filepath.Ext(inputPath), "."))
	if err != nil {
		return fmt.Errorf("subtitle_audio_probe_failed: %w", err)
	}
	if normalizeAudioCodec(metadata.AudioCodec) == codecNone {
		return &subtitleAPIError{Code: "subtitle_audio_required", Message: "El medio no tiene una pista de audio para generar subtítulos."}
	}
	if metadata.DurationSeconds <= 0 || float64(selected.EndMS) > metadata.DurationSeconds*1000+50 {
		return &subtitleAPIError{Code: "invalid_range", Message: "El fragmento supera la duración del medio preparado."}
	}
	return s.runNativeFFmpeg(ctx, []string{"-hide_banner", "-y", "-ss", fmt.Sprintf("%.3f", float64(selected.StartMS)/1000), "-i", inputPath, "-t", fmt.Sprintf("%.3f", float64(selected.EndMS-selected.StartMS)/1000), "-map", "0:a:0", "-vn", "-af", "aresample=async=1:first_pts=0", "-ar", "16000", "-ac", "1", "-c:a", "libmp3lame", "-b:a", "48k", outPath})
}

func escapeFFmpegFilterPath(path string) string {
	return strings.NewReplacer("\\", "\\\\", ":", "\\:", "'", "'\\''").Replace(path)
}

func subtitleLanguageName(language string) string {
	var out strings.Builder
	for _, char := range strings.ToLower(language) {
		if char == '-' || (char >= 'a' && char <= 'z') {
			out.WriteRune(char)
		}
	}
	if out.Len() == 0 || out.Len() > 20 {
		return "und"
	}
	return out.String()
}

func safeExportStem(name string) string {
	var out strings.Builder
	for _, char := range strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) || char == '-' || char == '_' {
			out.WriteRune(char)
		} else {
			out.WriteByte('-')
		}
		if out.Len() > 100 {
			break
		}
	}
	if out.Len() == 0 {
		return "mediaflow"
	}
	return out.String()
}

func createSubtitleBundle(outputPath, bundlePath, mediaName string, documents []subtitles.Document, showSpeakers bool, speakerNames ...map[string]string) error {
	if len(speakerNames) > 0 {
		if err := subtitles.ValidateSpeakerNames(speakerNames[0]); err != nil {
			return err
		}
	}
	file, err := os.Create(bundlePath)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	failed := true
	defer func() {
		if failed {
			_ = writer.Close()
			_ = os.Remove(bundlePath)
		}
	}()
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: filepath.Base(mediaName), Method: zip.Store})
	if err != nil {
		return err
	}
	media, err := os.Open(outputPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(entry, media)
	closeErr := media.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	used := map[string]bool{}
	for _, doc := range documents {
		name := safeExportStem(mediaName) + "." + subtitleLanguageName(doc.Language) + ".srt"
		if used[name] {
			name = safeExportStem(mediaName) + ".translated." + subtitleLanguageName(doc.Language) + ".srt"
		}
		used[name] = true
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, subtitles.SRT(doc, showSpeakers, speakerNames...)); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	failed = false
	return file.Sync()
}
