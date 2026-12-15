package returns

import (
	"fmt"
	"sort"
	"strings"
)

// claim.go derives everything anybody looks at. Nothing here is stored: every
// figure is replayed from the ledger each time it is asked for, so a claim
// total cannot drift away from the returns it is made of.
//
// FOUR STATES, NOT TWO. The whole complaint this tool exists to answer is value
// quietly written off, and that happens in the gap between "we sent a claim"
// and "we were paid". A claim with no credit note against it is not settled and
// it is not rejected — it is OPEN, and it must stay visible with the number of
// days it has been open, until something actually comes back. So:
//
//	logged               a return is on the register, on no claim yet
//	claimed              a claim is with the company, nothing back yet
//	credit-note-received the company issued a credit note (in full, or in part)
//	rejected             the company refused the whole claim, with its reason
//
// A claim credited in part stays open for the balance, keeps counting days, and
// says what is still owed. That is the case the states exist for.

type ClaimState string

const (
	StateLogged     ClaimState = "logged"
	StateClaimed    ClaimState = "claimed"
	StateCreditNote ClaimState = "credit-note-received"
	StateRejected   ClaimState = "rejected"
)

func (s ClaimState) Label() string {
	switch s {
	case StateLogged:
		return "logged — not yet claimed"
	case StateClaimed:
		return "claimed — awaiting the company"
	case StateCreditNote:
		return "credit note received"
	case StateRejected:
		return "rejected by the company"
	}
	return string(s)
}

// AllClaimStates is the vocabulary, in board order.
func AllClaimStates() []ClaimState {
	return []ClaimState{StateLogged, StateClaimed, StateCreditNote, StateRejected}
}

// ---------------------------------------------------------------------------
// one claim
// ---------------------------------------------------------------------------

// ClaimLine is one return on a claim, with the figures it contributes and the
// window verdict it was judged under. Every claim figure in this tool names the
// returns behind it, and this is how.
type ClaimLine struct {
	ReturnID string        `json:"returnId"`
	Return   ReturnBody    `json:"return"`
	Value    LineValue     `json:"value"`
	Window   WindowVerdict `json:"window"`
	Proof    Proof         `json:"proof"`
}

// SettlementView is one thing the company sent back.
type SettlementView struct {
	ID           string  `json:"id"`
	Outcome      Outcome `json:"outcome"`
	RecordedAt   string  `json:"recordedAt"`
	CNNumber     string  `json:"cnNumber,omitempty"`
	CNDate       Date    `json:"cnDate,omitempty"`
	TaxCredit    bool    `json:"taxCredit,omitempty"`
	TaxableMinor int64   `json:"taxableMinor"`
	TaxMinor     int64   `json:"taxMinor"`
	TotalMinor   int64   `json:"totalMinor"`
	Rejected     int64   `json:"rejectedMinor"`
	Reason       string  `json:"reason,omitempty"`
	Superseded   bool    `json:"superseded,omitempty"`
}

