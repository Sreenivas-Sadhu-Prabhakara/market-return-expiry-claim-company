package returns

import (
	"encoding/csv"
	"strings"
	"testing"
)

func readBack(t *testing.T, raw string) ([][]string, []string) {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("the export is not valid CSV: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("the export has no header")
	}
	return rows[1:], rows[0]
}

func cell(t *testing.T, header, row []string, name string) string {
	t.Helper()
	for i, h := range header {
		if h == name {
			if i >= len(row) {
				t.Fatalf("row is short of column %q", name)
			}
			return row[i]
		}
	}
	t.Fatalf("there is no column %q in %v", name, header)
	return ""
}

func TestReturnsCSVCarriesTheProofAndTheWindow(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	good := sampleReturn(today)
	bad := sampleReturn(today)
	bad.Batch = ""
	mustAppend(t, r, Entry{Kind: KindReturn, Return: &good})
	mustAppend(t, r, Entry{Kind: KindReturn, Return: &bad})

	var b strings.Builder
	if err := WriteReturnsCSV(&b, r.Board(today), INR); err != nil {
		t.Fatal(err)
	}
	rows, header := readBack(t, b.String())
	if len(rows) != 2 {
		t.Fatalf("exported %d rows", len(rows))
	}
	// Worst first, so the unprovable one leads.
	if got := cell(t, header, rows[0], "provable"); got != "no" {
		t.Errorf("the first row's provable = %q", got)
	}
	if got := cell(t, header, rows[0], "missing_proof"); !strings.Contains(got, "batch") {
		t.Errorf("missing_proof = %q", got)
	}
	if got := cell(t, header, rows[1], "total_minor_units"); got != "29500" {
		t.Errorf("total in minor units = %q, want 29500", got)
	}
	if got := cell(t, header, rows[1], "total_major_units"); got != "295.00" {
		t.Errorf("total in major units = %q", got)
	}
	if got := cell(t, header, rows[1], "currency"); got != "INR" {
		t.Errorf("the currency is not a column: %q", got)
	}
	if got := cell(t, header, rows[1], "window_source"); got == "" {
		t.Error("the window's source is not exported")
	}
	// The recording time and the asserted collection date are separate columns.
	if cell(t, header, rows[1], "recorded_at_utc") == cell(t, header, rows[1], "collected_on") {
		t.Error("the recording time and the collection date came out identical")
	}
	// No photograph, no path pattern, nothing that identifies a photo file.
	if got := cell(t, header, rows[1], "photo_reference_recorded"); got != "yes" && got != "no" {
		t.Errorf("the photo column leaks more than yes/no: %q", got)
	}
	if strings.Contains(b.String(), "photos/1.jpg") {
		t.Error("the export carries a photograph path; the reference stays in the local data file only")
	}
}

func TestClaimsCSVCarriesTheOpenBalance(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today.AddDays(-5), DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeCreditNote, CNNumber: "CN/1", CNDate: today, TaxableMinor: 10000,
	}})

	var b strings.Builder
	if err := WriteClaimsCSV(&b, r.ClaimBoard(today), INR); err != nil {
		t.Fatal(err)
	}
	rows, header := readBack(t, b.String())
	if len(rows) != 1 {
		t.Fatalf("exported %d claims", len(rows))
	}
	if got := cell(t, header, rows[0], "state"); got != string(StateCreditNote) {
		t.Errorf("state = %q", got)
	}
	if got := cell(t, header, rows[0], "open_minor_units"); got != "19500" {
		t.Errorf("open = %q, want 19500", got)
	}
	if got := cell(t, header, rows[0], "days_outstanding"); got != "5" {
		t.Errorf("days outstanding = %q", got)
	}
	if got := cell(t, header, rows[0], "return_ids"); got != ret.ID {
		t.Errorf("the claim does not name the returns behind it: %q", got)
	}
	if got := cell(t, header, rows[0], "window_source"); got == "" {
		t.Error("the claim's window source is not exported")
	}
	if got := cell(t, header, rows[0], "credit_notes"); !strings.Contains(got, "CN/1") {
		t.Errorf("the credit note is not named: %q", got)
	}
}

// TestLedgerCSVKeepsSupersededEntries: the ledger export is evidence, so it
// shows the corrections as well as the corrected.
func TestLedgerCSVKeepsSupersededEntries(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	first := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	fixed := body
	fixed.Qty = 4
	mustAppend(t, r, Entry{Kind: KindReturn, Supersedes: first.ID, Return: &fixed, Reason: "recount"})

	var b strings.Builder
	if err := WriteLedgerCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	rows, header := readBack(t, b.String())
	if len(rows) != 2 {
		t.Fatalf("the ledger export has %d rows; it must show every entry, superseded ones included", len(rows))
	}
	if got := cell(t, header, rows[0], "superseded_by"); got != "R-0002" {
		t.Errorf("the superseded row does not point at its replacement: %q", got)
	}
	if got := cell(t, header, rows[0], "qty"); got != "10" {
		t.Errorf("the original quantity was rewritten in the export: %q", got)
	}
	if got := cell(t, header, rows[1], "reason"); got != "recount" {
		t.Errorf("the correction's reason is missing: %q", got)
	}
}

func TestLedgerCSVCoversEveryKind(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	ret := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	mustAppend(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: ret.ID, Method: DisposalDestroyed, DoneOn: today, Qty: 10, Witness: "supervisor",
	}})
	claim := mustAppend(t, r, Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
	}})
	mustAppend(t, r, Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: claim.ID, Outcome: OutcomeRejected, RejectedMinor: 100,
	}, Reason: "no"})

	var b strings.Builder
	if err := WriteLedgerCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	rows, header := readBack(t, b.String())
	if len(rows) != 4 {
		t.Fatalf("exported %d rows for four entries", len(rows))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		seen[cell(t, header, row, "kind")] = true
		if cell(t, header, row, "entry_id") == "" {
			t.Error("a ledger row came out with no id")
		}
	}
	for _, k := range []Kind{KindReturn, KindDisposal, KindClaim, KindSettlement} {
		if !seen[string(k)] {
			t.Errorf("the ledger export is missing %s rows", k)
		}
	}
}

func TestCSVOfAnEmptyRegisterIsAHeaderNotNothing(t *testing.T) {
	r := New()
	var b strings.Builder
	if err := WriteReturnsCSV(&b, r.Board(Today()), INR); err != nil {
		t.Fatal(err)
	}
	rows, header := readBack(t, b.String())
	if len(header) == 0 {
		t.Error("an empty export has no header, so a spreadsheet cannot tell it apart from a broken file")
	}
	if len(rows) != 0 {
		t.Errorf("an empty register exported %d rows", len(rows))
	}
}
