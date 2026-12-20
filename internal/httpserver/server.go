package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mediaflow/internal/subtitles"
)

type Server struct {
	mux                    *http.ServeMux
	templates              map[string]*template.Template
	staticFS               http.Handler
	jobs                   *jobStore
	media                  *localMediaStore
	remote                 *remoteSourceStore
	remoteRunner           remoteDownloadRunner
	remoteSlots            chan struct{}
	remoteMaterializations sync.Mutex
	probeFile              func(context.Context, string, string) (uploadedMediaProbe, error)
	nativeFFmpegRunner     func(context.Context, []string) error
	ffmpegLab              bool
	processingMode         ProcessingMode
	stagingDir             string
	subtitles              *subtitleService
}

func NewServer() *Server {
	config, err := LoadRuntimeConfigFromEnv()
	if err != nil {
		panic(err)
	}
	return NewServerWithConfig(config)
}

func NewServerWithConfig(config RuntimeConfig) *Server {
	if !config.ProcessingMode.Valid() {
		panic("invalid MediaFlow processing mode")
	}
	defaults := DefaultRuntimeConfig()
	if strings.TrimSpace(config.StagingDir) == "" {
		config.StagingDir = defaults.StagingDir
	}
	if config.RemoteTTL <= 0 {
		config.RemoteTTL = defaults.RemoteTTL
	}
	if config.StagingMaxBytes <= 0 {
		config.StagingMaxBytes = defaults.StagingMaxBytes
	}
	if config.RemoteArtifactMaxBytes <= 0 {
		config.RemoteArtifactMaxBytes = defaults.RemoteArtifactMaxBytes
	}
	if config.RemoteMaxJobs <= 0 {
		config.RemoteMaxJobs = defaults.RemoteMaxJobs
	}
	if config.RemoteCleanupInterval <= 0 {
		config.RemoteCleanupInterval = defaults.RemoteCleanupInterval
	}
	s := &Server{mux: http.NewServeMux()}

	// Templates on disk
	s.templates = mustBuildTemplates("web/templates")

	// Static files from disk
	staticDir := filepath.Join("web", "static")
	s.staticFS = http.FileServer(http.Dir(staticDir))

	// Jobs store
	s.jobs = newJobStore()
	s.stagingDir = config.StagingDir
	s.media = newLocalMediaStore(config.StagingDir)
	remote, err := newRemoteSourceStore(config)
	if err != nil {
		panic(fmt.Sprintf("remote staging: %v", err))
	}
	s.remote = remote
	s.remoteRunner = runRemoteYtDlp
	s.remoteSlots = make(chan struct{}, config.RemoteMaxJobs)
	if recovered, err := remote.loadJobs(time.Now()); err != nil {
		log.Printf("remote jobs recovery: %v", err)
	} else {
		for index := range recovered {
			job := recovered[index]
			s.jobs.set(&job)
		}
	}
	remote.startCollector()
	s.probeFile = probeUploadedMedia
	s.nativeFFmpegRunner = runNativeFFmpeg
	s.ffmpegLab = envEnabled("MEDIAFLOW_FFMPEG_LAB")
	s.processingMode = config.ProcessingMode
	s.subtitles, err = newSubtitleService(s, config)
	if err != nil {
		panic(fmt.Sprintf("subtitle staging: %v", err))
	}

	s.routes()
	return s
}

func runNativeFFmpeg(ctx context.Context, args []string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	if stderr, err := cmd.StderrPipe(); err == nil {
		go io.Copy(logWriter{"ffmpeg"}, stderr)
	}
	return cmd.Run()
}

func (s *Server) runNativeFFmpeg(ctx context.Context, args []string) error {
	runner := s.nativeFFmpegRunner
	if runner == nil {
		runner = runNativeFFmpeg
	}
	return runner(ctx, args)
}

func (s *Server) routes() {
	s.registerSubtitleRoutes()
	staticHandler := http.StripPrefix("/static/", s.staticFS)
	s.mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setStaticAssetHeaders(w.Header(), r.URL.Path)
		staticHandler.ServeHTTP(w, r)
	}))
	s.mux.HandleFunc("/", s.handleHome)
	s.mux.HandleFunc("/trim", s.handleTrim)
	s.mux.HandleFunc("/internal/ffmpeg-lab", s.handleFFmpegLab)
	s.mux.HandleFunc("/api/formats", s.handleFormats)
	s.mux.HandleFunc("/api/download", s.handleDownload)
	s.mux.HandleFunc("/api/download/start", s.handleDownloadStart)
	s.mux.HandleFunc("/download/", s.handleDownloadGet)
	s.mux.HandleFunc("/api/upload", s.handleUpload)
	s.mux.HandleFunc("/api/stage", s.handleStage)
	s.mux.HandleFunc("/api/stage/start", s.handleStageStart)
	s.mux.HandleFunc("/api/progress", s.handleProgress)
	s.mux.HandleFunc("/api/jobs/", s.handleRemoteJob)
	s.mux.HandleFunc("/api/sources/", s.handleRemoteSource)
	s.mux.HandleFunc("/api/artifacts/", s.handleRemoteArtifact)
	s.mux.HandleFunc("/api/trim", s.handleTrimCut)
	s.mux.HandleFunc("/media/", s.handleMedia)
}

func setStaticAssetHeaders(header http.Header, path string) {
	if strings.HasSuffix(strings.ToLower(path), ".wasm") {
		header.Set("Content-Type", "application/wasm")
	}
	if strings.HasPrefix(path, "/static/vendor/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
	} else if strings.HasPrefix(path, "/static/") {
		header.Set("Cache-Control", "no-cache")
	}
	if strings.HasPrefix(path, "/static/vendor/ffmpeg/") {
		header.Set("Cross-Origin-Embedder-Policy", "require-corp")
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/internal/ffmpeg-lab" || (s.processingMode.UsesClient() && isApplicationPage(r.URL.Path)) {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
	}
	s.mux.ServeHTTP(w, r)
}

func isApplicationPage(path string) bool {
	return path == "/" || path == "/trim"
}

type pageData struct {
	Title             string
	MediaURL          string
	IsAudio           bool
	ClientLocal       bool
	LocalMedia        *localMedia
	RemoteSource      *remoteSourceManifest
	RemoteJob         *jobStatus
	MediaSize         string
	AvailableOutputs  string
	FFmpegLab         bool
	ProcessingMode    string
	SubtitleSourceRef string
}

func (s *Server) page(title string) pageData {
	return pageData{Title: title, ProcessingMode: string(s.processingMode)}
}

func envEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (s *Server) handleFFmpegLab(w http.ResponseWriter, r *http.Request) {
	if !s.ffmpegLab || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	t := s.templates["ffmpeg_lab"]
	data := s.page("MediaFlow – Laboratorio FFmpeg WASM")
	data.FFmpegLab = true
	if err := t.ExecuteTemplate(w, "base", data); err != nil {
		log.Printf("template render FFmpeg lab: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	t := s.templates["home"]
	data := s.page("MediaFlow")
	tmpl := "base"
	if isHTMX(r) {
		tmpl = "content"
	}
	if err := t.ExecuteTemplate(w, tmpl, data); err != nil {
		log.Printf("template render /: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (s *Server) handleTrim(w http.ResponseWriter, r *http.Request) {
	t := s.templates["trim"]
	mediaRef := strings.TrimSpace(r.URL.Query().Get("media"))
	sourceRef := strings.TrimSpace(r.URL.Query().Get("source"))
	mediaURL := ""
	isAudio := false
	clientLocal := s.processingMode.UsesClient() && isHTMX(r) && r.URL.Query().Get("client_local") == "1"
	if clientLocal {
		isAudio = r.URL.Query().Get("media_type") == "audio"
		w.Header().Set("HX-Push-Url", r.URL.RequestURI())
	}
	var uploaded *localMedia
	var remoteSource *remoteSourceManifest
	var remoteJob *jobStatus
	if clientLocal {
		// The File remains in the browser. Rendering only supplies the editor
		// shell that app.js hydrates with its object URL after the HTMX swap.
	} else if s.processingMode.UsesClient() && validOpaqueID(sourceRef, "src_") {
		source, err := s.remote.loadSource(sourceRef)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		remoteSource = &source
		isAudio = r.URL.Query().Get("media_type") == "audio" || source.MediaType == "audio"
		previewType := "video"
		if isAudio {
			previewType = "audio"
		}
		preview, previewJobID, previewArtifactID := source.previewFor(previewType)
		if job, ok := s.jobs.get(previewJobID); ok {
			remoteJob = job
		}
		if artifact, err := s.remote.loadArtifact(previewArtifactID); err == nil && artifact.State == "ready" && (isAudio || preview.AudioCodec != "") {
			mediaURL = artifact.contentURL()
		}
	} else if validLocalMediaID(mediaRef) {
		media, err := s.media.load(mediaRef)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		uploaded = &media
		mediaURL = media.mediaURL()
		isAudio = media.MediaType == "audio"
	} else if mediaFile := filepath.Base(mediaRef); mediaFile != "" && mediaFile == mediaRef {
		// Temporary compatibility path for staged remote media and old links.
		mediaURL = "/media/" + mediaFile
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(mediaFile), "."))
		isAudio = isAudioExt(ext)
	}
	data := s.page("MediaFlow – Cortar")
	data.MediaURL = mediaURL
	data.IsAudio = isAudio
	data.ClientLocal = clientLocal
	data.LocalMedia = uploaded
	data.RemoteSource = remoteSource
	data.RemoteJob = remoteJob
	if uploaded != nil {
		data.SubtitleSourceRef = uploaded.MediaID
	} else if !s.processingMode.UsesClient() && mediaRef != "" {
		if ref, err := s.registerStagedSubtitleSource(mediaRef); err == nil {
			data.SubtitleSourceRef = ref
		}
	}
	if uploaded != nil {
		data.MediaSize = uploaded.sizeLabel()
		data.AvailableOutputs = uploaded.availableOutputsValue()
	}
	tmpl := "base"
	if isHTMX(r) {
		tmpl = "content"
	}
	var rendered bytes.Buffer
	if err := t.ExecuteTemplate(&rendered, tmpl, data); err != nil {
		log.Printf("template render /trim: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	if _, err := w.Write(rendered.Bytes()); err != nil {
		log.Printf("template response /trim: %v", err)
	}
}

func mustBuildTemplates(base string) map[string]*template.Template {
	baseT := template.New("base")
	if _, err := baseT.ParseFiles(
		filepath.Join(base, "base.html"),
	); err != nil {
		log.Fatal(err)
	}
	if _, err := baseT.ParseGlob(filepath.Join(base, "partials", "*.html")); err != nil {
		log.Fatal(err)
	}

	// home
	homeT, err := baseT.Clone()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := homeT.ParseFiles(filepath.Join(base, "pages", "home.html")); err != nil {
		log.Fatal(err)
	}

	// trim
	trimT, err := baseT.Clone()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := trimT.ParseFiles(filepath.Join(base, "pages", "trim.html")); err != nil {
		log.Fatal(err)
	}

	ffmpegLabT, err := baseT.Clone()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := ffmpegLabT.ParseFiles(filepath.Join(base, "pages", "ffmpeg_lab.html")); err != nil {
		log.Fatal(err)
	}

	return map[string]*template.Template{
		"home":       homeT,
		"trim":       trimT,
		"ffmpeg_lab": ffmpegLabT,
	}
}

// --- Formats API ---

type ytDlpResult struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	Thumbnail    string           `json:"thumbnail"`
	Thumbnails   []ytDlpThumbnail `json:"thumbnails"`
	Duration     float64          `json:"duration"`
	Extractor    string           `json:"extractor"`
	ExtractorKey string           `json:"extractor_key"`
	WebpageURL   string           `json:"webpage_url"`
	Width        int              `json:"width"`
	Height       int              `json:"height"`
	Formats      []ytDlpFormat    `json:"formats"`
	Entries      []ytDlpResult    `json:"entries"`
	Language     string           `json:"language"`
}

type ytDlpThumbnail struct {
	URL string `json:"url"`
}

type ytDlpFormat struct {
	FormatID           string  `json:"format_id"`
	Ext                string  `json:"ext"`
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	Resolution         string  `json:"resolution"`
	FPS                float64 `json:"fps"`
	AudioChannels      int     `json:"audio_channels"`
	Filesize           int64   `json:"filesize"`
	FilesizeApprox     int64   `json:"filesize_approx"`
	TBR                float64 `json:"tbr"`
	Protocol           string  `json:"protocol"`
	VCodec             string  `json:"vcodec"`
	ACodec             string  `json:"acodec"`
	VBR                float64 `json:"vbr"`
	ABR                float64 `json:"abr"`
	ASR                int     `json:"asr"`
	FormatNote         string  `json:"format_note"`
	Language           string  `json:"language"`
	LanguagePreference float64 `json:"language_preference"`
}

type formatVM struct {
	ID                  string
	Ext                 string
	Resolution          string
	FPS                 string
	Channels            string
	FileSize            string
	FileSizeBytes       int64
	FileSizeApprox      bool
	TBR                 string
	Protocol            string
	VCodec              string
	VBR                 string
	ACodec              string
	ABR                 string
	ASR                 string
	Info                string
	Kind                string // audio | video | av | unknown
	Language            string
	LanguagePreference  float64
	Original            bool
	AutoDubbed          bool
	VideoCodec          string
	AudioCodec          string
	ClientProcessable   bool
	IncompatibilityCode string
}

type formatsViewData struct {
	Formats         []formatVM
	BestAudioID     string
	BestVideoID     string
	Metadata        mediaMetadataVM
	OutputOptions   []outputOptionVM
	RejectedFormats int
}

type mediaMetadataVM struct {
	SourceID               string
	Title                  string
	ThumbnailURL           string
	DurationSeconds        float64
	MediaType              string
	SourceName             string
	Width                  int
	Height                 int
	PreviewJobID           string
	PreviewArtifactID      string
	AudioPreviewJobID      string
	AudioPreviewArtifactID string
	PreviewHasAudio        bool
	ExpiresAt              time.Time
}

// hasFormatWarnings checks if stderr contains warnings about missing formats
func hasFormatWarnings(stderr []byte) bool {
	stderrStr := string(stderr)
	// Check for the specific warnings mentioned in the user's example
	patterns := []string{
		"Some formats may be missing",
		"nsig extraction failed",
		"Some web client https formats have been skipped",
	}
	for _, pattern := range patterns {
		if strings.Contains(stderrStr, pattern) {
			return true
		}
	}
	return false
}

// runYtDlpWithRetry executes yt-dlp with retry logic for format extraction failures
func runYtDlpWithRetry(ctx context.Context, url string, maxRetries int) ([]byte, error) {
	var lastErr error
	var lastStderr []byte

	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 1s, 2s, 4s
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			log.Printf("yt-dlp retry %d/%d after %v due to format warnings", attempt+1, maxRetries, backoff)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		cmd := exec.CommandContext(ctx, "yt-dlp", "-J", url)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		out, err := cmd.Output()
		stderrBytes := stderr.Bytes()

		if err != nil {
			lastErr = err
			lastStderr = stderrBytes
			if len(stderrBytes) > 0 {
				log.Printf("yt-dlp attempt %d failed: %s", attempt+1, string(stderrBytes))
			}
			continue
		}

		// Success case - check if we should retry due to format warnings
		if hasFormatWarnings(stderrBytes) && attempt < maxRetries-1 {
			log.Printf("yt-dlp attempt %d succeeded but had format warnings: %s", attempt+1, string(stderrBytes))
			lastErr = fmt.Errorf("format warnings detected")
			lastStderr = stderrBytes
			continue
		}

		// Either succeeded without warnings, or this was the last attempt
		if len(stderrBytes) > 0 {
			log.Printf("yt-dlp stderr (attempt %d): %s", attempt+1, string(stderrBytes))
		}
		return out, nil
	}

	// All attempts failed
	return nil, fmt.Errorf("yt-dlp failed after %d attempts: %w (stderr: %s)", maxRetries, lastErr, string(lastStderr))
}

func (s *Server) handleFormats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	url := strings.TrimSpace(r.Form.Get("url"))
	if url == "" {
		http.Error(w, "url requerida", http.StatusBadRequest)
		return
	}

	start := time.Now()
	log.Printf("/api/formats start source=%q", safeURLForLog(url))

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, err := runYtDlpWithRetry(ctx, url, 3)
	if err != nil {
		log.Printf("yt-dlp error after retries: %v", err)
		http.Error(w, "No se pudo obtener formatos", http.StatusBadRequest)
		log.Printf("/api/formats fail source=%q dur=%s", safeURLForLog(url), time.Since(start))
		return
	}

	result := ytDlpResult{}
	if err := json.Unmarshal(out, &result); err != nil {
		log.Printf("json parse error: %v", err)
		http.Error(w, "Respuesta inválida de yt-dlp", http.StatusBadRequest)
		return
	}

	if len(result.Formats) == 0 && len(result.Entries) > 0 {
		for _, e := range result.Entries {
			if len(e.Formats) > 0 {
				result = e
				break
			}
		}
	}

	vms := make([]formatVM, 0, len(result.Formats))
	for _, f := range result.Formats {
		fileSizeBytes := f.Filesize
		fileSizeApprox := false
		if fileSizeBytes <= 0 && f.FilesizeApprox > 0 {
			fileSizeBytes = f.FilesizeApprox
			fileSizeApprox = true
		}
		vm := formatVM{
			ID:                 f.FormatID,
			Ext:                f.Ext,
			Resolution:         computeResolution(f),
			FPS:                formatFPS(f.FPS),
			Channels:           formatChannels(f.AudioChannels),
			FileSize:           formatFileSize(f.Filesize, f.FilesizeApprox),
			FileSizeBytes:      fileSizeBytes,
			FileSizeApprox:     fileSizeApprox,
			TBR:                formatRateK(f.TBR),
			Protocol:           f.Protocol,
			VCodec:             emptyIfNone(f.VCodec),
			VBR:                formatRateK(f.VBR),
			ACodec:             emptyIfNone(f.ACodec),
			ABR:                formatRateK(f.ABR),
			ASR:                formatASR(f.ASR),
			Info:               buildInfo(f),
			Kind:               inferKind(f),
			Language:           f.Language,
			LanguagePreference: f.LanguagePreference,
			Original:           isOriginalAudioFormat(f, result.Language),
			AutoDubbed:         isAutoDubbedAudioFormat(f),
		}
		vms = append(vms, vm)
	}

	metadata := buildMediaMetadata(result, url, vms)
	// Apply only storyboard filtering first. Client deployments additionally
	// remove codecs the bundled WASM core cannot decode before any automatic
	// quality selection is made.
	filtered := NewFormatFilterWith(FormatFilterOpts{StoryboardOnly: true}).Apply(vms)
	rejectedFormats := 0
	if s.processingMode.UsesClient() {
		filtered, rejectedFormats = filterClientProcessableFormats(filtered)
	} else {
		filtered, _ = annotateFormatCompatibility(filtered)
	}
	sorted := NewFormatSorter().Sort(filtered)
	// Compute best selections for convenience in UI
	bestAudio, bestVideo := computeBestIDs(sorted)
	outputOptions := buildOutputCatalog(sorted, metadata.DurationSeconds)
	if s.processingMode.UsesClient() {
		source, err := s.createRemoteSource(url, metadata, sorted, outputOptions)
		if err != nil {
			log.Printf("remote source create: %v", err)
			http.Error(w, "No se pudo preparar una previsualización compatible: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		metadata.SourceID = source.ID
		metadata.PreviewJobID = source.PreviewJobID
		metadata.PreviewArtifactID = source.PreviewArtifactID
		metadata.AudioPreviewJobID = source.AudioPreviewJobID
		metadata.AudioPreviewArtifactID = source.AudioPreviewArtifactID
		metadata.PreviewHasAudio = source.Preview.AudioCodec != ""
		metadata.ExpiresAt = source.ExpiresAt
	}
	data := formatsViewData{Formats: sorted, BestAudioID: bestAudio, BestVideoID: bestVideo, Metadata: metadata, OutputOptions: outputOptions, RejectedFormats: rejectedFormats}
	t := s.templates["home"]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "formats_tbody", data); err != nil {
		log.Printf("template render formats: %v", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	log.Printf("/api/formats ok source=%q dur=%s formats=%d (raw=%d)", safeURLForLog(url), time.Since(start), len(sorted), len(vms))
}

func buildMediaMetadata(result ytDlpResult, requestURL string, formats []formatVM) mediaMetadataVM {
	mediaType := "audio"
	for _, format := range formats {
		if format.Kind == "video" || format.Kind == "av" {
			mediaType = "video"
			break
		}
	}

	title := strings.TrimSpace(result.Title)
	if title == "" {
		title = strings.TrimSpace(result.ID)
	}
	if title == "" {
		title = "Medio analizado"
	}

	thumbnailURL := safeRemoteImageURL(result.Thumbnail)
	if thumbnailURL == "" {
		for i := len(result.Thumbnails) - 1; i >= 0; i-- {
			if candidate := safeRemoteImageURL(result.Thumbnails[i].URL); candidate != "" {
				thumbnailURL = candidate
				break
			}
		}
	}

	width, height := result.Width, result.Height
	if width <= 0 || height <= 0 {
		for _, format := range formats {
			candidateWidth, candidateHeight := parseResolution(format.Resolution)
			if candidateWidth*candidateHeight > width*height {
				width, height = candidateWidth, candidateHeight
			}
		}
	}

	return mediaMetadataVM{
		SourceID:        strings.TrimSpace(result.ID),
		Title:           title,
		ThumbnailURL:    thumbnailURL,
		DurationSeconds: max(result.Duration, 0),
		MediaType:       mediaType,
		SourceName:      mediaSourceName(result, requestURL),
		Width:           width,
		Height:          height,
	}
}

func safeRemoteImageURL(raw string) string {
	value := strings.TrimSpace(raw)
	parsed, err := neturl.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return value
}

func safeURLForLog(raw string) string {
	parsed, err := neturl.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "invalid-url"
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.User = nil
	value := parsed.String()
	if len(value) > 180 {
		value = value[:180] + "…"
	}
	return value
}

func mediaSourceName(result ytDlpResult, requestURL string) string {
	name := strings.ToLower(strings.TrimSpace(result.ExtractorKey))
	if name == "" || name == "generic" {
		name = strings.ToLower(strings.TrimSpace(result.Extractor))
	}
	switch {
	case strings.Contains(name, "youtube"):
		return "YouTube"
	case strings.Contains(name, "twitter"):
		return "Twitter/X"
	case strings.Contains(name, "instagram"):
		return "Instagram"
	case strings.Contains(name, "vimeo"):
		return "Vimeo"
	case strings.Contains(name, "tiktok"):
		return "TikTok"
	case strings.Contains(name, "soundcloud"):
		return "SoundCloud"
	}

	for _, raw := range []string{result.WebpageURL, requestURL} {
		parsed, err := neturl.Parse(strings.TrimSpace(raw))
		if err != nil || parsed.Hostname() == "" {
			continue
		}
		host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
		switch {
		case strings.Contains(host, "youtube") || host == "youtu.be":
			return "YouTube"
		case strings.Contains(host, "twitter") || host == "x.com":
			return "Twitter/X"
		case strings.Contains(host, "instagram"):
			return "Instagram"
		case strings.Contains(host, "vimeo"):
			return "Vimeo"
		case strings.Contains(host, "tiktok"):
			return "TikTok"
		case strings.Contains(host, "soundcloud"):
			return "SoundCloud"
		default:
			return host
		}
	}
	return "Origen"
}

func computeResolution(f ytDlpFormat) string {
	if isNone(f.VCodec) && !isNone(f.ACodec) {
		return "audio only"
	}
	if f.Width > 0 && f.Height > 0 {
		return fmt.Sprintf("%dx%d", f.Width, f.Height)
	}
	if strings.TrimSpace(f.Resolution) != "" {
		return f.Resolution
	}
	return ""
}

func formatFPS(fps float64) string {
	if fps <= 0 {
		return ""
	}
	if fps == float64(int(fps)) {
		return strconv.Itoa(int(fps))
	}
	return strconv.FormatFloat(fps, 'f', 2, 64)
}

func formatChannels(ch int) string {
	if ch <= 0 {
		return ""
	}
	return strconv.Itoa(ch)
}

func formatFileSize(exact, approx int64) string {
	if exact > 0 {
		return humanBytes(exact)
	}
	if approx > 0 {
		return "~" + humanBytes(approx)
	}
	return ""
}

func formatRateK(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(int(v)) + "k"
}

func formatASR(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func buildInfo(f ytDlpFormat) string {
	parts := make([]string, 0, 3)
	if f.Language != "" {
		parts = append(parts, "["+f.Language+"]")
	}
	if f.FormatNote != "" {
		parts = append(parts, f.FormatNote)
	}
	return strings.Join(parts, " ")
}

func inferKind(f ytDlpFormat) string {
	// Heurística adicional: si la resolución contiene "audio only", tratar como audio
	if strings.Contains(strings.ToLower(strings.TrimSpace(f.Resolution)), "audio only") {
		return "audio"
	}

	vNone := isNone(f.VCodec)
	aNone := isNone(f.ACodec)
	switch {
	case vNone && !aNone:
		return "audio"
	case !vNone && aNone:
		return "video"
	case !vNone && !aNone:
		return "av"
	}

	// Fallback por extensión cuando no hay vcodec
	if vNone && isAudioExt(f.Ext) {
		return "audio"
	}
	return "unknown"
}

func isOriginalAudioFormat(f ytDlpFormat, videoLanguage string) bool {
	if inferKind(f) != "audio" || isAutoDubbedAudioFormat(f) {
		return false
	}
	note := strings.ToLower(f.FormatNote)
	if f.LanguagePreference > 0 || strings.Contains(note, "original") {
		return true
	}
	return f.Language != "" && videoLanguage != "" && strings.EqualFold(f.Language, videoLanguage)
}

func isAutoDubbedAudioFormat(f ytDlpFormat) bool {
	return inferKind(f) == "audio" && strings.Contains(strings.ToLower(f.FormatNote), "dubbed-auto")
}

func isAudioExt(ext string) bool {
	e := strings.ToLower(strings.TrimSpace(ext))
	switch e {
	case "m4a", "mp3", "aac", "opus", "ogg", "oga", "flac", "wav", "alac", "aiff":
		return true
	default:
		return false
	}
}

func isNone(s string) bool {
	return strings.TrimSpace(strings.ToLower(s)) == "none" || strings.TrimSpace(s) == ""
}

func emptyIfNone(s string) string {
	if isNone(s) {
		return ""
	}
	return s
}

func humanBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2fGiB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.2fMiB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.2fKiB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%dB", n)
	}
}

// --- Best selection helpers ---

func computeBestIDs(items []formatVM) (bestAudioID, bestVideoID string) {
	bestAudioID = bestAudio(items)
	// Prefer pure video; fall back to av if no video-only is present
	if id := bestVideo(items, "video"); id != "" {
		bestVideoID = id
	} else {
		bestVideoID = bestVideo(items, "av")
	}
	return
}

func bestAudio(items []formatVM) string {
	var best *formatVM
	for i := range items {
		it := &items[i]
		if it.Kind != "audio" {
			continue
		}
		if best == nil || betterAudio(*it, *best) {
			best = it
		}
	}
	if best != nil {
		return best.ID
	}
	return ""
}

func betterAudio(candidate, current formatVM) bool {
	if candidate.Original != current.Original {
		return candidate.Original
	}
	if candidate.AutoDubbed != current.AutoDubbed {
		return !candidate.AutoDubbed
	}
	// language_preference identifies the preferred source track, but yt-dlp can
	// assign slightly different values to qualities of that same language. Do
	// not let that make a low-quality HLS variant beat its M4A equivalent.
	if !sameAudioLanguage(candidate, current) && candidate.LanguagePreference != current.LanguagePreference {
		return candidate.LanguagePreference > current.LanguagePreference
	}
	if candidateCompatibility, currentCompatibility := audioMP4Compatibility(candidate), audioMP4Compatibility(current); candidateCompatibility != currentCompatibility {
		return candidateCompatibility > currentCompatibility
	}
	if candidateRate, currentRate := audioRate(candidate), audioRate(current); candidateRate != currentRate {
		return candidateRate > currentRate
	}
	if candidate.LanguagePreference != current.LanguagePreference {
		return candidate.LanguagePreference > current.LanguagePreference
	}
	return candidate.ID < current.ID
}

func sameAudioLanguage(left, right formatVM) bool {
	return strings.EqualFold(strings.TrimSpace(left.Language), strings.TrimSpace(right.Language))
}

func audioMP4Compatibility(item formatVM) int {
	ext := strings.ToLower(item.Ext)
	codec := strings.ToLower(item.ACodec)
	switch {
	case strings.Contains(codec, "mp4a.40.2"):
		return 4
	case ext == "m4a" || ext == "aac" || strings.Contains(codec, "mp4a") || strings.Contains(codec, "aac"):
		return 3
	case ext == "mp4":
		return 2
	case strings.Contains(codec, "opus") || ext == "webm" || ext == "opus":
		return 1
	default:
		return 0
	}
}

func bestVideo(items []formatVM, kind string) string {
	best, ok := bestVideoFormat(items, kind)
	if ok {
		return best.ID
	}
	return ""
}

const preferredVideoHeight = 1080

func bestVideoFormat(items []formatVM, kind string) (formatVM, bool) {
	best := formatVM{}
	found := false
	for _, candidate := range items {
		if candidate.Kind != kind {
			continue
		}
		width, height := parseResolution(candidate.Resolution)
		if width <= 0 || height <= 0 {
			continue
		}
		if !found || betterPreferredVideo(candidate, best) {
			best = candidate
			found = true
		}
	}
	return best, found
}

func betterPreferredVideo(candidate, current formatVM) bool {
	if candidateCompatibility, currentCompatibility := videoMP4Compatibility(candidate), videoMP4Compatibility(current); candidateCompatibility != currentCompatibility {
		return candidateCompatibility > currentCompatibility
	}
	candidateWidth, candidateHeight := parseResolution(candidate.Resolution)
	currentWidth, currentHeight := parseResolution(current.Resolution)
	candidateWithinTarget := candidateHeight <= preferredVideoHeight
	currentWithinTarget := currentHeight <= preferredVideoHeight
	if candidateWithinTarget != currentWithinTarget {
		return candidateWithinTarget
	}
	candidateArea := candidateWidth * candidateHeight
	currentArea := currentWidth * currentHeight
	if candidateArea != currentArea {
		if candidateWithinTarget {
			return candidateArea > currentArea
		}
		return candidateArea < currentArea
	}
	if candidateFPS, currentFPS := parseFPSInt(candidate.FPS), parseFPSInt(current.FPS); candidateFPS != currentFPS {
		return candidateFPS > currentFPS
	}
	if candidateProtocol, currentProtocol := directProtocolPreference(candidate.Protocol), directProtocolPreference(current.Protocol); candidateProtocol != currentProtocol {
		return candidateProtocol > currentProtocol
	}
	if candidateRate, currentRate := parseRate(candidate.TBR), parseRate(current.TBR); candidateRate != currentRate {
		return candidateRate > currentRate
	}
	return candidate.ID < current.ID
}

func videoMP4Compatibility(item formatVM) int {
	ext := strings.ToLower(item.Ext)
	codec := strings.ToLower(item.VCodec)
	switch {
	case ext == "mp4" && (strings.HasPrefix(codec, "avc") || strings.Contains(codec, "h264")):
		return 4
	case strings.HasPrefix(codec, "avc") || strings.Contains(codec, "h264"):
		return 3
	case ext == "mp4":
		return 2
	default:
		return 1
	}
}

func directProtocolPreference(protocol string) int {
	switch strings.ToLower(protocol) {
	case "https":
		return 3
	case "http":
		return 2
	case "m3u8_native", "m3u8":
		return 1
	default:
		return 0
	}
}

func videoContainerArgs(container string) []string {
	return []string{"--merge-output-format", container, "--remux-video", container}
}

func outputProcessingArgs(container string) []string {
	container = strings.ToLower(container)
	if isAudioOutputContainer(container) {
		args := []string{"-x", "--audio-format", container}
		if container == "mp3" {
			args = append(args, "--audio-quality", "192K")
		}
		return args
	}
	return videoContainerArgs(container)
}

func (s *Server) rejectClientNativeTranscode(w http.ResponseWriter, selection mediaSelection) bool {
	if !s.processingMode.UsesClient() || !isAudioOutputContainer(selection.Container) {
		return false
	}
	writeAPIError(
		w,
		http.StatusConflict,
		"client_processing_required",
		"Este despliegue convierte el audio en el navegador. El servidor no ejecutará una conversión nativa como alternativa silenciosa.",
	)
	return true
}

// --- Download API ---

// handleDownload downloads and optionally combines formats via yt-dlp and streams the file as attachment.
// Accepts POST form fields:
// - url: required
// - format_id: optional (single combined format id, including av or video-only)
// - video_id, audio_id: optional pair (both required if provided)
// - container: optional (default "mp4")
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	url := strings.TrimSpace(r.Form.Get("url"))
	if url == "" {
		http.Error(w, "url requerida", http.StatusBadRequest)
		return
	}
	selection, err := resolveMediaSelection(r.Form)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.rejectClientNativeTranscode(w, selection) {
		return
	}
	sel := selection.formatSelector()
	container := selection.Container

	tmpDir, err := os.MkdirTemp("", "mediaflow-*")
	if err != nil {
		log.Printf("tmp dir error: %v", err)
		http.Error(w, "no se pudo preparar descarga", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	ts := time.Now().Format("20060102-150405")
	fileName := fmt.Sprintf("mediaflow-%s.%s", ts, container)
	outPath := filepath.Join(tmpDir, fileName)

	// Long timeout for large downloads and audio conversions.
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()
	args := append([]string{"-f", sel}, outputProcessingArgs(container)...)
	args = append(args, "-o", outPath, url)
	log.Printf("/api/download selection=%q container=%s", sel, container)
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	// Stream stderr to logs if available (non-fatal if pipe fails)
	if stderr, err := cmd.StderrPipe(); err == nil {
		go io.Copy(logWriter{"yt-dlp"}, stderr)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("yt-dlp run error: %v", err)
		http.Error(w, "falló la descarga/procesado", http.StatusBadRequest)
		return
	}

	f, err := os.Open(outPath)
	if err != nil {
		log.Printf("open output error: %v", err)
		http.Error(w, "no se pudo abrir el archivo", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	contentType := contentTypeFor(container)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
	http.ServeContent(w, r, fileName, time.Now(), f)
}

// --- Background Download with progress ---

// handleDownloadStart mirrors handleStageStart but for a final download file, to be fetched later via /download/{id}.
// It returns {id} and progress can be polled via /api/progress?id=...
func (s *Server) handleDownloadStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Este endpoint solo admite solicitudes POST.")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "La solicitud de descarga no se puede interpretar.")
		return
	}
	url := strings.TrimSpace(r.Form.Get("url"))
	if url == "" {
		writeAPIError(w, http.StatusBadRequest, "url_required", "Introduce un enlace para descargar.")
		return
	}
	selection, err := resolveMediaSelection(r.Form)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_export_option", err.Error())
		return
	}
	if s.rejectClientNativeTranscode(w, selection) {
		return
	}
	sel := selection.formatSelector()
	container := selection.Container

	// Prepare output under staging so we can serve it later by id
	root := s.stagingRootPath()
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Printf("download-start mkdir error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "staging_unavailable", "No se pudo preparar el almacenamiento temporal.")
		return
	}
	id := newID()
	fileName := "mediaflow-" + id + "." + container
	outPath := filepath.Join(root, fileName)

	// Register job
	s.jobs.set(&jobStatus{ID: id, State: "pending", Percent: 0, Message: "", FileName: fileName, MediaURL: "", UpdatedAt: time.Now()})

	// Start background yt-dlp with progress JSON templates
	go func(jobID string, selection string, dest string) {
		update := func(state string, pct float64, msg string) {
			s.jobs.mu.Lock()
			j := s.jobs.jobs[jobID]
			if j != nil {
				j.State = state
				if pct >= 0 {
					j.Percent = pct
				}
				if msg != "" {
					j.Message = msg
				}
				j.UpdatedAt = time.Now()
			}
			s.jobs.mu.Unlock()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		args := []string{
			"--newline", "--quiet", "--no-warnings", "--progress",
			"--progress-delta", "0.5",
			"--progress-template", `download:{"event":"download","status":"%(progress.status)s","percent":"%(progress._percent_str)s","downloaded":"%(progress._downloaded_bytes_str)s","total":"%(progress._total_bytes_str)s","speed":"%(progress._speed_str)s","eta":"%(progress._eta_str)s"}`,
			"--progress-template", `postprocess:{"event":"postprocess","action":"%(progress.action)s","status":"%(progress.status)s"}`,
			"-f", selection,
		}
		container := strings.TrimPrefix(filepath.Ext(dest), ".")
		args = append(args, outputProcessingArgs(container)...)
		args = append(args, "-o", dest, url)
		log.Printf("/api/download/start job=%s selection=%q", jobID, selection)
		cmd := exec.CommandContext(ctx, "yt-dlp", args...)
		stdout, _ := cmd.StdoutPipe()
		stderr, _ := cmd.StderrPipe()
		_ = cmd.Start()

		// Parse progress lines
		go func() {
			sc := bufio.NewScanner(stdout)
			buf := make([]byte, 0, 64*1024)
			sc.Buffer(buf, 1024*1024)
			type dlEv struct {
				Event      string `json:"event"`
				Status     string `json:"status"`
				Percent    string `json:"percent"`
				Downloaded string `json:"downloaded"`
				Total      string `json:"total"`
				Speed      string `json:"speed"`
				Eta        string `json:"eta"`
				Action     string `json:"action"`
			}
			for sc.Scan() {
				line := sc.Bytes()
				idx := bytes.IndexByte(line, '{')
				if idx < 0 {
					continue
				}
				var ev dlEv
				if err := json.Unmarshal(line[idx:], &ev); err != nil {
					continue
				}
				if ev.Event == "download" {
					p := strings.TrimSuffix(strings.TrimSpace(ev.Percent), "%")
					if p == "" || strings.EqualFold(p, "N/A") {
						update("running", -1, ev.Downloaded+"/"+ev.Total)
					} else if v, err := strconv.ParseFloat(p, 64); err == nil {
						update("running", v, ev.Downloaded+"/"+ev.Total+" • "+ev.Speed+" • "+ev.Eta)
					} else {
						update("running", -1, ev.Downloaded+"/"+ev.Total)
					}
				} else if ev.Event == "postprocess" {
					update("running", 99, "Procesando…")
				}
			}
		}()

		go func() { io.Copy(logWriter{"yt-dlp"}, stderr) }()

		err := cmd.Wait()
		if err != nil {
			update("error", 0, "error: "+err.Error())
			return
		}
		update("done", 100, "Listo")
	}(id, sel, outPath)

	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, fmt.Sprintf(`{"id":"%s"}`, id))
}

// handleDownloadGet streams the completed file for a finished download job id with attachment disposition.
// URL format: /download/{id}
func (s *Server) handleDownloadGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/download/")
	id = filepath.Base(strings.TrimSpace(id))
	if id == "" {
		http.NotFound(w, r)
		return
	}
	st, ok := s.jobs.get(id)
	if !ok || st == nil {
		http.NotFound(w, r)
		return
	}
	if st.State != "done" {
		http.Error(w, "no listo", http.StatusConflict)
		return
	}
	name := strings.TrimSpace(st.FileName)
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, "/\\") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(s.stagingRootPath(), name)
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	ct := contentTypeFor(strings.TrimPrefix(filepath.Ext(full), "."))
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", name))
	http.ServeContent(w, r, name, time.Now(), f)
}