// ClaimView is a claim as read today.
type ClaimView struct {
	ID          string   `json:"id"`
	Company     string   `json:"company"`
	CompanyName string   `json:"companyName"`
	DocNo       string   `json:"docNo"`
	Currency    Currency `json:"currency"`
	LodgedOn    Date     `json:"lodgedOn"`
	RecordedAt  string   `json:"recordedAt"`
	Withdrawn   bool     `json:"withdrawn"`

	Superseded   bool   `json:"superseded"`
	SupersededBy string `json:"supersededBy,omitempty"`
	Corrects     string `json:"corrects,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Note         string `json:"note,omitempty"`

	// Window is the snapshot taken when the claim was lodged, not the company's
	// policy as it stands today. A claim is judged on what was in force then.
	Window Window `json:"window"`
	// Draft is set when nobody had confirmed that window against the company's
	// own policy. Every document printed for a draft claim is stamped DRAFT.
	Draft bool `json:"draft"`

	Lines       []ClaimLine      `json:"lines"`
	Settlements []SettlementView `json:"settlements"`

	ClaimedTaxableMinor int64 `json:"claimedTaxableMinor"`
	ClaimedTaxMinor     int64 `json:"claimedTaxMinor"`
	ClaimedTotalMinor   int64 `json:"claimedTotalMinor"`

	CreditedTaxableMinor int64 `json:"creditedTaxableMinor"`
	CreditedTaxMinor     int64 `json:"creditedTaxMinor"`
	CreditedTotalMinor   int64 `json:"creditedTotalMinor"`

	RejectedMinor     int64 `json:"rejectedMinor"`
	OpenMinor         int64 `json:"openMinor"`
	OverCreditedMinor int64 `json:"overCreditedMinor"`

	State           ClaimState `json:"state"`
	DaysOutstanding int        `json:"daysOutstanding"`
	AgeBand         string     `json:"ageBand"`

	AtRiskMinor int64 `json:"atRiskMinor"`

	Flags []string `json:"flags"`
}

// ClaimViewOf replays one claim as at a date.
func (r *Register) ClaimViewOf(claimID string, asOf Date) (ClaimView, bool) {
	entry, ok := r.Entry(claimID)
	if !ok || entry.Kind != KindClaim || entry.Claim == nil {
		return ClaimView{}, false
	}
	c := entry.Claim
	company, _ := r.Company(c.Company)

	v := ClaimView{
		ID:           entry.ID,
		Company:      c.Company,
		CompanyName:  company.Name,
		DocNo:        c.DocNo,
		Currency:     r.Business.Currency,
		LodgedOn:     c.LodgedOn,
		RecordedAt:   entry.RecordedAt,
		Withdrawn:    c.Withdrawn,
		Superseded:   !r.Live(entry.ID),
		SupersededBy: r.SupersededBy(entry.ID),
		Corrects:     entry.Supersedes,
		Reason:       entry.Reason,
		Note:         entry.Note,
		Window:       c.AppliedWindow,
		Draft:        !c.AppliedWindow.Confirmed,
		Lines:        []ClaimLine{},
		Settlements:  []SettlementView{},
		Flags:        []string{},
	}
	if v.CompanyName == "" {
		v.CompanyName = c.Company
		v.Flags = append(v.Flags, fmt.Sprintf("company %s is no longer on the register; this claim is read from the ledger alone", c.Company))
	}

	for _, id := range c.ReturnIDs {
		body := r.mustReturn(r.LiveVersion(id))
		if body == nil {
			v.Flags = append(v.Flags, fmt.Sprintf("return %s named on this claim is not on the register; the claim total below does NOT include it", id))
			continue
		}
		value, err := ValueLine(body.Qty, body.RateMinor, body.TaxRateBp)
		if err != nil {
			v.Flags = append(v.Flags, fmt.Sprintf("return %s could not be priced (%v); it is excluded from the total", id, err))
			continue
		}
		line := ClaimLine{
			ReturnID: r.LiveVersion(id),
			Return:   *body,
			Value:    value,
			Window:   WindowFor(c.AppliedWindow, *body, c.LodgedOn, fmt.Sprintf("the day claim %s was lodged", entry.ID)),
			Proof:    ProofOfReturn(*body),
		}
		v.Lines = append(v.Lines, line)
		v.ClaimedTaxableMinor += value.TaxableMinor
		v.ClaimedTaxMinor += value.TaxMinor
		if line.Window.AtRisk() {
			v.AtRiskMinor += value.TotalMinor
		}
	}
	v.ClaimedTotalMinor = v.ClaimedTaxableMinor + v.ClaimedTaxMinor

	for _, e := range r.Entries {
		if e.Kind != KindSettlement || e.Settlement == nil || e.Settlement.ClaimID != entry.ID {
			continue
		}
		s := SettlementView{
			ID:           e.ID,
			Outcome:      e.Settlement.Outcome,
			RecordedAt:   e.RecordedAt,
			CNNumber:     e.Settlement.CNNumber,
			CNDate:       e.Settlement.CNDate,
			TaxCredit:    e.Settlement.TaxCredit,
			TaxableMinor: e.Settlement.TaxableMinor,
			TaxMinor:     e.Settlement.TaxMinor,
			TotalMinor:   e.Settlement.TaxableMinor + e.Settlement.TaxMinor,
			Rejected:     e.Settlement.RejectedMinor,
			Reason:       e.Reason,
			Superseded:   !r.Live(e.ID),
		}
		v.Settlements = append(v.Settlements, s)
		if s.Superseded {
			continue
		}
		switch s.Outcome {
		case OutcomeCreditNote:
			v.CreditedTaxableMinor += s.TaxableMinor
			v.CreditedTaxMinor += s.TaxMinor
		case OutcomeRejected:
			v.RejectedMinor += s.Rejected
		}
	}
	v.CreditedTotalMinor = v.CreditedTaxableMinor + v.CreditedTaxMinor

	open := v.ClaimedTotalMinor - v.CreditedTotalMinor - v.RejectedMinor
	if open < 0 {
		v.OverCreditedMinor = -open
		open = 0
	}
	v.OpenMinor = open

	switch {
	case v.RejectedMinor >= v.ClaimedTotalMinor && v.ClaimedTotalMinor > 0 && v.CreditedTotalMinor == 0:
		v.State = StateRejected
	case v.CreditedTotalMinor > 0:
		v.State = StateCreditNote
	default:
		v.State = StateClaimed
	}

	if v.OpenMinor > 0 && !v.Withdrawn {
		v.DaysOutstanding = DaysBetween(v.LodgedOn, asOf)
		if v.DaysOutstanding < 0 {
			v.DaysOutstanding = 0
		}
		v.AgeBand = ageBand(v.DaysOutstanding)
	}

	v.Flags = append(v.Flags, claimFlags(v)...)
	return v, true
}

func claimFlags(v ClaimView) []string {
	out := []string{}
	if v.Withdrawn {
		out = append(out, "WITHDRAWN — this claim was pulled back; its returns are back on the register as logged and nothing settles against it")
		return out
	}
	if v.Draft {
		out = append(out, "DRAFT — the claim window applied here was never confirmed against "+v.CompanyName+"'s own policy, so every deadline on this claim is unverified")
	}
	if v.State == StateCreditNote && v.OpenMinor > 0 {
		out = append(out, fmt.Sprintf("PART-CREDITED AND STILL OPEN — %s of %s credited, %s still owed after %d day(s). A part credit is not a settlement: the balance stays open on this register until the company credits it or refuses it in writing",
			amount(v.Currency, v.CreditedTotalMinor), amount(v.Currency, v.ClaimedTotalMinor), amount(v.Currency, v.OpenMinor), v.DaysOutstanding))
	}
	if v.State == StateClaimed && v.RejectedMinor > 0 && v.OpenMinor > 0 {
		out = append(out, fmt.Sprintf("PART-REJECTED, BALANCE STILL OPEN — %s refused, %s still awaiting a credit note after %d day(s)",
			amount(v.Currency, v.RejectedMinor), amount(v.Currency, v.OpenMinor), v.DaysOutstanding))
	}
	if v.State == StateClaimed && v.RejectedMinor == 0 && v.OpenMinor > 0 {
		out = append(out, fmt.Sprintf("NO CREDIT NOTE RECEIVED — %s has been open for %d day(s) since it was lodged on %s. This is not settled and it is not refused; it is unanswered",
			amount(v.Currency, v.OpenMinor), v.DaysOutstanding, v.LodgedOn))
	}
	if v.OverCreditedMinor > 0 {
		out = append(out, fmt.Sprintf("OVER-CREDITED by %s — the company has credited more than this claim came to. Check whether a credit note has been recorded against the wrong claim",
			amount(v.Currency, v.OverCreditedMinor)))
	}
	if v.AtRiskMinor > 0 {
		out = append(out, fmt.Sprintf("%s of this claim is on returns whose claim window had closed, could not be dated, or belongs to a company with no window recorded — expect those lines to be queried",
			amount(v.Currency, v.AtRiskMinor)))
	}
	return out
}

func ageBand(days int) string {
	switch {
	case days <= 30:
		return "0-30 days"
	case days <= 60:
		return "31-60 days"
	case days <= 90:
		return "61-90 days"
	}
	return "over 90 days"
}

// ---------------------------------------------------------------------------
// the return board
// ---------------------------------------------------------------------------

// ReturnRow is one return as read today: what it is, what it is worth, whether
// it can be proved, where the stock is, whether the window is open, and where
// the money has got to.
type ReturnRow struct {
	ID          string     `json:"id"`
	RecordedAt  string     `json:"recordedAt"`
	Return      ReturnBody `json:"return"`
	CompanyName string     `json:"companyName"`

	Superseded   bool   `json:"superseded"`
	SupersededBy string `json:"supersededBy,omitempty"`
	Corrects     string `json:"corrects,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Note         string `json:"note,omitempty"`

	// LogLagDays is how long after the stock was collected this entry was
	// recorded. It is shown rather than hidden: a ledger written up a month
	// late is weaker evidence than one written on the van, and the operator
	// should be able to see which theirs is.
	LogLagDays int `json:"logLagDays"`

	Value       LineValue        `json:"value"`
	Proof       Proof            `json:"proof"`
	Disposition DispositionState `json:"disposition"`
	Window      WindowVerdict    `json:"window"`

	State           ClaimState `json:"state"`
	ClaimID         string     `json:"claimId,omitempty"`
	ClaimDocNo      string     `json:"claimDocNo,omitempty"`
	DaysOutstanding int        `json:"daysOutstanding"`
}

