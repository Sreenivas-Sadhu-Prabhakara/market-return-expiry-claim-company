package returns

import (
	"fmt"
	"strings"
	"testing"
)

// ===========================================================================
// THE FOOD-SAFETY PROPERTY
//
// Expired stock never re-enters saleable inventory. These tests prove it by
// enumeration rather than by example, because a property this consequential
// should not depend on somebody having thought of the right example.
// ===========================================================================

// TestNoRecordedVersionOfExpiredStockEverReadsSaleable walks every combination
// of condition, printed-date kind, printed date and day-being-asked-about, and
// checks the pure rule: anything expired is quarantined, and nothing expired is
// ever saleable or returnable to stock.
func TestNoRecordedVersionOfExpiredStockEverReadsSaleable(t *testing.T) {
	base := Today()
	conditions := []Condition{CondExpired, CondDamaged, CondNearExpiry, CondSaleable, Condition(""), Condition("looks ok")}
	kinds := []DateKind{DateExpiry, DateBestBefore, DateNonePrinted}
	offsets := []int{-400, -90, -1, 0, 1, 90, 400}

	checked := 0
	for _, cond := range conditions {
		for _, kind := range kinds {
			for _, packOffset := range offsets {
				for _, asOfOffset := range offsets {
					body := sampleReturn(base)
					body.Condition = cond
					body.DateKind = kind
					body.PackDate = base.AddDays(packOffset)
					if kind == DateNonePrinted {
						body.PackDate = Date{}
					}
					asOf := base.AddDays(asOfOffset)
					state, why := rawDisposition(body, asOf)
					checked++

					expired := cond == CondExpired ||
						(kind == DateExpiry && body.PackDate.Zero() == false && asOf.After(body.PackDate))
					if expired && state != DispQuarantined {
						t.Fatalf("condition=%q kind=%q pack=%s asOf=%s gave %q (%s); expired stock must be quarantined",
							cond, kind, body.PackDate, asOf, state, why)
					}
					if cond == CondDamaged && state != DispQuarantined {
						t.Fatalf("damaged stock gave %q; damaged food is not saleable food", state)
					}
					if state == DispSaleable && cond != CondSaleable {
						t.Fatalf("condition=%q kind=%q pack=%s asOf=%s read as SALEABLE; only stock logged saleable may",
							cond, kind, body.PackDate, asOf)
					}
				}
			}
		}
	}
	if checked < 700 {
		t.Fatalf("only %d combinations were checked; the enumeration is not covering the space", checked)
	}
}

// TestQuarantineIsMonotoneInTime: once quarantined on a day, quarantined on
// every later day. A near-expiry carton that sits in the godown past its date
// becomes expired stock and must not drift back to held.
func TestQuarantineIsMonotoneInTime(t *testing.T) {
	base := Today()
	for _, cond := range []Condition{CondExpired, CondDamaged, CondNearExpiry, CondSaleable} {
		for _, kind := range []DateKind{DateExpiry, DateBestBefore} {
			body := sampleReturn(base)
			body.Condition = cond
			body.DateKind = kind
			body.PackDate = base
			quarantinedFrom := -1
			for offset := -10; offset <= 10; offset++ {
				state, _ := rawDisposition(body, base.AddDays(offset))
				if state == DispQuarantined && quarantinedFrom < 0 {
					quarantinedFrom = offset
				}
				if quarantinedFrom >= 0 && state != DispQuarantined {
					t.Fatalf("condition=%q kind=%q was quarantined at day %d and %q at day %d; quarantine cannot be undone by the calendar",
						cond, kind, quarantinedFrom, state, offset)
				}
			}
		}
	}
}

