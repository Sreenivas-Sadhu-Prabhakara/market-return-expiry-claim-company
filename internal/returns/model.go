package returns

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// The ledger
// ---------------------------------------------------------------------------

// Kind is what one ledger entry records. Every kind goes into the same
// append-only slice in the order it was recorded, and every derived figure in
// this tool comes from replaying that slice. Nothing is edited and nothing is
// deleted: a correction is a new entry that names the one it supersedes.
type Kind string

const (
	// KindReturn is stock taken back from an outlet.
	KindReturn Kind = "return"
	// KindDisposal is quarantined stock physically dealt with — destroyed,
	// denatured, or handed to the company's own collection.
	KindDisposal Kind = "disposal"
	// KindClaim is a claim lodged on a principal company, naming the returns
	// it is made up of.
	KindClaim Kind = "claim"
	// KindSettlement is what came back: a credit note, or a rejection.
	KindSettlement Kind = "settlement"
)

// Entry is one row of the append-only ledger. The body for the entry's kind is
// set and the others are nil.
type Entry struct {
	ID string `json:"id"`

	Kind Kind `json:"kind"`

	// RecordedAt is when this tool was told, in UTC. It is set by the tool and
	// never by the operator or by an import, and it is the only date in the
	// entry that is not somebody's assertion.
	RecordedAt string `json:"recordedAt"`

	// Supersedes names an earlier entry of the same kind that this one
	// replaces. The earlier entry stays in the ledger and stays readable; it
	// is marked superseded and drops out of every total.
	Supersedes string `json:"supersedes,omitempty"`

	// Reason is why this entry supersedes another, why a claim was rejected,
	// or why stock was disposed of. It is required on a superseding entry.
	Reason string `json:"reason,omitempty"`

	Note string `json:"note,omitempty"`

	Return     *ReturnBody     `json:"return,omitempty"`
	Disposal   *DisposalBody   `json:"disposal,omitempty"`
	Claim      *ClaimBody      `json:"claim,omitempty"`
	Settlement *SettlementBody `json:"settlement,omitempty"`
}

// ---------------------------------------------------------------------------
// A return
// ---------------------------------------------------------------------------

// DateKind says what the date printed on the pack actually is. The difference
// matters: food past a use-by or expiry date may not be sold at all, while
// "best before" is a quality statement and the decision about stock past it is
// the operator's — so the tool keeps them apart and never treats one as the
// other.
type DateKind string

const (
	DateExpiry      DateKind = "expiry"      // use by / expiry / "not for sale after"
	DateBestBefore  DateKind = "best-before" // best before / best if used by
	DateNonePrinted DateKind = "none-printed"
)

// Condition is the field team's call on the stock in the carton, made with the
// pack in hand. It is the single most consequential field in this tool,
// because it decides whether the stock can ever be sold again.
type Condition string

const (
	// CondExpired is stock past its printed use-by or expiry date. It is
	// quarantined for destruction and there is no route back.
	CondExpired Condition = "expired"
	// CondDamaged is leaking, crushed, infested, swollen or opened stock. Also
	// quarantined: damaged food is not saleable food.
	CondDamaged Condition = "damaged"
	// CondNearExpiry is stock still inside its date but too short-dated for the
	// outlet to sell. It is held for a decision, and may go back into stock
	// only while it is genuinely still in date.
	CondNearExpiry Condition = "near-expiry"
	// CondSaleable is in-date, undamaged stock coming back for a commercial
	// reason — a range change, an overstock, a closed outlet.
	CondSaleable Condition = "saleable"
)

// ReturnReason is why the outlet sent it back, which is what the company's
// claims desk codes the claim against. It is kept separate from Condition on
// purpose: "scheme stock not sold" is a reason, and whether that stock is still
// saleable is a different question with a different answer.
type ReturnReason string

const (
	ReasonExpired      ReturnReason = "expired"
	ReasonNearExpiry   ReturnReason = "near-expiry"
	ReasonDamaged      ReturnReason = "damaged-in-transit"
	ReasonLeaking      ReturnReason = "leaking-or-infested"
	ReasonNotSold      ReturnReason = "not-sold-slow-moving"
	ReasonRangeChange  ReturnReason = "range-change-or-delisted"
	ReasonWrongSupply  ReturnReason = "wrong-or-short-supply"
	ReasonOutletClosed ReturnReason = "outlet-closed"
	ReasonOther        ReturnReason = "other"
)

