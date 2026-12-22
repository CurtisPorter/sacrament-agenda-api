// Package program models and renders sacrament meeting programs.
package program

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Hymn is a hymn title/name plus its hymnbook number, when known.
type Hymn struct {
	Title  string `json:"title,omitempty" doc:"Hymn or musical number name"`
	Number string `json:"number,omitempty" doc:"Hymn number, if stated"`
}

// UnmarshalJSON accepts either the structured hymn object or a plain string.
// Some models return "" for an unknown hymn; treat that as empty.
func (h *Hymn) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*h = Hymn{}
		return nil
	}
	if len(s) > 0 && s[0] == '"' {
		var title string
		if err := json.Unmarshal(data, &title); err != nil {
			return err
		}
		title = strings.TrimSpace(title)
		if placeholderRe.MatchString(title) {
			title = ""
		}
		h.Title = title
		h.Number = ""
		return nil
	}
	type alias Hymn
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*h = Hymn(a)
	return nil
}

// ProgramItem is one element in the ordered program after the sacrament and
// before the closing hymn, such as a speaker or an intermediate musical item.
type ProgramItem struct {
	Kind   string `json:"kind" doc:"speaker or intermediate_item"`
	Name   string `json:"name,omitempty" doc:"Speaker name (for kind=speaker)"`
	Topic  string `json:"topic,omitempty" doc:"Speaker topic or subject, if stated"`
	Title  string `json:"title,omitempty" doc:"Musical/intermediate item title (for kind=intermediate_item)"`
	Number string `json:"number,omitempty" doc:"Hymn number, if stated"`
}

// Calling is a name paired with a calling (for sustainings or releases).
type Calling struct {
	Name    string `json:"name,omitempty" doc:"Person's full name"`
	Calling string `json:"calling,omitempty" doc:"Calling or position"`
}

// Program is the structured information extracted from free-form text.
// Values left empty mean "not provided" and leave the markdown untouched.
type Program struct {
	Date                string        `json:"date,omitempty" doc:"Meeting date in YYYY-MM-DD form"`
	Presiding           string        `json:"presiding,omitempty" doc:"Who presides over the meeting"`
	Conducting          string        `json:"conducting,omitempty" doc:"Who conducts the meeting"`
	Organist            string        `json:"organist,omitempty" doc:"Who accompanies on the organ"`
	MusicLeader         string        `json:"music_leader,omitempty" doc:"Music leader, if stated"`
	VisitingAuthorities []string      `json:"visiting_authorities,omitempty" doc:"Visiting authorities"`
	Announcements       []string      `json:"announcements,omitempty" doc:"Announcements"`
	OpeningHymn         Hymn          `json:"opening_hymn,omitempty" doc:"Opening hymn"`
	Invocation          string        `json:"invocation,omitempty" doc:"Person offering the opening prayer"`
	Sustainings         []Calling     `json:"sustainings,omitempty" doc:"People to be sustained and their callings"`
	Releases            []Calling     `json:"releases,omitempty" doc:"People released and their callings"`
	MembershipRecords   []string      `json:"membership_records,omitempty" doc:"Membership records received"`
	Ordinances          []string      `json:"ordinances,omitempty" doc:"Ordinances and recognitions"`
	StakeBusiness       string        `json:"stake_business,omitempty" doc:"Stake business details"`
	SacramentHymn       Hymn          `json:"sacrament_hymn,omitempty" doc:"Sacrament hymn"`
	Sequence            []ProgramItem `json:"sequence,omitempty" doc:"Ordered program after the sacrament hymn and before the closing hymn: speakers and musical items in the exact order stated"`
	ClosingHymn         Hymn          `json:"closing_hymn,omitempty" doc:"Closing hymn"`
	Benediction         string        `json:"benediction,omitempty" doc:"Person offering the closing prayer"`
	MeetingType         string        `json:"meeting_type,omitempty" doc:"regular or fast_testimony"`
	Notes               string        `json:"notes,omitempty" doc:"Other program details"`
}

// ValidateDate accepts only canonical YYYY-MM-DD calendar dates.
func ValidateDate(s string) error {
	if s == "" {
		return fmt.Errorf("date is required")
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return fmt.Errorf("date must be a valid YYYY-MM-DD value")
	}
	return nil
}

// DateFileName returns the markdown filename used for a date.
func DateFileName(date string) string { return date + ".md" }

func cleanInline(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.TrimSpace(s)
	return s
}
