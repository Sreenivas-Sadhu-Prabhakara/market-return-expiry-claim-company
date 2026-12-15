package returns

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRefusesDaysThatDoNotExist(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "01-02-2026", "2026/02/01", "today"} {
		if got, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) = %s, want an error", raw, got)
		}
	}
	d, err := ParseDate("2024-02-29")
	if err != nil {
		t.Fatalf("2024 is a leap year: %v", err)
	}
	if d.String() != "2024-02-29" {
		t.Errorf("round trip gave %q", d.String())
	}
	if z, err := ParseDate("   "); err != nil || !z.Zero() {
		t.Errorf("an empty date should parse to the zero date, got %v %v", z, err)
	}
}

func TestDateArithmetic(t *testing.T) {
	d := MustParseDate("2026-01-31")
	if got := d.AddDays(1); got.String() != "2026-02-01" {
		t.Errorf("31 Jan + 1 = %s", got)
	}
	if got := d.AddDays(-31); got.String() != "2025-12-31" {
		t.Errorf("31 Jan - 31 = %s", got)
	}
	if got := MustParseDate("2026-02-10").EndOfMonth(); got.String() != "2026-02-28" {
		t.Errorf("end of Feb 2026 = %s", got)
	}
	if got := MustParseDate("2024-02-10").EndOfMonth(); got.String() != "2024-02-29" {
		t.Errorf("end of Feb 2024 = %s", got)
	}
	if got := MustParseDate("2026-12-05").EndOfMonth(); got.String() != "2026-12-31" {
		t.Errorf("end of Dec = %s", got)
	}
	if got := DaysBetween(MustParseDate("2026-01-01"), MustParseDate("2026-03-01")); got != 59 {
		t.Errorf("days from 1 Jan to 1 Mar 2026 = %d, want 59", got)
	}
	if got := DaysBetween(MustParseDate("2026-03-01"), MustParseDate("2026-01-01")); got != -59 {
		t.Errorf("the count should be negative backwards, got %d", got)
	}
	// A date spanning a daylight-saving change must still be whole days apart:
	// this is the bug the three-number Date type exists to avoid.
	if got := DaysBetween(MustParseDate("2026-03-28"), MustParseDate("2026-03-30")); got != 2 {
		t.Errorf("days across a European clock change = %d, want 2", got)
	}
	if !MustParseDate("2026-01-01").Before(MustParseDate("2026-01-02")) {
		t.Error("Before is wrong")
	}
	if !(Date{}).AddDays(5).Zero() {
		t.Error("adding days to a date nobody recorded should still be nothing recorded")
	}
}

func TestDateJSONIsAnISOString(t *testing.T) {
	raw, err := json.Marshal(MustParseDate("2026-07-04"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2026-07-04"` {
		t.Errorf("marshalled to %s", raw)
	}
	raw, _ = json.Marshal(Date{})
	if string(raw) != `""` {
		t.Errorf("the zero date marshalled to %s; a date input will not accept anything else", raw)
	}
	var back Date
	if err := json.Unmarshal([]byte(`"2026-07-04"`), &back); err != nil || back.String() != "2026-07-04" {
		t.Errorf("unmarshal gave %v %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"year":2026,"month":7,"day":4}`), &back); err != nil || back.String() != "2026-07-04" {
		t.Errorf("the object shape did not load: %v %v", back, err)
	}
	if err := json.Unmarshal([]byte(`"2026-02-30"`), &back); err == nil {
		t.Error("an impossible date loaded from JSON")
	}
}

func TestStampAndStampDay(t *testing.T) {
	s := Stamp()
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		t.Fatalf("Stamp() = %q, which is not RFC3339: %v", s, err)
	}
	day, ok := StampDay(s)
	if !ok {
		t.Fatalf("StampDay could not read %q", s)
	}
	if day != Today() {
		t.Errorf("StampDay(now) = %s, today is %s", day, Today())
	}
	if _, ok := StampDay("not a time"); ok {
		t.Error("StampDay accepted rubbish; a parse failure must be reported, not guessed at")
	}
}
