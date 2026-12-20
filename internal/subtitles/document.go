// Package subtitles holds the shared, clip-relative subtitle contract.
package subtitles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Source struct {
	Kind          string `json:"kind"`
	Ref           string `json:"ref"`
	AudioTrackKey string `json:"audioTrackKey"`
}

type Range struct {
	StartMS int64 `json:"startMs"`
	EndMS   int64 `json:"endMs"`
}

type Cue struct {
	Index     int    `json:"index"`
	StartMS   int64  `json:"startMs"`
	EndMS     int64  `json:"endMs"`
	Text      string `json:"text"`
	SpeakerID string `json:"speakerId,omitempty"`
}

type Document struct {
	Version        int       `json:"version"`
	ID             string    `json:"id"`
	Revision       int       `json:"revision"`
	Source         Source    `json:"source"`
	Range          Range     `json:"range"`
	RangeKey       string    `json:"rangeKey"`
	Timeline       string    `json:"timeline"`
	Language       string    `json:"language"`
	Diarization    bool      `json:"diarization"`
	Provider       string    `json:"provider"`
	Model          string    `json:"model"`
	BaseSubtitleID string    `json:"baseSubtitleId,omitempty"`
	PromptVersion  string    `json:"promptVersion,omitempty"`
	ContentHash    string    `json:"contentHash,omitempty"`
	Cues           []Cue     `json:"cues"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

type Track struct {
	SubtitleID string `json:"subtitleId"`
	Revision   int    `json:"revision"`
	Position   string `json:"position,omitempty"`
}

type Selection struct {
	Delivery          string            `json:"delivery"`
	Tracks            []Track           `json:"tracks"`
	ShowSpeakerLabels bool              `json:"showSpeakerLabels"`
	SpeakerNames      map[string]string `json:"speakerNames,omitempty"`
}

type ValidationError struct{ Code string }

func (e *ValidationError) Error() string { return e.Code }

func validationError(code string) error { return &ValidationError{Code: code} }

func RangeKey(source Source, selected Range) string {
	data, _ := json.Marshal(struct {
		Source Source
		Range  Range
	}{source, selected})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func ValidateDocument(doc Document) error {
	if doc.Version != 1 || doc.Revision < 1 || doc.ID == "" || doc.Source.Ref == "" {
		return validationError("invalid_subtitle_document")
	}
	if doc.Timeline != "clip" || doc.Range.StartMS < 0 || doc.Range.EndMS <= doc.Range.StartMS || doc.RangeKey != RangeKey(doc.Source, doc.Range) {
		return validationError("invalid_subtitle_range")
	}
	if len(doc.Cues) == 0 {
		return validationError("no_speech_detected")
	}
	for i, cue := range doc.Cues {
		if cue.Index != i+1 || cue.StartMS < 0 || cue.EndMS <= cue.StartMS || cue.EndMS > doc.Range.EndMS-doc.Range.StartMS || strings.TrimSpace(cue.Text) == "" {
			return validationError("invalid_subtitle_cue")
		}
		if i > 0 && cue.StartMS < doc.Cues[i-1].StartMS {
			return validationError("invalid_subtitle_order")
		}
	}
	return nil
}

func ValidateSelection(selection Selection) error {
	if err := ValidateSpeakerNames(selection.SpeakerNames); err != nil {
		return err
	}
	switch selection.Delivery {
	case "", "none":
		if len(selection.Tracks) != 0 {
			return validationError("invalid_subtitle_selection")
		}
		return nil
	case "burn", "sidecar":
	default:
		return validationError("invalid_subtitle_delivery")
	}
	if len(selection.Tracks) < 1 || len(selection.Tracks) > 2 {
		return validationError("invalid_subtitle_selection")
	}
	ids, positions := map[string]bool{}, map[string]bool{}
	for _, track := range selection.Tracks {
		if track.SubtitleID == "" || track.Revision < 1 || ids[track.SubtitleID] {
			return validationError("invalid_subtitle_selection")
		}
		ids[track.SubtitleID] = true
		if selection.Delivery == "burn" {
			if (track.Position != "top" && track.Position != "bottom") || positions[track.Position] {
				return validationError("invalid_subtitle_position")
			}
			positions[track.Position] = true
		}
	}
	return nil
}

// SpeakerLabels remain metadata: they are never sent to the translation model.
// ValidateSpeakerNames preserves speaker identities: keys are never trimmed.
// Names are display metadata; neither document text nor SpeakerID is rewritten.
func ValidateSpeakerNames(names map[string]string) error {
	if len(names) > 100 {
		return validationError("invalid_speaker_names")
	}
	for key, name := range names {
		if !utf8.ValidString(key) || strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > 80 || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
			return validationError("invalid_speaker_names")
		}
		for _, value := range []string{key, name} {
			for _, char := range value {
				if unicode.IsControl(char) {
					return validationError("invalid_speaker_names")
				}
			}
		}
	}
	return nil
}

func SpeakerLabels(cues []Cue, speakerNames ...map[string]string) map[string]string {
	labels := make(map[string]string)
	for _, cue := range cues {
		if cue.SpeakerID != "" && labels[cue.SpeakerID] == "" {
			labels[cue.SpeakerID] = fmt.Sprintf("Hablante %d", len(labels)+1)
		}
	}
	// Serializers accept an optional map for backwards compatibility. HTTP and
	// export boundaries reject invalid maps; direct pure callers fall back safely.
	if len(speakerNames) > 0 && ValidateSpeakerNames(speakerNames[0]) == nil {
		for id := range labels {
			if name := strings.TrimSpace(speakerNames[0][id]); name != "" {
				labels[id] = name
			}
		}
	}
	return labels
}
