package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/market-return-expiry-claim-company/internal/returns"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	ui := os.DirFS("web")
	return NewServer(tempStore(t), ui)
}

func call(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("response was not JSON (%d): %s", rec.Code, rec.Body.String())
	}
	return out
}

func mustCall(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	rec := call(t, s, method, path, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s = %d: %s", method, path, rec.Code, rec.Body.String())
	}
	return rec
}

func TestStateCarriesTheVocabularyWithExplicitValues(t *testing.T) {
	s := testServer(t)
	rec := mustCall(t, s, "GET", "/api/state", nil)
	state := decode[map[string]any](t, rec)

	for _, key := range []string{"conditions", "reasons", "dateKinds", "bases", "methods", "states"} {
		list, ok := state[key].([]any)
		if !ok || len(list) == 0 {
			t.Fatalf("%s is missing from /api/state", key)
		}
		for _, raw := range list {
			entry, ok := raw.(map[string]any)
			if !ok {
				t.Fatalf("%s holds something that is not an option", key)
			}
			value, _ := entry["value"].(string)
			label, _ := entry["label"].(string)
			if strings.TrimSpace(value) == "" && key != "bases" {
				t.Errorf("%s has an option with an empty value (%q); an option with no value submits its own label", key, label)
			}
			if label == "" {
				t.Errorf("%s has an option with no label", key)
			}
		}
	}
	if state["layoutDisclosure"] == "" {
		t.Error("the interface is not given the layout disclosure to show")
	}
	if state["dataFile"] == "" {
		t.Error("the interface is not told which file it is editing")
	}
}

func TestAppendIsTheOnlyWayIn(t *testing.T) {
	s := testServer(t)
	for _, method := range []string{"PUT", "DELETE", "PATCH"} {
		rec := call(t, s, method, "/api/entry", nil)
		if rec.Code == http.StatusOK {
			t.Errorf("%s /api/entry was accepted; the ledger is append-only", method)
		}
	}
}

// fullFlow drives the API the way the interface does: a company, a return, a
// claim, a credit note.
func fullFlow(t *testing.T, s *Server) (companyCode, returnID, claimID string) {
	t.Helper()
	today := returns.Today()

	mustCall(t, s, "PUT", "/api/company", returns.Company{
		Code: "ACME", Name: "Acme Foods",
		Window: returns.Window{
			Basis: returns.BasisAfterPackDate, Days: 90,
			Source: "Acme circular ACM/RET/07", Confirmed: true,
		},
	})

	body := returns.ReturnBody{
		Company: "ACME", Outlet: "Sri Lakshmi Stores", SKU: "ACME-BISC-200", Batch: "B100",
		DateKind: returns.DateExpiry, PackDate: today.AddDays(-30), ReturnedOn: today.AddDays(-10),
		Reason: returns.ReasonExpired, Condition: returns.CondExpired,
		Qty: 10, Unit: "pack", RateMinor: 2500, TaxRateBp: 1800,
	}
	ret := decode[returns.Entry](t, mustCall(t, s, "POST", "/api/entry",
		returns.Entry{Kind: returns.KindReturn, Return: &body}))

	claim := decode[returns.Entry](t, mustCall(t, s, "POST", "/api/entry", returns.Entry{
		Kind: returns.KindClaim, Claim: &returns.ClaimBody{
			Company: "ACME", LodgedOn: today.AddDays(-5), DocNo: "DN/1", ReturnIDs: []string{ret.ID},
		},
	}))
	return "ACME", ret.ID, claim.ID
}

