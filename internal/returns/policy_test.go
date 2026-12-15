package returns

import (
	"strings"
	"testing"
)

// windowFixture is a return with the dates a window test needs.
func windowFixture(pack Date, collected Date, kind DateKind) ReturnBody {
	b := sampleReturn(collected)
	b.DateKind = kind
	b.PackDate = pack
	b.ReturnedOn = collected
	return b
}

// TestAnUnrecordedWindowIsNeverInTime is the single most important assertion in
// this file. A company whose policy nobody has looked up must produce "unknown"
// and must never produce an encouraging answer.
func TestAnUnrecordedWindowIsNeverInTime(t *testing.T) {
	b := windowFixture(MustParseDate("2026-01-01"), MustParseDate("2026-01-10"), DateExpiry)
	for _, w := range []Window{
		{},
		{Basis: BasisNotRecorded},
		{Basis: BasisNotRecorded, Days: 90},
		{Basis: BasisNotRecorded, Days: 90, Source: "something somebody remembered"},
	} {
		v := WindowFor(w, b, MustParseDate("2030-01-01"), "today")
		if v.State != WindowUnknown {
			t.Fatalf("window %+v gave state %q, want unknown", w, v.State)
		}
		if !v.Deadline.Zero() {
			t.Errorf("an unrecorded window produced a deadline of %s", v.Deadline)
		}
		if !v.AtRisk() {
			t.Error("an unrecorded window is not counted as value at risk")
		}
		if !strings.Contains(v.Why, "will not guess") {
			t.Errorf("the reason does not say the tool will not guess: %q", v.Why)
		}
	}
}

func TestNoWindowIsADifferentAnswerFromUnknown(t *testing.T) {
	b := windowFixture(MustParseDate("2026-01-01"), MustParseDate("2026-01-10"), DateExpiry)
	v := WindowFor(Window{Basis: BasisNoWindow, Source: "clause 11 of the distributor agreement", Confirmed: true}, b,
		MustParseDate("2030-01-01"), "today")
	if v.State != WindowNone {
		t.Fatalf("state = %q, want no-window", v.State)
	}
	if v.AtRisk() {
		t.Error("a positively recorded \"no window\" should not be value at risk")
	}
	if !strings.Contains(v.Why, "clause 11") {
		t.Errorf("the source is not quoted back: %q", v.Why)
	}
}

func TestWindowDeadlinesByBasis(t *testing.T) {
	pack := MustParseDate("2026-06-30")
	collected := MustParseDate("2026-07-15")
	b := windowFixture(pack, collected, DateExpiry)

	cases := []struct {
		basis    WindowBasis
		days     int
		deadline string
	}{
		{BasisAfterPackDate, 90, "2026-09-28"},
		{BasisBeforePackDate, 30, "2026-05-31"},
		{BasisAfterReturn, 45, "2026-08-29"},
		{BasisAfterReturnMonthEnd, 15, "2026-08-15"}, // 31 Jul + 15
	}
	for _, c := range cases {
		v := WindowFor(Window{Basis: c.basis, Days: c.days, Source: "circular", Confirmed: true}, b, collected, "collection day")
		if v.Deadline.String() != c.deadline {
			t.Errorf("%s %d days gave deadline %s, want %s", c.basis, c.days, v.Deadline, c.deadline)
		}
		if !strings.Contains(v.BasisText, "day") {
			t.Errorf("%s produced no readable basis text", c.basis)
		}
	}
}

func TestWindowBoundaryIsInclusive(t *testing.T) {
	pack := MustParseDate("2026-06-30")
	b := windowFixture(pack, MustParseDate("2026-07-01"), DateExpiry)
	w := Window{Basis: BasisAfterPackDate, Days: 90, Source: "circular", Confirmed: true}

	onTheDay := WindowFor(w, b, MustParseDate("2026-09-28"), "today")
	if onTheDay.State != WindowOpen || onTheDay.DaysLeft != 0 {
		t.Errorf("on the deadline itself the window should still be open with nought days left, got %q / %d", onTheDay.State, onTheDay.DaysLeft)
	}
	dayAfter := WindowFor(w, b, MustParseDate("2026-09-29"), "today")
	if dayAfter.State != WindowClosed || dayAfter.DaysLate != 1 {
		t.Errorf("the day after the deadline should be closed by one day, got %q / %d", dayAfter.State, dayAfter.DaysLate)
	}
}

