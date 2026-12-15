package returns

import (
	"fmt"
	"io"
	"strings"
)

// layout.go is THE ONLY file in this tool that decides what a printed document
// looks like. If a claims desk or an accountant wants a field moved, added or
// renamed, it is changed here and nowhere else.
//
// ---------------------------------------------------------------------------
// WHAT THESE DOCUMENTS ARE
// ---------------------------------------------------------------------------
//
// The gate pass and the debit note this file prints are THIS TOOL'S OWN WORKING
// LAYOUTS. They are not a prescribed form. They are not reproduced from any
// published format, circular or rule, and no authority has approved them. They
// exist so that the carton leaving the godown and the claim reaching the
// company carry the same batch numbers, the same dates and the same figures as
// this register.
//
// Before you use either of them for anything that matters, check it against
//
//   - what your principal company's claims desk actually asks for — every
//     company has its own claim format and several insist on their own portal
//     or their own printed form; and
//   - what your accountant says a debit note of yours must carry under the tax
//     law that applies to you. In India, credit notes and debit notes are
//     governed by SECTION 34 OF THE CENTRAL GOODS AND SERVICES TAX ACT, 2017.
//     This tool names that section because it exists; it states no form
//     number, no time limit and no rate, and it has not reproduced any
//     prescribed particulars. In the Philippines the equivalent paperwork for a
//     sales return or allowance sits under the National Internal Revenue Code
//     and the BIR's own issuances.
//
// Both documents say all of that on their own face, every time they are
// printed, so nobody downstream can mistake them for a prescribed form.

// LayoutDisclosure is the sentence printed on every document, shown in the
// interface and repeated in the README and the explainer page. One wording, one
// place.
const LayoutDisclosure = "This layout is this tool's own working layout. It is NOT a prescribed form and no authority has approved it. " +
	"Check it against your company's claim format and, for the tax particulars, against your accountant's advice " +
	"(India: credit and debit notes are governed by section 34 of the CGST Act, 2017 — this tool states no form number, time limit or rate)."

const ruleLine = "--------------------------------------------------------------------------------"

// DocumentKind is which of the two layouts to print.
type DocumentKind string

const (
	// DocDebitNote is the claim document that goes to the company's claims
	// desk: what is being claimed, line by line, with the batch, the date and
	// the policy window every line is claimed under.
	DocDebitNote DocumentKind = "debit-note"
	// DocGatePass is the goods-movement document that travels with the cartons
	// out of the godown.
	DocGatePass DocumentKind = "gate-pass"
)

func ParseDocumentKind(raw string) (DocumentKind, error) {
	switch DocumentKind(clean(raw)) {
	case DocDebitNote:
		return DocDebitNote, nil
	case DocGatePass:
		return DocGatePass, nil
	}
	return "", fmt.Errorf("%q is not a document this tool prints: use debit-note or gate-pass", raw)
}

// WriteDocument prints one claim as one of the two layouts.
func (r *Register) WriteDocument(w io.Writer, kind DocumentKind, claimID string, asOf Date) error {
	view, ok := r.ClaimViewOf(claimID, asOf)
	if !ok {
		return fmt.Errorf("there is no claim %q on this register", claimID)
	}
	switch kind {
	case DocDebitNote:
		return r.writeDebitNote(w, view)
	case DocGatePass:
		return r.writeGatePass(w, view, asOf)
	}
	return fmt.Errorf("%q is not a document this tool prints", kind)
}

func (r *Register) docHeader(w io.Writer, view ClaimView, title string) {
	b := r.Business
	if view.Draft {
		fmt.Fprintf(w, "%s\n", ruleLine)
		fmt.Fprintf(w, "  *** D R A F T  --  DO NOT SEND ***\n")
		fmt.Fprintf(w, "  The claim window applied to this claim has not been confirmed against\n")
		fmt.Fprintf(w, "  %s's own returns policy. Confirm the window in the tool\n", nonEmpty(view.CompanyName, view.Company))
		fmt.Fprintf(w, "  (basis, days and where you read it) and print this again.\n")
	}
	fmt.Fprintf(w, "%s\n", ruleLine)
	fmt.Fprintf(w, "  %s\n", strings.ToUpper(title))
	fmt.Fprintf(w, "%s\n", ruleLine)
	fmt.Fprintf(w, "  From   : %s\n", nonEmpty(b.Name, "(your business name is not set in the tool)"))
	if b.TaxID != "" {
		fmt.Fprintf(w, "           Tax ID / GSTIN: %s\n", b.TaxID)
	}
	if b.Address != "" {
		fmt.Fprintf(w, "           %s\n", b.Address)
	}
	fmt.Fprintf(w, "  To     : %s  [%s]\n", nonEmpty(view.CompanyName, view.Company), view.Company)
	if company, ok := r.Company(view.Company); ok {
		if company.TaxID != "" {
			fmt.Fprintf(w, "           Tax ID / GSTIN: %s\n", company.TaxID)
		}
		if company.Desk != "" {
			fmt.Fprintf(w, "           Claims desk: %s\n", company.Desk)
		}
	}
	fmt.Fprintf(w, "  Our ref: %s   (register entry %s)\n", nonEmpty(view.DocNo, "(none)"), view.ID)
	fmt.Fprintf(w, "  Lodged : %s\n", view.LodgedOn)
	fmt.Fprintf(w, "  Printed from an append-only register; recorded on %s\n", view.RecordedAt)
	fmt.Fprintf(w, "%s\n", ruleLine)
}