func TestTheWholeFlowOverTheAPI(t *testing.T) {
	s := testServer(t)
	_, returnID, claimID := fullFlow(t, s)

	board := decode[boardResponse](t, mustCall(t, s, "GET", "/api/board", nil))
	if len(board.Rows) != 1 {
		t.Fatalf("the board has %d rows", len(board.Rows))
	}
	if board.Rows[0].State != returns.StateClaimed {
		t.Errorf("state = %q, want claimed", board.Rows[0].State)
	}
	if board.Summary.OpenMinor != 29500 {
		t.Errorf("open = %d, want 29500", board.Summary.OpenMinor)
	}

	view := decode[returns.ClaimView](t, mustCall(t, s, "GET", "/api/claim?id="+claimID, nil))
	if view.ClaimedTotalMinor != 29500 || len(view.Lines) != 1 {
		t.Errorf("claim came back as %+v", view)
	}

	row := decode[map[string]any](t, mustCall(t, s, "GET", "/api/return?id="+returnID, nil))
	if _, ok := row["lineage"]; !ok {
		t.Error("the return view does not carry its correction lineage")
	}

	claimable := decode[returns.Claimable](t, mustCall(t, s, "GET", "/api/claimable?company=ACME", nil))
	if len(claimable.Ready) != 0 {
		t.Errorf("a claimed return still shows as claimable: %+v", claimable.Ready)
	}

	// A credit note settles it.
	mustCall(t, s, "POST", "/api/entry", returns.Entry{
		Kind: returns.KindSettlement, Settlement: &returns.SettlementBody{
			ClaimID: claimID, Outcome: returns.OutcomeCreditNote, CNNumber: "ACM/CN/1",
			CNDate: returns.Today(), TaxCredit: true, TaxableMinor: 25000, TaxMinor: 4500,
		},
	})
	view = decode[returns.ClaimView](t, mustCall(t, s, "GET", "/api/claim?id="+claimID, nil))
	if view.State != returns.StateCreditNote || view.OpenMinor != 0 {
		t.Errorf("after the credit note: state %q, open %d", view.State, view.OpenMinor)
	}
}

func TestDocumentsAreServedAsPlainText(t *testing.T) {
	s := testServer(t)
	_, _, claimID := fullFlow(t, s)
	for _, doc := range []string{"debit-note", "gate-pass"} {
		rec := mustCall(t, s, "GET", "/api/document?doc="+doc+"&id="+claimID, nil)
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("%s came back as %q", doc, ct)
		}
		if !strings.Contains(rec.Body.String(), "NOT a prescribed form") {
			t.Errorf("%s does not disclose its layout", doc)
		}
		// The filename must not carry an outlet name or anything personal.
		if cd := rec.Header().Get("Content-Disposition"); strings.Contains(cd, "Lakshmi") {
			t.Errorf("the download filename leaks an outlet name: %q", cd)
		}
	}
	if rec := call(t, s, "GET", "/api/document?doc=invoice&id="+claimID, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown document kind returned %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/document?doc=debit-note&id=C-9999", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a missing claim returned %d", rec.Code)
	}
}

func TestExportsComeBackAsCSV(t *testing.T) {
	s := testServer(t)
	fullFlow(t, s)
	for _, path := range []string{"/api/returns.csv", "/api/claims.csv", "/api/ledger.csv"} {
		rec := mustCall(t, s, "GET", path, nil)
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
			t.Errorf("%s came back as %q", path, ct)
		}
		if !strings.Contains(rec.Body.String(), "\n") {
			t.Errorf("%s came back with no rows", path)
		}
	}
}

// TestFailuresAreLoudOverTheAPI is trap 11 at the HTTP boundary: a miss, a bad
// date and an unknown company all come back as errors with a status code, never
// as an empty success.
func TestFailuresAreLoudOverTheAPI(t *testing.T) {
	s := testServer(t)
	fullFlow(t, s)

	cases := []struct {
		path string
		code int
	}{
		{"/api/claim?id=C-9999", http.StatusNotFound},
		{"/api/return?id=R-9999", http.StatusNotFound},
		{"/api/claimable?company=NOBODY", http.StatusNotFound},
		{"/api/claimable", http.StatusBadRequest},
		{"/api/board?asOf=2026-02-30", http.StatusBadRequest},
		{"/api/board?asOf=not-a-date", http.StatusBadRequest},
	}
	for _, c := range cases {
		rec := call(t, s, "GET", c.path, nil)
		if rec.Code != c.code {
			t.Errorf("GET %s = %d, want %d: %s", c.path, rec.Code, c.code, rec.Body.String())
		}
		if msg := decode[map[string]string](t, rec)["error"]; msg == "" {
			t.Errorf("GET %s returned %d with no explanation", c.path, rec.Code)
		}
	}
}