// ReturnBody is a carton of stock taken off an outlet's shelf.
type ReturnBody struct {
	Company    string `json:"company"` // the principal's code on this register
	Outlet     string `json:"outlet"`  // the retailer's name
	OutletCode string `json:"outletCode,omitempty"`
	Beat       string `json:"beat,omitempty"` // the route/beat it was collected on
	SKU        string `json:"sku"`
	SKUName    string `json:"skuName,omitempty"`

	// Batch is the batch or lot code printed on the pack. It may be empty, and
	// when it is, the return is reported as UNPROVABLE and cannot go on a
	// claim — a missing batch is precisely why claim value gets written off.
	Batch string `json:"batch"`

	DateKind DateKind `json:"dateKind"`
	// PackDate is the date printed on the pack, read as DateKind says.
	PackDate Date `json:"packDate"`

	// ReturnedOn is the day the stock was collected from the outlet, as
	// asserted by whoever collected it. RecordedAt on the entry is when this
	// tool was told. They are different fields because they are different
	// facts.
	ReturnedOn Date `json:"returnedOn"`

	Reason    ReturnReason `json:"reason"`
	Condition Condition    `json:"condition"`

	Qty  int64  `json:"qty"`
	Unit string `json:"unit"` // "pack", "case", "bottle" — the operator's own word

	// RateMinor is the rate per unit being claimed, in minor units. It is the
	// operator's figure off their own purchase invoice or the company's rate
	// list. This tool never derives it.
	RateMinor int64 `json:"rateMinor"`
	// TaxRateBp is the tax rate on that SKU in basis points, also off the
	// operator's own purchase invoice.
	TaxRateBp int64 `json:"taxRateBp"`

	// PhotoRef is a note or a path on this machine saying where the photograph
	// of the carton is kept. The photograph itself is never read, copied or
	// stored by this tool, and never leaves the machine.
	PhotoRef string `json:"photoRef,omitempty"`
}

// ---------------------------------------------------------------------------
// A disposal
// ---------------------------------------------------------------------------

type DisposalMethod string

const (
	DisposalDestroyed  DisposalMethod = "destroyed"
	DisposalDenatured  DisposalMethod = "denatured"
	DisposalToCompany  DisposalMethod = "collected-by-company"
	DisposalToRecycler DisposalMethod = "handed-to-authorised-handler"
)

// DisposalBody records that quarantined stock has physically left the godown.
// Every disposal method here is terminal and none of them is a route back to
// saleable stock.
type DisposalBody struct {
	ReturnID string         `json:"returnId"`
	Method   DisposalMethod `json:"method"`
	DoneOn   Date           `json:"doneOn"`
	Qty      int64          `json:"qty"`
	Witness  string         `json:"witness,omitempty"`
	DocRef   string         `json:"docRef,omitempty"` // destruction certificate, gate pass number
}

// ---------------------------------------------------------------------------
// A claim
// ---------------------------------------------------------------------------

// ClaimBody is a claim lodged on one principal company. The claim's VALUE is
// not stored: it is replayed from the returns named here every time it is
// asked for, so it cannot drift away from them. What is stored is the policy
// window the claim was judged under at the moment it was lodged, so that a
// later change to the company's policy does not rewrite what was decided.
type ClaimBody struct {
	Company   string   `json:"company"`
	LodgedOn  Date     `json:"lodgedOn"`
	DocNo     string   `json:"docNo"` // the distributor's own debit note / claim number
	ReturnIDs []string `json:"returnIds"`

	AppliedWindow Window `json:"appliedWindow"`

	// Withdrawn marks a claim the distributor pulled back. It is set only by a
	// superseding entry, never by an edit.
	Withdrawn bool `json:"withdrawn,omitempty"`
}

// ---------------------------------------------------------------------------
// A settlement
// ---------------------------------------------------------------------------

type Outcome string

const (
	// OutcomeCreditNote is a credit note the company actually issued. The
	// figures are recorded exactly as the company stated them and are never
	// recomputed from the claim.
	OutcomeCreditNote Outcome = "credit-note"
	// OutcomeRejected is value the company refused, with its reason.
	OutcomeRejected Outcome = "rejected"
)

