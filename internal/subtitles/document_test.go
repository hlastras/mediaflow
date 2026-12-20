package subtitles

import (
	"strings"
	"testing"
)

func testDocument() Document {
	source := Source{Kind: "local", Ref: "media_fixture", AudioTrackKey: "primary"}
	rangeValue := Range{StartMS: 80000, EndMS: 95000}
	return Document{Version: 1, ID: "sub_original", Revision: 1, Source: source, Range: rangeValue, RangeKey: RangeKey(source, rangeValue), Timeline: "clip", Language: "en", Cues: []Cue{
		{Index: 1, StartMS: 120, EndMS: 2480, Text: "Hello everyone.", SpeakerID: "speaker_0"},
		{Index: 2, StartMS: 2490, EndMS: 3400, Text: "Good morning!", SpeakerID: "speaker_1"},
	}}
}

func TestTranslationPreservesTimelineAndSpeakers(t *testing.T) {
	original := testDocument()
	translated := original
	translated.Cues = append([]Cue(nil), original.Cues...)
	translated.Cues[0].Text = "Hola a todo el mundo.\nBienvenidos."
	translated.Cues[1].Text = "¡Buenos días!"
	for _, content := range []string{SRT(translated, false), "\ufeff" + strings.ReplaceAll(SRT(translated, false), "\n", "\r\n"), "```srt\n" + SRT(translated, false) + "```"} {
		cues, err := ValidateTranslation(original.Cues, content)
		if err != nil {
			t.Fatal(err)
		}
		if len(cues) != 2 || cues[0].SpeakerID != "speaker_0" || cues[0].EndMS != 2480 || cues[0].Text != translated.Cues[0].Text {
			t.Fatalf("unexpected cues: %#v", cues)
		}
	}
}

func TestTranslationRejectsChangedOrPartialResults(t *testing.T) {
	doc := testDocument()
	srt := SRT(doc, false)
	for name, content := range map[string]string{
		"intro":          "Aquí tienes el archivo:\n" + srt,
		"epilogue":       srt + "Espero que te sirva.",
		"missing":        strings.Split(srt, "\n\n")[0],
		"timestamp":      strings.Replace(srt, "00:00:00,120", "00:00:00,121", 1),
		"duplicate":      srt + srt,
		"markdown_intro": "Aquí tienes:\n```srt\n" + srt + "```",
		"empty_text":     "1\n00:00:00,120 --> 00:00:02,480\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateTranslation(doc.Cues, content); err == nil {
				t.Fatal("accepted invalid translation")
			}
		})
	}
}

func TestPreviewOffsetsClipExactlyOnce(t *testing.T) {
	doc := testDocument()
	if !strings.Contains(VTT(doc, true, false), "00:01:20.120 --> 00:01:22.480") {
		t.Fatal("preview lacks source offset")
	}
	if !strings.Contains(SRT(doc, false), "00:00:00,120 --> 00:00:02,480") {
		t.Fatal("download is not clip-relative")
	}
	doc.Cues[0].Text = "<script>&hello"
	if strings.Contains(VTT(doc, false, false), "<script>") {
		t.Fatal("VTT contains unsafe markup")
	}
}

func TestASSUsesTwoStylesAndLiteralProviderText(t *testing.T) {
	doc := testDocument()
	doc.Cues[0].Text = "Literal {\\pos(0,0)}\nsegunda línea"
	translated := doc
	translated.ID = "sub_translation"
	translated.BaseSubtitleID = doc.ID
	translated.Language = "es"
	selection := Selection{Delivery: "burn", Tracks: []Track{{SubtitleID: doc.ID, Revision: 1, Position: "bottom"}, {SubtitleID: translated.ID, Revision: 1, Position: "top"}}, ShowSpeakerLabels: true}
	ass, err := BuildASS([]Document{doc, translated}, selection, 1920, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(ass, "Dialogue:") != 4 || !strings.Contains(ass, ",Bottom,,") || !strings.Contains(ass, ",Top,,") || strings.Contains(ass, "{\\pos") || !strings.Contains(ass, "\\Nsegunda línea") || !strings.Contains(ass, "Hablante 1") {
		t.Fatalf("unexpected ASS: %s", ass)
	}
	selection.Tracks[1].Position = "bottom"
	if _, err := BuildASS([]Document{doc, translated}, selection, 1920, 1080); err == nil {
		t.Fatal("accepted colliding positions")
	}
}

func TestDocumentRejectsOutOfRangeAndKeepsRealOverlap(t *testing.T) {
	doc := testDocument()
	doc.Cues[1].StartMS = 500
	if err := ValidateDocument(doc); err != nil {
		t.Fatal("legitimate overlap rejected", err)
	}
	doc.Cues[1].EndMS = 16000
	if err := ValidateDocument(doc); err == nil {
		t.Fatal("cue outside clip accepted")
	}
}
