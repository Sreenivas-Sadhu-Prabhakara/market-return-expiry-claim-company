package returns

import (
	"fmt"
	"strings"
)

// policy.go turns one company's claim window into a deadline for one return,
// and says in words what that deadline was counted from.
//
// Three things it will not do:
//
//  1. It will not invent a window. A company with no window recorded produces
//     WindowUnknown, which reads "this tool does not know this company's return
//     policy" and never "in time".
//  2. It will not hide a window it cannot apply. A window counted from the date
//     printed on the pack, for a pack with no printed date, produces
//     WindowUndatable and says so.
//  3. It will not drop a return whose window has closed. A closed window is a
//     loud verdict with the deadline, the basis, the source and the number of
//     days late — because the claim can still be sent, and what the operator
//     needs is the number to argue about, not silence.

type WindowState string

const (
	// WindowUnknown: no window is recorded for this company. The tool cannot
	// say whether the return is in time and will not pretend otherwise.
	WindowUnknown WindowState = "unknown"
	// WindowNone: the operator has recorded, with a source, that this company
	// sets no claim window at all.
	WindowNone WindowState = "no-window"
	// WindowOpen: the claim is inside the window.
	WindowOpen WindowState = "in-window"
	// WindowClosed: the window has passed.
	WindowClosed WindowState = "closed"
	// WindowUndatable: the window is recorded but needs a date this return does
	// not carry.
	WindowUndatable WindowState = "undatable"
)

// WindowVerdict is the answer for one return under one window. Every field the
// operator would have to justify to a claims desk is on it: the deadline, what
// it was counted from, where the window was read, and whether anyone has
// confirmed it against the company's own policy.
type WindowVerdict struct {
	State    WindowState `json:"state"`
	Deadline Date        `json:"deadline"`

	Basis     WindowBasis `json:"basis"`
	BasisText string      `json:"basisText"`
	Days      int         `json:"days"`

	Source        string `json:"source"`
	EffectiveFrom Date   `json:"effectiveFrom"`
	Confirmed     bool   `json:"confirmed"`

	// Against is the date the verdict was measured on: the day the claim was
	// lodged for a return already on a claim, or the day being asked about for
	// one that is not.
	Against      Date   `json:"against"`
	AgainstLabel string `json:"againstLabel"`

	DaysLeft int `json:"daysLeft"`
	DaysLate int `json:"daysLate"`

	Why string `json:"why"`
}

// AtRisk reports whether this return's value is in doubt on the window alone.
func (v WindowVerdict) AtRisk() bool {
	return v.State == WindowClosed || v.State == WindowUnknown || v.State == WindowUndatable
}

