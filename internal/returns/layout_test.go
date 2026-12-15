package returns

import (
	"strings"
	"testing"
)

// claimFixture builds a register with one claim, for the document tests.
func claimFixture(t *testing.T, confirmed bool) (*Register, string, Date) {
	t.Helper()
	today := Today()
	r := New()
	r.Business = Business{Name: "Test Distributors", TaxID: "29AAAAA0000A1Z5", Address: "Godown 3", Currency: INR}
	if _, err := r.PutCompany(Company{
		Code: "ACME", Name: "Acme Foods", TaxID: "29BBBBB0000B1Z5", Desk: "claims@example",
		Window: Window{Basis: BasisAfterPackDate, Days: 90, Source: "Acme circular ACM/RET/07", Confirmed: confirmed},
	}); err != nil {
		t.Fatal(err)
	}
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	if !confirmed {
		return r, ret.ID, today
	}
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/2026/014", ReturnIDs: []string{ret.ID},
	}})
	return r, claim.ID, today
}

func render(t *testing.T, r *Register, kind DocumentKind, id string, asOf Date) string {
	t.Helper()
	var b strings.Builder
	if err := r.WriteDocument(&b, kind, id, asOf); err != nil {
		t.Fatalf("WriteDocument(%s): %v", kind, err)
	}
	return b.String()
}

// flat collapses the fixed-width document's line breaks so a test can assert on
// a sentence the layout wrapped across two lines.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// TestEveryDocumentDisclosesItsOwnLayout is trap 2: the layout is this tool's
// own and must say so on its own face, every time.
func TestEveryDocumentDisclosesItsOwnLayout(t *testing.T) {
	r, claimID, today := claimFixture(t, true)
	for _, kind := range []DocumentKind{DocDebitNote, DocGatePass} {
		out := flat(render(t, r, kind, claimID, today))
		if !strings.Contains(out, "this tool's own working layout") {
			t.Errorf("%s does not disclose that the layout is this tool's own:\n%s", kind, out)
		}
		if !strings.Contains(out, "NOT a prescribed form") {
			t.Errorf("%s does not say it is not a prescribed form", kind)
		}
		if !strings.Contains(out, "section 34 of the CGST Act, 2017") {
			t.Errorf("%s does not point at the real provision", kind)
		}
		// Nothing invented: no form number, no time limit, no rate asserted.
		for _, forbidden := range []string{"Form GSTR", "within 30 days of", "GST Form"} {
			if strings.Contains(out, forbidden) {
				t.Errorf("%s asserts %q, which this tool cannot source", kind, forbidden)
			}
		}
		if !strings.Contains(out, "CHECK CURRENT RULES") {
			t.Errorf("%s does not label the unsourced credit-note time limit:\n%s", kind, out)
		}
	}
}

func TestLayoutDisclosureIsOneString(t *testing.T) {
	// The disclosure wording is a single constant so the UI, the README and
	// the documents cannot drift apart.
	if !strings.Contains(LayoutDisclosure, "NOT a prescribed form") {
		t.Error("LayoutDisclosure does not carry the disclaimer")
	}
	r, claimID, today := claimFixture(t, true)
	out := flat(render(t, r, DocDebitNote, claimID, today))
	if !strings.Contains(out, LayoutDisclosure) {
		t.Error("the document does not print the shared disclosure constant")
	}
}

// TestAnUnconfirmedWindowStampsTheDocumentDraft is trap 3's structural block,
// seen from the paper side. A claim cannot even be lodged without a confirmed
// window, so this exercises a claim whose stored snapshot is unconfirmed.
func TestAnUnconfirmedWindowStampsTheDocumentDraft(t *testing.T) {
	today := Today()
	r, claimID, _ := claimFixture(t, true)

	// A lodged claim always carries a confirmed snapshot, because Append
	// refuses one that does not. This builds the state a data file would be in
	// if somebody had hand-edited the confirmation out of it: the document must
	// still refuse to look final.
	view, _ := r.ClaimViewOf(claimID, today)
	if view.Draft {
		t.Fatal("the confirmed fixture should not be a draft")
	}

	unconfirmed := New()
	unconfirmed.Business = r.Business
	unconfirmed.Companies = append([]Company{}, r.Companies...)
	unconfirmed.Entries = append([]Entry{}, r.Entries...)
	unconfirmed.Counters = map[Kind]int{}
	for i := range unconfirmed.Entries {
		if unconfirmed.Entries[i].Claim != nil {
			w := unconfirmed.Entries[i].Claim.AppliedWindow
			w.Confirmed = false
			unconfirmed.Entries[i].Claim.AppliedWindow = w
		}
	}
	unconfirmed.Normalise()

	out := render(t, unconfirmed, DocDebitNote, claimID, today)
	if !strings.Contains(out, "D R A F T") {
		t.Fatalf("an unconfirmed window did not stamp the document DRAFT:\n%s", out)
	}
	if !strings.Contains(out, "DO NOT SEND") {
		t.Error("the draft stamp does not tell the operator not to send it")
	}
}

// TestTheDebitNoteNamesItsReturnsAndWindow is trap 10 on the printed document.
func TestTheDebitNoteNamesItsReturnsAndWindow(t *testing.T) {
	r, claimID, today := claimFixture(t, true)
	out := flat(render(t, r, DocDebitNote, claimID, today))

	for _, want := range []string{
		"R-0001",                      // the return behind the figure
		"B100",                        // its batch
		"Sri Lakshmi Stores",          // the outlet
		"ACM/RET/07",                  // the window's source
		"within 90 days after",        // the window's basis in words
		"DN/2026/014",                 // our own reference
		"295.00",                      // the total, in major units
		"half rounded away from zero", // the rounding rule
		"whole number of paise",       // the unit
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the debit note does not carry %q:\n%s", want, out)
		}
	}
}

func TestTheGatePassSaysExpiredStockDoesNotGoBack(t *testing.T) {
	r, claimID, today := claimFixture(t, true)
	out := render(t, r, DocGatePass, claimID, today)
	if !strings.Contains(out, "NOT FOR RESALE") {
		t.Errorf("the gate pass does not mark the quarantined line:\n%s", out)
	}
	if !strings.Contains(out, "does not go back") {
		t.Error("the gate pass does not carry the one instruction that matters")
	}
	if !strings.Contains(out, "1 line(s) are quarantined") {
		t.Errorf("the gate pass does not count the quarantined lines:\n%s", out)
	}
}

func TestDocumentOfAMissingClaimIsAnError(t *testing.T) {
	r, _, today := claimFixture(t, true)
	var b strings.Builder
	if err := r.WriteDocument(&b, DocDebitNote, "C-9999", today); err == nil {
		t.Error("a document was produced for a claim that does not exist")
	}
	if _, err := ParseDocumentKind("invoice"); err == nil {
		t.Error("an unknown document kind was accepted")
	}
}

func TestWrapIntoKeepsLinesInsideTheDocument(t *testing.T) {
	long := strings.Repeat("word ", 40)
	out := wrapInto(long, 4, 40)
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 44 {
			t.Fatalf("a wrapped line ran to %d characters: %q", len(line), line)
		}
	}
	if wrapInto("", 2, 40) != "" {
		t.Error("wrapping nothing should give nothing")
	}
}
