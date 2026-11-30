package index

import (
	"testing"
	"time"
)

func dayOf(y int, m time.Month, d int) int {
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func TestParseDayReadsTheISOFormsAtDayPrecision(t *testing.T) {
	for in, want := range map[string][2]int{
		"1970-01-01":                {0, 0},
		"2026-11-27":                {dayOf(2026, 11, 27), dayOf(2026, 11, 27)},
		"2026-11":                   {dayOf(2026, 11, 1), dayOf(2026, 11, 30)},
		"2024-02":                   {dayOf(2024, 2, 1), dayOf(2024, 2, 29)}, // a leap year
		"2026":                      {dayOf(2026, 1, 1), dayOf(2026, 12, 31)},
		"2026-11-27T23:30:00-08:00": {dayOf(2026, 11, 27), dayOf(2026, 11, 27)}, // the date as written, its zone not applied
		"2026-11-27T00:00:00Z":      {dayOf(2026, 11, 27), dayOf(2026, 11, 27)},
		"2026-11-27 09:15":          {dayOf(2026, 11, 27), dayOf(2026, 11, 27)},
		" 2026-11-27 ":              {dayOf(2026, 11, 27), dayOf(2026, 11, 27)},
		"1969-12-31":                {-1, -1},
	} {
		first, last, ok := ParseDay(in)
		if !ok || first != want[0] || last != want[1] {
			t.Errorf("%q: %d %d %v, want %v", in, first, last, ok, want)
		}
	}
}

func TestParseDayRefusesWhatIsNotADate(t *testing.T) {
	for _, in := range []string{
		"", "June 2026", "2026-13", "2026-00", "2026-02-30", "2025-02-29", "26", "20261127", "2026/11/27",
		"2026-11-27 and more", "not a date", "0000", "12026", "2026-1-5", "-2026", "2026T10:00", "2026-11T10:00",
	} {
		if first, last, ok := ParseDay(in); ok {
			t.Errorf("%q read as %d %d", in, first, last)
		}
	}
}

func TestParseDayReadsTheRFC822AndRFC1123FormsAsWrittenWithoutTheZone(t *testing.T) {
	for in, want := range map[string]int{
		"Wed, 25 Nov 2026 16:17:38 GMT":   dayOf(2026, 11, 25), // antennaApp's front matter
		"Tue, 24 Nov 2026 16:15:31 GMT":   dayOf(2026, 11, 24),
		"25 Nov 2026 16:17:38 GMT":        dayOf(2026, 11, 25), // the weekday is optional
		"Wed, 25 Nov 2026 23:30:00 -0800": dayOf(2026, 11, 25), // the date as written, its zone not applied
		"Wed, 25 Nov 2026 23:30 PST":      dayOf(2026, 11, 25),
		"Wed, 25 Nov 2026":                dayOf(2026, 11, 25), // no time
		"5 Jan 2026 01:02:03 +0000":       dayOf(2026, 1, 5),   // a one-digit day
		"wed, 25 nov 2026 16:17:38 gmt":   dayOf(2026, 11, 25), // case does not matter
		" Wed, 25 Nov 2026 16:17:38 GMT ": dayOf(2026, 11, 25),
		"Thu, 29 Feb 2024 12:00:00 GMT":   dayOf(2024, 2, 29), // a leap day
	} {
		first, last, ok := ParseDay(in)
		if !ok || first != want || last != want {
			t.Errorf("%q: %d %d %v, want %d", in, first, last, ok, want)
		}
	}
}

func TestParseDayRefusesBadRFC822Dates(t *testing.T) {
	for _, in := range []string{
		"Wed, 30 Feb 2026 16:17:38 GMT", "Wed, 25 Foo 2026 16:17:38 GMT", "Wed, 32 Nov 2026 16:17:38 GMT",
		"Wed, 25 Nov 26 16:17:38 GMT", "Wed, 25 Nov 2026 25:00:00 GMT", "Wed, 25 Nov 2026 16:17:38 GMT extra",
		"Wed 25 Nov 2026", "Wed, 0 Nov 2026", "Wed, 29 Feb 2025 12:00:00 GMT",
	} {
		if first, last, ok := ParseDay(in); ok {
			t.Errorf("%q read as %d %d", in, first, last)
		}
	}
}
