package httpserver

import (
	"sort"
	"strconv"
	"strings"
)

// FormatSorter encapsulates ordering policy for formats.
// It does not filter; only sorts.
type FormatSorter struct{}

func NewFormatSorter() *FormatSorter { return &FormatSorter{} }

func (s *FormatSorter) Sort(items []formatVM) []formatVM {
	audios := make([]formatVM, 0)
	videos := make([]formatVM, 0)
	others := make([]formatVM, 0)
	for _, it := range items {
		switch it.Kind {
		case "audio":
			audios = append(audios, it)
		case "video", "av":
			videos = append(videos, it)
		default:
			others = append(others, it)
		}
	}

	sort.Slice(audios, func(i, j int) bool {
		ri := audioRate(audios[i])
		rj := audioRate(audios[j])
		if ri != rj {
			return ri < rj
		}
		return audios[i].ID < audios[j].ID
	})

	sort.Slice(videos, func(i, j int) bool {
		wi, hi := parseResolution(videos[i].Resolution)
		wj, hj := parseResolution(videos[j].Resolution)
		ai := wi * hi
		aj := wj * hj
		if ai != aj {
			return ai < aj
		}
		fi := parseFPSInt(videos[i].FPS)
		fj := parseFPSInt(videos[j].FPS)
		if fi != fj {
			return fi < fj
		}
		ri := parseRate(videos[i].TBR)
		rj := parseRate(videos[j].TBR)
		if ri != rj {
			return ri < rj
		}
		return videos[i].ID < videos[j].ID
	})

	ordered := make([]formatVM, 0, len(items))
	// unknown first, then audios, then videos
	ordered = append(ordered, others...)
	ordered = append(ordered, audios...)
	ordered = append(ordered, videos...)
	return ordered
}

// Helpers duplicated here to avoid export noise; rely on shared parsing utilities.
func audioRate(it formatVM) int {
	if r := parseRate(it.ABR); r > 0 {
		return r
	}
	return parseRate(it.TBR)
}

func parseFPSInt(s string) int {
	if strings.TrimSpace(s) == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if f < 0 {
		return 0
	}
	return int(f + 0.5)
}
