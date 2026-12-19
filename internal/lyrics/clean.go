package lyrics

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	parenNoiseRE = regexp.MustCompile(`(?i)\s*[\(\[]\s*(?:(?:feat(?:\.|\b)|ft(?:\.|\b)|featuring\b)[^)\]]*|[^)\]]*\bremaster(?:ed)?\b[^)\]]*|deluxe[^)\]]*|bonus\s+track[^)\]]*|radio\s+edit|single\s+version|album\s+version|live[^)\]]*|acoustic[^)\]]*|explicit|clean|mono|stereo|original[^)\]]*|expanded[^)\]]*)\s*[\)\]]`)
	dashNoiseRE  = regexp.MustCompile(`(?i)\s+-\s+(?:(?:\d{4}\s+)?remaster(?:ed)?(?:\s+\d{4})?(?:\s+version)?|radio\s+edit|single\s+version|album\s+version|live(?:\s+.*)?|acoustic(?:\s+.*)?|bonus\s+track(?:\s+.*)?|explicit|clean|(?:feat\.?|ft\.?|featuring)\s+.*)$`)
	artistFeatRE = regexp.MustCompile(`(?i)(?:\s*[\(\[]\s*(?:feat\.?|ft\.?|featuring)\s+[^\)\]]*[\)\]]|\s+(?:feat\.?|ft\.?|featuring)\s+.*)$`)
	spaceRE      = regexp.MustCompile(`\s+`)
	artistSplit  = regexp.MustCompile(`(?i)\s*(?:,|;|&|\band\b|\bx\b)\s*`)
)

func normalizeUnicode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// CleanTitle strips common streaming metadata suffixes (remasters, feat., live, radio edit)
// while preserving the original trimmed title if stripping would empty it.
func CleanTitle(title string) string {
	orig := strings.TrimSpace(title)
	if orig == "" {
		return ""
	}
	cleaned := orig
	for {
		next := parenNoiseRE.ReplaceAllString(cleaned, "")
		next = dashNoiseRE.ReplaceAllString(next, "")
		next = strings.TrimSpace(spaceRE.ReplaceAllString(next, " "))
		if next == cleaned {
			break
		}
		cleaned = next
	}
	if cleaned == "" {
		return orig
	}
	return cleaned
}

// CleanArtist removes trailing featured-artist clauses from an artist field.
func CleanArtist(artist string) string {
	orig := strings.TrimSpace(artist)
	if orig == "" {
		return ""
	}
	cleaned := strings.TrimSpace(artistFeatRE.ReplaceAllString(orig, ""))
	if cleaned == "" {
		return orig
	}
	return cleaned
}

// TitlesMatch returns true if raw or cleaned Unicode-normalized titles match.
func TitlesMatch(queryTitle, candidateTitle string) bool {
	qn := normalizeUnicode(queryTitle)
	cn := normalizeUnicode(candidateTitle)
	if qn != "" && qn == cn {
		return true
	}
	qc := normalizeUnicode(CleanTitle(queryTitle))
	cc := normalizeUnicode(CleanTitle(candidateTitle))
	return qc != "" && qc == cc
}

// ArtistsMatch returns true if cleaned artists match exactly or share a matching artist token.
func ArtistsMatch(queryArtist, candidateArtist string) bool {
	qa := normalizeUnicode(CleanArtist(queryArtist))
	ca := normalizeUnicode(CleanArtist(candidateArtist))
	if qa == "" || ca == "" {
		return false
	}
	if qa == ca {
		return true
	}

	qTokens := splitArtists(CleanArtist(queryArtist))
	cTokens := splitArtists(CleanArtist(candidateArtist))
	if len(qTokens) == 0 || len(cTokens) == 0 {
		return false
	}

	primaryQ := qTokens[0]
	for _, ct := range cTokens {
		if primaryQ == ct {
			return true
		}
	}
	primaryC := cTokens[0]
	for _, qt := range qTokens {
		if primaryC == qt {
			return true
		}
	}
	return false
}

func splitArtists(artist string) []string {
	parts := artistSplit.Split(artist, -1)
	tokens := make([]string, 0, len(parts))
	for _, p := range parts {
		if norm := normalizeUnicode(p); norm != "" {
			tokens = append(tokens, norm)
		}
	}
	return tokens
}

func sanitizeFilename(s string) string {
	replacer := strings.NewReplacer("/", " ", "\\", " ", ":", " ", "\x00", "")
	return strings.TrimSpace(spaceRE.ReplaceAllString(replacer.Replace(s), " "))
}
