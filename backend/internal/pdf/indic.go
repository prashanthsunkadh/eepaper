package pdf

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	multiSpaceRe  = regexp.MustCompile(`[ \t]{2,}`)
	hyphenBreakRe = regexp.MustCompile(`([a-zA-Z])-\s*\n\s*([a-z])`)
	slugCleanRe   = regexp.MustCompile(`[^a-z0-9]+`)
	techAcronymRe = regexp.MustCompile(`\b(ai|llm|gpu|api|iot|5g|saas)\b`)
)

// Common ligature/punctuation cleanup for DTP print exports.
var legacyIndicReplacer = strings.NewReplacer(
	"\u00ad", "", // soft hyphen
	"\ufeff", "", // BOM
	"ﬁ", "fi",
	"ﬂ", "fl",
	"ﬀ", "ff",
	"ﬃ", "ffi",
	"ﬄ", "ffl",
	"“", `"`,
	"”", `"`,
	"‘", `'`,
	"’", `'`,
	"—", " - ",
	"–", "-",
)

// NormalizeArticleText cleans PDF column hyphenation, converts legacy Nudi/Baraha 8-bit text
// into standard Unicode Kannada when enabled, repairs justified Kannada syllable kerning,
// and reflows soft-wrapped lines inside paragraphs while preserving explicit "\n\n" paragraph breaks.
func NormalizeArticleText(raw string, enableLegacyIndic bool) string {
	if raw == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	if enableLegacyIndic {
		s = ConvertNudiToUnicode(s)
	}

	s = legacyIndicReplacer.Replace(s)
	s = hyphenBreakRe.ReplaceAllString(s, "$1$2")

	if enableLegacyIndic {
		s = normalizeIndicSpacing(s)
		s = collapseKannadaSyllableKerning(s)
	}

	paras := strings.Split(s, "\n\n")
	outParas := make([]string, 0, len(paras))
	for _, p := range paras {
		lines := strings.Split(p, "\n")
		var pb strings.Builder
		for _, ln := range lines {
			ln = strings.TrimSpace(multiSpaceRe.ReplaceAllString(ln, " "))
			if ln == "" {
				continue
			}
			if pb.Len() > 0 {
				firstRune := []rune(ln)[0]
				if !isIndicCombiningMark(firstRune) {
					pb.WriteByte(' ')
				}
			}
			pb.WriteString(ln)
		}
		if pb.Len() > 0 {
			outParas = append(outParas, pb.String())
		}
	}
	return strings.Join(outParas, "\n\n")
}

// collapseKannadaSyllableKerning repairs justified narrow-column PDF kerning splits where a single
// Kannada word was broken into 3+ space-separated single-akshara tokens (e.g. "ಸ್ವ ರೂ ಪ ವ ನ್ನು" -> "ಸ್ವರೂಪವನ್ನು").
func collapseKannadaSyllableKerning(s string) string {
	lines := strings.Split(s, "\n")
	for li, line := range lines {
		words := strings.Split(line, " ")
		if len(words) < 3 {
			continue
		}
		var out []string
		for i := 0; i < len(words); {
			if isSingleKannadaAkshara(words[i]) {
				j := i + 1
				for j < len(words) && isSingleKannadaAkshara(words[j]) {
					j++
				}
				if j-i >= 3 {
					out = append(out, strings.Join(words[i:j], ""))
					i = j
					continue
				}
			}
			out = append(out, words[i])
			i++
		}
		lines[li] = strings.Join(out, " ")
	}
	return strings.Join(lines, "\n")
}

func isSingleKannadaAkshara(tok string) bool {
	if tok == "" {
		return false
	}
	baseCount := 0
	for _, r := range tok {
		if r < 0x0C80 || r > 0x0CFF {
			return false
		}
		if r == '್' || isIndicCombiningMark(r) || r == 'ಂ' || r == 'ಃ' {
			continue
		}
		baseCount++
	}
	// Allow 1 base consonant/vowel, or a conjunct cluster of 2 consonants linked by virama '್' (e.g. "ಸ್ವ", "ಪ್ರ", "ನ್ನು")
	if baseCount == 1 {
		return true
	}
	return baseCount == 2 && strings.ContainsRune(tok, '್')
}

// normalizeIndicSpacing cleans orphaned vowel signs/halants sometimes split by PDF glyph kerning
// in Kannada (U+0C80..U+0CFF), Devanagari (U+0900..U+097F), Tamil (U+0B80..U+0BFF), and Telugu (U+0C00..U+0C7F).
func normalizeIndicSpacing(s string) string {
	runes := []rune(s)
	if len(runes) < 2 {
		return s
	}
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		if runes[i] == ' ' && i+1 < len(runes) && isIndicCombiningMark(runes[i+1]) {
			continue
		}
		out = append(out, runes[i])
	}
	return string(out)
}

func isIndicCombiningMark(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)
}

// Summarize builds a concise 2-sentence / 220-char lead summary for OpenGraph cards & previews.
func Summarize(body string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = 220
	}
	clean := strings.ReplaceAll(body, "\n\n", " ")
	clean = strings.TrimSpace(multiSpaceRe.ReplaceAllString(clean, " "))
	runes := []rune(clean)
	if len(runes) <= maxChars {
		return clean
	}
	cut := string(runes[:maxChars])
	if idx := strings.LastIndexAny(cut, ".।?! "); idx > maxChars/2 {
		cut = strings.TrimSpace(cut[:idx])
	}
	return cut + "..."
}