// RowFor replays one return.
func (r *Register) RowFor(id string, asOf Date) (ReturnRow, bool) {
	entry, ok := r.Entry(id)
	if !ok || entry.Kind != KindReturn || entry.Return == nil {
		return ReturnRow{}, false
	}
	company, _ := r.Company(entry.Return.Company)
	row := ReturnRow{
		ID:           entry.ID,
		RecordedAt:   entry.RecordedAt,
		Return:       *entry.Return,
		CompanyName:  company.Name,
		Superseded:   !r.Live(entry.ID),
		SupersededBy: r.SupersededBy(entry.ID),
		Corrects:     entry.Supersedes,
		Reason:       entry.Reason,
		Note:         entry.Note,
		Proof:        ProofOfReturn(*entry.Return),
		Disposition:  r.DispositionOf(entry.ID, asOf),
		Window:       r.WindowForReturn(entry.ID, asOf),
		State:        StateLogged,
	}
	if row.CompanyName == "" {
		row.CompanyName = entry.Return.Company
	}
	if day, ok := StampDay(entry.RecordedAt); ok {
		row.LogLagDays = DaysBetween(entry.Return.ReturnedOn, day)
	}
	row.Value, _ = ValueLine(entry.Return.Qty, entry.Return.RateMinor, entry.Return.TaxRateBp)

	if claimID := r.ClaimOf(entry.ID); claimID != "" {
		if view, ok := r.ClaimViewOf(claimID, asOf); ok {
			row.ClaimID = view.ID
			row.ClaimDocNo = view.DocNo
			row.State = view.State
			row.DaysOutstanding = view.DaysOutstanding
		}
	}
	return row, true
}