// --- Staging API and media serving ---

// handleStage downloads the selected media to a staging directory and returns a JSON with an id and media URL.
// Accepts POST form fields similar to /api/download:
// - url: required
// - format_id OR (video_id + audio_id)
// - container: optional, default mp4
// Responds: {"id":"<id>", "url":"/media/<file>"}
func (s *Server) handleStage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	url := strings.TrimSpace(r.Form.Get("url"))
	if url == "" {
		http.Error(w, "url requerida", http.StatusBadRequest)
		return
	}
	selection, err := resolveMediaSelection(r.Form)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.rejectClientNativeTranscode(w, selection) {
		return
	}
	sel := selection.formatSelector()
	container := selection.Container

	root := s.stagingRootPath()
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Printf("staging mkdir error: %v", err)
		http.Error(w, "no se pudo preparar staging", http.StatusInternalServerError)
		return
	}

	id := newID()
	fileName := "mediaflow-" + id + "." + container
	outPath := filepath.Join(root, fileName)

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()
	args := append([]string{"-f", sel}, outputProcessingArgs(container)...)
	args = append(args, "-o", outPath, url)
	log.Printf("/api/stage selection=%q container=%s", sel, container)
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	if stderr, err := cmd.StderrPipe(); err == nil {
		go io.Copy(logWriter{"yt-dlp"}, stderr)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("yt-dlp stage error: %v", err)
		http.Error(w, "falló la preparación", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, fmt.Sprintf(`{"id":"%s","url":"/media/%s"}`, id, fileName))
}

