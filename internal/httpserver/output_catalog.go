package httpserver

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const outputOptionPrefix = "mf1_"

type outputOptionVM struct {
	OptionID       string
	Kind           string
	Format         string
	VideoCodec     string
	AudioCodec     string
	Resolution     string
	Quality        string
	EstimatedBytes int64
	EstimatedSize  string
	Approximate    bool
	Recommended    bool
	TrackKey       string
}

type mediaSelection struct {
	Kind      string `json:"k"`
	FormatID  string `json:"f,omitempty"`
	VideoID   string `json:"v,omitempty"`
	AudioID   string `json:"a,omitempty"`
	Container string `json:"c"`
}

func (s mediaSelection) formatSelector() string {
	if s.FormatID != "" {
		return s.FormatID
	}
	if s.VideoID != "" && s.AudioID != "" {
		return s.VideoID + "+" + s.AudioID
	}
	return s.VideoID
}

func encodeOutputOption(selection mediaSelection) string {
	payload, _ := json.Marshal(selection)
	return outputOptionPrefix + base64.RawURLEncoding.EncodeToString(payload)
}

func decodeOutputOption(optionID string) (mediaSelection, error) {
	if !strings.HasPrefix(optionID, outputOptionPrefix) {
		return mediaSelection{}, errors.New("opción de salida inválida")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(optionID, outputOptionPrefix))
	if err != nil {
		return mediaSelection{}, errors.New("opción de salida inválida")
	}
	var selection mediaSelection
	if err := json.Unmarshal(payload, &selection); err != nil {
		return mediaSelection{}, errors.New("opción de salida inválida")
	}
	if err := selection.validate(); err != nil {
		return mediaSelection{}, err
	}
	return selection, nil
}

func (s *mediaSelection) validate() error {
	s.Kind = strings.ToLower(strings.TrimSpace(s.Kind))
	s.Container = strings.ToLower(strings.TrimSpace(s.Container))
	if !allowedOutputContainer(s.Container) {
		return errors.New("formato de salida no compatible")
	}
	for _, id := range []string{s.FormatID, s.VideoID, s.AudioID} {
		if id != "" && !validFormatID(id) {
			return errors.New("opción de salida inválida")
		}
	}
	switch s.Kind {
	case "audio":
		if s.FormatID == "" || !isAudioOutputContainer(s.Container) || s.VideoID != "" || s.AudioID != "" {
			return errors.New("opción de audio inválida")
		}
	case "video":
		if s.Container != "mp4" {
			return errors.New("opción de vídeo inválida")
		}
		validCombined := s.VideoID != "" && s.AudioID != "" && s.FormatID == ""
		validSingle := s.FormatID != "" && s.VideoID == "" && s.AudioID == ""
		if !validCombined && !validSingle {
			return errors.New("opción de vídeo inválida")
		}
	default:
		return errors.New("tipo de salida inválido")
	}
	return nil
}

func resolveMediaSelection(form url.Values) (mediaSelection, error) {
	if optionID := strings.TrimSpace(form.Get("option_id")); optionID != "" {
		return decodeOutputOption(optionID)
	}

	selection := mediaSelection{
		FormatID:  strings.TrimSpace(form.Get("format_id")),
		VideoID:   strings.TrimSpace(form.Get("video_id")),
		AudioID:   strings.TrimSpace(form.Get("audio_id")),
		Container: strings.ToLower(strings.TrimSpace(form.Get("container"))),
	}
	if selection.Container == "" {
		selection.Container = "mp4"
	}
	if !allowedOutputContainer(selection.Container) {
		return mediaSelection{}, errors.New("formato de salida no compatible")
	}
	if selection.FormatID != "" {
		selection.Kind = "video"
		if isAudioOutputContainer(selection.Container) {
			selection.Kind = "audio"
		}
	} else if selection.VideoID != "" {
		selection.Kind = "video"
	} else {
		return mediaSelection{}, errors.New("selección requerida")
	}
	if selection.formatSelector() == "" {
		return mediaSelection{}, errors.New("selección requerida")
	}
	return selection, nil
}

func allowedOutputContainer(container string) bool {
	switch strings.ToLower(container) {
	case "mp4", "webm", "mkv", "mov", "m4v", "mp3", "m4a", "opus":
		return true
	default:
		return false
	}
}

func isAudioOutputContainer(container string) bool {
	switch strings.ToLower(container) {
	case "mp3", "m4a", "opus":
		return true
	default:
		return false
	}
}

func validFormatID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if r <= 32 || r == 127 || r == '+' || r == '/' || r == '\\' {
			return false
		}
	}
	return true
}

type audioTrackFormats struct {
	Key     string
	Formats []formatVM
}

func buildOutputCatalog(items []formatVM, durationSeconds float64) []outputOptionVM {
	dedicatedTracks := groupAudioTracks(items, false)
	audioTracks := dedicatedTracks
	if len(audioTracks) == 0 {
		audioTracks = groupAudioTracks(items, true)
	}

	videoOutputs := buildVideoOutputOptions(items, dedicatedTracks, durationSeconds)
	audioOutputs := buildAudioOutputOptions(audioTracks, durationSeconds)
	return append(videoOutputs, audioOutputs...)
}

