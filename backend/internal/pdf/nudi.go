package pdf

import (
	"regexp"
	"strings"
	"unicode"
)

// Complete Nudi / Baraha / KGP 8-bit ASCII-to-Unicode Kannada syllable table.
var nudiDirectMap = map[string]string{
	"C":     "ಅ",
	"D":     "ಆ",
	"E":     "ಇ",
	"F":     "ಈ",
	"G":     "ಉ",
	"H":     "ಊ",
	"IÄ":    "ಋ",
	"J":     "ಎ",
	"K":     "ಏ",
	"L":     "ಐ",
	"M":     "ಒ",
	"N":     "ಓ",
	"O":     "ಔ",
	"A":     "ಂ",
	"B":     "ಃ",
	"Pï":    "ಕ್",
	"PÀ":    "ಕ",
	"PÁ":    "ಕಾ",
	"Q":     "ಕಿ",
	"PÉ":    "ಕೆ",
	"PË":    "ಕೌ",
	"Sï":    "ಖ್",
	"R":     "ಖ",
	"SÁ":    "ಖಾ",
	"T":     "ಖಿ",
	"SÉ":    "ಖೆ",
	"SË":    "ಖೌ",
	"Uï":    "ಗ್",
	"UÀ":    "ಗ",
	"UÁ":    "ಗಾ",
	"V":     "ಗಿ",
	"UÉ":    "ಗೆ",
	"UË":    "ಗೌ",
	"Wï":    "ಘ್",
	"WÀ":    "ಘ",
	"WÁ":    "ಘಾ",
	"X":     "ಘಿ",
	"WÉ":    "ಘೆ",
	"WË":    "ಘೌ",
	"Y":     "ಙ",
	"Zï":    "ಚ್",
	"ZÀ":    "ಚ",
	"ZÁ":    "ಚಾ",
	"a":     "ಚಿ",
	"ZÉ":    "ಚೆ",
	"ZË":    "ಚೌ",
	"bï":    "ಛ್",
	"bÀ":    "ಛ",
	"bÁ":    "ಛಾ",
	"c":     "ಛಿ",
	"bÉ":    "ಛೆ",
	"bË":    "ಛೌ",
	"eï":    "ಜ್",
	"d":     "ಜ",
	"eÁ":    "ಜಾ",
	"f":     "ಜಿ",
	"eÉ":    "ಜೆ",
	"eË":    "ಜೌ",
	"gÀhiï": "ಝ್",
	"gÀhÄ":  "ಝ",
	"gÀhiÁ": "ಝಾ",
	"jhÄ":   "ಝಿ",
	"gÉhÄ":  "ಝೆ",
	"gÉhÆ":  "ಝೊ",
	"gÀhiË": "ಝೌ",
	"k":     "ಞ",
	"mï":    "ಟ್",
	"l":     "ಟ",
	"mÁ":    "ಟಾ",
	"n":     "ಟಿ",
	"mÉ":    "ಟೆ",
	"mË":    "ಟೌ",
	"oï":    "ಠ್",
	"oÀ":    "ಠ",
	"oÁ":    "ಠಾ",
	"p":     "ಠಿ",
	"oÉ":    "ಠೆ",
	"oË":    "ಠೌ",
	"qï":    "ಡ್",
	"qÀ":    "ಡ",
	"qÁ":    "ಡಾ",
	"r":     "ಡಿ",
	"qÉ":    "ಡೆ",
	"qË":    "ಡೌ",
	"qsï":   "ಢ್",
	"qsÀ":   "ಢ",
	"qsÁ":   "ಢಾ",
	"rü":    "ಢಿ",
	"qsÉ":   "ಢೆ",
	"qsË":   "ಢೌ",
	"uï":    "ಣ್",
	"t":     "ಣ",
	"uÁ":    "ಣಾ",
	"tÂ":    "ಣಿ",
	"uÉ":    "ಣೆ",
	"uË":    "ಣೌ",
	"vï":    "ತ್",
	"vÀ":    "ತ",
	"vÁ":    "ತಾ",
	"w":     "ತಿ",
	"vÉ":    "ತೆ",
	"vË":    "ತೌ",
	"xï":    "ಥ್",
	"xÀ":    "ಥ",
	"xÁ":    "ಥಾ",
	"y":     "ಥಿ",
	"xÉ":    "ಥೆ",
	"xË":    "ಥೌ",
	"zï":    "ದ್",
	"zÀ":    "ದ",
	"zÁ":    "ದಾ",
	"¢":     "ದಿ",
	"zÉ":    "ದೆ",
	"zË":    "ದೌ",
	"zsï":   "ಧ್",
	"zsÀ":   "ಧ",
	"zsÁ":   "ಧಾ",
	"¢ü":    "ಧಿ",
	"zsÉ":   "ಧೆ",
	"zsË":   "ಧೌ",
	"£ï":    "ನ್",
	"£À":    "ನ",
	"£Á":    "ನಾ",
	"¤":     "ನಿ",
	"£É":    "ನೆ",
	"£Ë":    "ನೌ",
	"¥ï":    "ಪ್",
	"¥À":    "ಪ",
	"¥Á":    "ಪಾ",
	"¦":     "ಪಿ",
	"¥ÀÅ":   "ಪು",
	"¥ÀÇ":   "ಪೂ",
	"¥É":    "ಪೆ",
	"¥ÉÇ":   "ಪೊ",
	"¥ÉÇÃ":  "ಪೋ",
	"¥Ë":    "ಪೌ",
	"¥sï":   "ಫ್",
	"¥sÀ":   "ಫ",
	"¥sÁ":   "ಫಾ",
	"¦ü":    "ಫಿ",
	"¥sÀÅ":  "ಫು",
	"¥sÀÇ":  "ಫೂ",
	"¥sÉ":   "ಫೆ",
	"¥sÉÇ":  "ಫೊ",
	"¥sÉÇÃ": "ಫೋ",
	"¥sË":   "ಫೌ",
	"¨ï":    "ಬ್",
	"§":     "ಬ",
	"¨Á":    "ಬಾ",
	"©":     "ಬಿ",
	"¨É":    "ಬೆ",
	"¨Ë":    "ಬೌ",
	"¨sï":   "ಭ್",
	"¨sÀ":   "ಭ",
	"¨sÁ":   "ಭಾ",
	"©ü":    "ಭಿ",
	"¨sÉ":   "ಭೆ",
	"¨sË":   "ಭೌ",
	"ªÀiï":  "ಮ್",
	"ªÀÄ":   "ಮ",
	"ªÀiÁ":  "ಮಾ",
	"«Ä":    "ಮಿ",
	"ªÉÄ":   "ಮೆ",
	"ªÉÆ":   "ಮೊ",
	"ªÉÆÃ":  "ಮೋ",
	"ªÀiË":  "ಮೌ",
	"AiÀiï": "ಯ್",
	"AiÀÄ":  "ಯ",
	"0iÀÄ":  "ಯ",
	"AiÀiÁ": "ಯಾ",
	"0iÀiÁ": "ಯಾ",
	"¬Ä":    "ಯಿ",
	"0iÀÄÄ": "ಯು",
	"AiÉÄ":  "ಯೆ",
	"0iÉÆ":  "ಯೊ",
	"AiÉÆ":  "ಯೊ",
	"AiÀiË": "ಯೌ",
	"gï":    "ರ್",
	"gÀ":    "ರ",
	"gÁ":    "ರಾ",
	"j":     "ರಿ",
	"gÉ":    "ರೆ",
	"gË":    "ರೌ",
	"¯ï":    "ಲ್",
	"®":     "ಲ",
	"¯Á":    "ಲಾ",
	"°":     "ಲಿ",
	"¯É":    "ಲೆ",
	"¯Ë":    "ಲೌ",
	"ªï":    "ವ್",
	"ªÀ":    "ವ",
	"ªÁ":    "ವಾ",
	"«":     "ವಿ",
	"ªÀÅ":   "ವು",
	"ªÀÇ":   "ವೂ",
	"ªÉ":    "ವೆ",
	"ªÉÃ":   "ವೇ",
	"ªÉÊ":   "ವೈ",
	"ªÉÇ":   "ವೊ",
	"ªÉÇÃ":  "ವೋ",
	"ªË":    "ವೌ",
	"±ï":    "ಶ್",
	"±À":    "ಶ",
	"±Á":    "ಶಾ",
	"²":     "ಶಿ",
	"±É":    "ಶೆ",
	"±Ë":    "ಶೌ",
	"µï":    "ಷ್",
	"µÀ":    "ಷ",
	"µÁ":    "ಷಾ",
	"¶":     "ಷಿ",
	"µÉ":    "ಷೆ",
	"µË":    "ಷೌ",
	"¸ï":    "ಸ್",
	"¸À":    "ಸ",
	"¸Á":    "ಸಾ",
	"¹":     "ಸಿ",
	"¸É":    "ಸೆ",
	"¸Ë":    "ಸೌ",
	"ºï":    "ಹ್",
	"ºÀ":    "ಹ",
	"ºÁ":    "ಹಾ",
	"»":     "ಹಿ",
	"ºÉ":    "ಹೆ",
	"ºË":    "ಹೌ",
	"¼ï":    "ಳ್",
	"¼À":    "ಳ",
	"¼Á":    "ಳಾ",
	"½":     "ಳಿ",
	"¼É":    "ಳೆ",
	"¼Ë":    "ಳೌ",
}