func (r *Register) writeDebitNote(w io.Writer, view ClaimView) error {
	cur := r.Business.Currency
	r.docHeader(w, view, "debit note / market return claim")

	fmt.Fprintf(w, "\n  CLAIM WINDOW APPLIED TO EVERY LINE BELOW\n")
	fmt.Fprintf(w, "    Basis   : %s\n", view.Window.Basis.Label(view.Window.Days))
	fmt.Fprintf(w, "    Source  : %s\n", wrapInto(sourceOrUnnamed(view.Window.Source), 14, 64))
	if !view.Window.EffectiveFrom.Zero() {
		fmt.Fprintf(w, "    In force from: %s\n", view.Window.EffectiveFrom)
	}
	if view.Window.Confirmed {
		fmt.Fprintf(w, "    Confirmed against the company's own policy by the person who recorded it.\n")
	} else {
		fmt.Fprintf(w, "    NOT CONFIRMED against the company's own policy -- this document is a DRAFT.\n")
	}

	fmt.Fprintf(w, "\n  LINES  (amounts in %s; figures in whole %s, shown in major units)\n\n", cur, cur.MinorName())
	fmt.Fprintf(w, "  %-9s %-14s %-14s %-11s %-6s %9s %12s %6s %11s\n",
		"ENTRY", "SKU", "BATCH", "PACK DATE", "QTY", "RATE", "TAXABLE", "TAX%", "TAX")
	for _, line := range view.Lines {
		fmt.Fprintf(w, "  %-9s %-14s %-14s %-11s %-6d %9s %12s %6s %11s\n",
			line.ReturnID,
			truncate(line.Return.SKU, 14),
			truncate(line.Return.Batch, 14),
			packDateCell(line.Return),
			line.Return.Qty,
			FormatMinor(line.Value.RateMinor),
			FormatMinor(line.Value.TaxableMinor),
			FormatRateBp(line.Value.TaxRateBp),
			FormatMinor(line.Value.TaxMinor))
		fmt.Fprintf(w, "      outlet %s%s · %s · collected %s · %s\n",
			line.Return.Outlet, outletCodeCell(line.Return), line.Return.Reason.Label(),
			line.Return.ReturnedOn, line.Return.Condition.Label())
		fmt.Fprintf(w, "      window: %s\n", wrapInto(line.Window.Why, 6, 72))
		if line.Return.PhotoRef != "" {
			fmt.Fprintf(w, "      photograph held by us: %s (not attached; held on our own machine)\n", line.Return.PhotoRef)
		} else {
			fmt.Fprintf(w, "      no photograph reference recorded against this line\n")
		}
	}

	fmt.Fprintf(w, "\n%s\n", ruleLine)
	fmt.Fprintf(w, "  %-28s %s %s\n", "Taxable value claimed", cur.Symbol(), FormatMinor(view.ClaimedTaxableMinor))
	fmt.Fprintf(w, "  %-28s %s %s\n", "Tax claimed", cur.Symbol(), FormatMinor(view.ClaimedTaxMinor))
	fmt.Fprintf(w, "  %-28s %s %s\n", "TOTAL CLAIMED", cur.Symbol(), FormatMinor(view.ClaimedTotalMinor))
	if view.CreditedTotalMinor > 0 || view.RejectedMinor > 0 {
		fmt.Fprintf(w, "  %-28s %s %s\n", "less credit notes received", cur.Symbol(), FormatMinor(view.CreditedTotalMinor))
		fmt.Fprintf(w, "  %-28s %s %s\n", "less value refused", cur.Symbol(), FormatMinor(view.RejectedMinor))
		fmt.Fprintf(w, "  %-28s %s %s\n", "STILL OPEN", cur.Symbol(), FormatMinor(view.OpenMinor))
	}
	fmt.Fprintf(w, "%s\n", ruleLine)

	fmt.Fprintf(w, "\n  HOW THESE FIGURES WERE WORKED OUT\n")
	fmt.Fprintf(w, "    Taxable value of a line = quantity x the rate per unit we recorded from our\n")
	fmt.Fprintf(w, "    own purchase invoice. Tax = taxable value x the rate on that invoice, rounded\n")
	fmt.Fprintf(w, "    to the nearest whole %s with a half rounded away from zero. Every amount is\n", cur.MinorSingular())
	fmt.Fprintf(w, "    held as a whole number of %s; no figure here passed through a decimal\n", cur.MinorName())
	fmt.Fprintf(w, "    fraction. The claim total is the sum of the lines above and is recomputed from\n")
	fmt.Fprintf(w, "    them every time this document is printed -- it is never stored.\n")
	fmt.Fprintf(w, "    The rates and tax rates are OURS, taken from our purchase documents. They are\n")
	fmt.Fprintf(w, "    not derived from any table inside this tool.\n")

	if len(view.Flags) > 0 {
		fmt.Fprintf(w, "\n  NOTED ON THIS CLAIM\n")
		for _, f := range view.Flags {
			fmt.Fprintf(w, "    - %s\n", wrapInto(f, 6, 72))
		}
	}

	r.docFooter(w)
	return nil
}

