package match

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stashapp/stash/pkg/models"
)

// PerformerMatch identifies a name occurrence. Position and Length are byte
// offsets in the original path, excluding surrounding word boundaries.
type PerformerMatch struct {
	Performer *models.Performer
	Position  int
	Length    int
}

// PerformerOptions change which performers are found in a path. The zero value
// finds every performer whose name is in it.
type PerformerOptions struct {
	// LongestMatchOnly drops names inside longer names.
	LongestMatchOnly bool
	// UseAliases also looks for aliases. This always drops names inside longer
	// ones, as aliases are often a part of another performer's name. The cache
	// must be preloaded with PreloadPerformersWithAliases.
	UseAliases bool
}

// PerformersForPath matches candidate performers' names against a path.
// It returns occurrences, including overlapping performers, without selecting
// the longest name. Aliases and dates are not considered.
func PerformersForPath(path string, performers []*models.Performer, cache *Cache) []PerformerMatch {
	pm := newPathMatcher(path, cache)
	var ret []PerformerMatch
	for _, p := range performers {
		ret = append(ret, pm.performerMatches(path, p, p.Name, false)...)
	}
	return ret
}

// PerformerAliases returns the aliases to look for. Aliases must be loaded. One
// with only spaces, such as from an import, would match between any two words.
func PerformerAliases(p *models.Performer) []string {
	var ret []string
	for _, alias := range p.Aliases.List() {
		if strings.TrimSpace(alias) != "" {
			ret = append(ret, alias)
		}
	}
	return ret
}

// performersForPathWithAliases is like PerformersForPath, but aliases count as
// well. Aliases must be loaded.
func performersForPathWithAliases(path string, performers []*models.Performer, cache *Cache) []PerformerMatch {
	pm := newPathMatcher(path, cache)
	var ret []PerformerMatch
	for _, p := range performers {
		// With overlapping ones, "Jo Jo" is found twice in "Jo Jo Jo". Otherwise,
		// the last word would count for somebody called "Jo".
		if strings.TrimSpace(p.Name) != "" {
			ret = append(ret, pm.performerMatches(path, p, p.Name, true)...)
		}
		for _, alias := range PerformerAliases(p) {
			ret = append(ret, pm.performerMatches(path, p, alias, true)...)
		}
	}
	return ret
}

var (
	boundaryASCII   = regexp.MustCompile(`_|` + reNotLetterWord)
	boundaryUnicode = regexp.MustCompile(`_|` + reNotLetterWordUnicode)
)

// boundaryRE matches what has to be around a name.
func (m *pathMatcher) boundaryRE() *regexp.Regexp {
	if m.useUnicode {
		return boundaryUnicode
	}
	return boundaryASCII
}

func (m *pathMatcher) isAfterBoundary(i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(m.loweredPath[:i])
	return m.boundaryRE().MatchString(string(r))
}

// nextBoundary returns the first boundary after the character at i, or the end.
func (m *pathMatcher) nextBoundary(i int) int {
	_, size := utf8.DecodeRuneInString(m.loweredPath[i:])
	i += size
	if found := m.boundaryRE().FindStringIndex(m.loweredPath[i:]); found != nil {
		return i + found[0]
	}
	return len(m.loweredPath)
}

// performerMatches returns the occurrences of a name of the performer, and
// optionally the ones that start inside another.
func (m *pathMatcher) performerMatches(path string, p *models.Performer, name string, overlapping bool) []PerformerMatch {
	// Owner decision for TAG-1: both directions skip one-letter names.
	if utf8.RuneCountInString(name) <= 1 {
		return nil
	}
	var ret []PerformerMatch
	re := m.cache.nameRegexp(name, m.useUnicode)
	for offset := 0; offset < len(m.loweredPath); {
		found := re.FindStringSubmatchIndex(m.loweredPath[offset:])
		if found == nil {
			break
		}
		start, end := offset+found[2], offset+found[3]
		if overlapping && start == offset && !m.isAfterBoundary(start) {
			// it's in the middle of a word, where only this part of the path starts
			offset = m.nextBoundary(offset)
			continue
		}
		position, endPosition := start, end
		if m.useUnicode {
			position = originalPathOffset(path, start)
			endPosition = originalPathOffset(path, end)
		}
		ret = append(ret, PerformerMatch{
			Performer: p,
			Position:  position,
			Length:    endPosition - position,
		})
		// Reuse the trailing boundary so adjacent occurrences are found.
		// The previous match guarantees a boundary at this position.
		if end <= offset {
			// Names containing only spaces can match an empty string.
			_, size := utf8.DecodeRuneInString(m.loweredPath[offset:])
			offset += size
		} else {
			offset = end
			if overlapping {
				// the next one can start at the first boundary inside this one
				offset = min(end, m.nextBoundary(start))
			}
		}
	}
	return ret
}

// strings.ToLower can change UTF-8 byte lengths (for example, İ becomes i).
// Translate offsets back to the caller's original path.
func originalPathOffset(path string, loweredOffset int) int {
	lowered := 0
	for original, r := range path {
		if lowered == loweredOffset {
			return original
		}
		lowered += utf8.RuneLen(unicode.ToLower(r))
	}
	return len(path)
}

// LongestPerformerMatches drops occurrences fully contained in a strictly longer
// occurrence. Equal spans, partial overlaps and separate occurrences survive.
func LongestPerformerMatches(matches []PerformerMatch) []PerformerMatch {
	var ret []PerformerMatch
	for _, m := range matches {
		contained := false
		for _, other := range matches {
			if other.Length > m.Length && other.Position <= m.Position && other.Position+other.Length >= m.Position+m.Length {
				contained = true
				break
			}
		}
		if !contained {
			ret = append(ret, m)
		}
	}
	return ret
}

// PathToPerformersWithOptions returns the performers in the path. It's used for
// tagging files as well as performers, so that both always agree.
func PathToPerformersWithOptions(ctx context.Context, path string, reader models.PerformerAutoTagQueryer, cache *Cache, trimExt bool, opts PerformerOptions) ([]*models.Performer, error) {
	var matches []PerformerMatch
	switch {
	case opts.UseAliases:
		if cache == nil || !cache.performerAliasesLoaded {
			return nil, errors.New("performers must be preloaded with their aliases")
		}
		matches = performersForPathWithAliases(path, cache.performerCandidates(getPathWords(path, trimExt)), cache)
	case opts.LongestMatchOnly:
		performers, err := PathToPerformers(ctx, path, reader, cache, trimExt)
		if err != nil {
			return nil, err
		}
		matches = PerformersForPath(path, performers, cache)
	default:
		return PathToPerformers(ctx, path, reader, cache, trimExt)
	}

	var ret []*models.Performer
	seen := make(map[int]bool)
	for _, m := range LongestPerformerMatches(matches) {
		if !seen[m.Performer.ID] {
			seen[m.Performer.ID] = true
			ret = append(ret, m.Performer)
		}
	}
	return ret, nil
}