var nudiVattakshara = map[rune]rune{
	'Ì': 'ಕ',
	'Í': 'ಖ',
	'Î': 'ಗ',
	'Ï': 'ಘ',
	'Õ': 'ಞ',
	'Ñ': 'ಚ',
	'Ò': 'ಛ',
	'Ó': 'ಜ',
	'Ô': 'ಝ',
	'Ö': 'ಟ',
	'×': 'ಠ',
	'Ø': 'ಡ',
	'Ù': 'ಢ',
	'Ú': 'ಣ',
	'Û': 'ತ',
	'Ü': 'ಥ',
	'Ý': 'ದ',
	'Þ': 'ಧ',
	'ß': 'ನ',
	'à': 'ಪ',
	'á': 'ಫ',
	'â': 'ಬ',
	'ã': 'ಭ',
	'ä': 'ಮ',
	'å': 'ಯ',
	'æ': 'ರ',
	'ç': 'ರ',
	'è': 'ಲ',
	'é': 'ವ',
	'ê': 'ಶ',
	'ë': 'ಷ',
	'ì': 'ಸ',
	'í': 'ಹ',
	'î': 'ಳ',
}

var (
	// Reversed aspirate kerning in justified DTP PDFs: e.g. "¨ÀUs" -> "¨sÀUÀ", "CzÀåsPÀë" -> "CzsÀåPÀë"
	nudiAspirateSwapRe     = regexp.MustCompile(`([qz¥¨])([ÀÁÉËïå]+)(s)`)
	nudiAspirateNextConsRe = regexp.MustCompile(`([qz¥¨])À([PSUWZbemoquvxz£¥¨ªg¯±µ¸º¼])s`)
	// Reversed matra + talakattu kerning: e.g. "¥ÄÀ" -> "¥ÀÄ", "ªÄÀ" -> "ªÀÄ"
	nudiMatraSwapRe = regexp.MustCompile(`([PSUWZbemoquvxz£¥¨ªg¯±µ¸º¼])([ÄÅÈø])À`)
)