// Board is every return currently in force, worst first: unprovable and
// quarantined-but-undisposed at the top, then closed windows, then by age.
func (r *Register) Board(asOf Date) []ReturnRow {
	rows := []ReturnRow{}
	for _, e := range r.LiveReturns() {
		if row, ok := r.RowFor(e.ID, asOf); ok {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rowRank(rows[i]) < rowRank(rows[j])
	})
	return rows
}

// rowRank orders the board by how much of a problem the row is.
func rowRank(row ReturnRow) int {
	switch {
	case !row.Proof.Provable:
		return 0
	case row.Window.State == WindowClosed:
		return 1
	case row.Window.State == WindowUnknown || row.Window.State == WindowUndatable:
		return 2
	case row.State == StateRejected:
		return 3
	case row.Disposition.State == DispQuarantined:
		return 4
	case row.State == StateClaimed && row.DaysOutstanding > 30:
		return 5
	case row.State == StateLogged:
		return 6
	case row.State == StateClaimed:
		return 7
	}
	return 8
}

// ---------------------------------------------------------------------------
// the summary
// ---------------------------------------------------------------------------

// Alert is one thing the operator is told, with the level it is told at.
type Alert struct {
	Level string `json:"level"` // bad | warn | info
	Text  string `json:"text"`
}

// AgeBucket is open claim value by how long it has been open.
type AgeBucket struct {
	Band      string `json:"band"`
	Claims    int    `json:"claims"`
	OpenMinor int64  `json:"openMinor"`
}

// Summary is the one screen somebody looks at in the morning.
type Summary struct {
	AsOf     Date     `json:"asOf"`
	Currency Currency `json:"currency"`

	// Empty is true when there is nothing on the register. It is reported
	// explicitly, because an empty register is not a clean one and a board of
	// no rows must never read as "nothing outstanding".
	Empty bool `json:"empty"`

	Counts map[ClaimState]int `json:"counts"`

	LoggedMinor   int64 `json:"loggedMinor"`
	ClaimedMinor  int64 `json:"claimedMinor"`
	CreditedMinor int64 `json:"creditedMinor"`
	RejectedMinor int64 `json:"rejectedMinor"`
	OpenMinor     int64 `json:"openMinor"`

	UnprovableCount int   `json:"unprovableCount"`
	UnprovableMinor int64 `json:"unprovableMinor"`

	WindowClosedCount int   `json:"windowClosedCount"`
	WindowClosedMinor int64 `json:"windowClosedMinor"`
	WindowUnsureCount int   `json:"windowUnsureCount"`
	WindowUnsureMinor int64 `json:"windowUnsureMinor"`

	QuarantinedCount int   `json:"quarantinedCount"`
	QuarantinedUnits int64 `json:"quarantinedUnits"`
	DestroyedCount   int   `json:"destroyedCount"`

	DraftCompanies []string    `json:"draftCompanies"`
	Ageing         []AgeBucket `json:"ageing"`
	Alerts         []Alert     `json:"alerts"`
}