// --- Background staging job with progress ---

type jobStatus struct {
	ID         string                     `json:"id"`
	Operation  string                     `json:"operation,omitempty"`
	SourceID   string                     `json:"sourceId,omitempty"`
	OptionID   string                     `json:"optionId,omitempty"`
	ArtifactID string                     `json:"artifactId,omitempty"`
	State      string                     `json:"state"`   // pending|running|done|error|cancelled
	Percent    float64                    `json:"percent"` // 0..100
	Message    string                     `json:"message"`
	FileName   string                     `json:"fileName"`
	MediaURL   string                     `json:"mediaUrl"`
	Artifacts  []remoteArtifactDescriptor `json:"artifacts,omitempty"`
	CreatedAt  time.Time                  `json:"createdAt,omitempty"`
	UpdatedAt  time.Time                  `json:"updatedAt"`
	ExpiresAt  time.Time                  `json:"expiresAt,omitempty"`
}

type jobStore struct {
	mu      sync.Mutex
	jobs    map[string]*jobStatus
	cancels map[string]context.CancelFunc
}

func newJobStore() *jobStore {
	return &jobStore{jobs: make(map[string]*jobStatus), cancels: make(map[string]context.CancelFunc)}
}

func (js *jobStore) set(j *jobStatus) {
	js.mu.Lock()
	defer js.mu.Unlock()
	js.jobs[j.ID] = j
}

