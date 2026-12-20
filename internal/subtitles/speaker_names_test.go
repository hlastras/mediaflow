package subtitles

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSpeakerNamesAreDisplayOnlyWithNumberedFallback(t *testing.T) {
	doc := testDocument()
	original := append([]Cue(nil), doc.Cues...)
	names := map[string]string{"speaker_0": "  María López  ", "speaker_1": "   ", "unknown": "Other"}
	labels := SpeakerLabels(doc.Cues, names)
	if labels["speaker_0"] != "María López" || labels["speaker_1"] != "Hablante 2" {
		t.Fatalf("unexpected labels: %v", labels)
	}
	if names["speaker_0"] != "  María López  " {
		t.Fatal("display normalization mutated supplied mapping")
	}
	srt := SRT(doc, true, names)
	if !strings.Contains(srt, "María López: Hello everyone.") || !strings.Contains(srt, "Hablante 2: Good morning!") || strings.Contains(srt, "speaker_0:") {
		t.Fatal("custom names/default labels missing")
	}
	if !reflect.DeepEqual(doc.Cues, original) {
		t.Fatal("speaker names changed original cues")
	}
	if SRT(doc, false, names) != SRT(doc, false) {
		t.Fatal("labels off included custom names")
	}
	if SpeakerLabels(doc.Cues, map[string]string{" speaker_0 ": "Wrong identity"})["speaker_0"] != "Hablante 1" {
		t.Fatal("speaker identity was trimmed")
	}
}
func TestSpeakerNamesVTTUsesSourceTimelineAndEscapesMarkup(t *testing.T) {
	doc := testDocument()
	names := map[string]string{"speaker_0": "Ana <b>&"}
	vtt := VTT(doc, true, true, names)
	if !strings.Contains(vtt, "00:01:20.120 --> 00:01:22.480") || !strings.Contains(vtt, "Ana &lt;b&gt;&amp;: Hello everyone.") || strings.Contains(vtt, "Ana <b>") {
		t.Fatal("named VTT changed timeline or introduced markup")
	}
	if VTT(doc, true, false, names) != VTT(doc, true, false) {
		t.Fatal("VTT labels off included names")
	}
}
func TestSpeakerNamesASSOriginalAndTranslationAreLiteral(t *testing.T) {
	doc := testDocument()
	translated := doc
	translated.ID = "sub_translation"
	translated.BaseSubtitleID = doc.ID
	translated.Language = "es"
	translated.Cues = append([]Cue(nil), doc.Cues...)
	translated.Cues[0].Text = "Hola."
	translated.Cues[1].Text = "Buenos días."
	name := `Ana {\pos(0,0)}`
	selection := Selection{Delivery: "burn", Tracks: []Track{{SubtitleID: doc.ID, Revision: 1, Position: "bottom"}, {SubtitleID: translated.ID, Revision: 1, Position: "top"}}, ShowSpeakerLabels: true, SpeakerNames: map[string]string{"speaker_0": name, "speaker_1": "Luis"}}
	ass, err := BuildASS([]Document{doc, translated}, selection, 1920, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(ass, "Ana ｛＼pos(0,0)｝:") != 2 || strings.Count(ass, "Luis:") != 2 || strings.Contains(ass, name) {
		t.Fatal("ASS did not apply literal names consistently to both languages")
	}
	selection.ShowSpeakerLabels = false
	ass, err = BuildASS([]Document{doc, translated}, selection, 1920, 1080)
	if err != nil || strings.Contains(ass, "Ana") || strings.Contains(ass, "Luis") || strings.Contains(ass, "Hablante") {
		t.Fatal("ASS labels off included names")
	}
}
func TestSpeakerNameValidationUsesRuneLimitsAndRejectsControls(t *testing.T) {
	valid := map[string]string{}
	for i := 0; i < 100; i++ {
		valid[fmt.Sprintf("speaker_%d", i)] = strings.Repeat("é", 80)
	}
	if err := ValidateSpeakerNames(valid); err != nil {
		t.Fatal("valid 100-name Unicode mapping rejected", err)
	}
	if err := ValidateSpeakerNames(map[string]string{strings.Repeat("界", 80): strings.Repeat("🙂", 80)}); err != nil {
		t.Fatal("limits counted UTF-8 bytes instead of runes", err)
	}
	invalidCount := map[string]string{}
	for i := 0; i < 101; i++ {
		invalidCount[fmt.Sprint(i)] = "Name"
	}
	for _, names := range []map[string]string{invalidCount, {"": "Name"}, {"   ": "Name"}, {"speaker\n0": "Name"}, {strings.Repeat("s", 81): "Name"}, {"speaker_0": strings.Repeat("é", 81)}, {"speaker_0": "Name\nInjected"}, {"speaker_0": "\tName"}, {"speaker_0": "Name\x00"}, {"speaker_0": "Name\u0085"}, {"speaker_0": "\xff"}, {"\xff": "Name"}} {
		if err := ValidateSpeakerNames(names); ErrorCode(err) != "invalid_speaker_names" {
			t.Fatal("invalid name mapping accepted")
		}
		if err := ValidateSelection(Selection{Delivery: "none", SpeakerNames: names}); err == nil {
			t.Fatal("invalid names bypassed selection validation")
		}
	}
	for _, names := range []map[string]string{nil, {}, {"speaker_0": ""}, {"speaker_0": "  "}} {
		if err := ValidateSpeakerNames(names); err != nil {
			t.Fatal("empty override did not permit fallback")
		}
	}
}
func TestSpeakerNamesInvalidDirectMapCannotInjectIntoSerializers(t *testing.T) {
	doc := testDocument()
	invalid := map[string]string{"speaker_0": "Bad\nCaption"}
	if SRT(doc, true, invalid) != SRT(doc, true) || VTT(doc, false, true, invalid) != VTT(doc, false, true) {
		t.Fatal("invalid direct mapping was rendered")
	}
	selection := Selection{Delivery: "burn", Tracks: []Track{{SubtitleID: doc.ID, Revision: 1, Position: "bottom"}}, ShowSpeakerLabels: true, SpeakerNames: invalid}
	if _, err := BuildASS([]Document{doc}, selection, 640, 360); ErrorCode(err) != "invalid_speaker_names" {
		t.Fatal("ASS accepted an invalid name")
	}
}
