package subtitles

import (
	"strings"
	"testing"
)

func TestNormalizeTranscriptPreservesInstantaneousWordsBeforeBetweenAfterTimedWords(t *testing.T) {
	body := `{"language":"eng","words":[
 {"start":0.1,"end":0.1,"word":"I","speaker":0},
 {"start":0.2,"end":0.6,"word":"want","speaker":0},
 {"start":0.7,"end":0.7,"word":"a","speaker":0},
 {"start":0.8,"end":1.2,"word":"sandwich","speaker":0},
 {"start":1.3,"end":1.3,"word":"now.","speaker":0}
 ]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 1 {
		t.Fatalf("got %d cues, want one", len(transcript.Cues))
	}
	cue := transcript.Cues[0]
	if cue.Index != 1 || cue.StartMS != 100 || cue.EndMS != 1300 || cue.Text != "I want a sandwich now." || cue.SpeakerID != "speaker_0" {
		t.Fatalf("words were lost, reordered or relabelled: %+v", cue)
	}
}
func TestNormalizeTranscriptPreservesSubMillisecondWords(t *testing.T) {
	body := `{"words":[{"start":0.2,"end":0.6,"word":"van","speaker":0},{"start":0.7001,"end":0.7002,"word":"a","speaker":0},{"start":0.8,"end":1.2,"word":"hablar.","speaker":0}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 1 || transcript.Cues[0].Text != "van a hablar." || transcript.Cues[0].StartMS != 200 || transcript.Cues[0].EndMS != 1200 {
		t.Fatal("sub-millisecond word was not retained in its group")
	}
}
func TestNormalizeTranscriptInstantaneousWordChangingSpeakerStartsNewGroup(t *testing.T) {
	body := `{"words":[{"start":0.2,"end":0.6,"word":"bien.","speaker":0},{"start":0.7,"end":0.7,"word":"O","speaker":2},{"start":0.8,"end":1.2,"word":"sea","speaker":2},{"start":1.3,"end":1.3,"word":"sí.","speaker":2}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 2 || transcript.Cues[0].Text != "bien." || transcript.Cues[0].SpeakerID != "speaker_0" || transcript.Cues[1].Text != "O sea sí." || transcript.Cues[1].SpeakerID != "speaker_2" || transcript.Cues[1].StartMS != 700 || transcript.Cues[1].EndMS != 1300 {
		t.Fatalf("speaker transition lost text or metadata: %+v", transcript.Cues)
	}
}
func TestNormalizeTranscriptInstantaneousPunctuationWaitsForTimedAnchor(t *testing.T) {
	body := `{"words":[{"start":0.1,"end":0.1,"word":"Sí.","speaker":0},{"start":0.2,"end":0.6,"word":"Claro.","speaker":0}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 1 || transcript.Cues[0].Text != "Sí. Claro." || transcript.Cues[0].StartMS != 100 || transcript.Cues[0].EndMS != 600 {
		t.Fatal("instantaneous punctuation created an unnecessary isolated cue")
	}
}
func TestNormalizeTranscriptInstantaneousFinalSpeakerGetsMinimumValidDuration(t *testing.T) {
	body := `{"words":[{"start":0.2,"end":0.6,"word":"First.","speaker":0},{"start":1.999,"end":1.999,"word":"Sí.","speaker":1}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 2 || transcript.Cues[1].Text != "Sí." || transcript.Cues[1].SpeakerID != "speaker_1" || transcript.Cues[1].StartMS != 1999 || transcript.Cues[1].EndMS != 2000 {
		t.Fatalf("final instantaneous speaker did not get a valid cue: %+v", transcript.Cues)
	}
}
func TestNormalizeTranscriptKeepsInstantaneousSegmentText(t *testing.T) {
	body := `{"segments":[{"start":0.1,"end":0.1,"text":"I","speaker":0},{"start":0.5,"end":1,"text":"First.","speaker":0},{"start":1.1001,"end":1.1002,"text":"O","speaker":1},{"start":1.2,"end":1.8,"text":"Second.","speaker":1}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 4 {
		t.Fatal("instantaneous segment text was lost")
	}
	var texts []string
	for _, cue := range transcript.Cues {
		if cue.EndMS <= cue.StartMS || cue.EndMS > 2000 {
			t.Fatal("instantaneous segment has an invalid interval")
		}
		texts = append(texts, cue.Text)
	}
	if strings.Join(texts, " ") != "I First. O Second." || transcript.Cues[0].SpeakerID != "speaker_0" || transcript.Cues[2].SpeakerID != "speaker_1" {
		t.Fatal("segment order or labels changed")
	}
}
func TestNormalizeTranscriptAllInstantaneousTokensStillProduceValidCaptions(t *testing.T) {
	for _, tc := range []struct{ body, text string }{
		{`{"words":[{"start":0.1,"end":0.1,"word":"O","speaker":0},{"start":0.1001,"end":0.1002,"word":"sea.","speaker":0}]}`, "O sea."},
		{`{"segments":[{"start":0.1,"end":0.1,"text":"Sí.","speaker":0}]}`, "Sí."},
	} {
		transcript, err := NormalizeTranscript([]byte(tc.body), TranscribeOptions{DurationMS: 2000, Diarization: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(transcript.Cues) != 1 || transcript.Cues[0].Text != tc.text || transcript.Cues[0].StartMS != 100 || transcript.Cues[0].EndMS != 101 || transcript.Cues[0].SpeakerID != "speaker_0" {
			t.Fatal("all-instantaneous text was discarded or given an invalid interval")
		}
	}
}
func TestNormalizeTranscriptInstantaneousWordsStillRequireRealSpeakerMetadata(t *testing.T) {
	body := `{"words":[{"start":0.1,"end":0.1,"word":"I"},{"start":0.2,"end":0.6,"word":"speak.","speaker":0}]}`
	if _, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 2000, Diarization: true}); ErrorCode(err) != "diarization_unavailable" {
		t.Fatal("speaker was invented for instantaneous word")
	}
	withSegments := `{"words":[{"start":0.1,"end":0.1,"word":"I"},{"start":0.2,"end":0.6,"word":"speak.","speaker":0}],"segments":[{"start":0.1,"end":0.6,"text":"I speak.","speaker":0}]}`
	transcript, err := NormalizeTranscript([]byte(withSegments), TranscribeOptions{DurationMS: 2000, Diarization: true})
	if err != nil || len(transcript.Cues) != 1 || transcript.Cues[0].Text != "I speak." || transcript.Cues[0].SpeakerID != "speaker_0" {
		t.Fatal("real labelled segment fallback was not preserved")
	}
}
func TestNormalizeTranscriptStillRejectsInvalidTimingAndMissingSpeakers(t *testing.T) {
	for _, tc := range []struct{ name, body, code string }{
		{"inverted", `{"words":[{"start":1,"end":0.9,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"inverted despite same rounded millisecond", `{"words":[{"start":1.0002,"end":1.0001,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"negative zero duration", `{"words":[{"start":-1,"end":-1,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"missing start", `{"words":[{"end":1,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"missing end", `{"words":[{"start":1,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"zero at clip boundary", `{"words":[{"start":2,"end":2,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"zero beyond clip", `{"segments":[{"start":3,"end":3,"text":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"collapsed interval beyond clip", `{"words":[{"start":3.0001,"end":3.0002,"word":"invalid","speaker":0}]}`, "transcription_timestamps_invalid"},
		{"visible segment missing speaker", `{"segments":[{"start":0.1,"end":0.1,"text":"I","speaker":0},{"start":0.2,"end":0.6,"text":"voice"}]}`, "diarization_unavailable"},
		{"instantaneous segment missing speaker", `{"segments":[{"start":0.1,"end":0.1,"text":"I"}]}`, "diarization_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeTranscript([]byte(tc.body), TranscribeOptions{DurationMS: 2000, Diarization: true})
			if ErrorCode(err) != tc.code {
				t.Fatalf("got %s, want %s", ErrorCode(err), tc.code)
			}
		})
	}
}
func TestNormalizeTranscriptScribeInstantaneous7522WordStaysInText(t *testing.T) {
	body := `{"words":[{"start":74.5,"end":75.1,"word":"va","speaker":0},{"start":75.22,"end":75.22,"word":"a","speaker":0},{"start":75.3,"end":76,"word":"hablar,","speaker":0}]}`
	transcript, err := NormalizeTranscript([]byte(body), TranscribeOptions{DurationMS: 159335, Diarization: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript.Cues) != 1 || transcript.Cues[0].Text != "va a hablar," || transcript.Cues[0].StartMS != 74500 || transcript.Cues[0].EndMS != 76000 || transcript.Cues[0].SpeakerID != "speaker_0" {
		t.Fatal("real-shaped instantaneous word was lost")
	}
}
