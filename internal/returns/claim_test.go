package returns

import (
	"strings"
	"testing"
)

// TestTheFourStatesInOrder walks a return through every transition and checks
// that each one is a distinct, named state — not a two-state "sent / settled".
func TestTheFourStatesInOrder(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today) // 10 packs at 25.00, 18% -> 250.00 + 45.00 = 295.00
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	// 1. logged
	row, _ := r.RowFor(ret.ID, today)
	if row.State != StateLogged {
		t.Fatalf("a return on no claim reads %q, want logged", row.State)
	}
	if row.ClaimID != "" {
		t.Errorf("a logged return names claim %q", row.ClaimID)
	}

	// 2. claimed
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-5), DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})
	row, _ = r.RowFor(ret.ID, today)
	if row.State != StateClaimed {
		t.Fatalf("after lodging, the return reads %q, want claimed", row.State)
	}
	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.State != StateClaimed {
		t.Fatalf("the claim reads %q, want claimed", view.State)
	}
	if view.ClaimedTotalMinor != 29500 {
		t.Fatalf("claimed total = %d minor units, want 29500", view.ClaimedTotalMinor)
	}
	if view.OpenMinor != 29500 || view.DaysOutstanding != 5 {
		t.Errorf("an unanswered claim should be fully open and five days old, got open=%d days=%d", view.OpenMinor, view.DaysOutstanding)
	}
	if !containsSubstring(view.Flags, "NO CREDIT NOTE RECEIVED") {
		t.Errorf("an unanswered claim does not say so: %v", view.Flags)
	}

	// 3. credit note received
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "ACM/CN/1",
		CNDate: today.AddDays(-1), TaxCredit: true, TaxableMinor: 25000, TaxMinor: 4500,
	}})
	view, _ = r.ClaimViewOf(claim.ID, today)
	if view.State != StateCreditNote {
		t.Fatalf("after a full credit note the claim reads %q", view.State)
	}
	if view.OpenMinor != 0 {
		t.Errorf("a fully credited claim is still open by %d", view.OpenMinor)
	}
	if view.DaysOutstanding != 0 {
		t.Errorf("a settled claim is still ageing at %d days", view.DaysOutstanding)
	}
	row, _ = r.RowFor(ret.ID, today)
	if row.State != StateCreditNote {
		t.Errorf("the return reads %q after its claim was credited", row.State)
	}

	// 4. rejected — a separate claim, refused outright
	other := sampleReturn(today)
	other.Batch = "B200"
	ret2 := mustAppend(t, r, Entry{Kind: KindReturn, Return: &other})
	claim2 := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-3), DocNo: "DN/2", ReturnIDs: []string{ret2.ID},
	}})
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim2.ID, Outcome: OutcomeRejected, RejectedMinor: 29500,
	}, Reason: "batch not traced to any despatch of ours"})
	view2, _ := r.ClaimViewOf(claim2.ID, today)
	if view2.State != StateRejected {
		t.Fatalf("a claim refused in full reads %q, want rejected", view2.State)
	}
	if view2.OpenMinor != 0 {
		t.Errorf("a fully rejected claim is still open by %d", view2.OpenMinor)
	}

	// All four states are distinct values, and the summary counts them apart.
	s := r.Summarise(today)
	if s.Counts[StateCreditNote] != 1 || s.Counts[StateRejected] != 1 {
		t.Errorf("the summary does not count the states apart: %v", s.Counts)
	}
}