func TestAClaimCannotBeLodgedOverTheAPIWithoutAConfirmedWindow(t *testing.T) {
	s := testServer(t)
	today := returns.Today()
	mustCall(t, s, "PUT", "/api/company", returns.Company{Code: "ACME", Name: "Acme Foods"})

	body := returns.ReturnBody{
		Company: "ACME", Outlet: "Store", SKU: "SKU-1", Batch: "B1",
		DateKind: returns.DateExpiry, PackDate: today.AddDays(-30), ReturnedOn: today.AddDays(-5),
		Reason: returns.ReasonExpired, Condition: returns.CondExpired,
		Qty: 2, Unit: "pack", RateMinor: 1000, TaxRateBp: 1800,
	}
	ret := decode[returns.Entry](t, mustCall(t, s, "POST", "/api/entry",
		returns.Entry{Kind: returns.KindReturn, Return: &body}))

	rec := call(t, s, "POST", "/api/entry", returns.Entry{
		Kind: returns.KindClaim, Claim: &returns.ClaimBody{
			Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{ret.ID},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a claim against an unconfirmed window returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "has not been confirmed") {
		t.Errorf("the refusal does not say what to do: %s", rec.Body.String())
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest("PUT", "/api/company", strings.NewReader(`{"code":"A","name":"A","wat":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a body with an unknown field returned %d", rec.Code)
	}
}

func TestSettingsAndTheCreditNoteLimit(t *testing.T) {
	s := testServer(t)
	mustCall(t, s, "PUT", "/api/settings", settingsRequest{
		Name: "Test Distributors", Currency: "PHP",
	})
	state := decode[stateResponse](t, mustCall(t, s, "GET", "/api/state", nil))
	if state.Business.Currency != returns.PHP {
		t.Errorf("currency = %q", state.Business.Currency)
	}
	if state.Business.CreditNoteLimit.Recorded() {
		t.Error("a credit-note time limit appeared that nobody entered; this tool states none of its own")
	}

	// Confirming a limit without naming where it was read is refused.
	rec := call(t, s, "PUT", "/api/settings", settingsRequest{
		Name: "Test Distributors", Currency: "PHP",
		CreditNoteLimit: &returns.CreditNoteLimit{Days: 180, Confirmed: true},
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("an unsourced confirmed time limit was accepted (%d)", rec.Code)
	}

	mustCall(t, s, "PUT", "/api/settings", settingsRequest{
		Name: "Test Distributors", Currency: "INR",
		CreditNoteLimit: &returns.CreditNoteLimit{Days: 180, Source: "checked with our CA on 1 April", Confirmed: true},
	})
	state = decode[stateResponse](t, mustCall(t, s, "GET", "/api/state", nil))
	if !state.Business.CreditNoteLimit.Recorded() {
		t.Error("the limit the operator entered was not kept")
	}
}

func TestTheWorkedExampleLoadsOverTheAPI(t *testing.T) {
	s := testServer(t)
	mustCall(t, s, "POST", "/api/example", nil)
	board := decode[boardResponse](t, mustCall(t, s, "GET", "/api/board", nil))
	if len(board.Rows) != 6 {
		t.Fatalf("the worked example produced %d rows", len(board.Rows))
	}
	if board.Summary.UnprovableCount != 1 {
		t.Errorf("the example should show exactly one unprovable return, got %d", board.Summary.UnprovableCount)
	}
	if rec := call(t, s, "POST", "/api/example", nil); rec.Code == http.StatusOK {
		t.Error("the worked example loaded twice")
	}
}

func TestSecurityHeadersAndNoCaching(t *testing.T) {
	s := testServer(t)
	rec := mustCall(t, s, "GET", "/api/state", nil)
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff is missing")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the API is cacheable")
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("the referrer policy is missing")
	}
}

func TestTheInterfaceIsServedFromTheBinary(t *testing.T) {
	s := testServer(t)
	rec := mustCall(t, s, "GET", "/", nil)
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("GET / did not serve the interface: %s", rec.Body.String()[:min(200, rec.Body.Len())])
	}
	// The page must declare a self-only CSP: no CDN, no external font.
	if !strings.Contains(rec.Body.String(), "Content-Security-Policy") {
		t.Error("the interface has no CSP")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
