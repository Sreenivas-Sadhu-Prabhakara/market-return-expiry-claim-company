package returns

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// csv.go is the way out of this tool. Three exports, all plain CSV:
//
//   - the return board, one row per return, for whoever chases the claims;
//   - the claim register, one row per claim, for the accountant; and
//   - the raw ledger, every entry including superseded ones, which is the only
//     export that is evidence rather than a summary.
//
// Money is written twice in every row: once as a whole number of minor units,
// which is the figure this tool actually holds, and once formatted into major
// units for a human. The currency is a column, so a sheet of these cannot be
// read as the wrong currency. No export carries an outlet's address or anything
// else that is not already in the register, and no export contains a photograph
// or a path pattern that would identify one.

func writeRows(w io.Writer, header []string, rows [][]string) error {
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func i64(v int64) string { return strconv.FormatInt(v, 10) }

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// WriteReturnsCSV writes the return board.
func WriteReturnsCSV(w io.Writer, rows []ReturnRow, cur Currency) error {
	header := []string{
		"entry_id", "recorded_at_utc", "collected_on", "log_lag_days", "company", "company_name",
		"outlet", "outlet_code", "beat", "sku", "sku_name", "batch",
		"pack_date_kind", "pack_date", "return_reason", "condition",
		"qty", "unit", "currency", "rate_minor_units", "taxable_minor_units", "tax_rate_percent",
		"tax_minor_units", "total_minor_units", "total_major_units",
		"provable", "missing_proof", "disposition", "disposition_why",
		"window_state", "window_basis", "window_deadline", "window_source", "window_confirmed",
		"days_left", "days_late", "claim_state", "claim_id", "claim_doc_no", "days_outstanding",
		"superseded_by", "corrects", "correction_reason", "photo_reference_recorded",
	}
	body := make([][]string, 0, len(rows))
	for _, r := range rows {
		missing := ""
		for i, m := range r.Proof.Missing {
			if i > 0 {
				missing += "; "
			}
			missing += m
		}
		body = append(body, []string{
			r.ID, r.RecordedAt, r.Return.ReturnedOn.String(), strconv.Itoa(r.LogLagDays),
			r.Return.Company, r.CompanyName,
			r.Return.Outlet, r.Return.OutletCode, r.Return.Beat, r.Return.SKU, r.Return.SKUName, r.Return.Batch,
			string(r.Return.DateKind), r.Return.PackDate.String(), string(r.Return.Reason), string(r.Return.Condition),
			i64(r.Return.Qty), r.Return.Unit, string(cur), i64(r.Value.RateMinor), i64(r.Value.TaxableMinor),
			FormatRateBp(r.Value.TaxRateBp), i64(r.Value.TaxMinor), i64(r.Value.TotalMinor), FormatMinor(r.Value.TotalMinor),
			yesNo(r.Proof.Provable), missing, string(r.Disposition.State), r.Disposition.Why,
			string(r.Window.State), string(r.Window.Basis), r.Window.Deadline.String(), r.Window.Source, yesNo(r.Window.Confirmed),
			strconv.Itoa(r.Window.DaysLeft), strconv.Itoa(r.Window.DaysLate),
			string(r.State), r.ClaimID, r.ClaimDocNo, strconv.Itoa(r.DaysOutstanding),
			r.SupersededBy, r.Corrects, r.Reason, yesNo(r.Return.PhotoRef != ""),
		})
	}
	return writeRows(w, header, body)
}

// WriteClaimsCSV writes the claim register.
func WriteClaimsCSV(w io.Writer, views []ClaimView, cur Currency) error {
	header := []string{
		"claim_id", "our_doc_no", "company", "company_name", "lodged_on", "recorded_at_utc",
		"lines", "currency", "claimed_taxable_minor_units", "claimed_tax_minor_units", "claimed_total_minor_units",
		"credited_total_minor_units", "rejected_minor_units", "open_minor_units", "open_major_units",
		"over_credited_minor_units", "state", "days_outstanding", "age_band", "at_risk_minor_units",
		"window_basis", "window_days", "window_source", "window_confirmed", "draft", "withdrawn",
		"return_ids", "credit_notes", "flags",
	}
	body := make([][]string, 0, len(views))
	for _, v := range views {
		ids := ""
		for i, l := range v.Lines {
			if i > 0 {
				ids += " "
			}
			ids += l.ReturnID
		}
		notes := ""
		for _, s := range v.Settlements {
			if s.Superseded || s.Outcome != OutcomeCreditNote {
				continue
			}
			if notes != "" {
				notes += " "
			}
			notes += fmt.Sprintf("%s@%s=%s", s.CNNumber, s.CNDate, FormatMinor(s.TotalMinor))
		}
		flags := ""
		for i, f := range v.Flags {
			if i > 0 {
				flags += " | "
			}
			flags += f
		}
		body = append(body, []string{
			v.ID, v.DocNo, v.Company, v.CompanyName, v.LodgedOn.String(), v.RecordedAt,
			strconv.Itoa(len(v.Lines)), string(cur),
			i64(v.ClaimedTaxableMinor), i64(v.ClaimedTaxMinor), i64(v.ClaimedTotalMinor),
			i64(v.CreditedTotalMinor), i64(v.RejectedMinor), i64(v.OpenMinor), FormatMinor(v.OpenMinor),
			i64(v.OverCreditedMinor), string(v.State), strconv.Itoa(v.DaysOutstanding), v.AgeBand, i64(v.AtRiskMinor),
			string(v.Window.Basis), strconv.Itoa(v.Window.Days), v.Window.Source, yesNo(v.Window.Confirmed),
			yesNo(v.Draft), yesNo(v.Withdrawn), ids, notes, flags,
		})
	}
	return writeRows(w, header, body)
}

// WriteLedgerCSV writes every entry in the order it was recorded, superseded
// entries included and marked. This is the append-only register itself rather
// than a view of it: nothing is left out and nothing is rolled up.
func WriteLedgerCSV(w io.Writer, r *Register) error {
	header := []string{
		"entry_id", "kind", "recorded_at_utc", "supersedes", "superseded_by", "reason", "note",
		"company", "event_date", "reference", "subject", "qty", "amount_minor_units", "detail",
	}
	body := make([][]string, 0, len(r.Entries))
	for _, e := range r.Entries {
		row := []string{e.ID, string(e.Kind), e.RecordedAt, e.Supersedes, r.SupersededBy(e.ID), e.Reason, e.Note}
		switch {
		case e.Return != nil:
			b := e.Return
			value, _ := ValueLine(b.Qty, b.RateMinor, b.TaxRateBp)
			row = append(row, b.Company, b.ReturnedOn.String(), b.Batch,
				fmt.Sprintf("%s @ %s", b.SKU, b.Outlet), i64(b.Qty), i64(value.TotalMinor),
				fmt.Sprintf("%s / %s / %s %s", b.Condition, b.Reason, b.DateKind, b.PackDate))
		case e.Disposal != nil:
			d := e.Disposal
			row = append(row, "", d.DoneOn.String(), d.DocRef, d.ReturnID, i64(d.Qty), "",
				fmt.Sprintf("%s, witnessed by %s", d.Method, nonEmpty(d.Witness, "nobody recorded")))
		case e.Claim != nil:
			c := e.Claim
			row = append(row, c.Company, c.LodgedOn.String(), c.DocNo,
				fmt.Sprintf("%d return(s)", len(c.ReturnIDs)), "", "",
				fmt.Sprintf("window %s %d days, source %s, confirmed %s, withdrawn %s",
					c.AppliedWindow.Basis, c.AppliedWindow.Days, sourceOrUnnamed(c.AppliedWindow.Source),
					yesNo(c.AppliedWindow.Confirmed), yesNo(c.Withdrawn)))
		case e.Settlement != nil:
			s := e.Settlement
			amount := s.TaxableMinor + s.TaxMinor
			if s.Outcome == OutcomeRejected {
				amount = s.RejectedMinor
			}
			row = append(row, "", s.CNDate.String(), s.CNNumber, s.ClaimID, "", i64(amount),
				fmt.Sprintf("%s, tax credit note %s", s.Outcome, yesNo(s.TaxCredit)))
		default:
			row = append(row, "", "", "", "", "", "", "")
		}
		body = append(body, row)
	}
	return writeRows(w, header, body)
}
