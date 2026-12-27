package embedded

import (
	"regexp"
	"strings"
)

// ASS and SSA subtitles can draw shapes with commands like m 0 0 l 100 0.
// FFmpeg keeps them as text when converting to WebVTT.
var assDrawing = regexp.MustCompile(`(^|[^\p{L}\d])m(?: +-?\d+(?:\.\d+)?){2}(?: +(?:[mnlbspc]\b|-?\d+(?:\.\d+)?))*`)

// cleanASSText removes what isn't text from subtitles that FFmpeg converted
// from ASS or SSA to WebVTT, and the cues that have nothing left.
func cleanASSText(vtt string) string {
	vtt = strings.ReplaceAll(vtt, "\r\n", "\n")
	blocks := strings.Split(vtt, "\n\n")
	ret := blocks[:0]

	for _, block := range blocks {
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
		for _, line := range lines[timing+1:] {
			line = assDrawing.ReplaceAllString(line, "$1")
			// a space which doesn't break the line
			line = strings.ReplaceAll(line, `\h`, " ")
			line = strings.TrimSpace(strings.Join(strings.Fields(line), " "))
			if line != "" {
				kept = append(kept, line)
			}
		}
		if len(kept) > timing+1 {
			ret = append(ret, strings.Join(kept, "\n"))
		}
	}

	return strings.TrimRight(strings.Join(ret, "\n\n"), "\n") + "\n"
}
