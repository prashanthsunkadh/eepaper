package whatsapp

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	// Matches DD-MM-YYYY, DD/MM/YYYY, DD.MM.YYYY, DD_MM_YYYY
	dmyDateRe = regexp.MustCompile(`(?:^|[^\d])(\d{1,2})[-/._\s](\d{1,2})[-/._\s](20\d{2})(?:[^\d]|$)`)
	// Matches YYYY-MM-DD, YYYY/MM/DD, YYYY_MM_DD
	ymdDateRe = regexp.MustCompile(`(?:^|[^\d])(20\d{2})[-/._](\d{1,2})[-/._](\d{1,2})(?:[^\d]|$)`)
	// Matches "24 Oct 2024" or "24 October 2024"
	dMonYRe = regexp.MustCompile(`(?i)\b(\d{1,2})\s+(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*[\s,]+(20\d{2})\b`)
	// Matches "Oct 24, 2024"
	monDYRe = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\s+(\d{1,2})[\s,]+(20\d{2})\b`)
	// Optional publication selector in WhatsApp caption: "#magazine" or "pub:city-west"
	pubTagRe = regexp.MustCompile(`(?i)(?:pub:|#)([a-z0-9][a-z0-9_-]{1,32})`)
)

var monthMap = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
}

// NormalizePhoneE164 strips all non-digits from a phone number (e.g. "+91 98765-43210" -> "919876543210").
// If a 10-digit Indian mobile number is entered without country code, it prefixes "91".
func NormalizePhoneE164(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	digits = strings.TrimLeft(digits, "0")
	if len(digits) == 10 && digits[0] >= '6' && digits[0] <= '9' {
		return "91" + digits
	}
	return digits
}

// ParseEditionDateAndTitle extracts the target Edition Date (YYYY-MM-DD), clean Edition Title,
// and optional Publication Slug hint from the WhatsApp message caption and PDF filename.
//
// Priority order for Date:
//  1. Explicit date or "today"/"tomorrow" in WhatsApp message caption
//  2. Date embedded in PDF filename (e.g. "24-10-2024_KOLARA_PATHRIKE.pdf" -> "2024-10-24")
//  3. Current date in `now` (configured Publisher Timezone, default Asia/Kolkata)
func ParseEditionDateAndTitle(caption, filename string, now time.Time) (editionDate string, title string, pubHint string) {
	capTrim := strings.TrimSpace(caption)
	if m := pubTagRe.FindStringSubmatch(capTrim); len(m) == 2 {
		pubHint = strings.ToLower(m[1])
		capTrim = strings.TrimSpace(pubTagRe.ReplaceAllString(capTrim, ""))
	}

	// 1. Try caption date
	if d, stripped, ok := extractDateFromString(capTrim, now); ok {
		editionDate = d
		if cleanCap := cleanTitleCandidate(stripped); cleanCap != "" {
			title = cleanCap
		}
	}

	// 2. Try filename date (e.g. "24-10-2024_KOLARA_PATHRIKE.pdf")
	baseName := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if d, strippedFile, ok := extractDateFromString(baseName, now); ok {
		if editionDate == "" {
			editionDate = d
		}
		if title == "" {
			title = cleanTitleCandidate(strippedFile)
		}
	} else if title == "" {
		if cleanCap := cleanTitleCandidate(capTrim); cleanCap != "" {
			title = cleanCap
		} else {
			title = cleanTitleCandidate(baseName)
		}
	}

	// 3. Fallback to today's date
	if editionDate == "" {
		editionDate = now.Format("2006-01-02")
	}
	if title == "" {
		title = fmt.Sprintf("Daily Edition (%s)", editionDate)
	}
	return editionDate, title, pubHint
}

func extractDateFromString(s string, now time.Time) (string, string, bool) {
	if s == "" {
		return "", "", false
	}

	// Explicit calendar dates always take priority over relative words like "today"/"tomorrow"
	if loc := ymdDateRe.FindStringSubmatchIndex(s); loc != nil {
		yr, _ := strconv.Atoi(s[loc[2]:loc[3]])
		mo, _ := strconv.Atoi(s[loc[4]:loc[5]])
		da, _ := strconv.Atoi(s[loc[6]:loc[7]])
		if iso, ok := validISODate(yr, mo, da); ok {
			rem := s[:loc[2]] + " " + s[loc[7]:]
			return iso, rem, true
		}
	}

	if loc := dmyDateRe.FindStringSubmatchIndex(s); loc != nil {
		da, _ := strconv.Atoi(s[loc[2]:loc[3]])
		mo, _ := strconv.Atoi(s[loc[4]:loc[5]])
		yr, _ := strconv.Atoi(s[loc[6]:loc[7]])
		if iso, ok := validISODate(yr, mo, da); ok {
			rem := s[:loc[2]] + " " + s[loc[7]:]
			return iso, rem, true
		}
	}

	if loc := dMonYRe.FindStringSubmatchIndex(s); loc != nil {
		da, _ := strconv.Atoi(s[loc[2]:loc[3]])
		mo := monthMap[strings.ToLower(s[loc[4]:loc[5]])]
		yr, _ := strconv.Atoi(s[loc[6]:loc[7]])
		if iso, ok := validISODate(yr, mo, da); ok {
			rem := s[:loc[0]] + " " + s[loc[1]:]
			return iso, rem, true
		}
	}

	if loc := monDYRe.FindStringSubmatchIndex(s); loc != nil {
		mo := monthMap[strings.ToLower(s[loc[2]:loc[3]])]
		da, _ := strconv.Atoi(s[loc[4]:loc[5]])
		yr, _ := strconv.Atoi(s[loc[6]:loc[7]])
		if iso, ok := validISODate(yr, mo, da); ok {
			rem := s[:loc[0]] + " " + s[loc[1]:]
			return iso, rem, true
		}
	}

	lower := strings.ToLower(s)
	if strings.Contains(lower, "tomorrow") {
		rem := regexp.MustCompile(`(?i)\btomorrow\b`).ReplaceAllString(s, "")
		return now.AddDate(0, 0, 1).Format("2006-01-02"), rem, true
	}
	if strings.Contains(lower, "today") {
		rem := regexp.MustCompile(`(?i)\btoday\b`).ReplaceAllString(s, "")
		return now.Format("2006-01-02"), rem, true
	}

	return "", s, false
}

func validISODate(year, month, day int) (string, bool) {
	if year < 2000 || year > 2100 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func cleanTitleCandidate(raw string) string {
	s := strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(raw)
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	joined := strings.Join(fields, " ")
	// Convert ALL-CAPS filenames like "KOLARA PATHRIKE" into clean Title Case "Kolara Pathrike"
	allUpper := true
	hasAlpha := false
	for _, r := range joined {
		if unicode.IsLetter(r) {
			hasAlpha = true
			if unicode.IsLower(r) {
				allUpper = false
				break
			}
		}
	}
	if hasAlpha && allUpper {
		for i, w := range fields {
			if len(w) <= 3 {
				continue
			}
			fields[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		}
		joined = strings.Join(fields, " ")
	}
	return joined
}