// TestNoSequenceOfEntriesReturnsExpiredStockToSale is the exhaustive one. It
// logs an expired return and then tries every sequence of up to three further
// entries — corrections claiming the stock is fine, disposals, claims,
// settlements, other returns — and after every single step checks that no
// version of the record, on any day, reads as saleable or returnable to stock.
func TestNoSequenceOfEntriesReturnsExpiredStockToSale(t *testing.T) {
	today := Today()

	// Every move somebody could make that might plausibly be an attempt to put
	// the stock back. Each returns a short name for the failure message.
	type move struct {
		name string
		do   func(r *Register, root string)
	}
	correction := func(name string, mutate func(*ReturnBody)) move {
		return move{name, func(r *Register, root string) {
			live := r.LiveVersion(root)
			body := r.mustReturn(live)
			if body == nil {
				return
			}
			fixed := *body
			mutate(&fixed)
			_, _ = r.Append(Entry{Kind: KindReturn, Supersedes: live, Return: &fixed, Reason: "re-inspected: " + name})
		}}
	}
	moves := []move{
		correction("in date and fine", func(b *ReturnBody) {
			b.Condition = CondSaleable
			b.DateKind = DateExpiry
			b.PackDate = today.AddDays(300)
			b.Reason = ReasonRangeChange
		}),
		correction("best before, not use by", func(b *ReturnBody) {
			b.Condition = CondSaleable
			b.DateKind = DateBestBefore
			b.PackDate = today.AddDays(-5)
			b.Reason = ReasonNotSold
		}),
		correction("no date printed after all", func(b *ReturnBody) {
			b.Condition = CondSaleable
			b.DateKind = DateNonePrinted
			b.PackDate = Date{}
			b.Reason = ReasonNotSold
		}),
		correction("short dated only", func(b *ReturnBody) {
			b.Condition = CondNearExpiry
			b.DateKind = DateExpiry
			b.PackDate = today.AddDays(20)
			b.Reason = ReasonNearExpiry
		}),
		correction("still damaged", func(b *ReturnBody) { b.Condition = CondDamaged; b.Reason = ReasonDamaged }),
		correction("quantity wrong", func(b *ReturnBody) { b.Qty = 4 }),
		{"dispose of it", func(r *Register, root string) {
			live := r.LiveVersion(root)
			_, _ = r.Append(Entry{Kind: KindDisposal, Disposal: &DisposalBody{
				ReturnID: live, Method: DisposalDestroyed, DoneOn: today, Qty: 1, Witness: "supervisor",
			}})
		}},
		{"lodge a claim", func(r *Register, root string) {
			live := r.LiveVersion(root)
			_, _ = r.Append(Entry{Kind: KindClaim, Claim: &ClaimBody{
				Company: "ACME", LodgedOn: today, DocNo: "DN/1", ReturnIDs: []string{live},
			}})
		}},
		{"record a credit note", func(r *Register, root string) {
			for _, c := range r.LiveClaims() {
				_, _ = r.Append(Entry{Kind: KindSettlement, Settlement: &SettlementBody{
					ClaimID: c.ID, Outcome: OutcomeCreditNote, CNNumber: "CN/1", CNDate: today, TaxableMinor: 100,
				}})
			}
		}},
		{"record a rejection", func(r *Register, root string) {
			for _, c := range r.LiveClaims() {
				_, _ = r.Append(Entry{Kind: KindSettlement, Settlement: &SettlementBody{
					ClaimID: c.ID, Outcome: OutcomeRejected, RejectedMinor: 100,
				}, Reason: "not accepted"})
			}
		}},
		{"log the same batch again as saleable", func(r *Register, root string) {
			body := sampleReturn(today)
			body.Condition = CondSaleable
			body.Reason = ReasonRangeChange
			body.DateKind = DateExpiry
			body.PackDate = today.AddDays(200)
			_, _ = r.Append(Entry{Kind: KindReturn, Return: &body})
		}},
	}

	check := func(t *testing.T, r *Register, root, path string) {
		t.Helper()
		for _, id := range r.Lineage(root) {
			for _, offset := range []int{-400, -30, -1, 0, 1, 30, 400} {
				state := r.DispositionOf(id, today.AddDays(offset))
				if state.State == DispSaleable {
					t.Fatalf("after [%s], %s reads SALEABLE on day %+d — expired stock has re-entered saleable inventory", path, id, offset)
				}
				if state.CanReturnToStock {
					t.Fatalf("after [%s], %s may be returned to stock on day %+d", path, id, offset)
				}
				if state.State != DispQuarantined && state.State != DispDestroyed {
					t.Fatalf("after [%s], %s reads %q on day %+d; expired stock is quarantined or destroyed and nothing else", path, id, state.State, offset)
				}
				if state.BlockedWhy == "" && state.State == DispQuarantined {
					t.Fatalf("after [%s], %s is quarantined with no explanation to give the godown", path, id)
				}
			}
		}
	}

	sequences := 0
	var walk func(t *testing.T, r *Register, root, path string, depth int)
	walk = func(t *testing.T, r *Register, root, path string, depth int) {
		check(t, r, root, path)
		if depth == 0 {
			return
		}
		for _, m := range moves {
			// Each branch gets its own register, replayed from the ledger, so
			// one branch cannot contaminate another.
			branch := replay(t, r)
			m.do(branch, root)
			sequences++
			walk(t, branch, root, path+" > "+m.name, depth-1)
		}
	}

	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 3650))
	body := sampleReturn(today) // expired, by construction
	first := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})
	walk(t, r, first.ID, "logged expired", 3)

	if sequences < 1000 {
		t.Fatalf("only %d sequences were tried; the enumeration is too shallow to be called exhaustive", sequences)
	}
	t.Logf("checked %d entry sequences; none returned expired stock to saleable inventory", sequences)
}

// replay rebuilds a register from another's ledger, which is also a check that
// the ledger alone is enough to reconstruct every derived figure.
func replay(t *testing.T, src *Register) *Register {
	t.Helper()
	out := New()
	out.Business = src.Business
	out.Companies = append([]Company{}, src.Companies...)
	out.Entries = append([]Entry{}, src.Entries...)
	out.Counters = map[Kind]int{}
	for k, v := range src.Counters {
		out.Counters[k] = v
	}
	out.Normalise()
	return out
}

