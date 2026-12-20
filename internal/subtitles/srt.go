package subtitles

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var srtTimeLine = regexp.MustCompile(`^(\d{2,}):([0-5]\d):([0-5]\d),(\d{3}) --> (\d{2,}):([0-5]\d):([0-5]\d),(\d{3})$`)

func timestamp(ms int64, decimal string) string {
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, ms/60000%60, ms/1000%60, decimal, ms%1000)
}

func SRT(doc Document, showSpeakers bool, speakerNames ...map[string]string) string {
	var out strings.Builder
	labels := SpeakerLabels(doc.Cues, speakerNames...)
	for _, cue := range doc.Cues {
		text := cue.Text
		if showSpeakers && cue.SpeakerID != "" {
			text = labels[cue.SpeakerID] + ": " + text
		}
		fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", cue.Index, timestamp(cue.StartMS, ","), timestamp(cue.EndMS, ","), text)
	}
	return out.String()
}

func ParseSRT(text string) ([]Cue, error) {
	if !utf8.ValidString(text) || strings.ContainsRune(text, '\x00') {
		return nil, validationError("translation_invalid_srt")
	}
	text = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff"))
	if text == "" || strings.ContainsRune(text, '\r') {
		return nil, validationError("translation_invalid_srt")
	}
	blocks := strings.Split(text, "\n\n")
	cues := make([]Cue, 0, len(blocks))
	for _, block := range blocks {
		if strings.TrimSpace(block) == "" {
			continue
		}
		lines := strings.Split(strings.Trim(block, "\n"), "\n")
		if len(lines) < 3 {
			return nil, validationError("translation_invalid_srt")
		}
		index, err := strconv.Atoi(lines[0])
		if err != nil || index != len(cues)+1 || strconv.Itoa(index) != lines[0] {
			return nil, validationError("translation_invalid_srt")
		}
		matches := srtTimeLine.FindStringSubmatch(lines[1])
		if matches == nil {
			return nil, validationError("translation_invalid_srt")
		}
		parseTime := func(fields []string) (int64, error) {
			var value int64
			for i, multiplier := range []int64{3600000, 60000, 1000, 1} {
				part, err := strconv.ParseInt(fields[i], 10, 64)
				if err != nil || part > (1<<53)/multiplier {
					return 0, validationError("translation_invalid_srt")
				}
				value += part * multiplier
			}
			return value, nil
		}
		start, startErr := parseTime(matches[1:5])
		end, endErr := parseTime(matches[5:9])
		body := strings.Join(lines[2:], "\n")
		if startErr != nil || endErr != nil || end <= start || strings.TrimSpace(body) == "" {
			return nil, validationError("translation_invalid_srt")
		}
		cues = append(cues, Cue{Index: index, StartMS: start, EndMS: end, Text: body})
	}
	if len(cues) == 0 {
		return nil, validationError("translation_invalid_srt")
	}
	return cues, nil
}

// ValidateTranslation accepts only a whole SRT (or one whole-file Markdown
// fence), never extracts a plausible subtitle from a prose response.
func ValidateTranslation(original []Cue, candidate string) ([]Cue, error) {
	candidate = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(candidate, "\r\n", "\n"), "\ufeff"))
	if strings.HasPrefix(candidate, "```") {
		lines := strings.Split(candidate, "\n")
		if len(lines) < 3 || (lines[0] != "```" && lines[0] != "```srt") || lines[len(lines)-1] != "```" {
			return nil, validationError("translation_invalid_srt")
		}
		candidate = strings.Join(lines[1:len(lines)-1], "\n")
	}
	cues, err := ParseSRT(candidate)
	if err != nil {
		return nil, err
	}
	if len(cues) != len(original) {
		return nil, validationError("translation_cue_mismatch")
	}
	for i := range cues {
		if cues[i].Index != original[i].Index {
			return nil, validationError("translation_cue_mismatch")
		}
		if cues[i].StartMS != original[i].StartMS || cues[i].EndMS != original[i].EndMS {
			return nil, validationError("translation_timestamp_mismatch")
		}
		cues[i].SpeakerID = original[i].SpeakerID
	}
	return cues, nil
}
