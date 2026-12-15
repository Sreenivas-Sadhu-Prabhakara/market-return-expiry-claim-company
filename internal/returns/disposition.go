package returns

import "fmt"

// disposition.go holds the one rule in this tool that is not commercial policy
// and not negotiable:
//
//	EXPIRED STOCK NEVER RE-ENTERS SALEABLE INVENTORY.
//
// That is a food-safety line, not an accounting one. Nothing in a claim
// deadline, a company's returns circular or a month-end stock value changes it,
// and so the state machine below has NO transition from quarantined to
// saleable — not by a later entry, not by a correction, not by any order of
// entries at all. There is no code path to look for, because there is none. The
// test suite proves that by brute force rather than by example.
//
// The corollary is deliberate and is stated to the operator in those words: if
// the original record was wrong — the wrong year keyed into an expiry, the
// wrong condition ticked — the correction is still recorded and still read, but
// the stock stays quarantined on this register. Putting goods back on sale is a
// decision made with the pack in hand and the printed date visible, in a stock
// register, not by amending a returns ledger after the fact.

// Disposition is where a return has got to, physically.
type Disposition string

const (
	// DispSaleable is in-date, undamaged stock that may go back into saleable
	// inventory.
	DispSaleable Disposition = "saleable"
	// DispHeld is stock awaiting the operator's decision: still in date, but
	// short-dated or past a best-before.
	DispHeld Disposition = "held"
	// DispQuarantined is stock that may not be sold. Terminal.
	DispQuarantined Disposition = "quarantined"
	// DispDestroyed is quarantined stock that has been disposed of. Terminal.
	DispDestroyed Disposition = "destroyed"
	// DispSuperseded is a return record that a later correction replaced.
	DispSuperseded Disposition = "superseded"
)

// Label is the interface's wording for a disposition.
func (d Disposition) Label() string {
	switch d {
	case DispSaleable:
		return "saleable — may go back into stock"
	case DispHeld:
		return "held — decide: mark down, or claim"
	case DispQuarantined:
		return "QUARANTINED — for destruction, never for sale"
	case DispDestroyed:
		return "destroyed"
	case DispSuperseded:
		return "superseded by a correction"
	}
	return string(d)
}

// DispositionState is the answer for one return, with the sentence that says
// why. The reason is never omitted: a quarantine the operator cannot explain to
// the company's claims desk is a quarantine they will argue with.
type DispositionState struct {
	State Disposition `json:"state"`
	Why   string      `json:"why"`
	// Terminal is true when no entry, in any order, can ever make this stock
	// saleable again.
	Terminal bool `json:"terminal"`
	// CanReturnToStock is the plain answer to the only question a godown
	// supervisor asks about a carton.
	CanReturnToStock bool `json:"canReturnToStock"`
	// Blocked is set when the operator asked to put it back and may not.
	BlockedWhy string `json:"blockedWhy,omitempty"`

	DisposalID string `json:"disposalId,omitempty"`
	DisposedOn Date   `json:"disposedOn,omitempty"`
	DisposedBy string `json:"disposedBy,omitempty"`
}

// expiredByDate reports whether the printed date on the pack puts the stock
// past a use-by. Only DateExpiry does that: "best before" is a quality
// statement and the judgement about stock past it belongs to the operator, so
// this tool holds that stock rather than quarantining it, and says which it is.
func expiredByDate(b ReturnBody, asOf Date) bool {
	if b.DateKind != DateExpiry || b.PackDate.Zero() {
		return false
	}
	// Stock is good through the whole of the printed day; it is past its date
	// the day after.
	return asOf.After(b.PackDate)
}

