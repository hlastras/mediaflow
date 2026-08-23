package httpserver

import (
	"net/url"
	"slices"
	"testing"
)

func TestBuildOutputCatalogNormalizesVideoAndAudioOptions(t *testing.T) {
	items := []formatVM{
		{ID: "313", Kind: "video", Ext: "webm", Resolution: "3840x2160", FPS: "30", Protocol: "https", VCodec: "vp9", TBR: "12000k", FileSizeBytes: 120 << 20},
		{ID: "136", Kind: "video", Ext: "mp4", Resolution: "1280x720", FPS: "30", Protocol: "https", VCodec: "avc1.64001f", TBR: "1400k", FileSizeBytes: 30 << 20},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", Protocol: "https", VCodec: "avc1.640028", TBR: "2500k", FileSizeBytes: 58 << 20},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, FileSizeBytes: 3 << 20},
		{ID: "251-1", Kind: "audio", Ext: "webm", ACodec: "opus", ABR: "132k", Language: "es-US", Original: true, FileSizeBytes: 3200 << 10},
		{ID: "140-0", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "en-US", AutoDubbed: true, FileSizeBytes: 3 << 20},
	}

	options := buildOutputCatalog(items, 192)

	if got := countOutputs(options, "video", "es-US"); got != 2 {
		t.Fatalf("Spanish video options = %d, want the two broadly compatible resolutions", got)
	}
	if got := countOutputs(options, "audio", "es-US"); got != 3 {
		t.Fatalf("Spanish audio options = %d, want MP3, M4A and OPUS", got)
	}

	video := findOutput(t, options, "video", "es-US", "mp4", "1920x1080")
	if video.VideoCodec != "h264" || video.AudioCodec != "aac" {
		t.Fatalf("video codecs = %s/%s, want h264/aac", video.VideoCodec, video.AudioCodec)
	}
	if !video.Recommended {
		t.Fatal("highest compatible resolution must be recommended")
	}
	if video.EstimatedBytes != (61<<20) || !video.Approximate {
		t.Fatalf("video estimate = %d approximate=%v, want approximate combined size %d", video.EstimatedBytes, video.Approximate, 61<<20)
	}
	selection, err := decodeOutputOption(video.OptionID)
	if err != nil {
		t.Fatalf("decode video option: %v", err)
	}
	if selection.VideoID != "137" || selection.AudioID != "140-1" || selection.Container != "mp4" {
		t.Fatalf("unexpected video selection: %#v", selection)
	}

	m4a := findOutput(t, options, "audio", "es-US", "m4a", "")
	m4aSelection, err := decodeOutputOption(m4a.OptionID)
	if err != nil {
		t.Fatalf("decode M4A option: %v", err)
	}
	if m4aSelection.FormatID != "140-1" {
		t.Fatalf("M4A source = %q, want compatible original 140-1", m4aSelection.FormatID)
	}
	opus := findOutput(t, options, "audio", "es-US", "opus", "")
	opusSelection, err := decodeOutputOption(opus.OptionID)
	if err != nil {
		t.Fatalf("decode OPUS option: %v", err)
	}
	if opusSelection.FormatID != "251-1" {
		t.Fatalf("OPUS source = %q, want original OPUS 251-1", opusSelection.FormatID)
	}
	mp3 := findOutput(t, options, "audio", "es-US", "mp3", "")
	if !mp3.Recommended || !mp3.Approximate || mp3.EstimatedBytes == 0 {
		t.Fatalf("MP3 recommendation/estimate is incomplete: %#v", mp3)
	}
	if mp3.VideoCodec != codecNone || mp3.AudioCodec != "opus" {
		t.Fatalf("MP3 source codecs = %s/%s, want none/opus", mp3.VideoCodec, mp3.AudioCodec)
	}
}

func TestResolveMediaSelectionAcceptsOpaqueOption(t *testing.T) {
	want := mediaSelection{Kind: "video", VideoID: "137", AudioID: "140-1", Container: "mp4"}
	values := url.Values{"option_id": {encodeOutputOption(want)}}

	got, err := resolveMediaSelection(values)
	if err != nil {
		t.Fatalf("resolveMediaSelection() error = %v", err)
	}
	if got != want || got.formatSelector() != "137+140-1" {
		t.Fatalf("resolved selection = %#v, want %#v", got, want)
	}
}

func TestDecodeOutputOptionRejectsInvalidSelections(t *testing.T) {
	invalid := []mediaSelection{
		{Kind: "video", VideoID: "137", Container: "mp4"},
		{Kind: "video", FormatID: "137", Container: "mp3"},
		{Kind: "audio", FormatID: "140", Container: "mp4"},
		{Kind: "audio", FormatID: "../140", Container: "m4a"},
	}
	for _, selection := range invalid {
		if _, err := decodeOutputOption(encodeOutputOption(selection)); err == nil {
			t.Fatalf("expected invalid selection to fail: %#v", selection)
		}
	}
}

func TestOutputProcessingArgsSupportAdvertisedAudioFormats(t *testing.T) {
	for _, format := range []string{"mp3", "m4a", "opus"} {
		args := outputProcessingArgs(format)
		if !slices.Contains(args, "-x") || !slices.Contains(args, format) {
			t.Fatalf("outputProcessingArgs(%q) = %v, want executable audio extraction", format, args)
		}
	}
	if args := outputProcessingArgs("mp4"); slices.Contains(args, "--recode-video") {
		t.Fatalf("MP4 output must not re-encode video: %v", args)
	}
}

func countOutputs(options []outputOptionVM, kind, track string) int {
	count := 0
	for _, option := range options {
		if option.Kind == kind && option.TrackKey == track {
			count++
		}
	}
	return count
}

func findOutput(t *testing.T, options []outputOptionVM, kind, track, format, resolution string) outputOptionVM {
	t.Helper()
	for _, option := range options {
		if option.Kind == kind && option.TrackKey == track && option.Format == format && (resolution == "" || option.Resolution == resolution) {
			return option
		}
	}
	t.Fatalf("output not found kind=%s track=%s format=%s resolution=%s", kind, track, format, resolution)
	return outputOptionVM{}
}