// TestAClosedWindowIsLoudAndKeepsTheValue: the brief's requirement that a
// return logged after the window closed says the window is closed and why,
// rather than being silently dropped.
func TestAClosedWindowIsLoudAndKeepsTheValue(t *testing.T) {
	pack := MustParseDate("2026-01-31")
	b := windowFixture(pack, MustParseDate("2026-02-10"), DateExpiry)
	v := WindowFor(Window{
		Basis: BasisAfterPackDate, Days: 60,
		Source: "Acme returns circular ACM/RET/07", EffectiveFrom: MustParseDate("2026-01-01"), Confirmed: true,
	}, b, MustParseDate("2026-06-01"), "the day claim C-0001 was lodged")

	if v.State != WindowClosed {
		t.Fatalf("state = %q, want closed", v.State)
	}
	if v.Deadline.String() != "2026-04-01" {
		t.Errorf("deadline = %s, want 2026-04-01", v.Deadline)
	}
	if v.DaysLate != 61 {
		t.Errorf("days late = %d, want 61", v.DaysLate)
	}
	for _, want := range []string{
		"CLAIM WINDOW HAS CLOSED",
		"2026-04-01",
		"within 60 days after the date printed on the pack",
		"ACM/RET/07",
		"the day claim C-0001 was lodged",
		"not dropped",
	} {
		if !strings.Contains(v.Why, want) {
			t.Errorf("the verdict does not mention %q:\n%s", want, v.Why)
		}
	}
}

func TestAWindowThatCannotBeDatedSaysSo(t *testing.T) {
	b := windowFixture(Date{}, MustParseDate("2026-02-10"), DateNonePrinted)
	v := WindowFor(Window{Basis: BasisAfterPackDate, Days: 90, Source: "circular", Confirmed: true}, b,
		MustParseDate("2026-03-01"), "today")
	if v.State != WindowUndatable {
		t.Fatalf("state = %q, want undatable", v.State)
	}
	if !v.Deadline.Zero() {
		t.Errorf("an undatable window produced a deadline of %s", v.Deadline)
	}
	if !v.AtRisk() {
		t.Error("an undatable window is not counted as value at risk")
	}
	if !strings.Contains(v.Why, "no deadline rather than an encouraging one") {
		t.Errorf("the verdict does not explain the refusal: %q", v.Why)
	}
}

func TestAnUnconfirmedWindowIsMarkedOnEveryVerdict(t *testing.T) {
	pack := MustParseDate("2026-06-30")
	b := windowFixture(pack, MustParseDate("2026-07-01"), DateExpiry)
	for _, basis := range []WindowBasis{BasisAfterPackDate, BasisNoWindow} {
		days := 90
		if basis == BasisNoWindow {
			days = 0
		}
		v := WindowFor(Window{Basis: basis, Days: days, Source: "a note", Confirmed: false}, b, pack, "today")
		if !strings.Contains(v.Why, "UNCONFIRMED") {
			t.Errorf("%s with an unconfirmed window did not say so: %q", basis, v.Why)
		}
	}
}

// TestAClaimSnapshotsItsWindow: changing a company's policy today must not
// rewrite the verdict on a claim lodged last month.
func TestAClaimSnapshotsItsWindow(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})

	before := r.WindowForReturn(ret.ID, today)
	if before.State != WindowOpen {
		t.Fatalf("the fixture should start inside the window, got %q: %s", before.State, before.Why)
	}

	// The company tightens its policy to seven days.
	if _, err := r.PutCompany(Company{Code: "ACME", Name: "Acme Foods", Window: confirmedWindow(BasisAfterPackDate, 7)}); err != nil {
		t.Fatal(err)
	}
	after := r.WindowForReturn(ret.ID, today)
	if after.Days != 90 {
		t.Errorf("the claim's window changed to %d days when the company's policy changed; a lodged claim keeps the window it was judged under", after.Days)
	}
	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.Window.Days != 90 {
		t.Errorf("the claim snapshot reads %d days", view.Window.Days)
	}

	// A return NOT on a claim does follow the new policy, which is right: it
	// has not been judged yet.
	fresh := sampleReturn(today)
	fresh.Batch = "B200"
	other := mustAppend(t, r, Entry{Kind: KindReturn, Return: &fresh})
	if got := r.WindowForReturn(other.ID, today); got.Days != 7 {
		t.Errorf("an unclaimed return should be judged on the policy as it stands, got %d days", got.Days)
	}
}

func TestWindowForAMissingCompanyIsUnknown(t *testing.T) {
	r := New()
	if got := r.WindowForReturn("R-0001", Today()); got.State != WindowUnknown {
		t.Errorf("an absent return gave %q, want unknown", got.State)
	}
}
