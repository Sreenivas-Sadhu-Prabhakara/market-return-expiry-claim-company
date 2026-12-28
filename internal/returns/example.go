package returns

import "fmt"

// exampleTaxBp is the GST rate the worked example uses for its packaged foods
// (biscuits, noodles, sauce, fruit juice): 5% from 22 September 2025 under
// Notification 9/2025-Central Tax (Rate). Every example date is relative to
// today, so all its stock was invoiced after that day. A real return takes the
// rate printed on the original purchase invoice, so stock invoiced before 22
// September 2025 keeps its 12% or 18%. The tool itself ships no rate.
const exampleTaxBp = 500

// example.go builds a small worked example so that an operator opening the tool
// for the first time can see what every screen is for before typing anything of
// their own.
//
// EVERY NAME, CODE, CIRCULAR AND FIGURE IN IT IS MADE UP. The two companies do
// not exist, the circular references do not exist, and the claim windows are
// invented for the example and labelled FICTIONAL in the source field that is
// printed beside every deadline they produce. Nothing here is a default, a
// starting point, or a figure to copy: this tool ships no claim window, and the
// worked example is not a back door for one.
//
// The example is built to show the five situations that cost real money:
//
//	R-0002  a return with NO BATCH recorded      — unprovable, cannot be claimed
//	R-0003  a return past the company's window   — closed, with the days late
//	R-0005  a company with NO WINDOW recorded    — unknown, not "in time"
//	C-0001  a claim credited in part             — the balance stays open
//	R-0006  a quarantine a correction cannot lift — the food-safety line, shown
func (r *Register) LoadExample() error {
	if len(r.Entries) > 0 || len(r.Companies) > 0 {
		return fmt.Errorf("the worked example only loads into an empty register, and this one already has %d entries and %d companies", len(r.Entries), len(r.Companies))
	}
	t := Today()

	r.Business = Business{
		Name:     "Sample Distributors (worked example)",
		TaxID:    "00AAAAA0000A0ZZ",
		Address:  "Godown 3, Market Road (worked example — not a real address)",
		Place:    "Worked example",
		Currency: INR,
	}

	if _, err := r.PutCompany(Company{
		Code:  "DEMOFOODS",
		Name:  "Demo Foods Ltd (fictional)",
		TaxID: "00BBBBB0000B0ZZ",
		Desk:  "claims desk — fictional contact for the worked example",
		Window: Window{
			Basis:         BasisAfterPackDate,
			Days:          90,
			Source:        "FICTIONAL — Demo Foods returns circular DF/RET/01, invented for this tool's worked example. Not a real policy. Replace it with your own company's.",
			EffectiveFrom: t.AddDays(-365),
			Confirmed:     true,
		},
	}); err != nil {
		return err
	}
	if _, err := r.PutCompany(Company{
		Code: "DEMOBEV",
		Name: "Demo Beverages (fictional)",
		Desk: "nobody has asked them for their returns policy yet",
		Window: Window{
			Basis: BasisNotRecorded,
		},
		Notes: "Left deliberately blank so the tool shows what an unrecorded claim window looks like: unknown, never \"in time\".",
	}); err != nil {
		return err
	}

	mk := func(b ReturnBody, note string) (string, error) {
		e, err := r.Append(Entry{Kind: KindReturn, Return: &b, Note: note})
		return e.ID, err
	}

	r1, err := mk(ReturnBody{
		Company: "DEMOFOODS", Outlet: "Sri Lakshmi Stores", OutletCode: "OUT-114", Beat: "Market Road",
		SKU: "DF-BISC-200", SKUName: "Demo cream biscuit 200g", Batch: "B2451",
		DateKind: DateExpiry, PackDate: t.AddDays(-40), ReturnedOn: t.AddDays(-20),
		Reason: ReasonExpired, Condition: CondExpired,
		Qty: 24, Unit: "pack", RateMinor: 2500, TaxRateBp: exampleTaxBp,
		PhotoRef: "photos/returns/2451-out114.jpg on this machine",
	}, "Expired at the outlet, batch and date read off the pack: provable and inside the window.")
	if err != nil {
		return err
	}

	if _, err := mk(ReturnBody{
		Company: "DEMOFOODS", Outlet: "New Krishna Kirana", OutletCode: "OUT-203", Beat: "Market Road",
		SKU: "DF-NOOD-70", SKUName: "Demo noodles 70g", Batch: "",
		DateKind: DateExpiry, PackDate: t.AddDays(-10), ReturnedOn: t.AddDays(-5),
		Reason: ReasonExpired, Condition: CondExpired,
		Qty: 60, Unit: "pack", RateMinor: 1200, TaxRateBp: exampleTaxBp,
	}, "The batch code was never written down. This is the entry the whole tool exists to shout about."); err != nil {
		return err
	}

	r3, err := mk(ReturnBody{
		Company: "DEMOFOODS", Outlet: "Anand General Stores", OutletCode: "OUT-087", Beat: "Bazaar Street",
		SKU: "DF-SAUCE-500", SKUName: "Demo tomato sauce 500g", Batch: "B2390",
		DateKind: DateExpiry, PackDate: t.AddDays(-200), ReturnedOn: t.AddDays(-150),
		Reason: ReasonExpired, Condition: CondExpired,
		Qty: 12, Unit: "bottle", RateMinor: 9500, TaxRateBp: exampleTaxBp,
		PhotoRef: "photos/returns/2390-out087.jpg on this machine",
	}, "Sat in the godown for five months. The window closed while it sat there.")
	if err != nil {
		return err
	}

	r4, err := mk(ReturnBody{
		Company: "DEMOFOODS", Outlet: "Sri Lakshmi Stores", OutletCode: "OUT-114", Beat: "Market Road",
		SKU: "DF-BISC-200", SKUName: "Demo cream biscuit 200g", Batch: "B2502",
		DateKind: DateBestBefore, PackDate: t.AddDays(25), ReturnedOn: t.AddDays(-3),
		Reason: ReasonNearExpiry, Condition: CondNearExpiry,
		Qty: 36, Unit: "pack", RateMinor: 2500, TaxRateBp: exampleTaxBp,
		PhotoRef: "photos/returns/2502-out114.jpg on this machine",
	}, "Still in date. Held for a decision — mark it down, or claim it.")
	if err != nil {
		return err
	}

	if _, err := mk(ReturnBody{
		Company: "DEMOBEV", Outlet: "Hotel Sagar", OutletCode: "OUT-310", Beat: "Station Road",
		SKU: "DB-JUICE-1L", SKUName: "Demo mixed fruit juice 1L", Batch: "J1180",
		DateKind: DateExpiry, PackDate: t.AddDays(60), ReturnedOn: t.AddDays(-2),
		Reason: ReasonRangeChange, Condition: CondSaleable,
		Qty: 48, Unit: "carton", RateMinor: 6000, TaxRateBp: exampleTaxBp,
	}, "In date and undamaged, so it can go back into stock. But nobody knows this company's claim window."); err != nil {
		return err
	}

	r6, err := mk(ReturnBody{
		Company: "DEMOFOODS", Outlet: "Anand General Stores", OutletCode: "OUT-087", Beat: "Bazaar Street",
		SKU: "DF-SAUCE-500", SKUName: "Demo tomato sauce 500g", Batch: "B2501",
		DateKind: DateExpiry, PackDate: t.AddDays(90), ReturnedOn: t.AddDays(-8),
		Reason: ReasonDamaged, Condition: CondDamaged,
		Qty: 6, Unit: "bottle", RateMinor: 9500, TaxRateBp: exampleTaxBp,
		PhotoRef: "photos/returns/2501-damage.jpg on this machine",
	}, "Damaged in transit. In date, but damaged food is not saleable food.")
	if err != nil {
		return err
	}

	if _, err := r.Append(Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: r3, Method: DisposalDestroyed, DoneOn: t.AddDays(-100), Qty: 12,
		Witness: "godown supervisor (worked example)", DocRef: "DEST/EX/01",
	}, Note: "Destroyed in the godown. The claim against it carried on regardless — and was late."}); err != nil {
		return err
	}

	c1, err := r.Append(Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "DEMOFOODS", LodgedOn: t.AddDays(-12), DocNo: "DN/EX/014",
		ReturnIDs: []string{r1, r3},
	}, Note: "One provable return inside the window, one past it. Sent together."})
	if err != nil {
		return err
	}

	if _, err := r.Append(Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: c1.ID, Outcome: OutcomeCreditNote, CNNumber: "DF/CN/EX/8891",
		CNDate: t.AddDays(-4), TaxCredit: true, TaxableMinor: 60000, TaxMinor: 3000,
	}, Note: "The company credited the in-window line and said nothing at all about the other one."}); err != nil {
		return err
	}

	if _, err := r.Append(Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "DEMOFOODS", LodgedOn: t.AddDays(-6), DocNo: "DN/EX/015",
		ReturnIDs: []string{r6},
	}, Note: "Lodged, nothing back yet. Open, not settled."}); err != nil {
		return err
	}

	c3, err := r.Append(Entry{Kind: KindClaim, Claim: &ClaimBody{
		Company: "DEMOFOODS", LodgedOn: t.AddDays(-1), DocNo: "DN/EX/016",
		ReturnIDs: []string{r4},
	}, Note: "Near-expiry stock pulled early and claimed."})
	if err != nil {
		return err
	}

	if _, err := r.Append(Entry{Kind: KindSettlement, Settlement: &SettlementBody{
		ClaimID: c3.ID, Outcome: OutcomeRejected, RejectedMinor: 94500,
	}, Reason: "Refused in full: the company's claims desk says near-expiry stock is not accepted on a market return (fictional reason for the worked example)."}); err != nil {
		return err
	}

	// The correction that proves the food-safety line. Somebody re-inspects the
	// damaged sauce and decides the outer cartons were crushed but the bottles
	// are fine. The correction is recorded, is read, and does NOT put the stock
	// back into saleable inventory.
	corrected := *r.mustReturn(r6)
	corrected.Condition = CondSaleable
	corrected.Reason = ReasonRangeChange
	if _, err := r.Append(Entry{
		Kind: KindReturn, Supersedes: r6, Return: &corrected,
		Reason: "Re-inspected on the dock: outer cartons crushed, inner bottles intact and in date.",
		Note:   "Watch what this does NOT do. The stock stays quarantined, and the tool says why.",
	}); err != nil {
		return err
	}

	return nil
}