// Fallback consonant map when a confirmed Nudi token dropped a trailing 'À' talakattu during PDF kerning/OCR.
var nudiBareConsonantFallback = map[rune]string{
	'P': "ಕ",
	'S': "ಖ",
	'U': "ಗ",
	'W': "ಘ",
	'Z': "ಚ",
	'b': "ಛ",
	'e': "ಜ",
	'm': "ಟ",
	'o': "ಠ",
	'q': "ಡ",
	'u': "ಣ",
	'v': "ತ",
	'x': "ಥ",
	'z': "ದ",
	'£': "ನ",
	'¥': "ಪ",
	'¨': "ಬ",
	'ª': "ವ",
	'g': "ರ",
	'¯': "ಲ",
	'±': "ಶ",
	'µ': "ಷ",
	'¸': "ಸ",
	'º': "ಹ",
	'¼': "ಳ",
}

func isKannadaDependentVowel(r rune) bool {
	switch r {
	case '್', 'ಾ', 'ಿ', 'ೀ', 'ು', 'ೂ', 'ೃ', 'ೆ', 'ೇ', 'ೈ', 'ೊ', 'ೋ', 'ೌ':
		return true
	}
	return false
}

// isNudiDependentMarker returns true for Nudi high-bit vowel signs, halants, arkavattu, and vattaksharas
// that can never legitimately start a new word after a space or line break.
func isNudiDependentMarker(r rune) bool {
	if r >= 'À' && r <= 'î' { // 0xC0..0xEE covers À..Ë vowel signs and Ì..î vattaksharas
		return true
	}
	switch r {
	case 'ï', 'ð', 'ü', 'ø', 'Â':
		return true
	}
	return false
}

