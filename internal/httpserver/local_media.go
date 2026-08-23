package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type localMedia struct {
	MediaID          string   `json:"mediaId"`
	OriginalName     string   `json:"originalName"`
	StoredFile       string   `json:"storedFile"`
	SizeBytes        int64    `json:"sizeBytes"`
	DurationSeconds  float64  `json:"durationSeconds"`
	MediaType        string   `json:"mediaType"`
	Container        string   `json:"container"`
	MIMEType         string   `json:"mimeType"`
	Width            int      `json:"width,omitempty"`
	Height           int      `json:"height,omitempty"`
	VideoCodec       string   `json:"videoCodec,omitempty"`
	AudioCodec       string   `json:"audioCodec,omitempty"`
	AvailableOutputs []string `json:"availableOutputs"`
}

func (m localMedia) mediaURL() string {
	return "/media/" + m.MediaID
}

func (m localMedia) sizeLabel() string {
	if m.SizeBytes <= 0 {
		return "No disponible"
	}
	return humanBytes(m.SizeBytes)
}

func (m localMedia) availableOutputsValue() string {
	return strings.Join(m.AvailableOutputs, ",")
}

func (m localMedia) supportsOutput(output string) bool {
	if m.MediaType == "video" && output == "mp4-compatible" {
		return true
	}
	for _, candidate := range m.AvailableOutputs {
		if candidate == output {
			return true
		}
	}
	return false
}

type uploadResponse struct {
	MediaID          string   `json:"mediaId"`
	MediaURL         string   `json:"mediaUrl"`
	OriginalName     string   `json:"originalName"`
	SizeBytes        int64    `json:"sizeBytes"`
	DurationSeconds  float64  `json:"durationSeconds"`
	MediaType        string   `json:"mediaType"`
	Container        string   `json:"container"`
	MIMEType         string   `json:"mimeType"`
	Width            *int     `json:"width"`
	Height           *int     `json:"height"`
	VideoCodec       string   `json:"videoCodec,omitempty"`
	AudioCodec       string   `json:"audioCodec,omitempty"`
	AvailableOutputs []string `json:"availableOutputs"`

	// Legacy aliases remain temporarily so existing clients keep working. They
	// now contain the opaque media ID rather than the physical staging name.
	ID   string `json:"id"`
	URL  string `json:"url"`
	File string `json:"file"`
}

func newUploadResponse(media localMedia) uploadResponse {
	response := uploadResponse{
		MediaID:          media.MediaID,
		MediaURL:         media.mediaURL(),
		OriginalName:     media.OriginalName,
		SizeBytes:        media.SizeBytes,
		DurationSeconds:  media.DurationSeconds,
		MediaType:        media.MediaType,
		Container:        media.Container,
		MIMEType:         media.MIMEType,
		VideoCodec:       normalizeVideoCodec(media.VideoCodec),
		AudioCodec:       normalizeAudioCodec(media.AudioCodec),
		AvailableOutputs: append([]string(nil), media.AvailableOutputs...),
		ID:               media.MediaID,
		URL:              media.mediaURL(),
		File:             media.MediaID,
	}
	if media.MediaType == "video" {
		response.Width = &media.Width
		response.Height = &media.Height
	}
	return response
}

type localMediaStore struct {
	root string
}

func newLocalMediaStore(root string) *localMediaStore {
	return &localMediaStore{root: root}
}

func (s *localMediaStore) save(media localMedia) error {
	if s == nil || !validLocalMediaID(media.MediaID) {
		return errors.New("identificador de medio inválido")
	}
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(s.root, ".mediaflow-manifest-*.json")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := json.NewEncoder(temporary).Encode(media); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, s.manifestPath(media.MediaID))
}

func (s *localMediaStore) load(mediaID string) (localMedia, error) {
	if s == nil || !validLocalMediaID(mediaID) {
		return localMedia{}, os.ErrNotExist
	}
	file, err := os.Open(s.manifestPath(mediaID))
	if err != nil {
		return localMedia{}, err
	}
	defer file.Close()
	var media localMedia
	if err := json.NewDecoder(file).Decode(&media); err != nil {
		return localMedia{}, err
	}
	if media.MediaID != mediaID || filepath.Base(media.StoredFile) != media.StoredFile || media.StoredFile == "" {
		return localMedia{}, errors.New("manifiesto de medio inválido")
	}
	return media, nil
}

func (s *localMediaStore) manifestPath(mediaID string) string {
	return filepath.Join(s.root, mediaID+".json")
}

func (s *localMediaStore) storedPath(media localMedia) string {
	return filepath.Join(s.root, filepath.Base(media.StoredFile))
}

