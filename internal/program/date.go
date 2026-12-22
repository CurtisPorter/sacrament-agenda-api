package program

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

const monthNamePattern = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

var (
	isoDateRe   = regexp.MustCompile(`\b(\d{4})-(\d{1,2})-(\d{1,2})\b`)
	monthDayRe  = regexp.MustCompile(`(?i)\b(` + monthNamePattern + `)\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?\b`)
	dayMonthRe  = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?(?:\s+of)?\s+(` + monthNamePattern + `)\.?(?:,?\s+(\d{4}))?\b`)
	slashDateRe = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})(?:/(\d{2}|\d{4}))?\b`)
	dashDateRe  = regexp.MustCompile(`\b(\d{1,2})-(\d{1,2})-(\d{4})\b`)
)

type dateMatch struct {
	index     int
	year      int
	month     int
	day       int
	yearGiven bool
}

// DetermineDate resolves the meeting date for a request. An explicit date is
// validated and used as-is. Otherwise a date mentioned in the text or parts is
// used, and if none is found the nearest upcoming Sunday is returned.
func DetermineDate(explicit, text string, parts map[string]string, now time.Time) (string, error) {
	if explicit != "" {
		if err := ValidateDate(explicit); err != nil {
			return "", err
		}
		return explicit, nil
	}
	if d, ok := ParseMeetingDate(text, now); ok {
		return d, nil
	}
	keys := make([]string, 0, len(parts))
	for k := range parts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if d, ok := ParseMeetingDate(k, now); ok {
			return d, nil
		}
		if d, ok := ParseMeetingDate(parts[k], now); ok {
			return d, nil
		}
	}
	return UpcomingSunday(now).Format(dateLayout), nil
}

// ParseMeetingDate finds the first date mentioned in text and returns it in
// YYYY-MM-DD form. When the year is omitted, the occurrence closest to now is
// chosen (so a date in the recent past or near future keeps its year).
func ParseMeetingDate(text string, now time.Time) (string, bool) {
	var matches []dateMatch

	for _, m := range isoDateRe.FindAllStringSubmatchIndex(text, -1) {
		if match, ok := buildMatch(text, m, "ymd", now); ok {
			matches = append(matches, match)
		}
	}
	for _, m := range monthDayRe.FindAllStringSubmatchIndex(text, -1) {
		if match, ok := buildMatch(text, m, "mdy", now); ok {
			matches = append(matches, match)
		}
	}
	for _, m := range dayMonthRe.FindAllStringSubmatchIndex(text, -1) {
		if match, ok := buildMatch(text, m, "dmy", now); ok {
			matches = append(matches, match)
		}
	}
	for _, m := range slashDateRe.FindAllStringSubmatchIndex(text, -1) {
		if match, ok := buildMatch(text, m, "slash", now); ok {
			matches = append(matches, match)
		}
	}
	for _, m := range dashDateRe.FindAllStringSubmatchIndex(text, -1) {
		if match, ok := buildMatch(text, m, "slash", now); ok {
			matches = append(matches, match)
		}
	}

	if len(matches) == 0 {
		return "", false
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].index < matches[j].index })
	chosen := matches[0]
	year := chosen.year
	if !chosen.yearGiven {
		inferred, ok := inferYear(chosen.month, chosen.day, now)
		if !ok {
			return "", false
		}
		year = inferred
	}
	if !validYMD(year, chosen.month, chosen.day) {
		return "", false
	}
	return time.Date(year, time.Month(chosen.month), chosen.day, 0, 0, 0, 0, time.UTC).Format(dateLayout), true
}

// UpcomingSunday returns the nearest Sunday on or after now's calendar date.
func UpcomingSunday(now time.Time) time.Time {
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	daysUntil := (7 - int(d.Weekday())) % 7
	return d.AddDate(0, 0, daysUntil)
}

func buildMatch(text string, loc []int, kind string, now time.Time) (dateMatch, bool) {
	groups := make([]string, 0, 4)
	for i := 2; i+1 < len(loc); i += 2 {
		if loc[i] < 0 {
			groups = append(groups, "")
			continue
		}
		groups = append(groups, text[loc[i]:loc[i+1]])
	}
	m := dateMatch{index: loc[0]}
	var yearStr string
	switch kind {
	case "ymd":
		yearStr, m.month, m.day = groups[0], parseNum(groups[1]), parseNum(groups[2])
	case "mdy":
		m.month = monthNumber(groups[0])
		m.day = parseNum(groups[1])
		yearStr = groupAt(groups, 2)
	case "dmy":
		m.day = parseNum(groups[0])
		m.month = monthNumber(groups[1])
		yearStr = groupAt(groups, 2)
	case "slash":
		m.month = parseNum(groups[0])
		m.day = parseNum(groups[1])
		yearStr = groupAt(groups, 2)
	}
	if m.month < 1 || m.month > 12 || m.day < 1 || m.day > 31 {
		return dateMatch{}, false
	}
	if yearStr != "" {
		y := parseNum(yearStr)
		if len(yearStr) == 2 {
			y += 2000
		}
		if !validYMD(y, m.month, m.day) {
			return dateMatch{}, false
		}
		m.year = y
		m.yearGiven = true
	} else {
		if _, ok := inferYear(m.month, m.day, now); !ok {
			// The date is impossible in every nearby year (e.g. Feb 30).
			return dateMatch{}, false
		}
	}
	return m, true
}

func groupAt(groups []string, i int) string {
	if i < len(groups) {
		return groups[i]
	}
	return ""
}

func parseNum(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func monthNumber(s string) int {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if len(s) < 3 {
		return 0
	}
	switch s[:3] {
	case "jan":
		return 1
	case "feb":
		return 2
	case "mar":
		return 3
	case "apr":
		return 4
	case "may":
		return 5
	case "jun":
		return 6
	case "jul":
		return 7
	case "aug":
		return 8
	case "sep":
		return 9
	case "oct":
		return 10
	case "nov":
		return 11
	case "dec":
		return 12
	default:
		return 0
	}
}

func validYMD(year, month, day int) bool {
	if year < 1 || month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return t.Year() == year && int(t.Month()) == month && t.Day() == day
}

func inferYear(month, day int, now time.Time) (int, bool) {
	nowDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	bestYear := 0
	var bestDiff time.Duration
	found := false
	for year := now.Year() - 4; year <= now.Year()+4; year++ {
		if !validYMD(year, month, day) {
			continue
		}
		candidate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		diff := candidate.Sub(nowDate)
		if diff < 0 {
			diff = -diff
		}
		if !found || diff < bestDiff {
			bestYear = year
			bestDiff = diff
			found = true
		}
	}
	if !found {
		return 0, false
	}
	return bestYear, true
}
