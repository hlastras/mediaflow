package httpserver

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"mediaflow/internal/subtitles"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubtitleContentSpeakerNamesSRTVTTAndLabelsOff(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	names := map[string]string{"speaker_0": "  María <b>&  "}
	raw, _ := json.Marshal(names)
	for _, tc := range []struct{ query, expected string }{{"format=srt&speakers=1", "María <b>&: Hello."}, {"format=vtt&timeline=source&speakers=1", "María &lt;b&gt;&amp;: Hello."}, {"format=srt&speakers=0", "\nHello.\n"}, {"format=vtt&speakers=0", "\nHello.\n"}} {
		response := doSubtitleJSON(t, server, http.MethodGet, "/api/subtitles/"+doc.ID+"/content?"+tc.query+"&speakerNames="+url.QueryEscape(string(raw)), nil)
		if response.Code != 200 || !strings.Contains(response.Body.String(), tc.expected) {
			t.Fatalf("named content failed: %d", response.Code)
		}
		if strings.Contains(tc.query, "speakers=0") && strings.Contains(response.Body.String(), "María") {
			t.Fatal("labels off applied name overrides")
		}
	}
	original, err := server.subtitles.loadDocument(doc.ID)
	if err != nil || original.Cues[0].SpeakerID != "speaker_0" || original.Cues[0].Text != "Hello." {
		t.Fatal("content override mutated canonical document")
	}
}
func TestSubtitleContentRejectsInvalidSpeakerNamesBeforeRendering(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	many := map[string]string{}
	for i := 0; i < 101; i++ {
		many[fmt.Sprint(i)] = "Name"
	}
	manyJSON, _ := json.Marshal(many)
	for _, raw := range []string{`[]`, `{"speaker_0":4}`, `{"speaker_0":"Line\nBreak"}`, `{"":"Name"}`, `{"speaker_0":"` + strings.Repeat("a", 81) + `"}`, string(manyJSON), strings.Repeat(" ", 65537) + `{}`} {
		response := doSubtitleJSON(t, server, http.MethodGet, "/api/subtitles/"+doc.ID+"/content?format=srt&speakers=0&speakerNames="+url.QueryEscape(raw), nil)
		if response.Code != 400 || !strings.Contains(response.Body.String(), "invalid_speaker_names") {
			t.Fatal("invalid query name mapping was accepted")
		}
	}
}
func TestSubtitleRenderPlanUsesSpeakerNamesAndRejectsInvalidMapping(t *testing.T) {
	server := newTestSubtitleServer(t, ProcessingModeClient)
	doc := createFixtureSubtitleDoc(t, server.subtitles)
	selection := subtitles.Selection{Delivery: "burn", Tracks: []subtitles.Track{{SubtitleID: doc.ID, Revision: 1, Position: "top"}}, ShowSpeakerLabels: true, SpeakerNames: map[string]string{"speaker_0": "Ada"}}
	body := map[string]any{"version": 1, "source": doc.Source, "range": doc.Range, "rangeKey": doc.RangeKey, "width": 640, "height": 360, "subtitles": selection}
	response := doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-render-plans", body)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "Ada: Hello.") {
		t.Fatal("render plan omitted speaker override")
	}
	selection.SpeakerNames["speaker_0"] = "Invalid\nName"
	body["subtitles"] = selection
	response = doSubtitleJSON(t, server, http.MethodPost, "/api/subtitle-render-plans", body)
	if response.Code != 400 {
		t.Fatal("invalid mapping reached ASS composition")
	}
}
func TestNativeSidecarSpeakerNamesOriginalTranslationAndLabelsOff(t *testing.T) {
	root := t.TempDir()
	media := filepath.Join(root, "clip.mp4")
	_ = os.WriteFile(media, []byte("media-fixture"), 0600)
	docs := []subtitles.Document{{Language: "en", Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "Hello.", SpeakerID: "speaker_0"}}}, {Language: "es", Cues: []subtitles.Cue{{Index: 1, StartMS: 0, EndMS: 1000, Text: "Hola.", SpeakerID: "speaker_0"}}}}
	names := map[string]string{"speaker_0": "  Ana  "}
	for _, show := range []bool{true, false} {
		bundle := filepath.Join(root, fmt.Sprintf("bundle-%t.zip", show))
		if err := createSubtitleBundle(media, bundle, "clip.mp4", docs, show, names); err != nil {
			t.Fatal(err)
		}
		reader, err := zip.OpenReader(bundle)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range reader.File {
			if !strings.HasSuffix(entry.Name, ".srt") {
				continue
			}
			stream, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(stream)
			_ = stream.Close()
			if err != nil {
				t.Fatal(err)
			}
			count++
			if show && !strings.Contains(string(data), "Ana: ") {
				t.Fatal("bundle language omitted speaker name")
			}
			if !show && strings.Contains(string(data), "Ana") {
				t.Fatal("bundle labels off included speaker name")
			}
		}
		_ = reader.Close()
		if count != 2 {
			t.Fatal("bundle lost subtitle language")
		}
	}
	invalidBundle := filepath.Join(root, "invalid.zip")
	if err := createSubtitleBundle(media, invalidBundle, "clip.mp4", docs, true, map[string]string{"speaker_0": "Invalid\nName"}); err == nil {
		t.Fatal("invalid mapping entered ZIP")
	}
	if _, err := os.Stat(invalidBundle); !os.IsNotExist(err) {
		t.Fatal("invalid mapping created an artifact")
	}
}
func TestNativeSelectionAcceptsLargeValidSpeakerMappingAndRetainsNames(t *testing.T) {
	names := map[string]string{}
	for i := 0; i < 100; i++ {
		names[fmt.Sprintf("speaker_%d", i)] = strings.Repeat("é", 80)
	}
	selection := subtitles.Selection{Delivery: "sidecar", Tracks: []subtitles.Track{{SubtitleID: "sub_fixture", Revision: 1}}, ShowSpeakerLabels: true, SpeakerNames: names}
	raw, _ := json.Marshal(selection)
	if len(raw) <= 8192 || len(raw) > 65536 {
		t.Fatal("large mapping fixture does not exercise new limit")
	}
	values := url.Values{"media_id": {"media_fixture"}, "start": {"0"}, "end": {"1"}, "subtitles": {string(raw)}, "source": {`{"kind":"local","ref":"media_fixture","audioTrackKey":"primary"}`}, "range_key": {"fixture-range-key"}}
	request, err := parseTrimExportRequest(values)
	if err != nil || len(request.Subtitles.SpeakerNames) != 100 || request.Subtitles.SpeakerNames["speaker_0"] != names["speaker_0"] {
		t.Fatal("native request lost valid large speaker mapping")
	}
	values.Set("subtitles", `{"delivery":"none","padding":"`+strings.Repeat("a", 65536)+`"}`)
	if _, err := parseTrimExportRequest(values); err == nil {
		t.Fatal("native subtitle selection bypassed 64 KiB limit")
	}
}
