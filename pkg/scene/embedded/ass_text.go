package embedded

import (
	"regexp"
	"strings"
)

// ASS and SSA subtitles can draw shapes with commands like m 0 0 l 100 0.
// FFmpeg keeps them as text when converting to WebVTT.
var assDrawing = regexp.MustCompile(`(^|[^\p{L}\d])m(?: +-?\d+(?:\.\d+)?){2}(?: +(?:[mnlbspc]\b|-?\d+(?:\.\d+)?))*`)

var vttTag = regexp.MustCompile(`<[^>]*>`)

// splitCues returns the header and the cues. ASS subtitles can have empty lines,
// which FFmpeg keeps, but in WebVTT they end a cue. So what follows one without
// a time of its own still belongs to the cue before it.
func splitCues(vtt string) []string {
	var ret []string
	inCue := false
	for _, block := range strings.Split(vtt, "\n\n") {
		if strings.Contains(block, " --> ") {
			inCue = true
			ret = append(ret, block)
		} else if inCue {
			ret[len(ret)-1] += "\n" + block
		} else {
			ret = append(ret, block)
		}
	}
	return ret
}

// cleanASSText removes what isn't text from subtitles that FFmpeg converted
// from ASS or SSA to WebVTT, and the cues that have nothing left.
func cleanASSText(vtt string) string {
	vtt = strings.ReplaceAll(vtt, "\r\n", "\n")
	var ret []string

	for _, block := range splitCues(vtt) {
		lines := strings.Split(block, "\n")
		timing := -1
		for i, line := range lines {
			if strings.Contains(line, " --> ") {
				timing = i
				break
			}
		}
		if timing == -1 {
			ret = append(ret, block)
			continue
		}

		kept := lines[:timing+1]
		hasText := false
		for _, line := range lines[timing+1:] {
			line = assDrawing.ReplaceAllString(line, "$1")
			// a space which doesn't break the line
			line = strings.ReplaceAll(line, `\h`, " ")
			line = strings.TrimSpace(strings.Join(strings.Fields(line), " "))
			if line != "" {
				kept = append(kept, line)
				// a drawing can leave the tags around it
				hasText = hasText || strings.TrimSpace(vttTag.ReplaceAllString(line, "")) != ""
			}
		}
		if hasText {
			ret = append(ret, strings.Join(kept, "\n"))
		}
	}

	return strings.TrimRight(strings.Join(ret, "\n\n"), "\n") + "\n"
}