// WindowFor applies a window to a return as at a date. It is pure: the whole
// of this tool's deadline arithmetic is here and nowhere else.
func WindowFor(w Window, b ReturnBody, against Date, againstLabel string) WindowVerdict {
	v := WindowVerdict{
		Basis:         w.Basis,
		Days:          w.Days,
		BasisText:     w.Basis.Label(w.Days),
		Source:        w.Source,
		EffectiveFrom: w.EffectiveFrom,
		Confirmed:     w.Confirmed,
		Against:       against,
		AgainstLabel:  againstLabel,
	}

	switch w.Basis {
	case BasisNotRecorded, "":
		v.State = WindowUnknown
		v.Why = "No claim window is recorded for this company, so this tool cannot say whether the claim is in time — and it will not guess. " +
			"Ask the company's claims desk or read the distributor agreement, then record the window with its basis and where you read it. " +
			"Until then treat every figure for this company as undated: a return nobody can date is a return that gets written off."
		return v
	case BasisNoWindow:
		v.State = WindowNone
		v.Why = fmt.Sprintf("Not time-barred: the policy you recorded (%s) states no claim window for this company.", sourceOrUnnamed(w.Source))
		if !w.Confirmed {
			v.Why += " UNCONFIRMED — nobody has ticked that this was read in the company's own policy, so every document for this company is stamped DRAFT."
		}
		return v
	}

	var from Date
	var fromLabel string
	switch w.Basis {
	case BasisAfterPackDate, BasisBeforePackDate:
		if b.DateKind == DateNonePrinted || b.PackDate.Zero() {
			v.State = WindowUndatable
			v.Why = fmt.Sprintf("This company's window runs %s, and no printed date is recorded on this return. "+
				"The deadline cannot be worked out, so this tool reports no deadline rather than an encouraging one. Read the date off the pack and correct the entry.", v.BasisText)
			return v
		}
		from, fromLabel = b.PackDate, fmt.Sprintf("the %s date printed on the pack, %s", b.DateKind, b.PackDate)
	case BasisAfterReturn:
		if b.ReturnedOn.Zero() {
			v.State = WindowUndatable
			v.Why = "This company's window runs from the collection date, and none is recorded on this return."
			return v
		}
		from, fromLabel = b.ReturnedOn, fmt.Sprintf("the day the stock was collected, %s", b.ReturnedOn)
	case BasisAfterReturnMonthEnd:
		if b.ReturnedOn.Zero() {
			v.State = WindowUndatable
			v.Why = "This company's window runs from the end of the collection month, and no collection date is recorded on this return."
			return v
		}
		from = b.ReturnedOn.EndOfMonth()
		fromLabel = fmt.Sprintf("the end of the month the stock was collected in, %s", from)
	}

	if w.Basis == BasisBeforePackDate {
		v.Deadline = from.AddDays(-w.Days)
	} else {
		v.Deadline = from.AddDays(w.Days)
	}

	days := DaysBetween(against, v.Deadline)
	if days >= 0 {
		v.State, v.DaysLeft = WindowOpen, days
		v.Why = fmt.Sprintf("In the window with %d day(s) to spare. The deadline of %s is %s, counted from %s. Window read from: %s.",
			days, v.Deadline, v.BasisText, fromLabel, sourceOrUnnamed(w.Source))
	} else {
		v.State, v.DaysLate = WindowClosed, -days
		v.Why = fmt.Sprintf("THE CLAIM WINDOW HAS CLOSED — %d day(s) late. The deadline was %s (%s, counted from %s), and %s is %s. "+
			"The claim is not dropped and the value stays on this register as open: send it and argue it if you mean to, but expect it to be refused on the window. Window read from: %s.",
			-days, v.Deadline, v.BasisText, fromLabel, againstLabel, against, sourceOrUnnamed(w.Source))
	}
	if !w.Confirmed {
		v.Why += " UNCONFIRMED — nobody has ticked that this window was read in the company's own policy, so every document for this company is stamped DRAFT."
	}
	return v
}

// sourceOrUnnamed renders the policy source for a sentence. It trims a trailing
// full stop so that quoting a source that already ends in one does not produce
// "..", and it never silently renders an empty source as nothing.
func sourceOrUnnamed(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), ".")
	if s == "" {
		return "no source named"
	}
	return s
}

// WindowForReturn applies the right window to a return: the one snapshotted on
// its claim if it is on one, otherwise the company's window as it stands now,
// measured against the day being asked about.
func (r *Register) WindowForReturn(returnID string, asOf Date) WindowVerdict {
	live := r.LiveVersion(returnID)
	body := r.mustReturn(live)
	if body == nil {
		return WindowVerdict{State: WindowUnknown, Why: "there is no such return on this register"}
	}
	if claimID := r.ClaimOf(live); claimID != "" {
		claim, _ := r.Entry(claimID)
		return WindowFor(claim.Claim.AppliedWindow, *body, claim.Claim.LodgedOn,
			fmt.Sprintf("the day claim %s was lodged", claimID))
	}
	company, ok := r.Company(body.Company)
	if !ok {
		return WindowVerdict{State: WindowUnknown, Why: fmt.Sprintf("company %q is not on this register", body.Company)}
	}
	return WindowFor(company.Window, *body, asOf, "the day asked about")
}