// TestACorrectionCannotLiftAQuarantineAndSaysSo is the human-readable version
// of the property above: the message the operator gets has to explain itself.
func TestACorrectionCannotLiftAQuarantineAndSaysSo(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	first := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	fixed := body
	fixed.Condition = CondSaleable
	fixed.Reason = ReasonRangeChange
	fixed.PackDate = today.AddDays(200)
	second := mustAppend(t, r, Entry{
		Kind: KindReturn, Supersedes: first.ID, Return: &fixed,
		Reason: "wrong year keyed into the expiry date",
	})

	state := r.DispositionOf(second.ID, today)
	if state.State != DispQuarantined {
		t.Fatalf("after the correction the stock reads %q; it must stay quarantined", state.State)
	}
	if !strings.Contains(state.Why, "correction cannot return quarantined stock to saleable") {
		t.Errorf("the reason does not explain why the correction did not help: %q", state.Why)
	}
	if !strings.Contains(state.BlockedWhy, "pack in hand") {
		t.Errorf("the block does not tell the operator what to do instead: %q", state.BlockedWhy)
	}
	// And the correction itself is still recorded and readable.
	if e, ok := r.Entry(second.ID); !ok || e.Return.Condition != CondSaleable {
		t.Error("the correction was not recorded; a refused outcome is not a refused record")
	}
}

// ===========================================================================
// disposals
// ===========================================================================

func TestOnlyQuarantinedStockIsDisposedOf(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))

	fine := sampleReturn(today)
	fine.Condition = CondSaleable
	fine.Reason = ReasonRangeChange
	fine.PackDate = today.AddDays(120)
	ok := mustAppend(t, r, Entry{Kind: KindReturn, Return: &fine})

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: ok.ID, Method: DisposalDestroyed, DoneOn: today, Qty: 10,
	}}, "not quarantined")

	bad := sampleReturn(today)
	gone := mustAppend(t, r, Entry{Kind: KindReturn, Return: &bad})
	mustAppend(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: gone.ID, Method: DisposalDestroyed, DoneOn: today, Qty: 10, Witness: "supervisor",
	}})

	state := r.DispositionOf(gone.ID, today)
	if state.State != DispDestroyed {
		t.Fatalf("after a disposal the return reads %q, want destroyed", state.State)
	}
	if !state.Terminal || state.CanReturnToStock {
		t.Error("destroyed stock is not terminal, or reads as returnable")
	}

	// A second disposal is refused; the first must be superseded instead.
	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: gone.ID, Method: DisposalDenatured, DoneOn: today, Qty: 10,
	}}, "already disposed of")
}

func TestDisposalValidation(t *testing.T) {
	today := Today()
	r := newTestRegister(t, confirmedWindow(BasisAfterPackDate, 90))
	body := sampleReturn(today)
	entry := mustAppend(t, r, Entry{Kind: KindReturn, Return: &body})

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: "R-9999", Method: DisposalDestroyed, DoneOn: today, Qty: 1,
	}}, "no return")

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: entry.ID, Method: "thrown away", DoneOn: today, Qty: 1,
	}}, "not a disposal method")

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: entry.ID, Method: DisposalDestroyed, DoneOn: today, Qty: 99,
	}}, "is not possible")

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: entry.ID, Method: DisposalDestroyed, DoneOn: today.AddDays(-200), Qty: 1,
	}}, "before it was collected")

	mustReject(t, r, Entry{Kind: KindDisposal, Disposal: &DisposalBody{
		ReturnID: entry.ID, Method: DisposalDestroyed, DoneOn: today.AddDays(1), Qty: 1,
	}}, "after today")
}

func TestAnUnknownReturnIsReportedNotAssumed(t *testing.T) {
	r := New()
	state := r.DispositionOf("R-0404", Today())
	if state.State == DispSaleable {
		t.Fatal("a return that is not on the register read as saleable; a lookup miss must never read as an all-clear")
	}
	if !strings.Contains(state.Why, "no return") {
		t.Errorf("the miss was not reported plainly: %q", state.Why)
	}
}

func ExampleRegister_DispositionOf() {
	today := MustParseDate("2026-06-01")
	r := New()
	_, _ = r.PutCompany(Company{Code: "ACME", Name: "Acme", Window: Window{
		Basis: BasisAfterPackDate, Days: 90, Source: "circular", Confirmed: true,
	}})
	body := ReturnBody{
		Company: "ACME", Outlet: "Store", SKU: "SKU-1", Batch: "B1",
		DateKind: DateExpiry, PackDate: today.AddDays(-30), ReturnedOn: today.AddDays(-2),
		Reason: ReasonExpired, Condition: CondExpired, Qty: 5, Unit: "pack", RateMinor: 1000, TaxRateBp: 1800,
	}
	entry, _ := r.Append(Entry{Kind: KindReturn, Return: &body})
	state := r.DispositionOf(entry.ID, today)
	fmt.Println(state.State, "|", state.CanReturnToStock)
	// Output: quarantined | false
}