func groupAudioTracks(items []formatVM, embedded bool) []audioTrackFormats {
	grouped := make(map[string][]formatVM)
	for _, item := range items {
		if (!embedded && item.Kind != "audio") || (embedded && item.Kind != "av") {
			continue
		}
		key := strings.TrimSpace(item.Language)
		if embedded {
			key = "embedded"
		} else if key == "" {
			key = "und"
		}
		grouped[key] = append(grouped[key], item)
	}
	tracks := make([]audioTrackFormats, 0, len(grouped))
	for key, formats := range grouped {
		tracks = append(tracks, audioTrackFormats{Key: key, Formats: formats})
	}
	sort.Slice(tracks, func(i, j int) bool {
		leftOriginal := trackHasOriginal(tracks[i])
		rightOriginal := trackHasOriginal(tracks[j])
		if leftOriginal != rightOriginal {
			return leftOriginal
		}
		return tracks[i].Key < tracks[j].Key
	})
	return tracks
}

func trackHasOriginal(track audioTrackFormats) bool {
	for _, item := range track.Formats {
		if item.Original {
			return true
		}
	}
	return false
}

func buildVideoOutputOptions(items []formatVM, tracks []audioTrackFormats, durationSeconds float64) []outputOptionVM {
	hasBroadlyCompatibleVideo := false
	for _, item := range items {
		eligibleKind := (len(tracks) > 0 && item.Kind == "video") || (len(tracks) == 0 && item.Kind == "av")
		if eligibleKind && videoMP4Compatibility(item) >= 3 {
			hasBroadlyCompatibleVideo = true
			break
		}
	}

	grouped := make(map[string][]formatVM)
	for _, item := range items {
		if len(tracks) > 0 {
			if item.Kind != "video" {
				continue
			}
		} else if item.Kind != "av" {
			continue
		}
		if hasBroadlyCompatibleVideo && videoMP4Compatibility(item) < 3 {
			continue
		}
		width, height := parseResolution(item.Resolution)
		if width <= 0 || height <= 0 {
			continue
		}
		key := strconv.Itoa(width) + "x" + strconv.Itoa(height)
		grouped[key] = append(grouped[key], item)
	}

	selected := make([]formatVM, 0, len(grouped))
	for _, formats := range grouped {
		best := formats[0]
		for _, candidate := range formats[1:] {
			if betterVideoOutput(candidate, best) {
				best = candidate
			}
		}
		selected = append(selected, best)
	}
	sort.Slice(selected, func(i, j int) bool {
		leftWidth, leftHeight := parseResolution(selected[i].Resolution)
		rightWidth, rightHeight := parseResolution(selected[j].Resolution)
		if leftWidth*leftHeight != rightWidth*rightHeight {
			return leftWidth*leftHeight > rightWidth*rightHeight
		}
		return selected[i].ID < selected[j].ID
	})

	options := make([]outputOptionVM, 0, len(selected)*max(1, len(tracks)))
	for index, video := range selected {
		if len(tracks) == 0 {
			selection := mediaSelection{Kind: "video", FormatID: video.ID, Container: "mp4"}
			bytes, approximate, known := estimateFormatBytes(video, durationSeconds)
			options = append(options, newVideoOutputOption(selection, video, normalizeAudioCodec(video.ACodec), "embedded", bytes, approximate || known, known, index == 0))
			continue
		}
		for _, track := range tracks {
			audio, ok := bestAudioForTarget(track.Formats, "m4a")
			if !ok {
				continue
			}
			videoBytes, videoApproximate, videoKnown := estimateFormatBytes(video, durationSeconds)
			audioBytes, audioApproximate, audioKnown := estimateFormatBytes(audio, durationSeconds)
			known := videoKnown && audioKnown
			bytes := int64(0)
			if known {
				bytes = videoBytes + audioBytes
			}
			selection := mediaSelection{Kind: "video", VideoID: video.ID, AudioID: audio.ID, Container: "mp4"}
			options = append(options, newVideoOutputOption(selection, video, normalizeAudioCodec(audio.ACodec), track.Key, bytes, videoApproximate || audioApproximate || known, known, index == 0))
		}
	}
	return options
}

func newVideoOutputOption(selection mediaSelection, video formatVM, audioCodec, trackKey string, bytes int64, approximate, known, recommended bool) outputOptionVM {
	_, height := parseResolution(video.Resolution)
	quality := fmt.Sprintf("%dp", height)
	if video.FPS != "" {
		quality += " · " + video.FPS + " fps"
	}
	return outputOptionVM{
		OptionID:       encodeOutputOption(selection),
		Kind:           "video",
		Format:         "mp4",
		VideoCodec:     normalizeVideoCodec(video.VCodec),
		AudioCodec:     audioCodec,
		Resolution:     video.Resolution,
		Quality:        quality,
		EstimatedBytes: bytes,
		EstimatedSize:  outputSizeLabel(bytes, approximate, known),
		Approximate:    approximate,
		Recommended:    recommended,
		TrackKey:       trackKey,
	}
}

