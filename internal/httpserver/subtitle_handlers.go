package httpserver

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mediaflow/internal/subtitles"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) registerSubtitleRoutes() {
	s.mux.HandleFunc("/api/subtitle-capabilities", s.handleSubtitleCapabilities)
	s.mux.HandleFunc("/api/subtitle-jobs", s.handleSubtitleJobs)
	s.mux.HandleFunc("/api/subtitle-jobs/", s.handleSubtitleJob)
	s.mux.HandleFunc("/api/subtitles/", s.handleSubtitleDocument)
	s.mux.HandleFunc("/api/subtitle-render-plans", s.handleSubtitleRenderPlan)
}
func subtitleJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func subtitleFailure(w http.ResponseWriter, status int, err error) {
	var apiErr *subtitleAPIError
	if !errors.As(err, &apiErr) {
		if errors.Is(err, errSubtitleNotFound) {
			apiErr = &subtitleAPIError{"subtitle_not_found", "El resultado no está disponible o ha caducado."}
		} else {
			apiErr = &subtitleAPIError{"subtitle_failed", "No se pudo procesar la petición de subtítulos."}
		}
	}
	subtitleJSON(w, status, map[string]any{"error": apiErr})
}
func subtitleRequestFailure(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	var apiErr *subtitleAPIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "provider_not_configured", "translation_not_configured":
			status = http.StatusServiceUnavailable
		case "subtitle_not_found":
			status = http.StatusNotFound
		case "request_id_conflict":
			status = http.StatusConflict
		case "subtitle_queue_full":
			status = http.StatusTooManyRequests
		case "audio_too_large":
			status = http.StatusRequestEntityTooLarge
		case "staging_quota_exceeded":
			status = http.StatusInsufficientStorage
		}
	}
	subtitleFailure(w, status, err)
}
func subtitleSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		subtitleFailure(w, http.StatusForbidden, &subtitleAPIError{"subtitle_origin_denied", "La petición debe venir de esta aplicación."})
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host != r.Host || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			subtitleFailure(w, http.StatusForbidden, &subtitleAPIError{"subtitle_origin_denied", "La petición debe venir de esta aplicación."})
			return false
		}
	}
	return true
}
func subtitleDecodeJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 65537))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return &subtitleAPIError{"subtitle_request_invalid", "JSON de subtítulos inválido."}
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return &subtitleAPIError{"subtitle_request_invalid", "La petición debe contener un único documento JSON."}
	}
	return nil
}
func (s *Server) handleSubtitleCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if s.subtitles == nil {
		subtitleFailure(w, http.StatusServiceUnavailable, errors.New("unavailable"))
		return
	}
	service := s.subtitles
	providers := []map[string]any{{"id": "groq", "model": service.config.GroqTranscriptionModel, "enabled": service.transcribers["groq"] != nil, "diarization": false}, {"id": "openrouter", "model": service.config.OpenRouterTranscriptionModel, "enabled": service.transcribers["openrouter"] != nil, "diarization": subtitles.SupportsDiarization(service.config.OpenRouterTranscriptionModel)}}
	subtitleJSON(w, http.StatusOK, map[string]any{"version": 1, "processingMode": s.processingMode, "maxAudioBytes": service.config.SubtitleMaxAudioBytes, "providers": providers, "translation": map[string]any{"enabled": service.translator != nil, "model": service.config.OpenRouterTranslationModel}, "targetLanguages": []map[string]string{{"code": "es", "label": "Español"}, {"code": "en", "label": "Inglés"}, {"code": "fr", "label": "Francés"}, {"code": "de", "label": "Alemán"}, {"code": "it", "label": "Italiano"}, {"code": "pt", "label": "Portugués"}}})
}
func (s *Server) handleSubtitleJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !subtitleSameOrigin(w, r) {
		return
	}
	if s.subtitles == nil {
		subtitleFailure(w, http.StatusServiceUnavailable, errors.New("unavailable"))
		return
	}
	service := s.subtitles
	var request subtitleJobRequest
	var audioPath, audioHash string
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType == "multipart/form-data" {
		if !s.processingMode.UsesClient() {
			subtitleRequestFailure(w, &subtitleAPIError{"subtitle_transport_invalid", "En modo servidor envía una referencia JSON al medio."})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, service.config.SubtitleMaxAudioBytes+65536)
		reader, err := r.MultipartReader()
		if err != nil {
			subtitleRequestFailure(w, &subtitleAPIError{"subtitle_request_invalid", "Carga de audio inválida."})
			return
		}
		if err := service.reserveAudio(); err != nil {
			subtitleRequestFailure(w, &subtitleAPIError{"staging_quota_exceeded", "No queda espacio temporal para el audio."})
			return
		}
		reserved := true
		defer func() {
			if reserved {
				service.releaseAudioReservation()
			}
		}()
		seen := map[string]bool{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				if audioPath != "" {
					_ = os.Remove(audioPath)
				}
				subtitleRequestFailure(w, &subtitleAPIError{"audio_too_large", "La carga de audio supera el límite o está incompleta."})
				return
			}
			name := part.FormName()
			if seen[name] || (name != "request" && name != "audio") {
				part.Close()
				if audioPath != "" {
					_ = os.Remove(audioPath)
				}
				subtitleRequestFailure(w, &subtitleAPIError{"subtitle_request_invalid", "La carga requiere exactamente metadatos y un audio."})
				return
			}
			seen[name] = true
			if name == "request" {
				data, readErr := io.ReadAll(io.LimitReader(part, 65537))
				part.Close()
				if readErr != nil || len(data) > 65536 {
					if audioPath != "" {
						_ = os.Remove(audioPath)
					}
					subtitleRequestFailure(w, &subtitleAPIError{"subtitle_request_invalid", "Metadatos de subtítulos demasiado grandes."})
					return
				}
				metadataRequest := &http.Request{Body: io.NopCloser(strings.NewReader(string(data)))}
				if err := subtitleDecodeJSON(metadataRequest, &request); err != nil {
					if audioPath != "" {
						_ = os.Remove(audioPath)
					}
					subtitleRequestFailure(w, err)
					return
				}
				continue
			}
			ext := strings.ToLower(filepath.Ext(part.FileName()))
			if ext != ".mp3" && ext != ".wav" {
				part.Close()
				subtitleRequestFailure(w, &subtitleAPIError{"audio_format_invalid", "Envía audio MP3 o WAV preparado para el fragmento."})
				return
			}
			file, err := os.CreateTemp(filepath.Join(service.root, "audio"), "upload-*"+ext)
			if err != nil {
				part.Close()
				subtitleFailure(w, http.StatusInternalServerError, err)
				return
			}
			audioPath = file.Name()
			hasher := sha256.New()
			size, copyErr := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(part, service.config.SubtitleMaxAudioBytes+1))
			closeErr := file.Close()
			part.Close()
			if copyErr != nil || closeErr != nil || size <= 0 || size > service.config.SubtitleMaxAudioBytes {
				_ = os.Remove(audioPath)
				subtitleRequestFailure(w, &subtitleAPIError{"audio_too_large", "El audio está vacío, incompleto o supera el límite."})
				return
			}
			audioHash = hex.EncodeToString(hasher.Sum(nil))
		}
		if audioPath != "" {
			defer func() {
				if audioPath != "" {
					_ = os.Remove(audioPath)
				}
			}()
		}
		if !seen["request"] || !seen["audio"] || request.Operation != "transcribe" {
			subtitleRequestFailure(w, &subtitleAPIError{"subtitle_request_invalid", "La transcripción cliente requiere metadatos y audio."})
			return
		}
		if err := validateSubtitleAudio(audioPath, request.Range.EndMS-request.Range.StartMS); err != nil {
			subtitleRequestFailure(w, err)
			return
		}
		service.releaseAudioReservation()
		reserved = false
	} else if contentType == "application/json" {
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		if err := subtitleDecodeJSON(r, &request); err != nil {
			subtitleRequestFailure(w, err)
			return
		}
		if request.Operation == "transcribe" && s.processingMode.UsesClient() {
			subtitleRequestFailure(w, &subtitleAPIError{"subtitle_audio_required", "En modo cliente prepara y envía el audio mediante multipart."})
			return
		}
	} else {
		subtitleRequestFailure(w, &subtitleAPIError{"subtitle_transport_invalid", "Utiliza JSON o audio multipart según el modo de procesamiento."})
		return
	}
	if err := service.validateRequest(request); err != nil {
		subtitleRequestFailure(w, err)
		return
	}
	status, launched, err := service.createJob(request, audioPath, audioHash)
	if err != nil {
		subtitleRequestFailure(w, err)
		return
	}
	if launched {
		audioPath = ""
	}
	w.Header().Set("Location", status.StatusURL)
	subtitleJSON(w, http.StatusAccepted, status)
}
func (s *Server) handleSubtitleJob(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/subtitle-jobs/")
	if !validOpaqueID(id, "subjob_") {
		subtitleFailure(w, http.StatusNotFound, errSubtitleNotFound)
		return
	}
	if s.subtitles == nil {
		subtitleFailure(w, http.StatusServiceUnavailable, errors.New("unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		job, err := s.subtitles.getJob(id)
		if err != nil {
			subtitleFailure(w, http.StatusNotFound, err)
			return
		}
		subtitleJSON(w, http.StatusOK, job)
	case http.MethodDelete:
		if !subtitleSameOrigin(w, r) {
			return
		}
		if err := s.subtitles.cancelJob(id); err != nil {
			subtitleFailure(w, http.StatusNotFound, err)
			return
		}
		job, _ := s.subtitles.getJob(id)
		subtitleJSON(w, http.StatusOK, job)
	default:
		w.Header().Set("Allow", "GET, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
func (s *Server) handleSubtitleDocument(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/subtitles/"), "/")
	if len(parts) > 2 || !validOpaqueID(parts[0], "sub_") || (len(parts) == 2 && parts[1] != "content") {
		subtitleFailure(w, http.StatusNotFound, errSubtitleNotFound)
		return
	}
	if s.subtitles == nil {
		subtitleFailure(w, http.StatusServiceUnavailable, errors.New("unavailable"))
		return
	}
	if r.Method == http.MethodDelete && len(parts) == 1 {
		if !subtitleSameOrigin(w, r) {
			return
		}
		if err := s.subtitles.deleteDocument(parts[0]); err != nil {
			subtitleFailure(w, http.StatusNotFound, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	doc, err := s.subtitles.loadDocument(parts[0])
	if err != nil {
		subtitleFailure(w, http.StatusNotFound, err)
		return
	}
	if len(parts) == 1 {
		subtitleJSON(w, http.StatusOK, doc)
		return
	}
	showSpeakers := r.URL.Query().Get("speakers") == "1"
	var speakerNames map[string]string
	if raw := r.URL.Query().Get("speakerNames"); raw != "" {
		if len(raw) > 65536 || json.Unmarshal([]byte(raw), &speakerNames) != nil || subtitles.ValidateSpeakerNames(speakerNames) != nil {
			subtitleRequestFailure(w, &subtitleAPIError{Code: "invalid_speaker_names", Message: "Los nombres de hablantes no son válidos."})
			return
		}
	}
	format := r.URL.Query().Get("format")
	var text, mimeType string
	switch format {
	case "", "srt":
		format = "srt"
		mimeType = "application/x-subrip; charset=utf-8"
		text = subtitles.SRT(doc, showSpeakers, speakerNames)
	case "vtt":
		timeline := r.URL.Query().Get("timeline")
		if timeline != "" && timeline != "clip" && timeline != "source" {
			subtitleRequestFailure(w, &subtitleAPIError{"subtitle_timeline_invalid", "Timeline de subtítulos inválido."})
			return
		}
		mimeType = "text/vtt; charset=utf-8"
		text = subtitles.VTT(doc, timeline == "source", showSpeakers, speakerNames)
	default:
		subtitleRequestFailure(w, &subtitleAPIError{"subtitle_format_invalid", "Formato de subtítulos inválido."})
		return
	}
	language := doc.Language
	if !validSubtitleLanguage(language) {
		language = "original"
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="subtitles.%s.%s"`, language, format))
	_, _ = io.WriteString(w, text)
}
func (s *Server) handleSubtitleRenderPlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !subtitleSameOrigin(w, r) {
		return
	}
	if s.subtitles == nil {
		subtitleFailure(w, http.StatusServiceUnavailable, errors.New("unavailable"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	var request struct {
		Version   int                  `json:"version"`
		Source    subtitles.Source     `json:"source"`
		Range     subtitles.Range      `json:"range"`
		RangeKey  string               `json:"rangeKey"`
		Width     int                  `json:"width"`
		Height    int                  `json:"height"`
		Subtitles subtitles.Selection  `json:"subtitles"`
		Selection *subtitles.Selection `json:"selection,omitempty"`
	}
	if err := subtitleDecodeJSON(r, &request); err != nil {
		subtitleRequestFailure(w, err)
		return
	}
	if request.Selection != nil {
		request.Subtitles = *request.Selection
	}
	if request.Version != 1 || request.RangeKey != subtitles.RangeKey(request.Source, request.Range) || request.Width < 1 || request.Height < 1 || request.Width > 16384 || request.Height > 16384 || request.Subtitles.Delivery != "burn" {
		subtitleRequestFailure(w, &subtitleAPIError{"subtitle_render_invalid", "El origen, rango o dimensiones del quemado son inválidos."})
		return
	}
	docs, err := s.subtitles.validateSelection(request.Subtitles, request.Source, request.Range)
	if err != nil {
		subtitleRequestFailure(w, &subtitleAPIError{"subtitle_selection_invalid", "La selección de subtítulos está desactualizada o no es válida."})
		return
	}
	ass, err := subtitles.BuildASS(docs, request.Subtitles, request.Width, request.Height)
	if err != nil {
		subtitleRequestFailure(w, &subtitleAPIError{"subtitle_render_invalid", "No se pudo construir el render de subtítulos."})
		return
	}
	subtitleJSON(w, http.StatusOK, map[string]any{"version": 1, "mimeType": "text/x-ssa", "assText": ass, "fontFamily": "Noto Sans"})
}

// Only the audio formats prepared by MediaFlow are accepted. These pure parsers
// verify duration without running native FFmpeg in client processing mode.
func validateSubtitleAudio(path string, expectedMS int64) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return &subtitleAPIError{"audio_unavailable", "El audio no está disponible."}
	}
	var duration float64
	if filepath.Ext(path) == ".wav" {
		duration, err = subtitleWAVDuration(data)
	} else {
		duration, err = subtitleMP3Duration(data)
	}
	if err != nil || expectedMS <= 0 {
		return &subtitleAPIError{"audio_format_invalid", "El audio debe ser MP3 o WAV válido, sin vídeo."}
	}
	const tolerance = 250 // MP3 encoder delay/frame padding, in milliseconds.
	if math.Abs(duration-float64(expectedMS)) > tolerance {
		return &subtitleAPIError{"audio_duration_mismatch", "La duración del audio no coincide con el fragmento seleccionado."}
	}
	return nil
}
func subtitleWAVDuration(data []byte) (float64, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0, errors.New("invalid WAV")
	}
	var rate, size uint32
	for offset := 12; offset+8 <= len(data); {
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if chunkSize < 0 || chunkSize > len(data)-offset-8 {
			return 0, errors.New("invalid WAV chunk")
		}
		chunk := data[offset+8 : offset+8+chunkSize]
		switch string(data[offset : offset+4]) {
		case "fmt ":
			if len(chunk) < 16 || binary.LittleEndian.Uint16(chunk[:2]) != 1 {
				return 0, errors.New("unsupported WAV encoding")
			}
			channels := binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate := binary.LittleEndian.Uint32(chunk[4:8])
			bits := binary.LittleEndian.Uint16(chunk[14:16])
			rate = binary.LittleEndian.Uint32(chunk[8:12])
			if channels < 1 || channels > 2 || sampleRate < 8000 || sampleRate > 48000 || bits != 16 || rate != sampleRate*uint32(channels)*2 {
				return 0, errors.New("invalid WAV parameters")
			}
		case "data":
			size += uint32(chunkSize)
		}
		offset += 8 + chunkSize + chunkSize%2
	}
	if rate == 0 || size == 0 {
		return 0, errors.New("empty WAV")
	}
	return float64(size) / float64(rate) * 1000, nil
}
func subtitleMP3Duration(data []byte) (float64, error) {
	offset := 0
	if len(data) >= 10 && string(data[:3]) == "ID3" {
		size := 0
		for _, b := range data[6:10] {
			if b&0x80 != 0 {
				return 0, errors.New("invalid ID3")
			}
			size = (size << 7) | int(b)
		}
		offset = 10 + size
		if data[5]&0x10 != 0 {
			offset += 10
		}
	}
	frames := 0
	duration := 0.0
	for offset+4 <= len(data) {
		if len(data)-offset == 128 && string(data[offset:offset+3]) == "TAG" {
			offset = len(data)
			break
		}
		h := binary.BigEndian.Uint32(data[offset : offset+4])
		version := (h >> 19) & 3
		layer := (h >> 17) & 3
		bitrateIndex := (h >> 12) & 15
		sampleIndex := (h >> 10) & 3
		padding := (h >> 9) & 1
		if h>>21 != 0x7ff || version == 1 || layer != 1 || bitrateIndex == 0 || bitrateIndex == 15 || sampleIndex == 3 {
			return 0, errors.New("invalid MP3 frame")
		}
		rates := []int{44100, 48000, 32000}
		sampleRate := rates[sampleIndex]
		bitrates := []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
		samples, coefficient := 1152, 144
		if version != 3 {
			sampleRate /= 2
			if version == 0 {
				sampleRate /= 2
			}
			bitrates = []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
			samples, coefficient = 576, 72
		}
		frameSize := coefficient*bitrates[bitrateIndex]*1000/sampleRate + int(padding)
		if frameSize < 4 || frameSize > len(data)-offset {
			return 0, errors.New("truncated MP3 frame")
		}
		duration += float64(samples) * 1000 / float64(sampleRate)
		offset += frameSize
		frames++
	}
	if frames == 0 || offset != len(data) {
		return 0, errors.New("invalid MP3 audio")
	}
	return duration, nil
}