// TestAPartCreditedClaimStaysOpen is the case the four states exist for: money
// came back, but not all of it, and the balance must keep ageing.
func TestAPartCreditedClaimStaysOpen(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	a := sampleReturn(today) // 29500
	a.PackDate = today.AddDays(-60)
	a.ReturnedOn = today.AddDays(-45)
	b := a
	b.Batch = "B200"
	b.Qty = 20 // 500.00 + 90.00 = 590.00
	retA := mustAppend(t, r, Entry{Kind: KindReturn, Return: &a})
	retB := mustAppend(t, r, Entry{Kind: KindReturn, Return: &b})

	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-40), DocNo: "DN/7", ReturnIDs: []string{retA.ID, retB.ID},
	}})
	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.ClaimedTotalMinor != 29500+59000 {
		t.Fatalf("claimed total = %d, want %d", view.ClaimedTotalMinor, 29500+59000)
	}

	// The company credits only the first line.
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "ACM/CN/9",
		CNDate: today.AddDays(-10), TaxCredit: true, TaxableMinor: 25000, TaxMinor: 4500,
	}})

	view, _ = r.ClaimViewOf(claim.ID, today)
	if view.State != StateCreditNote {
		t.Fatalf("state = %q", view.State)
	}
	if view.OpenMinor != 59000 {
		t.Fatalf("balance still open = %d, want 59000 — a part credit is not a settlement", view.OpenMinor)
	}
	if view.DaysOutstanding != 40 {
		t.Errorf("days outstanding = %d, want 40: the balance keeps ageing from the day the claim was lodged", view.DaysOutstanding)
	}
	if view.AgeBand != "31-60 days" {
		t.Errorf("age band = %q", view.AgeBand)
	}
	if !containsSubstring(view.Flags, "PART-CREDITED AND STILL OPEN") {
		t.Fatalf("a part-credited claim does not say the balance is open: %v", view.Flags)
	}
	if !containsSubstring(view.Flags, "590.00") {
		t.Errorf("the open balance is not named in the flag: %v", view.Flags)
	}

	s := r.Summarise(today)
	if s.OpenMinor != 59000 {
		t.Errorf("the summary's open total = %d, want 59000", s.OpenMinor)
	}
	if s.Ageing[1].Band != "31-60 days" || s.Ageing[1].OpenMinor != 59000 {
		t.Errorf("the ageing buckets do not carry the open balance: %+v", s.Ageing)
	}
}

// TestAPartRejectedClaimKeepsTheBalanceOpen: the company refuses part and says
// nothing about the rest. That is not a rejection and not a settlement.
func TestAPartRejectedClaimKeepsTheBalanceOpen(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	body.PackDate = today.AddDays(-40)
	body.ReturnedOn = today.AddDays(-25)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-20), DocNo: "DN/8", ReturnIDs: []string{ret.ID},
	}})
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeRejected, RejectedMinor: 9500,
	}, Reason: "handling deduction"})

	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.State != StateClaimed {
		t.Fatalf("a part rejection with nothing credited reads %q; it is still awaiting the balance", view.State)
	}
	if view.OpenMinor != 29500-9500 {
		t.Errorf("open = %d, want %d", view.OpenMinor, 29500-9500)
	}
	if !containsSubstring(view.Flags, "PART-REJECTED, BALANCE STILL OPEN") {
		t.Errorf("flags do not say the balance is open: %v", view.Flags)
	}
}

func TestOverCreditingIsFlaggedNotAbsorbed(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-2), DocNo: "DN/9", ReturnIDs: []string{ret.ID},
	}})
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "CN/X", CNDate: today, TaxableMinor: 40000, TaxMinor: 0,
	}})
	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.OverCreditedMinor != 40000-29500 {
		t.Fatalf("over-credit = %d, want %d", view.OverCreditedMinor, 40000-29500)
	}
	if view.OpenMinor != 0 {
		t.Errorf("open = %d; an over-credit is not a negative balance", view.OpenMinor)
	}
	if !containsSubstring(view.Flags, "OVER-CREDITED") {
		t.Errorf("an over-credit was absorbed silently: %v", view.Flags)
	}
}

// TestClaimTotalsAreReplayedNotStored: correcting a line changes the claim
// total, because the total is derived from the lines every time.
func TestClaimTotalsAreReplayedNotStored(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})

	before, _ := r.ClaimViewOf(claim.ID, today)
	if before.ClaimedTotalMinor != 29500 {
		t.Fatalf("before = %d", before.ClaimedTotalMinor)
	}

	fixed := body
	fixed.Qty = 4
	mustAppend(t, r, Entry{Kind: KindReturn, Supersedes: ret.ID, Return: &fixed, Reason: "recount: four packs"})

	after, _ := r.ClaimViewOf(claim.ID, today)
	if after.ClaimedTotalMinor != 11800 {
		t.Fatalf("after the correction the claim total is %d, want 11800 — the total must be replayed from the live lines", after.ClaimedTotalMinor)
	}
	if len(after.Lines) != 1 || after.Lines[0].ReturnID == ret.ID {
		t.Errorf("the claim line did not follow the correction: %+v", after.Lines)
	}

	// The claim entry itself holds no total to go stale.
	entry, _ := r.Entry(claim.ID)
	if entry.Claim == nil || len(entry.Claim.ReturnIDs) != 1 {
		t.Fatal("the stored claim should hold return ids and nothing else")
	}
}