func betterVideoOutput(candidate, current formatVM) bool {
	if candidateCompatibility, currentCompatibility := videoMP4Compatibility(candidate), videoMP4Compatibility(current); candidateCompatibility != currentCompatibility {
		return candidateCompatibility > currentCompatibility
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

func buildAudioOutputOptions(tracks []audioTrackFormats, durationSeconds float64) []outputOptionVM {
	targets := []string{"mp3", "m4a", "opus"}
	options := make([]outputOptionVM, 0, len(tracks)*len(targets))
	for _, track := range tracks {
		for _, target := range targets {
			source, ok := bestAudioForTarget(track.Formats, target)
			if !ok {
				continue
			}
			bytes, approximate, known := estimateAudioOutputBytes(source, target, durationSeconds)
			selection := mediaSelection{Kind: "audio", FormatID: source.ID, Container: target}
			options = append(options, outputOptionVM{
				OptionID:       encodeOutputOption(selection),
				Kind:           "audio",
				Format:         target,
				VideoCodec:     codecNone,
				AudioCodec:     normalizeAudioCodec(source.ACodec),
				Quality:        strings.ToUpper(target),
				EstimatedBytes: bytes,
				EstimatedSize:  outputSizeLabel(bytes, approximate, known),
				Approximate:    approximate,
				Recommended:    target == "mp3",
				TrackKey:       track.Key,
			})
		}
	}
	return options
}

func bestAudioForTarget(items []formatVM, target string) (formatVM, bool) {
	if len(items) == 0 {
		return formatVM{}, false
	}
	best := items[0]
	for _, candidate := range items[1:] {
		if betterAudioForTarget(candidate, best, target) {
			best = candidate
		}
	}
	return best, true
}

func betterAudioForTarget(candidate, current formatVM, target string) bool {
	if candidate.Original != current.Original {
		return candidate.Original
	}
	if candidate.AutoDubbed != current.AutoDubbed {
		return !candidate.AutoDubbed
	}
	if !sameAudioLanguage(candidate, current) && candidate.LanguagePreference != current.LanguagePreference {
		return candidate.LanguagePreference > current.LanguagePreference
	}
	if candidateMatch, currentMatch := audioMatchesTarget(candidate, target), audioMatchesTarget(current, target); candidateMatch != currentMatch {
		return candidateMatch
	}
	if target == "m4a" {
		if candidateCompatibility, currentCompatibility := audioMP4Compatibility(candidate), audioMP4Compatibility(current); candidateCompatibility != currentCompatibility {
			return candidateCompatibility > currentCompatibility
		}
	}
	if candidateRate, currentRate := audioRate(candidate), audioRate(current); candidateRate != currentRate {
		return candidateRate > currentRate
	}
	if candidate.LanguagePreference != current.LanguagePreference {
		return candidate.LanguagePreference > current.LanguagePreference
	}
	return candidate.ID < current.ID
}

func audioMatchesTarget(item formatVM, target string) bool {
	ext := strings.ToLower(item.Ext)
	codec := strings.ToLower(item.ACodec)
	switch target {
	case "m4a":
		return ext == "m4a" || ext == "aac" || strings.Contains(codec, "mp4a") || strings.Contains(codec, "aac")
	case "opus":
		return ext == "opus" || strings.Contains(codec, "opus")
	case "mp3":
		return ext == "mp3" || strings.Contains(codec, "mp3")
	default:
		return false
	}
}

func estimateFormatBytes(item formatVM, durationSeconds float64) (int64, bool, bool) {
	if item.FileSizeBytes > 0 {
		return item.FileSizeBytes, item.FileSizeApprox, true
	}
	rate := parseRate(item.TBR)
	if item.Kind == "audio" && audioRate(item) > 0 {
		rate = audioRate(item)
	}
	if rate <= 0 || durationSeconds <= 0 {
		return 0, false, false
	}
	return bytesForRate(rate, durationSeconds), true, true
}

func estimateAudioOutputBytes(source formatVM, target string, durationSeconds float64) (int64, bool, bool) {
	if source.Kind == "audio" && audioMatchesTarget(source, target) {
		return estimateFormatBytes(source, durationSeconds)
	}
	if durationSeconds <= 0 {
		return 0, false, false
	}
	rate := audioRate(source)
	if target == "mp3" {
		rate = 192
	} else if rate <= 0 {
		rate = 128
	}
	return bytesForRate(rate, durationSeconds), true, true
}

func bytesForRate(kilobitsPerSecond int, durationSeconds float64) int64 {
	return int64(float64(kilobitsPerSecond) * 1000 * durationSeconds / 8)
}

func outputSizeLabel(bytes int64, approximate, known bool) string {
	if !known || bytes <= 0 {
		return "No disponible"
	}
	label := humanBytes(bytes)
	if approximate {
		return "≈ " + label
	}
	return label
}
