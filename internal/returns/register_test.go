package returns

import (
	"encoding/json"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// helpers shared by every test in this package
// ---------------------------------------------------------------------------

// confirmedWindow is a window with a source and a tick, so that tests about
// something other than the window are not all blocked by the DRAFT gate.
func confirmedWindow(basis WindowBasis, days int) Window {
	return Window{
		Basis:     basis,
		Days:      days,
		Source:    "test fixture policy note",
		Confirmed: true,
	}
}

// newTestRegister gives a register with one company whose window is confirmed.
func newTestRegister(t *testing.T, w Window) *Register {
	t.Helper()
	r := New()
	r.Business.Name = "Test Distributors"
	if _, err := r.PutCompany(Company{Code: "ACME", Name: "Acme Foods", Window: w}); err != nil {
		t.Fatalf("PutCompany: %v", err)
	}
	return r
}

// sampleReturn is a provable, priced return; the fields a test cares about are
// overwritten by the caller.
func sampleReturn(t Date) ReturnBody {
	return ReturnBody{
		Company:    "ACME",
		Outlet:     "Sri Lakshmi Stores",
		OutletCode: "OUT-1",
		SKU:        "ACME-BISC-200",
		Batch:      "B100",
		DateKind:   DateExpiry,
		PackDate:   t.AddDays(-30),
		ReturnedOn: t.AddDays(-10),
		Reason:     ReasonExpired,
		Condition:  CondExpired,
		Qty:        10,
		Unit:       "pack",
		RateMinor:  2500,
		TaxRateBp:  1800,
		PhotoRef:   "photos/1.jpg",
	}
}

func mustAppend(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	out, err := r.Append(e)
	if err != nil {
		t.Fatalf("Append(%s): %v", e.Kind, err)
	}
	return out
}

func mustReject(t *testing.T, r *Register, e Entry, wantSubstring string) {
	t.Helper()
	_, err := r.Append(e)
	if err == nil {
		t.Fatalf("Append(%s) was accepted; it should have been refused", e.Kind)
	}
	if wantSubstring != "" && !strings.Contains(err.Error(), wantSubstring) {
		t.Fatalf("Append(%s) refused with %q, which does not mention %q", e.Kind, err, wantSubstring)
	}
}

// ---------------------------------------------------------------------------
// the ledger
// ---------------------------------------------------------------------------

func TestAppendSetsItsOwnIDAndStamp(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	got := mustAppend(t, r, Entry{
		ID: "R-9999", RecordedAt: "1999-01-01T00:00:00Z", Kind: KindReturn, Return: &body,
	})
	if got.ID != "R-0001" {
		t.Errorf("id = %q; the register assigns ids, a caller cannot choose one", got.ID)
	}
	if got.RecordedAt == "1999-01-01T00:00:00Z" {
		t.Error("the caller's recording stamp was kept; the recording time is the tool's and nobody else's")
	}
	if day, ok := StampDay(got.RecordedAt); !ok || day != today {
		t.Errorf("recording stamp %q does not resolve to today", got.RecordedAt)
	}
	// Recording time and the asserted event date are separate facts.
	if got.Return.ReturnedOn == day(t, got.RecordedAt) {
		t.Error("the asserted collection date happens to equal the recording day in this fixture; the test cannot tell them apart")
	}
}

func day(t *testing.T, stamp string) Date {
	t.Helper()
	d, _ := StampDay(stamp)
	return d
}

func TestNoBackDatingAndNoFutureDating(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	future := sampleReturn(today)
	future.ReturnedOn = today.AddDays(1)
	mustReject(t, r, Entry{Kind: KindReturn, Return: &future}, "after today")

	ancient := sampleReturn(today)
	ancient.PackDate = today.AddDays(-MaxBackdateDays - 60)
	ancient.ReturnedOn = today.AddDays(-MaxBackdateDays - 1)
	mustReject(t, r, Entry{Kind: KindReturn, Return: &ancient}, "back-date")

	missing := sampleReturn(today)
	missing.ReturnedOn = Date{}
	mustReject(t, r, Entry{Kind: KindReturn, Return: &missing}, "required")
}

func TestCorrectionIsANewEntryAndNeedsAReason(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	first := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	fixed := body
	fixed.Qty = 8
	mustReject(t, r, Entry{Kind: KindReturn, Supersedes: first.ID, Return: &fixed}, "must say why")

	second := mustAppend(t, r, Entry{
		Kind: KindReturn, Supersedes: first.ID, Return: &fixed,
		Reason: "recount on the dock: eight packs, not ten",
	})

	if len(r.Entries) != 2 {
		t.Fatalf("the ledger has %d entries; a correction adds one, it does not replace one", len(r.Entries))
	}
	if original, ok := r.Entry(first.ID); !ok || original.Return.Qty != 10 {
		t.Error("the original entry was changed; the ledger is append-only and the original must stay readable")
	}
	if r.LiveVersion(first.ID) != second.ID {
		t.Errorf("LiveVersion(%s) = %s, want %s", first.ID, r.LiveVersion(first.ID), second.ID)
	}
	if got := r.Lineage(second.ID); len(got) != 2 || got[0] != first.ID || got[1] != second.ID {
		t.Errorf("Lineage = %v, want [%s %s]", got, first.ID, second.ID)
	}
	if r.Live(first.ID) {
		t.Error("the superseded entry still reads as live")
	}

	// No forking: a second correction of the same original is refused and
	// pointed at the live version instead.
	third := fixed
	third.Qty = 9
	mustReject(t, r, Entry{Kind: KindReturn, Supersedes: first.ID, Return: &third, Reason: "again"}, "already been superseded")
}

func TestLedgerHasNoEditAndNoDeletePath(t *testing.T) {
	// There is no Update, no Delete and no Remove on the ledger: the only
	// mutation is Append. This test exists so that adding one breaks a build.
	var r any = New()
	type mutators interface {
		Update(Entry) error
	}
	if _, ok := r.(mutators); ok {
		t.Fatal("the register has grown an Update method; the ledger is append-only")
	}
	type deleters interface {
		Delete(string) error
	}
	if _, ok := r.(deleters); ok {
		t.Fatal("the register has grown a Delete method; the ledger is append-only")
	}
}

func TestReturnValidation(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	unknown := sampleReturn(today)
	unknown.Company = "NOBODY"
	mustReject(t, r, Entry{Kind: KindReturn, Return: &unknown}, "not a company on this register")

	noOutlet := sampleReturn(today)
	noOutlet.Outlet = ""
	mustReject(t, r, Entry{Kind: KindReturn, Return: &noOutlet}, "outlet")

	noSKU := sampleReturn(today)
	noSKU.SKU = ""
	mustReject(t, r, Entry{Kind: KindReturn, Return: &noSKU}, "SKU")

	zero := sampleReturn(today)
	zero.Qty = 0
	mustReject(t, r, Entry{Kind: KindReturn, Return: &zero}, "is not a return")

	// A date kind and a date must agree with each other.
	noDate := sampleReturn(today)
	noDate.PackDate = Date{}
	mustReject(t, r, Entry{Kind: KindReturn, Return: &noDate}, "that date is required")

	nonePrinted := sampleReturn(today)
	nonePrinted.DateKind = DateNonePrinted
	mustReject(t, r, Entry{Kind: KindReturn, Return: &nonePrinted}, "no printed date")

	// Expired, but the printed date had not passed when it was collected: one
	// of the two is a typo and which one changes whether it may be sold.
	contradiction := sampleReturn(today)
	contradiction.PackDate = today.AddDays(30)
	mustReject(t, r, Entry{Kind: KindReturn, Return: &contradiction}, "check which of the two is wrong")

	badEnum := sampleReturn(today)
	badEnum.Condition = "fine"
	mustReject(t, r, Entry{Kind: KindReturn, Return: &badEnum}, "not a condition")

	// An empty condition must never be accepted and quietly treated as
	// saleable — this is the <option> with no value= trap.
	emptyEnum := sampleReturn(today)
	emptyEnum.Condition = ""
	mustReject(t, r, Entry{Kind: KindReturn, Return: &emptyEnum}, "not a condition")

	labelAsValue := sampleReturn(today)
	labelAsValue.Condition = Condition("— choose —")
	mustReject(t, r, Entry{Kind: KindReturn, Return: &labelAsValue}, "not a condition")
}

// ---------------------------------------------------------------------------
// proof
// ---------------------------------------------------------------------------

func TestAReturnWithNoBatchIsUnprovable(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	noBatch := sampleReturn(today)
	noBatch.Batch = ""
	entry := mustAppend(t, r, Entry{Kind: KindReturn, Return: &noBatch})

	p := r.ProofOf(entry.ID)
	if p.Provable {
		t.Fatal("a return with no batch recorded reads as provable; the missing batch is exactly why claims get written off")
	}
	if !strings.Contains(p.Why, "UNPROVABLE") {
		t.Errorf("the reason does not say unprovable: %q", p.Why)
	}
	if !strings.Contains(strings.Join(p.Missing, " "), "batch") {
		t.Errorf("the missing list does not name the batch: %v", p.Missing)
	}

	// And it cannot go on a claim at all.
	mustReject(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{entry.ID},
	}}, "cannot go on a claim")
}