// rawDisposition is what one recorded version of a return implies on its own,
// with no history behind it. The register's DispositionOf combines this across
// every version in a correction chain, so that a correction can never lift a
// quarantine.
func rawDisposition(b ReturnBody, asOf Date) (Disposition, string) {
	switch b.Condition {
	case CondExpired:
		return DispQuarantined, "logged as expired at the outlet; expired stock may not be sold"
	case CondDamaged:
		return DispQuarantined, "logged as damaged, leaking, swollen or infested; damaged food is not saleable food"
	}
	if expiredByDate(b, asOf) {
		return DispQuarantined, fmt.Sprintf("the use-by/expiry date printed on the pack, %s, has passed", b.PackDate)
	}
	switch b.Condition {
	case CondNearExpiry:
		if b.PackDate.Zero() {
			return DispHeld, "logged as near expiry with no printed date recorded; decide with the pack in hand"
		}
		return DispHeld, fmt.Sprintf("still in date (%s %s) but pulled as short-dated; mark it down or claim it", b.DateKind, b.PackDate)
	case CondSaleable:
		if b.DateKind == DateBestBefore && !b.PackDate.Zero() && asOf.After(b.PackDate) {
			return DispHeld, fmt.Sprintf("past its best-before date of %s. Best before is a quality date, not a safety one, so this tool does not quarantine it — the decision is yours, and it is yours to justify", b.PackDate)
		}
		return DispSaleable, "logged as in date and undamaged"
	}
	// An unparsed condition must never read as saleable.
	return DispHeld, fmt.Sprintf("condition %q is not one this tool recognises; it is held rather than assumed saleable", b.Condition)
}

// DispositionOf answers for one return, reading its whole correction chain.
//
// If ANY version of the record — the original or any correction — puts the
// stock in quarantine, the stock is quarantined. That is what makes the rule
// hold under corrections, and it is why there is no argument to this function
// that produces a saleable answer for stock once recorded as expired.
func (r *Register) DispositionOf(id string, asOf Date) DispositionState {
	entry, ok := r.Entry(id)
	if !ok || entry.Kind != KindReturn || entry.Return == nil {
		return DispositionState{
			State: DispHeld,
			Why:   fmt.Sprintf("there is no return %q on this register, so this tool cannot say anything about it", id),
		}
	}

	live := r.LiveVersion(id)
	state, why := rawDisposition(*r.mustReturn(live), asOf)

	// Walk every version in the chain, original first. A quarantine anywhere in
	// the lineage sticks.
	for _, version := range r.Lineage(id) {
		body := r.mustReturn(version)
		if body == nil {
			continue
		}
		vState, vWhy := rawDisposition(*body, asOf)
		if vState == DispQuarantined {
			state = DispQuarantined
			if version != live {
				why = fmt.Sprintf("%s (recorded on entry %s, which a later correction replaced; a correction cannot return quarantined stock to saleable)", vWhy, version)
			} else {
				why = vWhy
			}
			break
		}
	}

	out := DispositionState{State: state, Why: why}

	if id != live {
		// The caller asked about a record that has been corrected. Say so, but
		// keep a quarantine visible: the carton is still quarantined whichever
		// version of the paperwork you are reading.
		if state == DispQuarantined {
			out.Why = why + ". This record was superseded by " + live
		} else {
			out.State = DispSuperseded
			out.Why = "superseded by " + live
		}
	}

	switch out.State {
	case DispQuarantined:
		out.Terminal = true
		out.BlockedWhy = "Quarantined stock cannot go back into saleable inventory on this register, and no entry — including a correction — will change that. If the original record was wrong, the correction is still recorded and still read here; but the decision to sell goods is made with the pack in hand and its printed date visible, in your stock register, not by amending a returns ledger."
		if d, ok := r.disposalFor(live); ok {
			out.State = DispDestroyed
			out.DisposalID = d.ID
			out.DisposedOn = d.Disposal.DoneOn
			out.DisposedBy = string(d.Disposal.Method)
			out.Why = fmt.Sprintf("%s; disposed of on %s (%s)", why, d.Disposal.DoneOn, d.Disposal.Method)
		}
	case DispDestroyed:
		out.Terminal = true
	case DispSaleable:
		out.CanReturnToStock = true
	case DispHeld:
		out.CanReturnToStock = true
	}
	return out
}

// mustReturn pulls the return body for an entry id, or nil.
func (r *Register) mustReturn(id string) *ReturnBody {
	e, ok := r.Entry(id)
	if !ok || e.Kind != KindReturn {
		return nil
	}
	return e.Return
}

// disposalFor finds the live disposal entry against a return, if any.
func (r *Register) disposalFor(returnID string) (Entry, bool) {
	for _, e := range r.Entries {
		if e.Kind != KindDisposal || e.Disposal == nil {
			continue
		}
		if e.Disposal.ReturnID != returnID {
			continue
		}
		if r.supersededBy[e.ID] != "" {
			continue
		}
		return e, true
	}
	return Entry{}, false
}