// TestEveryClaimFigureNamesItsReturnsAndWindow is trap 10: no bare number.
func TestEveryClaimFigureNamesItsReturnsAndWindow(t *testing.T) {
	today := Today()
	w := Window{Basis: BasisAfterPackDate, Days: 90, Source: "Acme circular ACM/RET/07", Confirmed: true}
	r := newTestRegister(t, w)
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})

	view, _ := r.ClaimViewOf(claim.ID, today)
	if len(view.Lines) != 1 {
		t.Fatalf("the claim shows %d lines", len(view.Lines))
	}
	line := view.Lines[0]
	if line.ReturnID != ret.ID {
		t.Errorf("the line does not name its return")
	}
	if line.Value.TotalMinor+0 != view.ClaimedTotalMinor {
		t.Errorf("the lines do not add up to the total")
	}
	if line.Window.Source != "Acme circular ACM/RET/07" {
		t.Errorf("the line's window does not carry its source: %q", line.Window.Source)
	}
	if view.Window.Source != "Acme circular ACM/RET/07" || view.Window.Days != 90 {
		t.Errorf("the claim does not carry the window it was judged under: %+v", view.Window)
	}
	if view.Draft {
		t.Error("a confirmed window produced a DRAFT claim")
	}
}

// TestAClaimCannotBeLodgedAgainstAnUnconfirmedWindow is trap 3's structural
// block.
func TestAClaimCannotBeLodgedAgainstAnUnconfirmedWindow(t *testing.T) {
	today := Today()
	r := New()
	if _, err := r.PutCompany(Company{Code: "ACME", Name: "Acme Foods", Window: Window{
		Basis: BasisAfterPackDate, Days: 90, Source: "something somebody said", Confirmed: false,
	}}); err != nil {
		t.Fatal(err)
	}
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}}, "has not been confirmed")

	// And a company with no window at all is likewise blocked.
	if _, err := r.PutCompany(Company{Code: "ACME", Name: "Acme Foods"}); err != nil {
		t.Fatal(err)
	}
	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}}, "has not been confirmed")

	s := r.Summarise(today)
	if len(s.DraftCompanies) != 1 || s.DraftCompanies[0] != "ACME" {
		t.Errorf("the summary does not name the unconfirmed company: %v", s.DraftCompanies)
	}
}

// TestAReturnPastTheWindowIsClaimableAndLoud: the brief's requirement that a
// late return is not silently dropped.
func TestAReturnPastTheWindowIsClaimableAndLoud(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 30))
	body := sampleReturn(today)
	body.PackDate = today.AddDays(-200)
	body.ReturnedOn = today.AddDays(-150)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	row, _ := r.RowFor(ret.ID, today)
	if row.Window.State != WindowClosed {
		t.Fatalf("window state = %q, want closed", row.Window.State)
	}
	if row.Window.DaysLate != 170 {
		t.Errorf("days late = %d, want 170", row.Window.DaysLate)
	}

	// It can still be claimed. The claim says what it is carrying.
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/LATE", ReturnIDs: []string{ret.ID},
	}})
	view, _ := r.ClaimViewOf(claim.ID, today)
	if view.AtRiskMinor != 29500 {
		t.Errorf("value at risk = %d, want the whole claim", view.AtRiskMinor)
	}
	if !containsSubstring(view.Flags, "claim window had closed") {
		t.Errorf("the claim does not flag the closed window: %v", view.Flags)
	}
	if view.ClaimedTotalMinor != 29500 {
		t.Errorf("the late line was dropped from the total: %d", view.ClaimedTotalMinor)
	}

	s := r.Summarise(today)
	if s.WindowClosedCount != 1 || s.WindowClosedMinor != 29500 {
		t.Errorf("the summary does not carry the closed-window value: %d / %d", s.WindowClosedCount, s.WindowClosedMinor)
	}
	if !alertsMention(s.Alerts, "past their company's claim window") {
		t.Errorf("no alert about the closed window: %+v", s.Alerts)
	}
}

func TestClaimValidation(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "", ReturnIDs: []string{ret.ID},
	}}, "claim number is required")

	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{},
	}}, "claims nothing")

	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID, ret.ID},
	}}, "twice")

	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-20), DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}}, "after this claim was lodged")

	// Two companies' stock cannot share a claim.
	if _, err := r.PutCompany(Company{Code: "OTHER", Name: "Other", Window: confirmedWindow(BasisAfterPackDate, 90)}); err != nil {
		t.Fatal(err)
	}
	foreign := sampleReturn(today)
	foreign.Company = "OTHER"
	foreign.Batch = "B300"
	ret2 := mustAppend(t, r, Entry{Kind: KindReturn, Return: &foreign})
	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID, ret2.ID},
	}}, "a claim goes to one company")

	// And the same return cannot sit on two live claims.
	mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})
	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/2", ReturnIDs: []string{ret.ID},
	}}, "already on claim")
}

