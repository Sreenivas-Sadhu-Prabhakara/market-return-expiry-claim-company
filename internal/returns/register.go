package returns

import (
	"fmt"
	"sort"
	"strings"
)

// Register is the whole of this tool's state: who we are, which principals we
// claim from, and the append-only ledger of returns, disposals, claims and
// settlements.
//
// THE LEDGER IS APPEND-ONLY. There is no edit and no delete, in the domain or
// over the API. A correction is a new entry that names the entry it supersedes
// and gives a reason; the superseded entry stays in the file and stays readable
// for ever, marked as superseded, and drops out of every total. Recording time
// is set by the tool and never by whoever is typing.
//
// NO TOTAL IS STORED. Every claim figure in this tool — what was claimed, what
// was credited, what is still open, how many days it has been open — is
// computed by replaying the ledger at the moment it is asked for. A stored
// running total is a second copy of the truth, and the second copy is the one
// that is wrong.
type Register struct {
	Business  Business  `json:"business"`
	Companies []Company `json:"companies"`
	Entries   []Entry   `json:"entries"`

	// Counters are the per-kind id sequences. They only ever go up.
	Counters map[Kind]int `json:"counters"`

	// indexes, rebuilt by Normalise and never serialised
	byID         map[string]int
	supersededBy map[string]string
}

// New starts an empty register. Note what is NOT here: no company, no claim
// window, no tax rate, no settlement percentage. An empty register asserts
// nothing, which is the only honest starting point for figures that are one
// company's commercial policy.
func New() *Register {
	r := &Register{
		Business:  Business{Currency: INR},
		Companies: []Company{},
		Entries:   []Entry{},
		Counters:  map[Kind]int{},
	}
	r.reindex()
	return r
}