// InferCategory assigns an accurate bilingual (English + Kannada) editorial category from headline/body keywords,
// avoiding false substring matches like "ai" inside "rain"/"said"/Nudi "AiÀÄ".
func InferCategory(headline, body string) string {
	hLower := strings.ToLower(headline)
	combined := strings.ToLower(headline + " " + body)

	hasPoliticsSignal := containsAny(combined, "election", "parliament", "minister", "cabinet", "policy", "senate", "assembly", "ಚುನಾವಣೆ", "ಮತಯಾಚನೆ", "ನಾಮಪತ್ರ", "ಸಚಿವ", "ಶಾಸಕ", "ಮುಖ್ಯಮಂತ್ರಿ", "ಬಿಜೆಪಿ", "ಕಾಂಗ್ರೆಸ್", "ಜೆಡಿಎಸ್", "ರಾಜಕೀಯ", "ಮಸೂದೆ", "ಲೋಕಸಭೆ", "ವಿಧಾನಸಭೆ")
	hasAgriSignal := containsAny(combined, "ಕೃಷಿ", "ರೈತ", "ತೋಟಗಾರಿಕೆ", "ಬೆಳೆ ಹಾನಿ", "ಬೆಳೆ ವಿಮೆ", "ಬೆಳೆಗಾರ", "ಕೃಷಿ ಬೆಳೆ", "ರೋಗಬಾಧೆ", "ಕೀಟನಾಶಕ", "ಬಿತ್ತನೆ", "ಸಿಂಪರಣೆ", "ಮಳೆ ಹಾನಿ", "agriculture", "farmers", "harvest")
	headlineHasAgri := containsAny(hLower, "ಕೃಷಿ", "ರೈತ", "ಬೆಳೆ", "ತೋಟಗಾರಿಕೆ", "ಮಳೆ ಹಾನಿ", "agriculture", "farmers", "harvest")

	switch {
	case containsAny(combined, "ಸಾರ್ವಜನಿಕ ಪ್ರಕಟಣೆ", "ನ್ಯಾಯಾಧೀಶರ ನ್ಯಾಯಾಲಯ", "public notice", "court notice", "ಟೆಂಡರ್"):
		return "Public Notice"
	case containsAny(combined, "ಪೊಲೀಸ್", "ಆರೋಪಿ", "ಬಂಧಿಸಿ", "ಬಂಧನ", "ಗಾಂಜಾ", "ಅಪಘಾತ", "ಡಿಕ್ಕಿ", "ಕಾಣೆಯಾದ", "ದೂರು", "ಪತ್ತೆಗಾಗಿ", "arrested", "police", "crime", "seized"):
		return "Crime & Civic"
	case hasAgriSignal && (!hasPoliticsSignal || headlineHasAgri):
		return "Agriculture"
	case containsAny(combined, "ಪರೀಕ್ಷೆ", "ವಿದ್ಯಾರ್ಥಿ", "ಶಾಲಾ", "ಶಾಲೆ", "ಕಾಲೇಜು", "ನೇಮಕಾತಿ", "ಹುದ್ದೆ", "ಶಿಕ್ಷಕರ", "ನೀಟ್", "ಸಿಇಟಿ", "exam", "students", "university", "recruitment"):
		return "Education & Jobs"
	case containsAny(combined, "cricket", "football", "match", "tournament", "olympic", "trophy", "stadium", "sports", "ಕ್ರೀಡೆ", "ಪಂದ್ಯ", "ಟೂರ್ನಿ"):
		return "Sports"
	case containsAny(combined, "market", "stock", "bank", "gdp", "economy", "startup", "revenue", "budget", "tax", "business", "ವಾಣಿಜ್ಯ", "ಆರ್ಥಿಕ", "ಬ್ಯಾಂಕ್", "ಷೇರು"):
		return "Business"
	case techAcronymRe.MatchString(combined) || containsAny(combined, "software", "quantum", "microchip", "semiconductor", "satellite", "robotics", "cybersecurity", "ತಂತ್ರಜ್ಞಾನ", "ಡಿಜಿಟಲ್"):
		return "Technology"
	case hasPoliticsSignal:
		return "Politics"
	case containsAny(hLower, "ಒಳ್ನುಡಿ", "ವಚನ", "ಸಂಪಾದಕೀಯ", "ಅಭಿಪ್ರಾಯ") || containsAny(combined, "editorial", "opinion", "perspective", "viewpoint"):
		return "Opinion"
	case containsAny(combined, "cinema", "film", "music", "festival", "culture", "theatre", "ರಂಗಭೂಮಿ", "ನಾಟಕ", "ಕಲಾವಿದ", "ಉತ್ಸವ", "ಪಲ್ಲಕ್ಕಿ", "ಸಾಹಿತ್ಯಕೂಟ", "ಪ್ರಶಸ್ತಿ"):
		return "Culture"
	case containsAny(combined, "ನಗರಸಭೆ", "ಪುರಸಭೆ", "ರಸ್ತೆ", "ಮಳೆ ನೀರು", "ಕಸದ", "ಚರಂಡಿ", "ಕುಡಿಯುವ ನೀರಿಗೆ", "ಬೀದಿ ನಾಯಿ"):
		return "Local & Civic"
	default:
		return "Top News"
	}
}

func containsAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

// MakeSlug produces a URL-safe slug with a fallback prefix when headlines are purely non-ASCII Indic text.
func MakeSlug(text, fallback string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	slug := strings.Trim(slugCleanRe.ReplaceAllString(lower, "-"), "-")
	if len(slug) > 64 {
		slug = strings.Trim(slug[:64], "-")
	}
	if slug == "" {
		return fallback
	}
	return slug
}
