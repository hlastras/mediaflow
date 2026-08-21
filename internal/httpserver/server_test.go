package httpserver

import "testing"

func TestBestAudioPrefersOriginalTrackBeforeBitrate(t *testing.T) {
	items := []formatVM{
		{ID: "251-0", Kind: "audio", ABR: "141k", Language: "en-US", AutoDubbed: true, LanguagePreference: -1},
		{ID: "251-1", Kind: "audio", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "251-1" {
		t.Fatalf("bestAudio() = %q, want original track 251-1", got)
	}
}

func TestBestAudioUsesBitrateWithinSameTrackPreference(t *testing.T) {
	items := []formatVM{
		{ID: "139-1", Kind: "audio", ABR: "49k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "251-1", Kind: "audio", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "251-1" {
		t.Fatalf("bestAudio() = %q, want highest-quality original track 251-1", got)
	}
}

func TestBestAudioPrefersMP4CompatibleOriginalTrack(t *testing.T) {
	items := []formatVM{
		{ID: "251-1", Kind: "audio", Ext: "webm", ACodec: "opus", ABR: "132k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "140-1" {
		t.Fatalf("bestAudio() = %q, want MP4-compatible original track 140-1", got)
	}
}

func TestBestVideoPrefersDirectMP4AtHighestResolution(t *testing.T) {
	items := []formatVM{
		{ID: "136", Kind: "video", Ext: "mp4", Resolution: "1280x720", FPS: "30", TBR: "1439k", Protocol: "https", VCodec: "avc1.64001f"},
		{ID: "270", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "4191k", Protocol: "m3u8", VCodec: "avc1.640028"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "2551k", Protocol: "https", VCodec: "avc1.640028"},
	}

	if got := bestVideo(items, "video"); got != "137" {
		t.Fatalf("bestVideo() = %q, want direct highest-resolution MP4 137", got)
	}
}

func TestBestVideoPrefersCompatibleH264OverHigherResolutionVP9(t *testing.T) {
	items := []formatVM{
		{ID: "313", Kind: "video", Ext: "webm", Resolution: "3840x2160", FPS: "30", TBR: "12000k", Protocol: "https", VCodec: "vp9"},
		{ID: "137", Kind: "video", Ext: "mp4", Resolution: "1920x1080", FPS: "30", TBR: "2551k", Protocol: "https", VCodec: "avc1.640028"},
	}

	if got := bestVideo(items, "video"); got != "137" {
		t.Fatalf("bestVideo() = %q, want broadly compatible H.264 format 137", got)
	}
}

func TestBestAudioPrefersAACLCOverHEAAC(t *testing.T) {
	items := []formatVM{
		{ID: "139-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.5", ABR: "160k", Language: "es-US", Original: true, LanguagePreference: 10},
		{ID: "140-1", Kind: "audio", Ext: "m4a", ACodec: "mp4a.40.2", ABR: "130k", Language: "es-US", Original: true, LanguagePreference: 10},
	}

	if got := bestAudio(items); got != "140-1" {
		t.Fatalf("bestAudio() = %q, want broadly compatible AAC-LC format 140-1", got)
	}
}

func TestVideoContainerArgsNeverReencode(t *testing.T) {
	for _, arg := range videoContainerArgs("mp4") {
		if arg == "--recode-video" {
			t.Fatal("videoContainerArgs must not request a full re-encode")
		}
	}
}

func TestOriginalAudioDetectionRejectsAutomaticDub(t *testing.T) {
	original := ytDlpFormat{VCodec: "none", ACodec: "opus", Language: "es-US", LanguagePreference: 10, FormatNote: "Spanish original"}
	autoDub := ytDlpFormat{VCodec: "none", ACodec: "opus", Language: "en-US", LanguagePreference: 10, FormatNote: "American English - dubbed-auto"}

	if !isOriginalAudioFormat(original, "es-US") {
		t.Fatal("expected the source-language track to be marked original")
	}
	if isOriginalAudioFormat(autoDub, "es-US") {
		t.Fatal("automatic dub must never be marked original")
	}
}