// IsLikelyNudi detects whether a string contains legacy Nudi / Baraha 8-bit Kannada text.
func IsLikelyNudi(s string) bool {
	if s == "" {
		return false
	}
	nudiHits := 0
	uniKnHits := 0
	for _, r := range s {
		if (r >= 0x00A1 && r <= 0x00FF) || r == 'μ' {
			nudiHits++
		} else if r >= 0x0C80 && r <= 0x0CFF {
			uniKnHits++
		}
	}
	if uniKnHits >= 8 && nudiHits <= 2 {
		return false
	}
	return nudiHits >= 2
}

// repairNudiKerning repairs justified DTP kerning splits (spaces or line wraps inserted right before
// dependent Nudi vowel/vattakshara glyphs, e.g. "EA¢£ À" -> "EA¢£À", "¸ÀÆPÀ\nëä" -> "¸ÀÆPÀëä")
// and canonicalizes reversed aspirate/matra glyph pairs ("¥ÄÀ" -> "¥ÀÄ", "¨ÀUs" -> "¨sÀU").
func repairNudiKerning(s string) string {
	s = strings.ReplaceAll(s, "μ", "µ")
	s = strings.ReplaceAll(s, "\u00a0", " ")

	runes := []rune(s)
	cleaned := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if (r == ' ' || r == '\t' || r == '\n') && i+1 < len(runes) {
			next := runes[i+1]
			// Strip kerning space/newline immediately preceding a Nudi dependent marker
			if isNudiDependentMarker(next) && len(cleaned) > 0 && cleaned[len(cleaned)-1] != '\n' {
				continue
			}
			// Strip kerning space inside aspirate consonant pairs: q s, z s, ¥ s, ¨ s
			if r == ' ' && next == 's' && len(cleaned) > 0 {
				prev := cleaned[len(cleaned)-1]
				if prev == 'q' || prev == 'z' || prev == '¥' || prev == '¨' {
					continue
				}
			}
		}
		cleaned = append(cleaned, r)
	}

	out := string(cleaned)
	out = nudiAspirateSwapRe.ReplaceAllString(out, "${1}${3}${2}")
	out = nudiAspirateNextConsRe.ReplaceAllString(out, "${1}sÀ${2}À")
	out = nudiMatraSwapRe.ReplaceAllString(out, "${1}À${2}")
	return out
}

// ConvertNudiToUnicode converts Nudi / Baraha ASCII-encoded Kannada text to standard Unicode Kannada,
// while preserving embedded English words (e.g. "Kolara PatriKe, Thursday, October 24, 2024").
func ConvertNudiToUnicode(input string) string {
	if !IsLikelyNudi(input) {
		return input
	}

	normalized := repairNudiKerning(input)

	lines := strings.Split(normalized, "\n")
	for li, line := range lines {
		tokens := strings.Split(line, " ")
		for ti, tok := range tokens {
			if tok == "" || isPlainEnglishWordInContext(tokens, ti) {
				continue
			}
			tokens[ti] = convertNudiToken(tok)
		}
		lines[li] = strings.Join(tokens, " ")
	}
	return strings.Join(lines, "\n")
}

