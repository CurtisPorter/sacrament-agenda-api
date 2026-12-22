package program

import (
	"testing"
	"time"
)

func TestParseMeetingDateFromSampleText(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	text := `Gordon Lane-Hymns
Hymns for Sunday, Dec 13
Opening: #205 “Once in Royal David’s City”
Sacrament: #191 “Behold the Great Redeemer Die”
Intermediate: #264 “Hark, All Ye Nations”
Closing: #1207 “Still, Still, Still”`

	got, ok := ParseMeetingDate(text, now)
	if !ok || got != "2026-12-13" {
		t.Fatalf("ParseMeetingDate = %q, %v; want 2026-12-13, true", got, ok)
	}
}

func TestParseMeetingDateFormats(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	tests := map[string]string{
		"Meeting on 2027-01-03":          "2027-01-03",
		"Service Sunday, December 13":    "2026-12-13",
		"Service on December 20th, 2026": "2026-12-20",
		"Service on 3 Jan 2027":          "2027-01-03",
		"Service on 3rd of January":      "2027-01-03",
		"Service on 1/3/2027":            "2027-01-03",
		"Service on 1-3-2027":            "2027-01-03",
		"Second meeting: Jan 10":         "2027-01-10",
		"No date, hymn #205 and #1207":   "",
	}
	for text, want := range tests {
		got, ok := ParseMeetingDate(text, now)
		if want == "" {
			if ok {
				t.Errorf("ParseMeetingDate(%q) = %q, want no date", text, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("ParseMeetingDate(%q) = %q, %v; want %q, true", text, got, ok, want)
		}
	}
}

func TestDetermineDateExtractsFromTextOrPartsAndFallsBackToSunday(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)

	if got, err := DetermineDate("2026-12-27", "Hymns for Sunday, Dec 13", nil, now); err != nil || got != "2026-12-27" {
		t.Errorf("explicit date: got %q, %v; want 2026-12-27", got, err)
	}
	if got, err := DetermineDate("", "Hymns for Sunday, Dec 13", nil, now); err != nil || got != "2026-12-13" {
		t.Errorf("date from text: got %q, %v; want 2026-12-13", got, err)
	}
	if got, err := DetermineDate("", "notes", map[string]string{"meeting": "Sunday, January 3"}, now); err != nil || got != "2027-01-03" {
		t.Errorf("date from parts: got %q, %v; want 2027-01-03", got, err)
	}
	if got, err := DetermineDate("", "Opening hymn #205 and closing hymn #1207", nil, now); err != nil || got != "2026-12-27" {
		t.Errorf("Sunday fallback: got %q, %v; want 2026-12-27", got, err)
	}
	if _, err := DetermineDate("not-a-date", "text", nil, now); err == nil {
		t.Error("invalid explicit date should fail")
	}
}

func TestUpcomingSunday(t *testing.T) {
	tests := []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC), "2026-12-27"},
		{time.Date(2026, time.December, 27, 10, 0, 0, 0, time.UTC), "2026-12-27"},
		{time.Date(2026, time.December, 28, 10, 0, 0, 0, time.UTC), "2027-01-03"},
	}
	for _, tt := range tests {
		if got := UpcomingSunday(tt.now).Format("2006-01-02"); got != tt.want {
			t.Errorf("UpcomingSunday(%s) = %s, want %s", tt.now.Format("2006-01-02"), got, tt.want)
		}
	}
}
