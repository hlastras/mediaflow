package httpserver

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ExportOperation is the shared vocabulary used by the native and browser
// engines. Keep these values in sync with web/static/js/export-contract.js.
type ExportOperation string

const (
	ExportOperationFastCut      ExportOperation = "fast-cut"
	ExportOperationExactCut     ExportOperation = "exact-cut"
	ExportOperationAudioConvert ExportOperation = "audio-convert"
	ExportOperationTranscode    ExportOperation = "video-transcode"
)

type ExportPrecision string

const (
	ExportPrecisionFast    ExportPrecision = "fast"
	ExportPrecisionPrecise ExportPrecision = "precise"
)

type trimExportRequest struct {
	MediaRef  string
	Output    string
	Start     float64
	End       float64
	Precision ExportPrecision
}

type nativeExportPlan struct {
	Operation ExportOperation
	Container string
	Args      []string
}

type exportRequestError struct {
	Code    string
	Message string
}

func (e *exportRequestError) Error() string { return e.Message }

func newExportRequestError(code, message string) error {
	return &exportRequestError{Code: code, Message: message}
}

func parseTrimExportRequest(values map[string][]string) (trimExportRequest, error) {
	first := func(name string) string {
		if items := values[name]; len(items) > 0 {
			return strings.TrimSpace(items[0])
		}
		return ""
	}

	mediaRef := first("media_id")
	if mediaRef == "" {
		mediaRef = first("media")
	}
	if mediaRef == "" {
		return trimExportRequest{}, newExportRequestError("media_required", "Selecciona un medio para exportar.")
	}

	startText, endText := first("start"), first("end")
	if startText == "" || endText == "" {
		return trimExportRequest{}, newExportRequestError("range_required", "Selecciona el inicio y el final del corte.")
	}
	start, startErr := strconv.ParseFloat(startText, 64)
	end, endErr := strconv.ParseFloat(endText, 64)
	if startErr != nil || endErr != nil || math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) || start < 0 || end <= start {
		return trimExportRequest{}, newExportRequestError("invalid_range", "El rango de corte no es válido.")
	}

	precision := ExportPrecision(strings.ToLower(first("precision")))
	if precision == "" {
		precision = ExportPrecisionFast
	}
	if precision != ExportPrecisionFast && precision != ExportPrecisionPrecise {
		return trimExportRequest{}, newExportRequestError("invalid_precision", "El tipo de corte no es válido.")
	}

	output := strings.ToLower(first("output"))
	if output == "" {
		output = strings.ToLower(first("container"))
	}

	return trimExportRequest{
		MediaRef:  mediaRef,
		Output:    output,
		Start:     start,
		End:       end,
		Precision: precision,
	}, nil
}

func buildNativeExportPlan(inputPath, outputPath, container string, inputIsAudio bool, request trimExportRequest) (nativeExportPlan, error) {
	container = strings.ToLower(strings.TrimSpace(container))
	if !allowedTrimContainer(container) {
		return nativeExportPlan{}, newExportRequestError("unsupported_output", "El formato de salida no es compatible.")
	}
	if request.End <= request.Start {
		return nativeExportPlan{}, newExportRequestError("invalid_range", "El rango de corte no es válido.")
	}

	start := fmt.Sprintf("%.3f", request.Start)
	duration := fmt.Sprintf("%.3f", request.End-request.Start)
	fastInput := []string{"-hide_banner", "-y", "-ss", start, "-i", inputPath, "-t", duration}

	if inputIsAudio {
		// Audio packet boundaries are commonly tens of milliseconds apart. Always
		// decode and encode audio cuts so the requested millisecond is respected,
		// including when the user keeps the original container.
		switch container {
		case "mp3":
			return nativeExportPlan{ExportOperationAudioConvert, container, append(fastInput,
				"-vn", "-c:a", "libmp3lame", "-b:a", "192k", outputPath,
			)}, nil
		case "m4a":
			return nativeExportPlan{ExportOperationAudioConvert, container, append(fastInput,
				"-vn", "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", outputPath,
			)}, nil
		case "opus":
			return nativeExportPlan{ExportOperationAudioConvert, container, append(fastInput,
				"-vn", "-c:a", "libopus", "-b:a", "128k", outputPath,
			)}, nil
		case "webm":
			return nativeExportPlan{ExportOperationAudioConvert, container, append(fastInput,
				"-vn", "-c:a", "libopus", "-b:a", "128k", outputPath,
			)}, nil
		case "wav":
			return nativeExportPlan{ExportOperationAudioConvert, container, append(fastInput,
				"-vn", "-c:a", "pcm_s16le", outputPath,
			)}, nil
		default:
			return nativeExportPlan{}, newExportRequestError("unsupported_output", "El formato de audio no admite un corte preciso.")
		}
	}

	if request.Precision == ExportPrecisionPrecise {
		if container != "mp4" {
			return nativeExportPlan{}, newExportRequestError("precise_requires_mp4", "El corte preciso de vídeo genera una salida MP4 compatible.")
		}
		// Seek after opening the input so the native engine decodes up to the exact
		// requested timestamp. This is intentionally slower than stream copy.
		args := []string{
			"-hide_banner", "-y",
			"-i", inputPath,
			"-ss", start,
			"-t", duration,
			"-map", "0:v:0", "-map", "0:a:0?",
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-b:a", "160k",
			"-movflags", "+faststart",
			outputPath,
		}
		return nativeExportPlan{ExportOperationExactCut, container, args}, nil
	}

	args := append(fastInput,
		"-map", "0:v?", "-map", "0:a?",
		"-c", "copy", "-avoid_negative_ts", "make_zero",
	)
	if container == "mp4" {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, outputPath)
	return nativeExportPlan{ExportOperationFastCut, container, args}, nil
}

func exportErrorDetails(err error) (string, string) {
	var requestError *exportRequestError
	if errors.As(err, &requestError) {
		return requestError.Code, requestError.Message
	}
	return "invalid_export_request", "La solicitud de exportación no es válida."
}