// Summarise replays the whole ledger.
func (r *Register) Summarise(asOf Date) Summary {
	s := Summary{
		AsOf:           asOf,
		Currency:       r.Business.Currency,
		Counts:         map[ClaimState]int{},
		DraftCompanies: []string{},
		Alerts:         []Alert{},
	}
	for _, st := range AllClaimStates() {
		s.Counts[st] = 0
	}

	rows := r.Board(asOf)
	s.Empty = len(rows) == 0 && len(r.Companies) == 0

	for _, row := range rows {
		s.Counts[row.State]++
		if row.State == StateLogged {
			s.LoggedMinor += row.Value.TotalMinor
		}
		if !row.Proof.Provable {
			s.UnprovableCount++
			s.UnprovableMinor += row.Value.TotalMinor
		}
		switch row.Window.State {
		case WindowClosed:
			s.WindowClosedCount++
			s.WindowClosedMinor += row.Value.TotalMinor
		case WindowUnknown, WindowUndatable:
			s.WindowUnsureCount++
			s.WindowUnsureMinor += row.Value.TotalMinor
		}
		switch row.Disposition.State {
		case DispQuarantined:
			s.QuarantinedCount++
			s.QuarantinedUnits += row.Return.Qty
		case DispDestroyed:
			s.DestroyedCount++
		}
	}

	buckets := map[string]*AgeBucket{}
	for _, e := range r.LiveClaims() {
		view, ok := r.ClaimViewOf(e.ID, asOf)
		if !ok || view.Withdrawn {
			continue
		}
		s.ClaimedMinor += view.ClaimedTotalMinor
		s.CreditedMinor += view.CreditedTotalMinor
		s.RejectedMinor += view.RejectedMinor
		s.OpenMinor += view.OpenMinor
		if view.OpenMinor > 0 {
			b, ok := buckets[view.AgeBand]
			if !ok {
				b = &AgeBucket{Band: view.AgeBand}
				buckets[view.AgeBand] = b
			}
			b.Claims++
			b.OpenMinor += view.OpenMinor
		}
	}
	for _, band := range []string{"0-30 days", "31-60 days", "61-90 days", "over 90 days"} {
		if b, ok := buckets[band]; ok {
			s.Ageing = append(s.Ageing, *b)
		} else {
			s.Ageing = append(s.Ageing, AgeBucket{Band: band})
		}
	}

	for _, c := range r.Companies {
		if !c.Window.Confirmed {
			s.DraftCompanies = append(s.DraftCompanies, c.Code)
		}
	}

	s.Alerts = r.alerts(s, rows)
	return s
}

// amount renders a figure for an alert with its currency symbol, so no number
// in this tool ever appears without its unit.
func amount(cur Currency, minor int64) string { return cur.Symbol() + " " + FormatMinor(minor) }