func TestPhotoMissingIsWeakNotUnprovable(t *testing.T) {
	today := Today()
	body := sampleReturn(today)
	body.PhotoRef = ""
	p := ProofOfReturn(body)
	if !p.Provable {
		t.Error("a missing photograph should weaken a claim, not make it unprovable: the batch and the date are the proof")
	}
	if len(p.Weak) == 0 {
		t.Error("a missing photograph reference should still be reported")
	}
}

// ---------------------------------------------------------------------------
// companies
// ---------------------------------------------------------------------------

func TestACompanyStartsWithNoWindow(t *testing.T) {
	r := New()
	c, err := r.PutCompany(Company{Code: "fresh", Name: "Fresh Foods"})
	if err != nil {
		t.Fatalf("PutCompany: %v", err)
	}
	if c.Code != "FRESH" {
		t.Errorf("code = %q, want FRESH", c.Code)
	}
	if c.Window.Basis != BasisNotRecorded {
		t.Errorf("a new company's window basis = %q; this tool ships no claim window", c.Window.Basis)
	}
	if c.Window.Confirmed {
		t.Error("an unrecorded window reads as confirmed; nothing can be confirmed that was never recorded")
	}
}

func TestWindowNeedsASourceAndSensibleDays(t *testing.T) {
	r := New()
	if _, err := r.PutCompany(Company{Code: "A", Name: "A", Window: Window{Basis: BasisAfterPackDate, Days: 90}}); err == nil {
		t.Error("a window with no source was accepted; the source is printed next to every deadline it produces")
	}
	if _, err := r.PutCompany(Company{Code: "A", Name: "A", Window: Window{Basis: BasisAfterPackDate, Days: 0, Source: "x"}}); err == nil {
		t.Error("a window of nought days was accepted")
	}
	if _, err := r.PutCompany(Company{Code: "A", Name: "A", Window: Window{Basis: BasisAfterPackDate, Days: MaxWindowDays + 1, Source: "x"}}); err == nil {
		t.Error("a ten-year-plus window was accepted")
	}
	if _, err := r.PutCompany(Company{Code: "A", Name: "A", Window: Window{Basis: BasisNoWindow}}); err == nil {
		t.Error("\"this company has no window\" was accepted with no source; that is a positive claim about their policy")
	}
	if _, err := r.PutCompany(Company{Code: "A B", Name: "A", Window: Window{Basis: BasisNotRecorded}}); err == nil {
		t.Error("a company code with a space in it was accepted")
	}
	if _, err := r.PutCompany(Company{Code: "A", Name: "A", Window: Window{Basis: "whenever"}}); err == nil {
		t.Error("an unknown window basis was accepted")
	}
}

