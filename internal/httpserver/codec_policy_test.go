package httpserver

import "testing"

func TestNormalizeVideoCodecFamilies(t *testing.T) {
	tests := map[string]string{
		"av01.0.08M.08": "av1",
		"avc1.640028":   "h264",
		"hvc1.1.6.L120": "h265",
		"vp09.00.41.08": "vp9",
		"vp8":           "vp8",
		"mystery":       "unknown",
	}
	for input, want := range tests {
		if got := normalizeVideoCodec(input); got != want {
			t.Errorf("normalizeVideoCodec(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestClientCompatibilityRejectsOnlyKnownBlockedAV1(t *testing.T) {
	av1 := evaluateMediaCompatibility("av01.0.08M.08", "mp4a.40.2", "mp4")
	if av1.ClientProcessable || av1.IncompatibilityCode != "unsupported_input_codec" {
		t.Fatalf("unexpected AV1 compatibility: %#v", av1)
	}
	h264 := evaluateMediaCompatibility("avc1.640028", "mp4a.40.2", "mp4")
	if !h264.ClientProcessable || h264.VideoCodec != "h264" || h264.AudioCodec != "aac" {
		t.Fatalf("unexpected H.264 compatibility: %#v", h264)
	}
	unknown := evaluateMediaCompatibility("future-codec", "future-audio", "mkv")
	if !unknown.ClientProcessable {
		t.Fatalf("unknown codecs must remain unverified rather than silently blocked: %#v", unknown)
	}
}

func TestClientFormatPolicyRemovesAV1BeforeSelection(t *testing.T) {
	items := []formatVM{
		{ID: "401", Kind: "video", Ext: "mp4", VCodec: "av01.0.08M.08"},
		{ID: "137", Kind: "video", Ext: "mp4", VCodec: "avc1.640028", ACodec: "none"},
		{ID: "140", Kind: "audio", Ext: "m4a", VCodec: "none", ACodec: "mp4a.40.2"},
	}
	filtered, rejected := filterClientProcessableFormats(items)
	if rejected != 1 || len(filtered) != 2 {
		t.Fatalf("filtered = %#v, rejected = %d", filtered, rejected)
	}
	for _, item := range filtered {
		if item.ID == "401" {
			t.Fatal("AV1 format survived client filtering")
		}
	}
}
