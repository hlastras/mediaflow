package httpserver

import (
	"strconv"
	"strings"
)

// FormatFilter encapsulates filtering logic to approximate yt-dlp -F listing.
// Keep it isolated so future filters can be extended in one place.
// Now supports options to enable only a subset of filters.
type FormatFilter struct{ opts FormatFilterOpts }

type FormatFilterOpts struct{ StoryboardOnly bool }

func NewFormatFilter() *FormatFilter                          { return &FormatFilter{} }
func NewFormatFilterWith(opts FormatFilterOpts) *FormatFilter { return &FormatFilter{opts: opts} }

func (f *FormatFilter) Apply(in []formatVM) []formatVM {
	// 1) Drop non-downloadable utility formats (storyboards)
	step1 := make([]formatVM, 0, len(in))
	for _, it := range in {
		if strings.EqualFold(it.Ext, "mhtml") || containsWord(it.Info, "storyboard") {
			continue
		}
		step1 = append(step1, it)
	}

	if f.opts.StoryboardOnly {
		// Only storyboard pruning requested
		return step1
	}

	// 2) Drop explicit dash-only variants (match info hints like "*_dash" or "webm_dash")
	step2 := make([]formatVM, 0, len(step1))
	for _, it := range step1 {
		info := strings.ToLower(it.Info)
		if strings.Contains(info, "_dash") || strings.Contains(info, "dash,") || strings.Contains(info, "dash ") {
			// Keep m3u8-based streams; they usually present as protocol m3u8/m3u8_native
			if it.Protocol != "m3u8" && it.Protocol != "m3u8_native" {
				continue
			}
		}
		step2 = append(step2, it)
	}

	// 3) Prefer HLS (m3u8/m3u8_native) over direct https for same video characteristics (width,height,fps)
	//    Also prefer non-AV1 over AV1 at the same res/fps if an alternative exists.
	groups := map[string][]formatVM{}
	for _, it := range step2 {
		if it.Kind == "audio" {
			// Keep audio as-is for now; language variants are valuable
			groups["audio:"+audioKey(it)] = append(groups["audio:"+audioKey(it)], it)
			continue
		}
		if it.Kind == "video" || it.Kind == "av" {
			key := "video:" + videoKey(it)
			groups[key] = append(groups[key], it)
			continue
		}
		// unknown, keep as is
		groups["other:"] = append(groups["other:"], it)
	}

	out := make([]formatVM, 0, len(step2))
	for key, list := range groups {
		if strings.HasPrefix(key, "video:") {
			// choose best by preferences
			chosen := chooseBestVideo(list)
			if chosen.ID != "" {
				out = append(out, chosen)
			} else {
				out = append(out, list...)
			}
			continue
		}
		// audio and other: pass through (already pruned by steps above)
		out = append(out, list...)
	}

	// Return unsorted; sorting handled by FormatSorter
	return out
}

func audioKey(it formatVM) string {
	// Group by language (if present) and codec characteristics to avoid collapsing languages
	lang := extractLang(it.Info)
	return strings.ToLower(strings.Join([]string{it.Ext, it.ACodec, it.ASR, lang}, ":"))
}

func videoKey(it formatVM) string {
	// Use parsed width x height x fps
	w, h := parseResolution(it.Resolution)
	fps := it.FPS
	return strconv.Itoa(w) + "x" + strconv.Itoa(h) + "@" + fps
}

func chooseBestVideo(list []formatVM) formatVM {
	if len(list) == 0 {
		return formatVM{}
	}
	// Prefer HLS protocols
	preferProto := func(p string) int {
		switch p {
		case "m3u8_native":
			return 3
		case "m3u8":
			return 2
		case "https":
			return 1
		default:
			return 0
		}
	}
	// Prefer non-AV1 over AV1 if same res/fps available
	isAV1 := func(v formatVM) bool {
		vc := strings.ToLower(v.VCodec)
		return strings.HasPrefix(vc, "av01") || strings.Contains(vc, "av1")
	}
	best := list[0]
	for _, it := range list[1:] {
		// If one is AV1 and the other is not, prefer non-AV1
		if isAV1(best) && !isAV1(it) {
			best = it
			continue
		}
		if !isAV1(best) && isAV1(it) {
			continue
		}
		// Prefer by protocol
		bp, ip := preferProto(best.Protocol), preferProto(it.Protocol)
		if ip > bp {
			best = it
			continue
		}
		if ip < bp {
			continue
		}
		// Higher TBR
		if parseRate(best.TBR) < parseRate(it.TBR) {
			best = it
			continue
		}
	}
	return best
}

func parseResolution(res string) (int, int) {
	res = strings.TrimSpace(res)
	if res == "" || strings.Contains(res, "audio") {
		return 0, 0
	}
	parts := strings.Split(res, "x")
	if len(parts) != 2 {
		return 0, 0
	}
	w, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
	// Strip trailing fps/annotations like " @ 30"
	hPart := parts[1]
	if i := strings.Index(hPart, " "); i >= 0 {
		hPart = hPart[:i]
	}
	h, _ := strconv.Atoi(strings.TrimSpace(hPart))
	return w, h
}

func parseRate(k string) int {
	k = strings.TrimSpace(strings.TrimSuffix(k, "k"))
	if k == "" {
		return 0
	}
	v, _ := strconv.Atoi(k)
	return v
}

func extractLang(info string) string {
	// Extract token like "[es-US]" or "[en]"
	s := strings.TrimSpace(info)
	if s == "" {
		return ""
	}
	i := strings.Index(s, "[")
	j := strings.Index(s, "]")
	if i >= 0 && j > i {
		return s[i+1 : j]
	}
	return ""
}

func containsWord(hay, needle string) bool {
	h := strings.ToLower(hay)
	n := strings.ToLower(needle)
	return strings.Contains(h, n)
}