func TestSettlementValidation(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-2), DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: "C-9999", Outcome: OutcomeCreditNote, CNNumber: "x", CNDate: today, TaxableMinor: 1,
	}}, "no claim")

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "", CNDate: today, TaxableMinor: 1,
	}}, "credit-note number is required")

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "x", CNDate: today.AddDays(-30), TaxableMinor: 1,
	}}, "before the claim was lodged")

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "x", CNDate: today,
	}}, "credit note for nothing")

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeRejected, RejectedMinor: 100,
	}}, "reason for refusing is required")

	mustReject(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: "ignored", RejectedMinor: 100,
	}, Reason: "x"}, "not a settlement outcome")
}

// TestWithdrawingAClaimReleasesItsReturns: a withdrawal is a correction, and
// the returns go back to logged rather than disappearing.
func TestWithdrawingAClaimReleasesItsReturns(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})

	withdrawn := *claim.Claim
	withdrawn.Withdrawn = true
	mustAppend(t, r, Entry{Kind: KindClaim, Supersedes: claim.ID, Claim: &withdrawn,
		Reason: "company asked for it on their own portal format instead"})

	row, _ := r.RowFor(ret.ID, today)
	if row.State != StateLogged {
		t.Fatalf("after the claim was withdrawn the return reads %q, want logged", row.State)
	}
	if r.ClaimOf(ret.ID) != "" {
		t.Error("the withdrawn claim still owns the return")
	}
	// The original claim and its reason stay on the ledger.
	if e, ok := r.Entry(claim.ID); !ok || e.Claim.Withdrawn {
		t.Error("the original claim entry was changed instead of superseded")
	}
	s := r.Summarise(today)
	if s.ClaimedMinor != 0 {
		t.Errorf("a withdrawn claim still counts %d as claimed", s.ClaimedMinor)
	}
}

// TestAnEmptyRegisterDoesNotReadAsAllClear is trap 11, the dangerous one.
func TestAnEmptyRegisterDoesNotReadAsAllClear(t *testing.T) {
	s := New().Summarise(Today())
	if !s.Empty {
		t.Error("an empty register does not report itself as empty")
	}
	if len(s.Alerts) == 0 {
		t.Fatal("an empty register produced no alerts at all; a board of no rows reads as nothing outstanding")
	}
	if !alertsMention(s.Alerts, "EMPTY register, not a clean one") {
		t.Errorf("the alerts do not say the register is empty rather than clear: %+v", s.Alerts)
	}
	if !alertsMention(s.Alerts, "ships no window and will not guess one") {
		t.Errorf("the alerts do not say no company is recorded: %+v", s.Alerts)
	}
}

func TestClaimableNamesWhatItRefuses(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	good := sampleReturn(today)
	bad := sampleReturn(today)
	bad.Batch = ""
	retGood := mustAppend(t, r, Entry{Kind: KindReturn, Return: &good})
	retBad := mustAppend(t, r, Entry{Kind: KindReturn, Return: &bad})

	c := r.ClaimableFor("ACME", today)
	if len(c.Ready) != 1 || c.Ready[0].ID != retGood.ID {
		t.Errorf("ready = %+v", c.Ready)
	}
	if len(c.Blocked) != 1 || c.Blocked[0].ID != retBad.ID {
		t.Fatalf("blocked = %+v; a return that cannot be claimed must appear, with its reason", c.Blocked)
	}
	if !strings.Contains(c.Why[retBad.ID], "UNPROVABLE") {
		t.Errorf("the blocked return has no reason: %q", c.Why[retBad.ID])
	}
	if c.ReadyMinor != 29500 || c.BlockedMinor != 29500 {
		t.Errorf("the money is not split between ready and blocked: %d / %d", c.ReadyMinor, c.BlockedMinor)
	}
}

func TestBoardPutsTheWorstFirst(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	fine := sampleReturn(today)
	fine.Condition = CondSaleable
	fine.Reason = ReasonRangeChange
	fine.PackDate = today.AddDays(120)
	mustAppend(t, r, Entry{Kind: KindReturn, Return: &fine})

	unprovable := sampleReturn(today)
	unprovable.Batch = ""
	mustAppend(t, r, Entry{Kind: KindReturn, Return: &unprovable})

	rows := r.Board(today)
	if len(rows) != 2 {
		t.Fatalf("board has %d rows", len(rows))
	}
	if rows[0].Proof.Provable {
		t.Error("the board does not put the unprovable return first")
	}
}

// ---------------------------------------------------------------------------

func containsSubstring(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func alertsMention(alerts []Alert, want string) bool {
	for _, a := range alerts {
		if strings.Contains(a.Text, want) {
			return true
		}
	}
	return false
}