// isPlainEnglishWordInContext keeps genuine English words & acronyms (such as "Kolara", "RNI", "Reg.No", "October")
// intact inside mixed bilingual mastheads/articles while converting genuine Nudi tokens.
func isPlainEnglishWordInContext(tokens []string, idx int) bool {
	tok := tokens[idx]
	hasUnicodeKannada := false
	for _, r := range tok {
		if (r >= 0x80 && r <= 0xFF) || r == 'μ' {
			return false // Contains Nudi high-bit glyph -> definitely Nudi!
		}
		if r >= 0x0C80 && r <= 0x0CFF {
			hasUnicodeKannada = true
		}
	}
	if hasUnicodeKannada {
		// Token already uses Unicode Kannada (and zero Nudi Latin-1 bytes), e.g. "(Bipolar)ವಿಭಜನೆಯಾಗಿತ್ತು."
		return true
	}
	if strings.Contains(tok, "http://") || strings.Contains(tok, "https://") || strings.Contains(tok, "@") || strings.Contains(tok, "www.") {
		return true
	}

	alphaCount := 0
	upperCount := 0
	hasNonNudiBareLatin := false
	for _, r := range tok {
		if r < 0x80 && unicode.IsLetter(r) {
			alphaCount++
			if unicode.IsUpper(r) {
				upperCount++
			}
			switch r {
			case 'b', 'e', 'g', 'h', 'i', 'm', 'q', 's', 'u', 'v', 'x', 'z',
				'I', 'P', 'S', 'U', 'W', 'Z':
				// In Nudi, these letters require a high-bit suffix (À, Á, É, ï, etc.) to form a valid syllable
				hasNonNudiBareLatin = true
			}
		}
	}
	if alphaCount == 0 {
		return true // Pure numbers / punctuation like "24-10-2024" or "22%"
	}
	if hasNonNudiBareLatin && !strings.Contains(tok, "0i") && !strings.Contains(tok, "Ai") {
		return true
	}
	if alphaCount >= 4 {
		return true
	}
	// Short 2-3 letter uppercase English abbreviations like "RNI", "KLR", "KA", "SK", "Ph:" next to ASCII/digits
	if upperCount >= 2 && upperCount == alphaCount {
		if (idx > 0 && hasPureASCIIContext(tokens[idx-1])) || (idx+1 < len(tokens) && hasPureASCIIContext(tokens[idx+1])) {
			return true
		}
	}
	return false
}

func hasPureASCIIContext(tok string) bool {
	if tok == "" {
		return false
	}
	for _, r := range tok {
		if r >= 0x80 {
			return false
		}
	}
	return true
}