// Normalise repairs an on-disk file: it trims text, defaults the currency,
// rebuilds the indexes and makes the counters at least as large as the ids
// already present, so a hand-edited file cannot produce a duplicate id.
func (r *Register) Normalise() {
	if r.Companies == nil {
		r.Companies = []Company{}
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if r.Counters == nil {
		r.Counters = map[Kind]int{}
	}
	if r.Business.Currency == "" {
		r.Business.Currency = INR
	}
	for i := range r.Companies {
		r.Companies[i].Code = strings.ToUpper(strings.TrimSpace(r.Companies[i].Code))
		r.Companies[i].Name = strings.TrimSpace(r.Companies[i].Name)
		if r.Companies[i].Window.Basis == "" {
			r.Companies[i].Window.Basis = BasisNotRecorded
		}
	}
	for _, e := range r.Entries {
		if n, ok := idNumber(e.ID); ok && n > r.Counters[e.Kind] {
			r.Counters[e.Kind] = n
		}
	}
	r.reindex()
}

func (r *Register) reindex() {
	r.byID = make(map[string]int, len(r.Entries))
	r.supersededBy = make(map[string]string)
	for i, e := range r.Entries {
		r.byID[e.ID] = i
		if e.Supersedes != "" {
			r.supersededBy[e.Supersedes] = e.ID
		}
	}
}

// ---------------------------------------------------------------------------
// ids
// ---------------------------------------------------------------------------

func prefixOf(k Kind) string {
	switch k {
	case KindReturn:
		return "R"
	case KindDisposal:
		return "D"
	case KindClaim:
		return "C"
	case KindSettlement:
		return "S"
	}
	return "X"
}

func idNumber(id string) (int, bool) {
	_, digits, ok := strings.Cut(id, "-")
	if !ok {
		return 0, false
	}
	n := 0
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func (r *Register) nextID(k Kind) string {
	r.Counters[k]++
	return fmt.Sprintf("%s-%04d", prefixOf(k), r.Counters[k])
}

// ---------------------------------------------------------------------------
// reads
// ---------------------------------------------------------------------------

// Entry looks one entry up by id.
func (r *Register) Entry(id string) (Entry, bool) {
	i, ok := r.byID[id]
	if !ok {
		return Entry{}, false
	}
	return r.Entries[i], true
}

// SupersededBy names the entry that replaced this one, or "".
func (r *Register) SupersededBy(id string) string { return r.supersededBy[id] }

// LiveVersion follows the correction chain forward to the entry that is
// currently in force. For an entry nobody has corrected it is the entry itself.
func (r *Register) LiveVersion(id string) string {
	seen := map[string]bool{}
	for {
		next := r.supersededBy[id]
		if next == "" || seen[next] {
			return id
		}
		seen[next] = true
		id = next
	}
}

// Lineage is every version of a record, original first, live last.
func (r *Register) Lineage(id string) []string {
	// walk back to the original
	seen := map[string]bool{id: true}
	root := id
	for {
		e, ok := r.Entry(root)
		if !ok || e.Supersedes == "" || seen[e.Supersedes] {
			break
		}
		seen[e.Supersedes] = true
		root = e.Supersedes
	}
	out := []string{root}
	for {
		next := r.supersededBy[out[len(out)-1]]
		if next == "" {
			return out
		}
		for _, had := range out {
			if had == next {
				return out
			}
		}
		out = append(out, next)
	}
}

// Live reports whether this entry is the version currently in force.
func (r *Register) Live(id string) bool { return r.supersededBy[id] == "" }

// Company looks a principal up by code.
func (r *Register) Company(code string) (Company, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, c := range r.Companies {
		if c.Code == code {
			return c, true
		}
	}
	return Company{}, false
}

// LiveReturns are the return entries currently in force, oldest first.
func (r *Register) LiveReturns() []Entry {
	out := []Entry{}
	for _, e := range r.Entries {
		if e.Kind == KindReturn && r.Live(e.ID) {
			out = append(out, e)
		}
	}
	return out
}

// LiveClaims are the claim entries currently in force, oldest first.
func (r *Register) LiveClaims() []Entry {
	out := []Entry{}
	for _, e := range r.Entries {
		if e.Kind == KindClaim && r.Live(e.ID) {
			out = append(out, e)
		}
	}
	return out
}

// ClaimOf names the live claim a return sits on, or "". A return is only ever
// on one live claim: the append path refuses a second.
func (r *Register) ClaimOf(returnID string) string {
	live := r.LiveVersion(returnID)
	for _, e := range r.LiveClaims() {
		if e.Claim.Withdrawn {
			continue
		}
		for _, id := range e.Claim.ReturnIDs {
			if r.LiveVersion(id) == live {
				return e.ID
			}
		}
	}
	return ""
}

// Outlets, SKUs and Beats are the values already in the ledger, for the
// interface's own type-ahead lists. They are not a master file: this tool
// deliberately keeps no outlet master, so nothing about an outlet exists here
// beyond what somebody typed on a return.
func (r *Register) Outlets() []string {
	return r.distinct(func(b ReturnBody) string { return b.Outlet })
}
func (r *Register) SKUs() []string  { return r.distinct(func(b ReturnBody) string { return b.SKU }) }
func (r *Register) Beats() []string { return r.distinct(func(b ReturnBody) string { return b.Beat }) }

func (r *Register) distinct(pick func(ReturnBody) string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, e := range r.Entries {
		if e.Kind != KindReturn || e.Return == nil {
			continue
		}
		v := strings.TrimSpace(pick(*e.Return))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// proof
// ---------------------------------------------------------------------------

// Proof is whether a return can be stood behind at a company's claims desk.
//
// The missing batch is the whole complaint behind this tool. A carton with no
// batch code is a carton the company cannot match to a despatch, so the claim
// against it gets knocked back or quietly written off. The tool therefore
// refuses to put an unprovable return on a claim at all, and says why in those
// terms, rather than letting it ride and be deducted later.
type Proof struct {
	Provable bool     `json:"provable"`
	Missing  []string `json:"missing"`
	Weak     []string `json:"weak"`
	Why      string   `json:"why"`
}

// ProofOf judges the live version of a return.
func (r *Register) ProofOf(id string) Proof {
	body := r.mustReturn(r.LiveVersion(id))
	if body == nil {
		return Proof{Missing: []string{"the return itself"}, Why: "there is no such return on this register"}
	}
	return ProofOfReturn(*body)
}

// ProofOfReturn is the pure judgement on one return body.
func ProofOfReturn(b ReturnBody) Proof {
	p := Proof{Missing: []string{}, Weak: []string{}}
	if strings.TrimSpace(b.Batch) == "" {
		p.Missing = append(p.Missing, "batch or lot code from the pack")
	}
	dateMatters := b.Condition == CondExpired || b.Condition == CondNearExpiry ||
		b.Reason == ReasonExpired || b.Reason == ReasonNearExpiry
	switch {
	case dateMatters && b.DateKind == DateNonePrinted:
		p.Missing = append(p.Missing, "the printed expiry date — this return is claimed on its date, and none is recorded")
	case dateMatters && b.PackDate.Zero():
		p.Missing = append(p.Missing, "the printed expiry date")
	}
	if strings.TrimSpace(b.PhotoRef) == "" {
		p.Weak = append(p.Weak, "no photograph reference recorded")
	}
	if b.RateMinor == 0 {
		p.Weak = append(p.Weak, "the claim rate per unit is zero, so this line claims nothing")
	}
	p.Provable = len(p.Missing) == 0
	if p.Provable {
		p.Why = "batch and date are recorded; the company's claims desk can match this to a despatch"
		return p
	}
	p.Why = "UNPROVABLE, not claimable: " + strings.Join(p.Missing, "; ") +
		". Without it the company cannot match this carton to anything it despatched, which is how claim value gets written off. Record it from the pack, or write the stock off rather than claiming it."
	return p
}

// ---------------------------------------------------------------------------
// the single mutation
// ---------------------------------------------------------------------------

// Append validates an entry and adds it to the ledger. It is the only way the
// ledger changes. It sets the id and the recording stamp itself and ignores
// whatever the caller put in those fields, so neither the interface nor an
// import can back-date a record or reuse an id.
func (r *Register) Append(in Entry) (Entry, error) {
	if len(r.Entries) >= MaxEntries {
		return Entry{}, fmt.Errorf("this register already holds %d entries, which is this tool's limit", MaxEntries)
	}
	in.ID = ""
	in.RecordedAt = Stamp()
	in.Reason = trimTo(in.Reason)
	in.Note = trimTo(in.Note)
	in.Supersedes = strings.TrimSpace(in.Supersedes)

	if in.Supersedes != "" {
		prior, ok := r.Entry(in.Supersedes)
		if !ok {
			return Entry{}, fmt.Errorf("there is no entry %q to supersede", in.Supersedes)
		}
		if prior.Kind != in.Kind {
			return Entry{}, fmt.Errorf("entry %s is a %s; a %s cannot supersede it", in.Supersedes, prior.Kind, in.Kind)
		}
		if next := r.supersededBy[in.Supersedes]; next != "" {
			return Entry{}, fmt.Errorf("entry %s has already been superseded by %s; correct %s instead", in.Supersedes, next, next)
		}
		if in.Reason == "" {
			return Entry{}, fmt.Errorf("a correction must say why: entry %s stays in the ledger and the reason is read beside it", in.Supersedes)
		}
	}

	recordedDay, _ := StampDay(in.RecordedAt)

	var err error
	switch in.Kind {
	case KindReturn:
		err = r.validateReturn(&in, recordedDay)
	case KindDisposal:
		err = r.validateDisposal(&in, recordedDay)
	case KindClaim:
		err = r.validateClaim(&in, recordedDay)
	case KindSettlement:
		err = r.validateSettlement(&in, recordedDay)
	default:
		err = fmt.Errorf("%q is not a kind of entry this register keeps", in.Kind)
	}
	if err != nil {
		return Entry{}, err
	}

	in.ID = r.nextID(in.Kind)
	r.Entries = append(r.Entries, in)
	r.byID[in.ID] = len(r.Entries) - 1
	if in.Supersedes != "" {
		r.supersededBy[in.Supersedes] = in.ID
	}
	return in, nil
}

func trimTo(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		return s[:MaxTextLen]
	}
	return s
}

// assertedDate checks a date the operator says something happened on. The
// recording day is the tool's own, so an event cannot be asserted in the future
// and cannot be dragged back indefinitely: both are how a register stops being
// evidence.
func assertedDate(label string, d Date, recordedDay Date) error {
	if d.Zero() {
		return fmt.Errorf("%s is required: this tool keeps the day it was told separate from the day it happened, and the second one is yours to give", label)
	}
	if d.After(recordedDay) {
		return fmt.Errorf("%s is %s, which is after today (%s). This register does not accept a date in the future", label, d, recordedDay)
	}
	if DaysBetween(d, recordedDay) > MaxBackdateDays {
		return fmt.Errorf("%s is %s, %d days before today. This register will not back-date further than %d days; log it with today's collection and say what it is in the note",
			label, d, DaysBetween(d, recordedDay), MaxBackdateDays)
	}
	return nil
}

func (r *Register) validateReturn(in *Entry, recordedDay Date) error {
	if in.Return == nil {
		return fmt.Errorf("a return entry needs its return details")
	}
	b := in.Return
	b.Company = strings.ToUpper(strings.TrimSpace(b.Company))
	b.Outlet = trimTo(b.Outlet)
	b.OutletCode = trimTo(b.OutletCode)
	b.Beat = trimTo(b.Beat)
	b.SKU = trimTo(b.SKU)
	b.SKUName = trimTo(b.SKUName)
	b.Batch = trimTo(b.Batch)
	b.Unit = trimTo(b.Unit)
	b.PhotoRef = trimTo(b.PhotoRef)

	if _, ok := r.Company(b.Company); !ok {
		return fmt.Errorf("%q is not a company on this register; add the principal and its claim window first", b.Company)
	}
	if b.Outlet == "" {
		return fmt.Errorf("the outlet the stock came off is required")
	}
	if b.SKU == "" {
		return fmt.Errorf("the SKU code is required")
	}
	if b.Unit == "" {
		b.Unit = "pack"
	}
	if _, err := ParseCondition(string(b.Condition)); err != nil {
		return err
	}
	if _, err := ParseReason(string(b.Reason)); err != nil {
		return err
	}
	if _, err := ParseDateKind(string(b.DateKind)); err != nil {
		return err
	}
	if b.DateKind == DateNonePrinted && !b.PackDate.Zero() {
		return fmt.Errorf("the pack is recorded as carrying no printed date, but a date of %s was given; say which it is", b.PackDate)
	}
	if b.DateKind != DateNonePrinted && b.PackDate.Zero() {
		return fmt.Errorf("the pack is recorded as carrying a %s date, so that date is required; if nothing is printed on it, record it as none-printed", b.DateKind)
	}
	if err := assertedDate("the date the stock was collected from the outlet", b.ReturnedOn, recordedDay); err != nil {
		return err
	}
	if b.Qty < 1 {
		return fmt.Errorf("a return of %d %s is not a return", b.Qty, b.Unit)
	}
	if _, err := ValueLine(b.Qty, b.RateMinor, b.TaxRateBp); err != nil {
		return err
	}
	// A pack recorded as expired whose printed date has NOT passed is a
	// contradiction worth stopping at the form, because one of the two is a
	// typo and which one it is changes whether the stock may be sold.
	if b.Condition == CondExpired && b.DateKind == DateExpiry && !b.PackDate.Zero() && !b.ReturnedOn.After(b.PackDate) {
		return fmt.Errorf("the stock is recorded as expired but the printed expiry %s had not passed when it was collected on %s; check which of the two is wrong before logging it",
			b.PackDate, b.ReturnedOn)
	}
	return nil
}

func (r *Register) validateDisposal(in *Entry, recordedDay Date) error {
	if in.Disposal == nil {
		return fmt.Errorf("a disposal entry needs its disposal details")
	}
	d := in.Disposal
	d.ReturnID = strings.TrimSpace(d.ReturnID)
	d.Witness = trimTo(d.Witness)
	d.DocRef = trimTo(d.DocRef)

	entry, ok := r.Entry(d.ReturnID)
	if !ok || entry.Kind != KindReturn {
		return fmt.Errorf("there is no return %q on this register", d.ReturnID)
	}
	if live := r.LiveVersion(d.ReturnID); live != d.ReturnID {
		return fmt.Errorf("return %s was corrected by %s; record the disposal against %s", d.ReturnID, live, live)
	}
	if _, err := ParseDisposalMethod(string(d.Method)); err != nil {
		return err
	}
	if err := assertedDate("the date the stock was disposed of", d.DoneOn, recordedDay); err != nil {
		return err
	}
	if d.DoneOn.Before(entry.Return.ReturnedOn) {
		return fmt.Errorf("the stock cannot have been disposed of on %s, before it was collected from the outlet on %s", d.DoneOn, entry.Return.ReturnedOn)
	}
	if d.Qty < 1 || d.Qty > entry.Return.Qty {
		return fmt.Errorf("return %s is %d %s; a disposal of %d is not possible", d.ReturnID, entry.Return.Qty, entry.Return.Unit, d.Qty)
	}
	if in.Supersedes == "" {
		if prior, ok := r.disposalFor(d.ReturnID); ok {
			return fmt.Errorf("return %s was already disposed of on entry %s; supersede that entry rather than adding a second", d.ReturnID, prior.ID)
		}
	}
	state := r.DispositionOf(d.ReturnID, d.DoneOn)
	if state.State != DispQuarantined && state.State != DispDestroyed {
		return fmt.Errorf("return %s is %s on %s, not quarantined. Only quarantined stock is disposed of here; if this stock is not saleable, log a correction that records the condition it is actually in",
			d.ReturnID, state.State, d.DoneOn)
	}
	return nil
}

func (r *Register) validateClaim(in *Entry, recordedDay Date) error {
	if in.Claim == nil {
		return fmt.Errorf("a claim entry needs its claim details")
	}
	c := in.Claim
	c.Company = strings.ToUpper(strings.TrimSpace(c.Company))
	c.DocNo = trimTo(c.DocNo)

	company, ok := r.Company(c.Company)
	if !ok {
		return fmt.Errorf("%q is not a company on this register", c.Company)
	}
	// Trap 3's structural block: an unconfirmed window stamps every document
	// DRAFT, and a DRAFT claim is not lodged.
	if !company.Window.Confirmed {
		return fmt.Errorf("the claim window for %s has not been confirmed against the company's own policy. "+
			"Open the company, enter the window and its basis with the circular or agreement clause it comes from, and tick that you have read it there. "+
			"Until then this tool will not say whether a return is in time, and will not lodge a claim it cannot date", company.Name)
	}
	if c.DocNo == "" {
		return fmt.Errorf("your own debit-note or claim number is required, so the claim can be found again when the company writes back")
	}
	if err := assertedDate("the date the claim was lodged with the company", c.LodgedOn, recordedDay); err != nil {
		return err
	}
	if len(c.ReturnIDs) == 0 {
		return fmt.Errorf("a claim with no returns on it claims nothing")
	}
	if len(c.ReturnIDs) > MaxReturnsPerClaim {
		return fmt.Errorf("a claim of %d lines is beyond this tool's limit of %d; split it", len(c.ReturnIDs), MaxReturnsPerClaim)
	}

	seen := map[string]bool{}
	normalised := make([]string, 0, len(c.ReturnIDs))
	for _, raw := range c.ReturnIDs {
		id := r.LiveVersion(strings.TrimSpace(raw))
		entry, ok := r.Entry(id)
		if !ok || entry.Kind != KindReturn {
			return fmt.Errorf("there is no return %q on this register", raw)
		}
		if seen[id] {
			return fmt.Errorf("return %s is on this claim twice", id)
		}
		seen[id] = true
		if entry.Return.Company != c.Company {
			return fmt.Errorf("return %s is %s's stock, not %s's; a claim goes to one company", id, entry.Return.Company, c.Company)
		}
		if p := ProofOfReturn(*entry.Return); !p.Provable {
			return fmt.Errorf("return %s cannot go on a claim. %s", id, p.Why)
		}
		if entry.Return.ReturnedOn.After(c.LodgedOn) {
			return fmt.Errorf("return %s was collected on %s, after this claim was lodged on %s", id, entry.Return.ReturnedOn, c.LodgedOn)
		}
		if on := r.ClaimOf(id); on != "" && on != in.Supersedes {
			return fmt.Errorf("return %s is already on claim %s; withdraw or correct that claim first", id, on)
		}
		normalised = append(normalised, id)
	}
	c.ReturnIDs = normalised
	// The window is snapshotted here and never read live again, so a later
	// change to the company's policy cannot rewrite what this claim was judged
	// against.
	c.AppliedWindow = company.Window
	return nil
}

func (r *Register) validateSettlement(in *Entry, recordedDay Date) error {
	if in.Settlement == nil {
		return fmt.Errorf("a settlement entry needs its settlement details")
	}
	s := in.Settlement
	s.ClaimID = strings.TrimSpace(s.ClaimID)
	s.CNNumber = trimTo(s.CNNumber)

	claim, ok := r.Entry(s.ClaimID)
	if !ok || claim.Kind != KindClaim {
		return fmt.Errorf("there is no claim %q on this register", s.ClaimID)
	}
	if live := r.LiveVersion(s.ClaimID); live != s.ClaimID {
		return fmt.Errorf("claim %s was corrected by %s; record the settlement against %s", s.ClaimID, live, live)
	}
	if claim.Claim.Withdrawn {
		return fmt.Errorf("claim %s was withdrawn; nothing settles against it", s.ClaimID)
	}
	if _, err := ParseOutcome(string(s.Outcome)); err != nil {
		return err
	}
	switch s.Outcome {
	case OutcomeCreditNote:
		if s.CNNumber == "" {
			return fmt.Errorf("the company's own credit-note number is required: it is the evidence that the claim was settled")
		}
		if err := assertedDate("the date on the company's credit note", s.CNDate, recordedDay); err != nil {
			return err
		}
		if s.CNDate.Before(claim.Claim.LodgedOn) {
			return fmt.Errorf("the credit note is dated %s, before the claim was lodged on %s; check which date is wrong", s.CNDate, claim.Claim.LodgedOn)
		}
		if s.TaxableMinor < 0 || s.TaxMinor < 0 {
			return fmt.Errorf("a credit note cannot be for a negative amount")
		}
		if s.TaxableMinor == 0 && s.TaxMinor == 0 {
			return fmt.Errorf("a credit note for nothing is not a settlement; if the company refused the claim, record it as a rejection with its reason")
		}
		s.RejectedMinor = 0
	case OutcomeRejected:
		if s.RejectedMinor < 1 {
			return fmt.Errorf("record the value the company refused; a rejection of nothing says nothing")
		}
		if in.Reason == "" {
			return fmt.Errorf("the company's reason for refusing is required: it is what you argue with, and what you fix on the next claim")
		}
		s.TaxableMinor, s.TaxMinor, s.CNNumber, s.CNDate, s.TaxCredit = 0, 0, "", Date{}, false
	}
	return nil
}

// ---------------------------------------------------------------------------
// companies — settings, not ledger
// ---------------------------------------------------------------------------

// PutCompany adds or replaces a principal. The company list is settings and not
// a ledger: it describes a standing arrangement rather than recording an event,
// and a claim already lodged keeps its own snapshot of the window, so changing
// the policy here cannot rewrite a claim that was already judged.
func (r *Register) PutCompany(in Company) (Company, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = trimTo(in.Name)
	in.TaxID = trimTo(in.TaxID)
	in.Desk = trimTo(in.Desk)
	in.Notes = trimTo(in.Notes)
	in.Window.Source = trimTo(in.Window.Source)

	if in.Code == "" {
		return Company{}, fmt.Errorf("a short code for the company is required; it goes on every return")
	}
	if strings.ContainsAny(in.Code, " \t,") {
		return Company{}, fmt.Errorf("%q has a space or a comma in it; a company code is one word", in.Code)
	}
	if in.Name == "" {
		return Company{}, fmt.Errorf("the company's name is required")
	}
	basis, err := ParseBasis(string(in.Window.Basis))
	if err != nil {
		return Company{}, err
	}
	in.Window.Basis = basis
	if err := validateWindow(&in.Window); err != nil {
		return Company{}, err
	}

	for i := range r.Companies {
		if r.Companies[i].Code == in.Code {
			r.Companies[i] = in
			return in, nil
		}
	}
	if len(r.Companies) >= MaxCompanies {
		return Company{}, fmt.Errorf("this register already holds %d companies, which is this tool's limit", MaxCompanies)
	}
	r.Companies = append(r.Companies, in)
	return in, nil
}

func validateWindow(w *Window) error {
	switch w.Basis {
	case BasisNotRecorded:
		// Nothing is asserted, so nothing else is required — and nothing can
		// be confirmed either. "Not recorded" is never a confirmed state.
		w.Days, w.Confirmed = 0, false
		return nil
	case BasisNoWindow:
		w.Days = 0
		if strings.TrimSpace(w.Source) == "" {
			return fmt.Errorf("stating that this company sets no claim window is a positive claim about its policy; name where you read it")
		}
	default:
		if w.Days < 1 || w.Days > MaxWindowDays {
			return fmt.Errorf("a claim window of %d days is not a window this tool will use", w.Days)
		}
		if strings.TrimSpace(w.Source) == "" {
			return fmt.Errorf("name the circular, agreement clause or claims-desk note the window comes from; it is printed next to every deadline it produces")
		}
	}
	if w.Confirmed && strings.TrimSpace(w.Source) == "" {
		return fmt.Errorf("a window cannot be confirmed without naming where it was read")
	}
	return nil
}

// RemoveCompany drops a principal that has nothing on the ledger. One with
// returns against it stays, because deleting it would orphan them.
func (r *Register) RemoveCompany(code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, e := range r.Entries {
		if e.Kind == KindReturn && e.Return != nil && e.Return.Company == code {
			return fmt.Errorf("%s has returns on the ledger (%s and possibly others). The ledger is append-only, so the company stays", code, e.ID)
		}
	}
	for i := range r.Companies {
		if r.Companies[i].Code == code {
			r.Companies = append(r.Companies[:i], r.Companies[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("%q is not a company on this register", code)
}
