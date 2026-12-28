package returns

import (
	"strings"
	"testing"
)

// TestTheWorkedExampleShowsTheFiveExpensiveSituations loads the example and
// checks that each of the five things it exists to demonstrate is actually
// demonstrated. If the example stops showing one of them it has stopped
// teaching, and this test is how that is noticed.
func TestTheWorkedExampleShowsTheFiveExpensiveSituations(t *testing.T) {
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatalf("LoadExample: %v", err)
	}
	today := Today()
	rows := r.Board(today)
	if len(rows) != 6 {
		t.Fatalf("the example has %d live returns, expected 6", len(rows))
	}

	var unprovable, closed, unknown, quarantinedAfterCorrection int
	for _, row := range rows {
		if !row.Proof.Provable {
			unprovable++
		}
		switch row.Window.State {
		case WindowClosed:
			closed++
		case WindowUnknown, WindowUndatable:
			unknown++
		}
		if row.Corrects != "" && row.Disposition.State == DispQuarantined {
			quarantinedAfterCorrection++
		}
	}
	if unprovable != 1 {
		t.Errorf("%d unprovable returns in the example, want exactly 1 (the missing batch)", unprovable)
	}
	if closed != 1 {
		t.Errorf("%d closed windows in the example, want exactly 1", closed)
	}
	if unknown != 1 {
		t.Errorf("%d unknown windows in the example, want exactly 1 (the company with no policy recorded)", unknown)
	}
	if quarantinedAfterCorrection != 1 {
		t.Errorf("%d corrected-but-still-quarantined returns, want exactly 1 — the food-safety line is the point of the example", quarantinedAfterCorrection)
	}

	// A claim credited in part, with the balance still open.
	var partCredited int
	for _, view := range r.ClaimBoard(today) {
		if view.State == StateCreditNote && view.OpenMinor > 0 {
			partCredited++
		}
	}
	if partCredited != 1 {
		t.Errorf("%d part-credited claims in the example, want exactly 1", partCredited)
	}

	// All four states appear.
	s := r.Summarise(today)
	for _, state := range AllClaimStates() {
		if s.Counts[state] == 0 {
			t.Errorf("the worked example never reaches the %q state, so the screen that shows it is untested by eye", state)
		}
	}
}

// TestTheWorkedExampleNeverLooksLikeRealPolicy: a demo window is a made-up
// window, and the source field that is printed next to every deadline has to
// say so, because that field is the only thing standing between a demo figure
// and somebody treating it as a default.
func TestTheWorkedExampleNeverLooksLikeRealPolicy(t *testing.T) {
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Companies {
		if c.Window.Basis == BasisNotRecorded {
			continue
		}
		if !strings.Contains(strings.ToUpper(c.Window.Source), "FICTIONAL") {
			t.Errorf("company %s ships a window sourced %q, which does not say it is made up", c.Code, c.Window.Source)
		}
		if !strings.Contains(c.Name, "fictional") {
			t.Errorf("company %s is named %q, which could be mistaken for a real principal", c.Code, c.Name)
		}
	}
	if !strings.Contains(r.Business.Name, "worked example") {
		t.Errorf("the example business is named %q", r.Business.Name)
	}
}

func TestTheWorkedExampleOnlyLoadsOnce(t *testing.T) {
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatal(err)
	}
	if err := r.LoadExample(); err == nil {
		t.Error("the worked example loaded on top of real data")
	}
}

// TestTheWorkedExampleSurvivesAReplay: the derived figures come out the same
// when the ledger is reloaded, which is the whole claim behind "nothing is
// stored".
func TestTheWorkedExampleSurvivesAReplay(t *testing.T) {
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatal(err)
	}
	today := Today()
	before := r.Summarise(today)
	again := replay(t, r).Summarise(today)

	if before.OpenMinor != again.OpenMinor || before.ClaimedMinor != again.ClaimedMinor ||
		before.CreditedMinor != again.CreditedMinor || before.RejectedMinor != again.RejectedMinor {
		t.Fatalf("a replay of the same ledger gave different money:\n%+v\n%+v", before, again)
	}
	if before.UnprovableMinor != again.UnprovableMinor || before.WindowClosedMinor != again.WindowClosedMinor {
		t.Error("a replay gave different at-risk figures")
	}
}

// TestTheWorkedExampleUsesTodaysPackagedFoodRate pins the figures the docs page
// prints: the example's foods are 5% GST from 22 September 2025, and its stock
// is all dated after that day.
func TestTheWorkedExampleUsesTodaysPackagedFoodRate(t *testing.T) {
	r := New()
	if err := r.LoadExample(); err != nil {
		t.Fatal(err)
	}
	for _, row := range r.Board(Today()) {
		if row.Value.TaxRateBp != 500 {
			t.Errorf("%s is taxed at %d bp in the example, want 500", row.ID, row.Value.TaxRateBp)
		}
	}
	var found bool
	for _, view := range r.ClaimBoard(Today()) {
		if view.State == StateCreditNote && view.OpenMinor > 0 {
			found = true
			if view.ClaimedTotalMinor != 182700 || view.OpenMinor != 119700 {
				t.Errorf("part-credited claim: claimed %d open %d, want 182700 and 119700 as the docs page prints", view.ClaimedTotalMinor, view.OpenMinor)
			}
		}
	}
	if !found {
		t.Fatal("no part-credited claim in the example")
	}
}