func (js *jobStore) get(id string) (*jobStatus, bool) {
	js.mu.Lock()
	defer js.mu.Unlock()
	j, ok := js.jobs[id]
	if !ok {
		return nil, false
	}
	// return a shallow copy to avoid races
	c := *j
	return &c, true
}

func (js *jobStore) update(id string, mutate func(*jobStatus)) (*jobStatus, bool) {
	js.mu.Lock()
	defer js.mu.Unlock()
	job, ok := js.jobs[id]
	if !ok {
		return nil, false
	}
	mutate(job)
	copy := *job
	copy.Artifacts = append([]remoteArtifactDescriptor(nil), job.Artifacts...)
	return &copy, true
}

func (js *jobStore) registerCancel(id string, cancel context.CancelFunc) bool {
	js.mu.Lock()
	defer js.mu.Unlock()
	if js.cancels == nil {
		js.cancels = make(map[string]context.CancelFunc)
	}
	job, ok := js.jobs[id]
	if !ok || job.State == "cancelled" {
		cancel()
		return false
	}
	js.cancels[id] = cancel
	return true
}

func (js *jobStore) requestCancel(id string) (*jobStatus, bool) {
	js.mu.Lock()
	job, ok := js.jobs[id]
	if !ok {
		js.mu.Unlock()
		return nil, false
	}
	if job.State == "done" || job.State == "error" || job.State == "cancelled" {
		copy := *job
		js.mu.Unlock()
		return &copy, true
	}
	job.State = "cancelled"
	job.Message = "Preparación cancelada por el usuario."
	job.UpdatedAt = time.Now()
	cancel := js.cancels[id]
	copy := *job
	js.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return &copy, true
}

