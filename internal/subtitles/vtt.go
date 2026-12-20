package subtitles

import (
	"fmt"
	"html"
	"strings"
)

func VTT(doc Document, sourceTimeline, showSpeakers bool, speakerNames ...map[string]string) string {
	var out strings.Builder
	out.WriteString("WEBVTT\n\n")
	offset := int64(0)
	if sourceTimeline {
		offset = doc.Range.StartMS
	}
	labels := SpeakerLabels(doc.Cues, speakerNames...)
	for _, cue := range doc.Cues {
		text := cue.Text
		if showSpeakers && cue.SpeakerID != "" {
			text = labels[cue.SpeakerID] + ": " + text
		}
		fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", cue.Index, timestamp(cue.StartMS+offset, "."), timestamp(cue.EndMS+offset, "."), html.EscapeString(text))
	}
	return out.String()
}
