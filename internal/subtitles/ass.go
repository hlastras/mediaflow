package subtitles

import (
	"fmt"
	"strings"
)

func assTimestamp(ms int64) string {
	cs := (ms + 5) / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

func assText(text string) string {
	// Literal provider text must never become ASS override commands. Full-width
	// variants retain visible punctuation without libass interpreting the tags.
	return strings.NewReplacer("\\", "＼", "{", "｛", "}", "｝", "\r", "", "\n", "\\N").Replace(text)
}

func BuildASS(docs []Document, selection Selection, width, height int) (string, error) {
	if err := ValidateSelection(selection); err != nil {
		return "", err
	}
	if selection.Delivery != "burn" || len(docs) != len(selection.Tracks) || width < 1 || height < 1 || width > 8192 || height > 8192 {
		return "", validationError("invalid_subtitle_render_plan")
	}
	fontSize := max(14, height/22)
	margin := max(12, height/20)
	var out strings.Builder
	fmt.Fprintf(&out, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nScaledBorderAndShadow: yes\nWrapStyle: 0\n\n[V4+ Styles]\n", width, height)
	out.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	for _, style := range []struct {
		name      string
		alignment int
	}{{"Top", 8}, {"Bottom", 2}} {
		fmt.Fprintf(&out, "Style: %s,Noto Sans,%d,&H00FFFFFF,&H00FFFFFF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,2,1,%d,%d,%d,%d,1\n", style.name, fontSize, style.alignment, margin, margin, margin)
	}
	out.WriteString("\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for i, track := range selection.Tracks {
		var doc *Document
		for index := range docs {
			if docs[index].ID == track.SubtitleID && docs[index].Revision == track.Revision {
				doc = &docs[index]
				break
			}
		}
		if doc == nil {
			return "", validationError("subtitle_not_found")
		}
		if err := ValidateDocument(*doc); err != nil {
			return "", err
		}
		if i > 0 && (doc.Source != docs[0].Source || doc.Range != docs[0].Range) {
			return "", validationError("subtitle_range_mismatch")
		}
		style := "Bottom"
		if track.Position == "top" {
			style = "Top"
		}
		labels := SpeakerLabels(doc.Cues, selection.SpeakerNames)
		for _, cue := range doc.Cues {
			text := cue.Text
			if selection.ShowSpeakerLabels && cue.SpeakerID != "" {
				text = labels[cue.SpeakerID] + ": " + text
			}
			end := cue.EndMS
			if (end+5)/10 <= (cue.StartMS+5)/10 {
				end = cue.StartMS + 10
			}
			fmt.Fprintf(&out, "Dialogue: %d,%s,%s,%s,,0,0,0,,%s\n", i, assTimestamp(cue.StartMS), assTimestamp(end), style, assText(text))
		}
	}
	return out.String(), nil
}
