package httpserver

import "strings"

const (
	codecNone    = "none"
	codecUnknown = "unknown"
)

type mediaCompatibility struct {
	VideoCodec           string
	AudioCodec           string
	Container            string
	ClientProcessable    bool
	IncompatibilityCode  string
	IncompatibilityCause string
}

func normalizeVideoCodec(value string) string {
	codec := strings.ToLower(strings.TrimSpace(value))
	switch {
	case codec == "", codec == "none":
		return codecNone
	case strings.HasPrefix(codec, "av01"), codec == "av1", strings.HasPrefix(codec, "av1."):
		return "av1"
	case strings.HasPrefix(codec, "avc1"), strings.HasPrefix(codec, "avc3"), codec == "h264", codec == "avc":
		return "h264"
	case strings.HasPrefix(codec, "hev1"), strings.HasPrefix(codec, "hvc1"), codec == "h265", codec == "hevc":
		return "h265"
	case strings.HasPrefix(codec, "vp09"), codec == "vp9":
		return "vp9"
	case strings.HasPrefix(codec, "vp08"), codec == "vp8":
		return "vp8"
	default:
		return codecUnknown
	}
}

func normalizeAudioCodec(value string) string {
	codec := strings.ToLower(strings.TrimSpace(value))
	switch {
	case codec == "", codec == "none":
		return codecNone
	case strings.HasPrefix(codec, "mp4a"), strings.Contains(codec, "aac"):
		return "aac"
	case strings.Contains(codec, "opus"):
		return "opus"
	case strings.Contains(codec, "vorbis"):
		return "vorbis"
	case strings.Contains(codec, "mp3"):
		return "mp3"
	case strings.Contains(codec, "flac"):
		return "flac"
	case strings.HasPrefix(codec, "pcm_"):
		return "pcm"
	default:
		return codecUnknown
	}
}

func evaluateMediaCompatibility(videoCodec, audioCodec, container string) mediaCompatibility {
	compatibility := mediaCompatibility{
		VideoCodec:        normalizeVideoCodec(videoCodec),
		AudioCodec:        normalizeAudioCodec(audioCodec),
		Container:         strings.ToLower(strings.TrimSpace(container)),
		ClientProcessable: true,
	}
	if compatibility.VideoCodec == "av1" {
		compatibility.ClientProcessable = false
		compatibility.IncompatibilityCode = "unsupported_input_codec"
		compatibility.IncompatibilityCause = "El motor del navegador no puede decodificar vídeo AV1. Elige una variante H.264 o procesa en modo servidor."
	}
	return compatibility
}

func filterClientProcessableFormats(items []formatVM) ([]formatVM, int) {
	filtered := make([]formatVM, 0, len(items))
	rejected := 0
	for _, item := range items {
		compatibility := evaluateMediaCompatibility(item.VCodec, item.ACodec, item.Ext)
		item.VideoCodec = compatibility.VideoCodec
		item.AudioCodec = compatibility.AudioCodec
		item.ClientProcessable = compatibility.ClientProcessable
		item.IncompatibilityCode = compatibility.IncompatibilityCode
		if !compatibility.ClientProcessable {
			rejected++
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered, rejected
}

func annotateFormatCompatibility(items []formatVM) ([]formatVM, int) {
	annotated := make([]formatVM, 0, len(items))
	incompatible := 0
	for _, item := range items {
		compatibility := evaluateMediaCompatibility(item.VCodec, item.ACodec, item.Ext)
		item.VideoCodec = compatibility.VideoCodec
		item.AudioCodec = compatibility.AudioCodec
		item.ClientProcessable = compatibility.ClientProcessable
		item.IncompatibilityCode = compatibility.IncompatibilityCode
		if !compatibility.ClientProcessable {
			incompatible++
		}
		annotated = append(annotated, item)
	}
	return annotated, incompatible
}
