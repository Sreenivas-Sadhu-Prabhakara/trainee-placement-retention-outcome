package outcomes

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRejectsDaysThatDoNotExist(t *testing.T) {
	cases := []struct {
		raw     string
		wantErr bool
	}{
		{"2026-01-15", false},
		{"2028-02-29", false}, // 2028 is a leap year
		{"", false},           // not recorded is a legitimate answer
		{"2027-02-29", true},
		{"2026-02-30", true},
		{"2026-13-01", true},
		{"15/01/2026", true},
		{"2026-1-5", true},
		{"yesterday", true},
	}
	for _, tc := range cases {
		got, err := ParseDate(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q should be refused, got %s", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.raw, err)
		}
	}
}

func TestDateJSONIsAnISOString(t *testing.T) {
	type holder struct {
		On Date `json:"on"`
	}
	raw, err := json.Marshal(holder{On: MustParseDate("2026-04-15")})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"on":"2026-04-15"}` {
		t.Errorf("encoded as %s", raw)
	}

	// The zero date goes out as "" so a date input will take it.
	raw, _ = json.Marshal(holder{})
	if string(raw) != `{"on":""}` {
		t.Errorf("the zero date encoded as %s", raw)
	}

	var back holder
	if err := json.Unmarshal([]byte(`{"on":"2026-04-15"}`), &back); err != nil {
		t.Fatal(err)
	}
	if back.On.String() != "2026-04-15" {
		t.Errorf("decoded as %s", back.On)
	}
	// A file written by an older build held the three numbers.
	if err := json.Unmarshal([]byte(`{"on":{"year":2026,"month":4,"day":15}}`), &back); err != nil {
		t.Fatal(err)
	}
	if back.On.String() != "2026-04-15" {
		t.Errorf("the object form decoded as %s", back.On)
	}
	if err := json.Unmarshal([]byte(`{"on":"2027-02-29"}`), &back); err == nil {
		t.Error("an impossible date in a data file should be an error, not a silent 1 March")
	}
}

func TestAddMonthsClampsToTheEndOfTheMonth(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-15", 3, "2026-04-15"},
		{"2026-11-30", 3, "2027-02-28"},
		{"2027-11-29", 3, "2028-02-29"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-01-31", 3, "2026-04-30"},
		{"2026-10-31", 2, "2026-12-31"},
		{"2026-12-15", 3, "2027-03-15"},
		{"2026-03-15", -3, "2025-12-15"},
		{"2026-01-15", 12, "2027-01-15"},
	}
	for _, tc := range cases {
		if got := AddMonths(MustParseDate(tc.from), tc.months); got.String() != tc.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", tc.from, tc.months, got, tc.want)
		}
	}
	if got := AddMonths(Date{}, 3); !got.Zero() {
		t.Errorf("moving a date that was never recorded should leave it unrecorded, got %s", got)
	}
}

func TestDaysBetweenCrossesFebruaryExactly(t *testing.T) {
	cases := []struct {
		from, to string
		want     int
	}{
		{"2026-01-15", "2026-04-15", 90},
		{"2028-01-15", "2028-04-15", 91}, // 2028 has a 29 February
		{"2026-04-15", "2026-01-15", -90},
		{"2026-01-15", "2026-01-15", 0},
	}
	for _, tc := range cases {
		if got := DaysBetween(MustParseDate(tc.from), MustParseDate(tc.to)); got != tc.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", tc.from, tc.to, got, tc.want)
		}
	}
	if got := DaysBetween(Date{}, MustParseDate("2026-01-15")); got != 0 {
		t.Errorf("a gap from a date that was never recorded is nought, got %d", got)
	}
}

func TestOnOrAfterIsInclusive(t *testing.T) {
	mark := MustParseDate("2026-04-15")
	if !mark.OnOrAfter(mark) {
		t.Error("the mark itself counts as on the mark")
	}
	if MustParseDate("2026-04-14").OnOrAfter(mark) {
		t.Error("the day before the mark is not on or after it")
	}
	if !MustParseDate("2026-04-16").OnOrAfter(mark) {
		t.Error("the day after the mark is after it")
	}
}

func TestDaysInMonth(t *testing.T) {
	cases := []struct {
		year  int
		month time.Month
		want  int
	}{
		{2026, time.February, 28},
		{2028, time.February, 29},
		{2026, time.April, 30},
		{2026, time.December, 31},
		{2100, time.February, 28}, // a century that is not a leap year
		{2000, time.February, 29},
	}
	for _, tc := range cases {
		if got := DaysInMonth(tc.year, tc.month); got != tc.want {
			t.Errorf("DaysInMonth(%d, %s) = %d, want %d", tc.year, tc.month, got, tc.want)
		}
	}
}