func (js *jobStore) clearCancel(id string) {
	js.mu.Lock()
	defer js.mu.Unlock()
	delete(js.cancels, id)
}

// handleStageStart starts a yt-dlp job that reports progress lines as JSON via --progress-template.
// It returns {id} immediately. Poll /api/progress?id=... to read status.
func (s *Server) handleStageStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Este endpoint solo admite solicitudes POST.")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "La solicitud de preparación no se puede interpretar.")
		return
	}
	url := strings.TrimSpace(r.Form.Get("url"))
	if url == "" {
		writeAPIError(w, http.StatusBadRequest, "url_required", "Introduce un enlace para preparar.")
		return
	}
	selection, err := resolveMediaSelection(r.Form)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_export_option", err.Error())
		return
	}
	if s.rejectClientNativeTranscode(w, selection) {
		return
	}
	sel := selection.formatSelector()
	container := selection.Container

	// Prepare paths
	root := s.stagingRootPath()
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Printf("staging mkdir error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "staging_unavailable", "No se pudo preparar el almacenamiento temporal.")
		return
	}
	id := newID()
	fileName := "mediaflow-" + id + "." + container
	outPath := filepath.Join(root, fileName)

	// Register job
	s.jobs.set(&jobStatus{ID: id, State: "pending", Percent: 0, Message: "", FileName: fileName, MediaURL: "/media/" + fileName, UpdatedAt: time.Now()})

	// Start background goroutine
	go func(jobID string, selection string, dest string) {
		update := func(state string, pct float64, msg string) {
			s.jobs.mu.Lock()
			j := s.jobs.jobs[jobID]
			if j != nil {
				j.State = state
				if pct >= 0 {
					j.Percent = pct
				}
				if msg != "" {
					j.Message = msg
				}
				j.UpdatedAt = time.Now()
			}
			s.jobs.mu.Unlock()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		// Build yt-dlp with progress JSON lines
		// Use human-friendly strings; percent will be like "10.3%" which we parse.
		args := []string{
			"--newline", "--quiet", "--no-warnings", "--progress",
			"--progress-delta", "0.5",
			"--progress-template", `download:{"event":"download","status":"%(progress.status)s","percent":"%(progress._percent_str)s","downloaded":"%(progress._downloaded_bytes_str)s","total":"%(progress._total_bytes_str)s","speed":"%(progress._speed_str)s","eta":"%(progress._eta_str)s"}`,
			"--progress-template", `postprocess:{"event":"postprocess","action":"%(progress.action)s","status":"%(progress.status)s"}`,
			"-f", selection,
		}
		container := strings.TrimPrefix(filepath.Ext(dest), ".")
		args = append(args, outputProcessingArgs(container)...)
		args = append(args, "-o", dest, url)
		log.Printf("/api/stage/start job=%s selection=%q", jobID, selection)
		cmd := exec.CommandContext(ctx, "yt-dlp", args...)
		stdout, _ := cmd.StdoutPipe()
		stderr, _ := cmd.StderrPipe()
		_ = cmd.Start()

		// Read stdout for progress
		go func() {
			sc := bufio.NewScanner(stdout)
			buf := make([]byte, 0, 64*1024)
			sc.Buffer(buf, 1024*1024)
			type dlEv struct {
				Event      string `json:"event"`
				Status     string `json:"status"`
				Percent    string `json:"percent"`
				Downloaded string `json:"downloaded"`
				Total      string `json:"total"`
				Speed      string `json:"speed"`
				Eta        string `json:"eta"`
				Action     string `json:"action"`
			}
			for sc.Scan() {
				line := sc.Bytes()
				// Find JSON payload after optional prefix like "download:"
				idx := bytes.IndexByte(line, '{')
				if idx < 0 {
					continue
				}
				var ev dlEv
				if err := json.Unmarshal(line[idx:], &ev); err != nil {
					continue
				}
				// Log raw event from yt-dlp
				if ev.Event == "download" {
					log.Printf("progress(stream): status=%s percent=%s downloaded=%s total=%s speed=%s eta=%s",
						ev.Status, ev.Percent, ev.Downloaded, ev.Total, ev.Speed, ev.Eta)
				} else if ev.Event == "postprocess" {
					log.Printf("progress(stream): postprocess status=%s action=%s", ev.Status, ev.Action)
				}
				if ev.Event == "download" {
					p := strings.TrimSuffix(strings.TrimSpace(ev.Percent), "%")
					if p == "" || strings.EqualFold(p, "N/A") {
						update("running", -1, ev.Downloaded+"/"+ev.Total)
					} else if v, err := strconv.ParseFloat(p, 64); err == nil {
						update("running", v, ev.Downloaded+"/"+ev.Total+" • "+ev.Speed+" • "+ev.Eta)
					} else {
						update("running", -1, ev.Downloaded+"/"+ev.Total)
					}
				} else if ev.Event == "postprocess" {
					update("running", 99, "Procesando…")
				}
			}
		}()

		go func() {
			io.Copy(logWriter{"yt-dlp"}, stderr)
		}()

		err := cmd.Wait()
		if err != nil {
			update("error", 0, "error: "+err.Error())
			return
		}
		update("done", 100, "Listo")
	}(id, sel, outPath)

	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, fmt.Sprintf(`{"id":"%s"}`, id))
}