func validLocalMediaID(mediaID string) bool {
	if !strings.HasPrefix(mediaID, "media_") || len(mediaID) > 64 {
		return false
	}
	value := strings.TrimPrefix(mediaID, "media_")
	if value == "" {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'f') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

type ffprobeResult struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		Size       string `json:"size"`
	} `json:"format"`
	Streams []struct {
		CodecType   string `json:"codec_type"`
		CodecName   string `json:"codec_name"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		Disposition struct {
			AttachedPicture int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
}

type uploadedMediaProbe struct {
	SizeBytes        int64
	DurationSeconds  float64
	MediaType        string
	Container        string
	MIMEType         string
	Width            int
	Height           int
	VideoCodec       string
	AudioCodec       string
	AvailableOutputs []string
}

func probeUploadedMedia(ctx context.Context, path, extension string) (uploadedMediaProbe, error) {
	command := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=format_name,duration,size:stream=codec_type,codec_name,width,height:stream_disposition=attached_pic",
		"-of", "json",
		path,
	)
	output, err := command.Output()
	if err != nil {
		return uploadedMediaProbe{}, fmt.Errorf("ffprobe: %w", err)
	}
	var result ffprobeResult
	if err := json.Unmarshal(output, &result); err != nil {
		return uploadedMediaProbe{}, fmt.Errorf("respuesta de ffprobe inválida: %w", err)
	}
	return buildUploadedMediaProbe(result, extension)
}

func buildUploadedMediaProbe(result ffprobeResult, extension string) (uploadedMediaProbe, error) {
	extension = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
	if !supportedUploadExtension(extension) || !probeContainerMatchesExtension(result.Format.FormatName, extension) {
		return uploadedMediaProbe{}, errors.New("el contenido no coincide con un formato compatible")
	}

	probe := uploadedMediaProbe{Container: extension}
	probe.DurationSeconds, _ = strconv.ParseFloat(result.Format.Duration, 64)
	probe.SizeBytes, _ = strconv.ParseInt(result.Format.Size, 10, 64)
	if probe.DurationSeconds < 0 {
		probe.DurationSeconds = 0
	}

	for _, stream := range result.Streams {
		switch stream.CodecType {
		case "video":
			if stream.Disposition.AttachedPicture != 0 {
				continue
			}
			probe.MediaType = "video"
			if stream.Width*stream.Height > probe.Width*probe.Height {
				probe.Width, probe.Height = stream.Width, stream.Height
				probe.VideoCodec = stream.CodecName
			}
		case "audio":
			if probe.AudioCodec == "" {
				probe.AudioCodec = stream.CodecName
			}
		}
	}
	if probe.MediaType == "" && probe.AudioCodec != "" {
		probe.MediaType = "audio"
	}
	if probe.MediaType == "" {
		return uploadedMediaProbe{}, errors.New("el archivo no contiene audio ni vídeo reproducible")
	}
	if probe.MediaType == "video" && extension != "mp4" && extension != "webm" {
		return uploadedMediaProbe{}, errors.New("el contenedor no es compatible con vídeo")
	}
	if probe.MediaType == "audio" && extension == "mp4" {
		probe.Container = "m4a"
	}
	probe.MIMEType = localMediaMIMEType(probe.MediaType, probe.Container)
	probe.AvailableOutputs = availableLocalOutputs(probe.MediaType, probe.Container)
	return probe, nil
}

func supportedUploadExtension(extension string) bool {
	switch extension {
	case "mp4", "webm", "mp3", "wav", "m4a":
		return true
	default:
		return false
	}
}

func probeContainerMatchesExtension(formatName, extension string) bool {
	formats := "," + strings.ToLower(strings.TrimSpace(formatName)) + ","
	switch extension {
	case "mp4", "m4a":
		return strings.Contains(formats, ",mov,") || strings.Contains(formats, ",mp4,") || strings.Contains(formats, ",m4a,")
	case "webm":
		return strings.Contains(formats, ",webm,") || strings.Contains(formats, ",matroska,")
	case "mp3":
		return strings.Contains(formats, ",mp3,")
	case "wav":
		return strings.Contains(formats, ",wav,")
	default:
		return false
	}
}

func localMediaMIMEType(mediaType, container string) string {
	switch container {
	case "mp4":
		return "video/mp4"
	case "webm":
		if mediaType == "audio" {
			return "audio/webm"
		}
		return "video/webm"
	case "m4a":
		return "audio/mp4"
	case "mp3":
		return "audio/mpeg"
	case "wav":
		return "audio/wav"
	case "opus":
		return "audio/ogg"
	default:
		return "application/octet-stream"
	}
}

func availableLocalOutputs(mediaType, container string) []string {
	outputs := []string{"original"}
	if mediaType == "video" {
		return append(outputs, "mp4-compatible")
	}
	if mediaType != "audio" {
		return outputs
	}
	for _, output := range []string{"mp3", "m4a", "opus"} {
		if output != container {
			outputs = append(outputs, output)
		}
	}
	return outputs
}

func allowedTrimContainer(container string) bool {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "mp4", "webm", "mp3", "wav", "m4a", "opus":
		return true
	default:
		return false
	}
}