func (r *Register) writeGatePass(w io.Writer, view ClaimView, asOf Date) error {
	r.docHeader(w, view, "gate pass — market returns leaving our godown")

	fmt.Fprintf(w, "\n  CARTONS ON THIS PASS\n\n")
	fmt.Fprintf(w, "  %-9s %-16s %-14s %-11s %-6s %-26s\n", "ENTRY", "SKU", "BATCH", "PACK DATE", "QTY", "CONDITION / WHERE IT GOES")
	var units int64
	quarantined := 0
	for _, line := range view.Lines {
		disp := r.DispositionOf(line.ReturnID, asOf)
		fmt.Fprintf(w, "  %-9s %-16s %-14s %-11s %-6d %-26s\n",
			line.ReturnID,
			truncate(line.Return.SKU, 16),
			truncate(line.Return.Batch, 14),
			packDateCell(line.Return),
			line.Return.Qty,
			truncate(string(disp.State), 26))
		units += line.Return.Qty
		if disp.State == DispQuarantined || disp.State == DispDestroyed {
			quarantined++
			fmt.Fprintf(w, "      NOT FOR RESALE — %s\n", wrapInto(disp.Why, 6, 72))
		}
	}
	fmt.Fprintf(w, "\n  Total: %d line(s), %d unit(s). %d line(s) are quarantined and may not be sold.\n", len(view.Lines), units, quarantined)

	fmt.Fprintf(w, "\n  THE ONE INSTRUCTION ON THIS PASS\n")
	fmt.Fprintf(w, "    Stock marked NOT FOR RESALE above is expired or damaged. It does not go back\n")
	fmt.Fprintf(w, "    into saleable stock, at any price, at any later date, whatever the company\n")
	fmt.Fprintf(w, "    decides about the claim. Record its destruction or its collection in the tool.\n")

	fmt.Fprintf(w, "\n  Driver / carrier  : ______________________________________\n")
	fmt.Fprintf(w, "  Vehicle           : ______________________________________\n")
	fmt.Fprintf(w, "  Out at            : ______________________________________\n")
	fmt.Fprintf(w, "  Our signature     : ______________________________________\n")
	fmt.Fprintf(w, "  Received by       : ______________________________________\n")

	r.docFooter(w)
	return nil
}

func (r *Register) docFooter(w io.Writer) {
	fmt.Fprintf(w, "\n%s\n", ruleLine)
	fmt.Fprintf(w, "  ABOUT THIS LAYOUT\n")
	fmt.Fprintf(w, "    %s\n", wrapInto(LayoutDisclosure, 4, 74))
	limit := r.Business.CreditNoteLimit
	if limit.Recorded() {
		fmt.Fprintf(w, "\n    Credit-note time limit recorded in this tool: %d days (%s).\n", limit.Days, limit.Source)
		fmt.Fprintf(w, "    That figure was entered by us, not supplied by this tool. Check current rules.\n")
	} else {
		fmt.Fprintf(w, "\n    No credit-note time limit is recorded in this tool. There is a statutory\n")
		fmt.Fprintf(w, "    outer limit on when a credit note may still carry a tax adjustment; this\n")
		fmt.Fprintf(w, "    tool does not state it, because it has been amended and quoting a stale\n")
		fmt.Fprintf(w, "    version would be worse than quoting none. CHECK CURRENT RULES and enter it.\n")
	}
	fmt.Fprintf(w, "\n    Printed by Market Return & Expiry Claim to Company (Open MSME, MIT licensed).\n")
	fmt.Fprintf(w, "    Nothing in this tool was sent anywhere to produce this document.\n")
	fmt.Fprintf(w, "%s\n", ruleLine)
}

// ---------------------------------------------------------------------------
// small formatting helpers, used only by the layouts
// ---------------------------------------------------------------------------

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}

func packDateCell(b ReturnBody) string {
	if b.DateKind == DateNonePrinted || b.PackDate.Zero() {
		return "none printed"
	}
	if b.DateKind == DateBestBefore {
		return "BB " + b.PackDate.String()
	}
	return b.PackDate.String()
}

func outletCodeCell(b ReturnBody) string {
	if b.OutletCode == "" {
		return ""
	}
	return " [" + b.OutletCode + "]"
}

// wrapInto wraps text to width, indenting every line after the first by indent
// spaces, so a long sentence inside a fixed-width document stays inside it.
func wrapInto(text string, indent, width int) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	pad := strings.Repeat(" ", indent)
	var b strings.Builder
	lineLen := 0
	for i, word := range words {
		if i > 0 {
			if lineLen+1+len(word) > width {
				b.WriteString("\n")
				b.WriteString(pad)
				lineLen = 0
			} else {
				b.WriteString(" ")
				lineLen++
			}
		}
		b.WriteString(word)
		lineLen += len(word)
	}
	return b.String()
}