// SettlementBody is one thing that came back from the company against a claim.
type SettlementBody struct {
	ClaimID string  `json:"claimId"`
	Outcome Outcome `json:"outcome"`

	// For a credit note: the company's own number and date, and the figures
	// printed on it.
	CNNumber string `json:"cnNumber,omitempty"`
	CNDate   Date   `json:"cnDate,omitempty"`
	// TaxCredit says whether the company's credit note carried a tax
	// adjustment (a "tax" credit note) or was a financial credit note without
	// one. The tool records which; it does not decide which was correct.
	TaxCredit bool `json:"taxCredit,omitempty"`

	TaxableMinor int64 `json:"taxableMinor,omitempty"`
	TaxMinor     int64 `json:"taxMinor,omitempty"`

	// For a rejection: the value the company refused.
	RejectedMinor int64 `json:"rejectedMinor,omitempty"`
}

// ---------------------------------------------------------------------------
// Companies and their policy
// ---------------------------------------------------------------------------

// WindowBasis is what the claim window is counted from. It is printed next to
// every deadline the window produces, because the number of days means nothing
// without it.
type WindowBasis string

const (
	// BasisNotRecorded is where every company starts. The tool knows no window
	// for this company and says so, loudly, rather than guessing one.
	BasisNotRecorded WindowBasis = "not-recorded"
	// BasisNoWindow is the operator stating positively that this company sets
	// no window. That is a different fact from not knowing, and is only
	// accepted with the policy reference that says so.
	BasisNoWindow WindowBasis = "no-window"
	// BasisAfterPackDate: the claim must reach the company within N days AFTER
	// the date printed on the pack.
	BasisAfterPackDate WindowBasis = "after-pack-date"
	// BasisBeforePackDate: the stock must be back with the company at least N
	// days BEFORE the date printed on the pack.
	BasisBeforePackDate WindowBasis = "before-pack-date"
	// BasisAfterReturn: within N days after the stock was collected from the
	// outlet.
	BasisAfterReturn WindowBasis = "after-return"
	// BasisAfterReturnMonthEnd: within N days after the end of the month in
	// which the stock was collected.
	BasisAfterReturnMonthEnd WindowBasis = "after-return-month-end"
)

// Window is one company's returns-claim window, as the operator read it off
// that company's own policy. Nothing in it is seeded.
type Window struct {
	Basis WindowBasis `json:"basis"`
	Days  int         `json:"days"`

	// Source is where the operator read it: the circular number, the clause of
	// the distributor agreement, the claims-desk email. It is printed beside
	// every deadline and on every claim document.
	Source string `json:"source"`
	// EffectiveFrom is the date the policy the operator read took effect.
	EffectiveFrom Date `json:"effectiveFrom"`
	// Confirmed is the operator stating they have read this in the company's
	// own policy document, not remembered it. Until it is set, every claim
	// document for the company is stamped DRAFT and the claim cannot be lodged.
	Confirmed bool `json:"confirmed"`
}

// Company is one principal whose stock comes back.
type Company struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	TaxID  string `json:"taxId,omitempty"` // GSTIN in India, TIN in the Philippines
	Desk   string `json:"desk,omitempty"`  // the claims desk contact, in the operator's words
	Window Window `json:"window"`
	Notes  string `json:"notes,omitempty"`
}

// CreditNoteLimit is the statutory outer limit on when a credit note may still
// carry a tax adjustment. This tool ships NO value for it: see params.go. It is
// recorded only if the operator looks it up and enters it.
type CreditNoteLimit struct {
	Days      int    `json:"days"`
	Source    string `json:"source"`
	Confirmed bool   `json:"confirmed"`
}

// Recorded reports whether the operator has entered a limit at all.
func (l CreditNoteLimit) Recorded() bool { return l.Days > 0 && l.Confirmed }

// Business is who is making the claim.
type Business struct {
	Name     string   `json:"name"`
	TaxID    string   `json:"taxId,omitempty"`
	Address  string   `json:"address,omitempty"`
	Place    string   `json:"place,omitempty"`
	Currency Currency `json:"currency"`

	CreditNoteLimit CreditNoteLimit `json:"creditNoteLimit"`
}

// ---------------------------------------------------------------------------
// enum parsing — every one refuses an unknown value rather than defaulting
// ---------------------------------------------------------------------------

func clean(raw string) string { return strings.ToLower(strings.TrimSpace(raw)) }

