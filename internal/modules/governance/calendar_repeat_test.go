package governance

import (
	"strings"
	"testing"
	"time"
)

func TestCalendarRepeatDays(t *testing.T) {
	for _, tc := range []struct{ name, every, first, until, want string }{
		{"every week", "week", "2027-01-05", "2027-01-26", "2027-01-05 2027-01-12 2027-01-19 2027-01-26"},
		{"every two weeks", "two_weeks", "2027-01-05", "2027-02-01", "2027-01-05 2027-01-19"},
		{"first Wednesday", "month", "2027-01-06", "2027-04-30", "2027-01-06 2027-02-03 2027-03-03 2027-04-07"},
		{"fifth Friday means the last", "month", "2027-01-29", "2027-04-30", "2027-01-29 2027-02-26 2027-03-26 2027-04-30"},
		{"across the year", "month", "2027-11-09", "2028-01-31", "2027-11-09 2027-12-14 2028-01-11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, _ := time.Parse(time.DateOnly, tc.first)
			days, err := (&CalendarRepeat{Every: tc.every, Until: tc.until}).days(first)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range days {
				got = append(got, d.Format(time.DateOnly))
			}
			if s := strings.Join(got, " "); s != tc.want {
				t.Fatalf("got %s\nwant %s", s, tc.want)
			}
		})
	}
}

func TestCalendarRepeatLimits(t *testing.T) {
	first := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	for _, until := range []string{"2027-01-05", "2026-12-01", "2030-01-01", "never"} {
		if _, err := (&CalendarRepeat{Every: "week", Until: until}).days(first); err == nil {
			t.Errorf("until %s accepted", until)
		}
	}
	if err := (&CalendarRepeat{Every: "day", Until: "2027-02-01"}).check(); err == nil {
		t.Error("unknown frequency accepted")
	}
}