func convertNudiToken(word string) string {
	runes := []rune(word)
	out := make([]rune, 0, len(runes)*2)

	for i := 0; i < len(runes); {
		r := runes[i]
		// Skip Nudi visual spacing/kerning filler glyphs
		if r == 'ö' || r == '÷' {
			i++
			continue
		}

		// Greedy longest-match lookup (5 runes down to 1 rune)
		matched := false
		maxSpan := 5
		if rem := len(runes) - i; rem < maxSpan {
			maxSpan = rem
		}
		for span := maxSpan; span >= 1; span-- {
			sub := string(runes[i : i+span])
			if uni, ok := nudiDirectMap[sub]; ok {
				// If previous output ended in explicit halant '್', separate with ZWNJ so independent consonant doesn't form unintended ottu
				if len(out) > 0 && out[len(out)-1] == '್' {
					out = append(out, '\u200c')
				}
				out = append(out, []rune(uni)...)
				i += span
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		// Handle Arkavattu ('ð' = 'ರ್' placed at the start of the preceding syllable)
		if r == 'ð' {
			out = applyArkavattu(out)
			i++
			continue
		}

		// Handle Vattakshara (subscript consonant conjuncts)
		if vattu, ok := nudiVattakshara[r]; ok {
			out = applyVattakshara(out, vattu)
			i++
			continue
		}

		// Handle Dependent Vowel Modifier / Broken Vowel Cases (including 'ø' 0xF8 -> 'ೃ')
		if nextOut, ok := applyBrokenVowel(out, r); ok {
			out = nextOut
			i++
			continue
		}

		// Handle bare Nudi consonant whose 'À' talakattu was dropped by PDF kerning
		if bareUni, ok := nudiBareConsonantFallback[r]; ok {
			if len(out) > 0 && out[len(out)-1] == '್' {
				out = append(out, '\u200c')
			}
			out = append(out, []rune(bareUni)...)
			i++
			continue
		}

		out = append(out, r)
		i++
	}

	return string(out)
}

func applyVattakshara(out []rune, vattu rune) []rune {
	if len(out) > 0 {
		last := out[len(out)-1]
		// If preceding consonant ended with explicit halant '್' (e.g. "¸Á¥sïÖªÉÃgï" -> ಫ್ಟ್),
		// attach subscript consonant under that halant and preserve trailing halant without doubling '್್'.
		if last == '್' {
			return append(out, vattu, '್')
		}
		if isKannadaDependentVowel(last) {
			depVowel := last
			out[len(out)-1] = '್'
			return append(out, vattu, depVowel)
		}
	}
	return append(out, '್', vattu)
}

func applyArkavattu(out []rune) []rune {
	if len(out) == 0 {
		return append(out, 'ರ', '್')
	}
	idx := len(out)
	// Step back over trailing dependent vowel OR explicit halant '್' (fixes "PÉÆÃmïð" -> ಕೋರ್ಟ್, "ªÀiÁZïð" -> ಮಾರ್ಚ್)
	if idx > 0 && isKannadaDependentVowel(out[idx-1]) {
		idx--
	}
	// Step back over base consonant and any preceding (C + '್') conjunct chain
	if idx > 0 {
		idx--
		for idx >= 2 && out[idx-1] == '್' {
			idx -= 2
		}
	}
	res := make([]rune, 0, len(out)+2)
	res = append(res, out[:idx]...)
	res = append(res, 'ರ', '್')
	res = append(res, out[idx:]...)
	return res
}

func applyBrokenVowel(out []rune, r rune) ([]rune, bool) {
	var last rune
	if len(out) > 0 {
		last = out[len(out)-1]
	}

	switch r {
	case 'À':
		// Redundant talakattu after an already-formed consonant
		return out, true
	case 'Á':
		if last == '್' {
			out[len(out)-1] = 'ಾ'
		} else if !isKannadaDependentVowel(last) {
			out = append(out, 'ಾ')
		}
		return out, true
	case 'Ã':
		switch last {
		case 'ಿ':
			out[len(out)-1] = 'ೀ'
		case 'ೆ':
			out[len(out)-1] = 'ೇ'
		case 'ೊ':
			out[len(out)-1] = 'ೋ'
		default:
			out = append(out, 'ೀ')
		}
		return out, true
	case 'Ä', 'Å':
		if last == '್' {
			out[len(out)-1] = 'ು'
		} else {
			out = append(out, 'ು')
		}
		return out, true
	case 'Æ', 'Ç':
		if last == 'ೆ' {
			out[len(out)-1] = 'ೊ'
		} else if last == '್' {
			out[len(out)-1] = 'ೂ'
		} else {
			out = append(out, 'ೂ')
		}
		return out, true
	case 'È', 'ø': // 'ø' (0xF8) is Nudi's subscript Ru-matra (e.g. "¥ÀjμÀÌøvÀ" -> ಪರಿಷ್ಕೃತ)
		if last == '್' {
			out[len(out)-1] = 'ೃ'
		} else {
			out = append(out, 'ೃ')
		}
		return out, true
	case 'É':
		if last == '್' {
			out[len(out)-1] = 'ೆ'
		} else if !isKannadaDependentVowel(last) {
			out = append(out, 'ೆ')
		}
		return out, true
	case 'Ê':
		if last == 'ೆ' || last == '್' {
			out[len(out)-1] = 'ೈ'
		} else {
			out = append(out, 'ೈ')
		}
		return out, true
	case 'Ë':
		if last == '್' {
			out[len(out)-1] = 'ೌ'
		} else {
			out = append(out, 'ೌ')
		}
		return out, true
	case 'ï':
		if last != '್' {
			out = append(out, '್')
		}
		return out, true
	}
	return out, false
}