func (r *Register) alerts(s Summary, rows []ReturnRow) []Alert {
	out := []Alert{}

	// An empty or near-empty register must say so. A board of no rows is the
	// most dangerous screen in a tool like this, because it reads as "nothing
	// outstanding" when it means "nothing recorded".
	if len(r.Companies) == 0 {
		out = append(out, Alert{"warn", "No principal company is on this register yet, so nothing can be logged. Add the company and the claim window from its own returns policy — this tool ships no window and will not guess one."})
	}
	if len(rows) == 0 {
		out = append(out, Alert{"warn", "No returns are on this register. That is an EMPTY register, not a clean one: it says nothing about the cartons in the godown. Everything below is nought because nothing has been logged."})
		return out
	}

	if s.UnprovableCount > 0 {
		out = append(out, Alert{"bad", fmt.Sprintf("%d return(s) worth %s cannot be claimed: the batch or the printed date is missing. This is the single biggest cause of written-off claim value and the only fix is to read it off the pack before the carton is crushed.",
			s.UnprovableCount, amount(s.Currency, s.UnprovableMinor))})
	}
	if s.WindowClosedCount > 0 {
		out = append(out, Alert{"bad", fmt.Sprintf("%d return(s) worth %s are past their company's claim window. They are still on this register as open — send and argue them if you mean to, but do not count them as money coming in.",
			s.WindowClosedCount, amount(s.Currency, s.WindowClosedMinor))})
	}
	if s.WindowUnsureCount > 0 {
		out = append(out, Alert{"warn", fmt.Sprintf("%d return(s) worth %s belong to a company with no claim window recorded, or could not be dated. This tool does NOT know whether they are in time and will not say that they are.",
			s.WindowUnsureCount, amount(s.Currency, s.WindowUnsureMinor))})
	}
	if len(s.DraftCompanies) > 0 {
		out = append(out, Alert{"warn", fmt.Sprintf("The claim window is unconfirmed for %s. Claims for those companies cannot be lodged and every document for them is stamped DRAFT until someone ticks that the window was read in the company's own policy.", strings.Join(s.DraftCompanies, ", "))})
	}

	overdue := 0
	var overdueMinor int64
	for _, e := range r.LiveClaims() {
		if view, ok := r.ClaimViewOf(e.ID, asOfOr(s.AsOf)); ok && view.OpenMinor > 0 && view.DaysOutstanding > 60 {
			overdue++
			overdueMinor += view.OpenMinor
		}
	}
	if overdue > 0 {
		out = append(out, Alert{"bad", fmt.Sprintf("%d claim(s) worth %s have been open for more than 60 days with no credit note. Unanswered is not settled: chase them by number before the company's own books close.", overdue, amount(s.Currency, overdueMinor))})
	}

	awaiting := 0
	for _, row := range rows {
		if row.Disposition.State == DispQuarantined {
			awaiting++
		}
	}
	if awaiting > 0 {
		out = append(out, Alert{"warn", fmt.Sprintf("%d quarantined return(s) have no disposal recorded. Quarantined stock sitting in the same godown as saleable stock is how expired goods get back on a shelf; record what was done with it.", awaiting)})
	}

	if s.Counts[StateLogged] > 0 {
		out = append(out, Alert{"info", fmt.Sprintf("%d return(s) worth %s are logged but on no claim. Nothing is recovered until a claim is lodged.", s.Counts[StateLogged], amount(s.Currency, s.LoggedMinor))})
	}
	return out
}

func asOfOr(d Date) Date {
	if d.Zero() {
		return Today()
	}
	return d
}

// ClaimBoard is every claim as read today, worst first.
func (r *Register) ClaimBoard(asOf Date) []ClaimView {
	out := []ClaimView{}
	for _, e := range r.LiveClaims() {
		if view, ok := r.ClaimViewOf(e.ID, asOf); ok {
			out = append(out, view)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].OpenMinor != out[j].OpenMinor {
			return out[i].OpenMinor > out[j].OpenMinor
		}
		return out[i].DaysOutstanding > out[j].DaysOutstanding
	})
	return out
}

// Claimable lists the returns of one company that could go on a claim today,
// with the reason for every one that cannot. The refusals are the point: a
// screen that silently shows six of eleven returns is how the other five get
// written off.
type Claimable struct {
	Company      string            `json:"company"`
	Ready        []ReturnRow       `json:"ready"`
	Blocked      []ReturnRow       `json:"blocked"`
	ReadyMinor   int64             `json:"readyMinor"`
	BlockedMinor int64             `json:"blockedMinor"`
	Why          map[string]string `json:"why"`
}

// ClaimableFor answers "what can I claim from this company today?".
func (r *Register) ClaimableFor(code string, asOf Date) Claimable {
	out := Claimable{Company: code, Ready: []ReturnRow{}, Blocked: []ReturnRow{}, Why: map[string]string{}}
	for _, row := range r.Board(asOf) {
		if row.Return.Company != code || row.State != StateLogged {
			continue
		}
		if !row.Proof.Provable {
			out.Blocked = append(out.Blocked, row)
			out.BlockedMinor += row.Value.TotalMinor
			out.Why[row.ID] = row.Proof.Why
			continue
		}
		out.Ready = append(out.Ready, row)
		out.ReadyMinor += row.Value.TotalMinor
		if row.Window.State == WindowClosed {
			out.Why[row.ID] = row.Window.Why
		}
	}
	return out
}