// handleProgress returns current job status as JSON: {id,state,percent,message,mediaUrl}
func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "job_required", "Falta el identificador del trabajo.")
		return
	}
	st, ok := s.jobs.get(id)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "job_not_found", "El trabajo ya no está disponible.")
		return
	}
	// Log percent returned to frontend
	log.Printf("progress(response): id=%s state=%s percent=%.2f message=%s", st.ID, st.State, st.Percent, st.Message)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(st)
}

// handleMedia serves staged media inline for playback.
// URL format: /media/{mediaId}; physical filenames remain temporarily
// supported for staged remote media and old links.
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ref := strings.TrimPrefix(r.URL.Path, "/media/")
	if ref == "" || strings.Contains(ref, "..") || strings.ContainsAny(ref, "/\\") {
		http.NotFound(w, r)
		return
	}
	fileName := ref
	contentType := ""
	if validLocalMediaID(ref) {
		media, err := s.media.load(ref)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		fileName = media.StoredFile
		contentType = media.MIMEType
	}
	full := filepath.Join(s.media.root, filepath.Base(fileName))
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if contentType == "" {
		contentType = contentTypeFor(strings.TrimPrefix(filepath.Ext(full), "."))
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, fileName, time.Now(), f)
}

// --- Upload API ---
// handleUpload receives a multipart/form-data file field named "file", stores
// it under stagingRoot and persists an ffprobe-validated manifest. The response
// exposes an opaque media ID, original identity and supported export formats.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Este endpoint solo admite solicitudes POST.")
		return
	}
	if s.processingMode.UsesClient() {
		writeAPIError(
			w,
			http.StatusConflict,
			"client_upload_not_allowed",
			"Los archivos locales se procesan dentro del navegador y no se pueden subir al servidor en modo cliente.",
		)
		return
	}
	// Limit the in-memory portion; file content streams from temp files
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32 MiB memory cap
		writeAPIError(w, http.StatusBadRequest, "invalid_upload", "La subida no se puede interpretar.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "file_required", "Selecciona un archivo para subir.")
		return
	}
	defer file.Close()

	// Prepare staging path
	root := s.media.root
	if err := os.MkdirAll(root, 0o755); err != nil {
		log.Printf("staging mkdir error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "staging_unavailable", "No se pudo preparar el almacenamiento temporal.")
		return
	}

	// Sanitize filename and reject unknown extensions before writing staging.
	orig := filepath.Base(strings.TrimSpace(header.Filename))
	if orig == "" || orig == "." {
		writeAPIError(w, http.StatusBadRequest, "invalid_filename", "El nombre del archivo no es válido.")
		return
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(orig), "."))
	if !supportedUploadExtension(ext) {
		writeAPIError(w, http.StatusUnsupportedMediaType, "unsupported_input", "El formato del archivo no es compatible.")
		return
	}
	mediaID := "media_" + newID()
	fileName := "mediaflow-" + strings.TrimPrefix(mediaID, "media_") + "." + ext
	outPath := filepath.Join(root, fileName)
	keepFile := false
	defer func() {
		if !keepFile {
			os.Remove(outPath)
		}
	}()

	out, err := os.Create(outPath)
	if err != nil {
		log.Printf("upload create error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "upload_storage_failed", "No se pudo almacenar el archivo.")
		return
	}
	written, err := io.Copy(out, file)
	if err != nil {
		out.Close()
		log.Printf("upload write error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "upload_storage_failed", "No se pudo guardar el archivo completo.")
		return
	}
	if err := out.Close(); err != nil {
		log.Printf("upload close error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "upload_storage_failed", "No se pudo finalizar la subida.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	probe, err := s.probeFile(ctx, outPath, ext)
	if err != nil {
		log.Printf("upload probe error file=%q: %v", orig, err)
		writeAPIError(w, http.StatusUnsupportedMediaType, "unsupported_input", "El archivo no contiene audio o vídeo compatible.")
		return
	}
	if s.processingMode.UsesClient() {
		compatibility := evaluateMediaCompatibility(probe.VideoCodec, probe.AudioCodec, probe.Container)
		if !compatibility.ClientProcessable {
			writeAPIError(w, http.StatusUnsupportedMediaType, compatibility.IncompatibilityCode, compatibility.IncompatibilityCause)
			return
		}
	}
	if probe.SizeBytes <= 0 {
		probe.SizeBytes = written
	}
	media := localMedia{
		MediaID:          mediaID,
		OriginalName:     orig,
		StoredFile:       fileName,
		SizeBytes:        probe.SizeBytes,
		DurationSeconds:  probe.DurationSeconds,
		MediaType:        probe.MediaType,
		Container:        probe.Container,
		MIMEType:         probe.MIMEType,
		Width:            probe.Width,
		Height:           probe.Height,
		VideoCodec:       probe.VideoCodec,
		AudioCodec:       probe.AudioCodec,
		AvailableOutputs: probe.AvailableOutputs,
	}
	if err := s.media.save(media); err != nil {
		log.Printf("upload manifest error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "media_registration_failed", "No se pudo registrar el archivo.")
		return
	}
	keepFile = true

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(newUploadResponse(media)); err != nil {
		log.Printf("upload response error: %v", err)
	}
}

func stagingRoot() string {
	return filepath.Join(os.TempDir(), "mediaflow-staging")
}

func (s *Server) stagingRootPath() string {
	if s != nil && strings.TrimSpace(s.stagingDir) != "" {
		return s.stagingDir
	}
	return stagingRoot()
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

type logWriter struct{ prefix string }

func (lw logWriter) Write(p []byte) (int, error) {
	log.Printf("%s: %s", lw.prefix, strings.TrimSpace(string(p)))
	return len(p), nil
}

func contentTypeFor(container string) string {
	switch strings.ToLower(container) {
	case "mp4":
		return "video/mp4"
	case "m4v":
		return "video/x-m4v"
	case "mkv":
		return "video/x-matroska"
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	case "mp3":
		return "audio/mpeg"
	case "m4a":
		return "audio/mp4"
	case "aac":
		return "audio/aac"
	case "wav":
		return "audio/wav"
	case "flac":
		return "audio/flac"
	case "ogg", "oga":
		return "audio/ogg"
	case "opus":
		return "audio/ogg"
	default:
		return "application/octet-stream"
	}
}

func isHTMX(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message}); err != nil {
		log.Printf("api error response: %v", err)
	}
}

// --- Trim cut API ---
// handleTrimCut takes a staged media file and start/end seconds and returns the cut as attachment.
// Form fields:
// - media: required, staged file name (as from /trim?media=...)
// - start: required, seconds (float)
// - end: required, seconds (float)
// - container: optional (default mp4)
func (s *Server) handleTrimCut(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Este endpoint solo admite solicitudes POST.")
		return
	}
	if s.processingMode.UsesClient() {
		writeAPIError(
			w,
			http.StatusConflict,
			"client_processing_required",
			"Este despliegue procesa en el navegador y el servidor no ejecutará FFmpeg como alternativa silenciosa.",
		)
		return
	}
	if err := r.ParseForm(); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", "La solicitud de exportación no se puede interpretar.")
		return
	}
	request, err := parseTrimExportRequest(r.Form)
	if err != nil {
		code, message := exportErrorDetails(err)
		writeAPIError(w, http.StatusBadRequest, code, message)
		return
	}
	mediaRef := request.MediaRef
	if filepath.Base(mediaRef) != mediaRef {
		writeAPIError(w, http.StatusBadRequest, "invalid_media", "La referencia del medio no es válida.")
		return
	}

	requestedOutput := request.Output
	container := requestedOutput
	inPath := ""
	inputIsAudio := false
	if validLocalMediaID(mediaRef) {
		media, err := s.media.load(mediaRef)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "media_not_found", "El medio ya no está disponible.")
			return
		}
		if requestedOutput == "" {
			requestedOutput = "original"
		}
		if !media.supportsOutput(requestedOutput) {
			writeAPIError(w, http.StatusBadRequest, "unsupported_output", "El formato de salida no está disponible para este medio.")
			return
		}
		container = requestedOutput
		if container == "original" {
			container = media.Container
		} else if container == "mp4-compatible" {
			container = "mp4"
			if normalizeVideoCodec(media.VideoCodec) != "h264" ||
				(normalizeAudioCodec(media.AudioCodec) != "aac" && normalizeAudioCodec(media.AudioCodec) != codecNone) {
				request.Precision = ExportPrecisionPrecise
			}
		}
		inPath = s.media.storedPath(media)
		inputIsAudio = media.MediaType == "audio"
	} else {
		// Temporary compatibility path for staged remote media and old links.
		if requestedOutput == "" {
			container = "mp4"
		}
		inPath = filepath.Join(s.stagingRootPath(), mediaRef)
		inputIsAudio = isAudioExt(strings.TrimPrefix(filepath.Ext(mediaRef), "."))
	}
	if request.Precision == ExportPrecisionPrecise && !inputIsAudio {
		container = "mp4"
	}
	if _, err := os.Stat(inPath); err != nil {
		writeAPIError(w, http.StatusNotFound, "media_not_found", "El medio ya no está disponible.")
		return
	}
	var subtitleDocuments []subtitles.Document
	var subtitleMetadata uploadedMediaProbe
	activeSubtitles := request.Subtitles.Delivery == "burn" || request.Subtitles.Delivery == "sidecar"
	if activeSubtitles {
		if s.subtitles == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "subtitles_unavailable", "El servicio de subtítulos no está disponible.")
			return
		}
		subtitleInput, err := s.resolveSubtitleInput(request.SubtitleSource)
		if err != nil || filepath.Clean(subtitleInput) != filepath.Clean(inPath) {
			writeAPIError(w, http.StatusBadRequest, "subtitle_source_mismatch", "Los subtítulos no pertenecen al medio que exportas.")
			return
		}
		selected := subtitles.Range{StartMS: int64(math.Round(request.Start * 1000)), EndMS: int64(math.Round(request.End * 1000))}
		if request.SubtitleRangeKey != subtitles.RangeKey(request.SubtitleSource, selected) {
			writeAPIError(w, http.StatusConflict, "subtitle_range_mismatch", "Regenera los subtítulos para el rango seleccionado.")
			return
		}
		subtitleDocuments, err = s.subtitles.validateSelection(request.Subtitles, request.SubtitleSource, selected)
		if err != nil {
			writeAPIError(w, http.StatusConflict, "invalid_subtitle_selection", "Los subtítulos han caducado o no corresponden al corte.")
			return
		}
		probe := s.probeFile
		if probe == nil {
			probe = probeUploadedMedia
		}
		subtitleMetadata, err = probe(r.Context(), inPath, strings.TrimPrefix(filepath.Ext(inPath), "."))
		if err != nil || request.End > subtitleMetadata.DurationSeconds+.05 {
			writeAPIError(w, http.StatusBadRequest, "invalid_range", "No se puede aplicar ese rango al medio preparado.")
			return
		}
		if inputIsAudio && request.Subtitles.Delivery == "burn" {
			writeAPIError(w, http.StatusBadRequest, "subtitle_video_required", "Los subtítulos solo se pueden quemar en un vídeo.")
			return
		}
		if !inputIsAudio && (request.Subtitles.Delivery == "burn" || request.Start > 0 || request.End < subtitleMetadata.DurationSeconds-.05) {
			request.Precision = ExportPrecisionPrecise
			container = "mp4"
		}
		if s.remote != nil {
			estimate := int64(float64(subtitleMetadata.SizeBytes) * (request.End - request.Start) / max(.001, subtitleMetadata.DurationSeconds))
			if err := s.remote.ensureCapacity(estimate); err != nil {
				writeAPIError(w, http.StatusInsufficientStorage, "staging_quota_exceeded", "No hay espacio suficiente para preparar la exportación.")
				return
			}
		}
	}

	temporaryRoot := ""
	if activeSubtitles {
		temporaryRoot = s.stagingRootPath()
	}
	tmpDir, err := os.MkdirTemp(temporaryRoot, "mediaflow-trim-*")
	if err != nil {
		log.Printf("tmp dir error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "export_setup_failed", "No se pudo preparar la exportación.")
		return
	}
	defer os.RemoveAll(tmpDir)
	if request.Subtitles.Delivery == "burn" {
		ass, err := subtitles.BuildASS(subtitleDocuments, request.Subtitles, subtitleMetadata.Width, subtitleMetadata.Height)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_subtitle_render_plan", "No se pudo preparar la colocación de los subtítulos.")
			return
		}
		request.SubtitleASSPath = filepath.Join(tmpDir, "render.ass")
		if err := os.WriteFile(request.SubtitleASSPath, []byte(ass), 0600); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "export_setup_failed", "No se pudo preparar la exportación.")
			return
		}
		request.SubtitleFontsDir, err = filepath.Abs(filepath.Join("web", "static", "vendor", "fonts", "notosans"))
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "export_setup_failed", "No se pudo resolver la fuente de subtítulos.")
			return
		}
	}

	ts := time.Now().Format("20060102-150405")
	outName := fmt.Sprintf("mediaflow-cut-%s.%s", ts, container)
	outPath := filepath.Join(tmpDir, outName)

	plan, err := buildNativeExportPlan(inPath, outPath, container, inputIsAudio, request)
	if err != nil {
		code, message := exportErrorDetails(err)
		writeAPIError(w, http.StatusBadRequest, code, message)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()
	log.Printf("/api/trim operation=%s ffmpeg %v", plan.Operation, plan.Args)
	if err := s.runNativeFFmpeg(ctx, plan.Args); err != nil {
		log.Printf("ffmpeg export error operation=%s: %v", plan.Operation, err)
		writeAPIError(w, http.StatusUnprocessableEntity, "processing_failed", "FFmpeg no pudo completar la exportación.")
		return
	}
	responseType := contentTypeFor(container)
	if activeSubtitles && s.remote != nil {
		info, err := os.Stat(outPath)
		if err != nil || info.Size() > s.remote.maxArtifactSize {
			writeAPIError(w, http.StatusInsufficientStorage, "staging_quota_exceeded", "El resultado supera el límite de almacenamiento.")
			return
		}
	}
	if request.Subtitles.Delivery == "sidecar" {
		bundleName := safeExportStem(outName) + ".zip"
		bundlePath := filepath.Join(tmpDir, bundleName)
		if s.remote != nil {
			info, err := os.Stat(outPath)
			if err != nil || s.remote.ensureCapacity(info.Size()) != nil {
				writeAPIError(w, http.StatusInsufficientStorage, "staging_quota_exceeded", "No hay espacio para empaquetar vídeo y subtítulos.")
				return
			}
		}
		if err := createSubtitleBundle(outPath, bundlePath, outName, subtitleDocuments, request.Subtitles.ShowSpeakerLabels, request.Subtitles.SpeakerNames); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "export_bundle_failed", "No se pudo crear el ZIP con los subtítulos.")
			return
		}
		outPath, outName, responseType = bundlePath, bundleName, "application/zip"
	}

	f, err := os.Open(outPath)
	if err != nil {
		log.Printf("open trim output error: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "output_unavailable", "La exportación terminó, pero no se pudo abrir el resultado.")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", responseType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", outName))
	w.Header().Set("X-MediaFlow-Operation", string(plan.Operation))
	http.ServeContent(w, r, outName, time.Now(), f)
}