func ParseDateKind(raw string) (DateKind, error) {
	switch DateKind(clean(raw)) {
	case DateExpiry:
		return DateExpiry, nil
	case DateBestBefore:
		return DateBestBefore, nil
	case DateNonePrinted:
		return DateNonePrinted, nil
	}
	return "", fmt.Errorf("%q is not a kind of printed date: use expiry, best-before or none-printed", raw)
}

func ParseCondition(raw string) (Condition, error) {
	switch Condition(clean(raw)) {
	case CondExpired:
		return CondExpired, nil
	case CondDamaged:
		return CondDamaged, nil
	case CondNearExpiry:
		return CondNearExpiry, nil
	case CondSaleable:
		return CondSaleable, nil
	}
	return "", fmt.Errorf("%q is not a condition: use expired, damaged, near-expiry or saleable", raw)
}

func ParseReason(raw string) (ReturnReason, error) {
	switch ReturnReason(clean(raw)) {
	case ReasonExpired, ReasonNearExpiry, ReasonDamaged, ReasonLeaking, ReasonNotSold,
		ReasonRangeChange, ReasonWrongSupply, ReasonOutletClosed, ReasonOther:
		return ReturnReason(clean(raw)), nil
	}
	return "", fmt.Errorf("%q is not a return reason on this register", raw)
}

func ParseDisposalMethod(raw string) (DisposalMethod, error) {
	switch DisposalMethod(clean(raw)) {
	case DisposalDestroyed, DisposalDenatured, DisposalToCompany, DisposalToRecycler:
		return DisposalMethod(clean(raw)), nil
	}
	return "", fmt.Errorf("%q is not a disposal method on this register", raw)
}

func ParseOutcome(raw string) (Outcome, error) {
	switch Outcome(clean(raw)) {
	case OutcomeCreditNote:
		return OutcomeCreditNote, nil
	case OutcomeRejected:
		return OutcomeRejected, nil
	}
	return "", fmt.Errorf("%q is not a settlement outcome: use credit-note or rejected", raw)
}

func ParseBasis(raw string) (WindowBasis, error) {
	switch WindowBasis(clean(raw)) {
	case BasisNotRecorded, "":
		return BasisNotRecorded, nil
	case BasisNoWindow, BasisAfterPackDate, BasisBeforePackDate, BasisAfterReturn, BasisAfterReturnMonthEnd:
		return WindowBasis(clean(raw)), nil
	}
	return "", fmt.Errorf("%q is not a claim-window basis this tool knows", raw)
}

// Label is the human sentence for a basis, used wherever a deadline is shown.
func (b WindowBasis) Label(days int) string {
	switch b {
	case BasisAfterPackDate:
		return fmt.Sprintf("within %d days after the date printed on the pack", days)
	case BasisBeforePackDate:
		return fmt.Sprintf("at least %d days before the date printed on the pack", days)
	case BasisAfterReturn:
		return fmt.Sprintf("within %d days after the stock was collected from the outlet", days)
	case BasisAfterReturnMonthEnd:
		return fmt.Sprintf("within %d days after the end of the month the stock was collected in", days)
	case BasisNoWindow:
		return "no claim window — the company's policy states none"
	}
	return "no claim window recorded for this company"
}

// ConditionLabel and ReasonLabel give the interface a readable form without a
// second copy of the vocabulary in JavaScript.
func (c Condition) Label() string {
	switch c {
	case CondExpired:
		return "expired — past its printed date"
	case CondDamaged:
		return "damaged — leaking, crushed, infested or opened"
	case CondNearExpiry:
		return "near expiry — still in date, too short-dated to sell"
	case CondSaleable:
		return "saleable — in date and undamaged"
	}
	return string(c)
}

func (r ReturnReason) Label() string {
	switch r {
	case ReasonExpired:
		return "expired at the outlet"
	case ReasonNearExpiry:
		return "near expiry, pulled early"
	case ReasonDamaged:
		return "damaged in transit or handling"
	case ReasonLeaking:
		return "leaking, swollen or infested"
	case ReasonNotSold:
		return "not sold / slow moving"
	case ReasonRangeChange:
		return "range change or delisted"
	case ReasonWrongSupply:
		return "wrong or short supply"
	case ReasonOutletClosed:
		return "outlet closed"
	case ReasonOther:
		return "other"
	}
	return string(r)
}