func TestCompanyWithLedgerEntriesCannotBeRemoved(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	if err := r.RemoveCompany("ACME"); err == nil {
		t.Error("a company with returns on the append-only ledger was removed, orphaning them")
	}
	if _, err := r.PutCompany(Company{Code: "GONE", Name: "Gone"}); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveCompany("GONE"); err != nil {
		t.Errorf("a company with nothing on the ledger should be removable: %v", err)
	}
}

// ---------------------------------------------------------------------------
// round trip
// ---------------------------------------------------------------------------

func TestRegisterSurvivesAJSONRoundTrip(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	first := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	fixed := body
	fixed.Qty = 8
	mustAppend(t, r, Entry{Kind: KindReturn, Supersedes: first.ID, Return: &fixed, Reason: "recount"})

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()

	if len(back.Entries) != len(r.Entries) {
		t.Fatalf("reloaded %d entries, wrote %d", len(back.Entries), len(r.Entries))
	}
	if back.LiveVersion(first.ID) != r.LiveVersion(first.ID) {
		t.Error("the correction chain did not survive the round trip")
	}
	// A reloaded register must not reuse an id.
	next := mustAppend(t, back, Entry{Kind: KindReturn, Return: &body})
	if _, clash := r.Entry(next.ID); clash {
		t.Errorf("a reloaded register handed out %s again", next.ID)
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	raw := `{"business":{},"companies":[{"code":" acme ","name":"Acme"}],"entries":[]}`
	r := New()
	if err := json.Unmarshal([]byte(raw), r); err != nil {
		t.Fatal(err)
	}
	r.Normalise()
	c, ok := r.Company("ACME")
	if !ok {
		t.Fatal("a code with stray spaces was not normalised")
	}
	if c.Window.Basis != BasisNotRecorded {
		t.Errorf("a company with no window in the file came back with basis %q", c.Window.Basis)
	}
	if r.Business.Currency != INR {
		t.Errorf("currency defaulted to %q", r.Business.Currency)
	}
}
