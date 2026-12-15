package returns

// params.go is the one place in this tool where a figure lives.
//
// Read it before you trust any number the tool prints, because the short
// version is this: THIS TOOL SHIPS NO CLAIM WINDOW, NO SETTLEMENT RATE AND NO
// TAX RATE. Every one of those is typed in by the operator, carries the policy
// or invoice it was read off, and is shown beside the figure it produced.
//
// ---------------------------------------------------------------------------
// The claim window is commercial policy, not law
// ---------------------------------------------------------------------------
//
// How long a principal company gives a distributor to send back expired or
// damaged stock, and how long after that it will still honour a claim, is a
// term of the distributor agreement and the company's own returns circular. It
// is not fixed by any statute in either market. It differs between companies,
// between divisions of the same company, between a general-trade and a
// modern-trade channel, and it is revised — often at the start of a financial
// year, sometimes in the middle of one.
//
// So the tool ships NOTHING here. A company added to the register starts with
// BasisNotRecorded, and every deadline for that company reads "no claim window
// recorded" rather than a date. An absent policy is reported as absent. It is
// never reported as "in time", because a return the tool cannot judge is
// exactly the return that gets quietly written off, and a tool that says
// nothing is wrong is worse than a tool that says it does not know.
//
// The window's basis is kept with the window and printed next to every
// deadline it produces, because "ninety days" is meaningless on its own: ninety
// days from the date on the pack, from the day the van collected the stock, or
// from the end of that month are three different deadlines, and companies use
// all three.
//
// ---------------------------------------------------------------------------
// The settlement rate is likewise not ours to state
// ---------------------------------------------------------------------------
//
// Whether a company credits a return at full invoice value, at a percentage, at
// the landed rate, net of a handling deduction, or not at all for a particular
// reason code is again the agreement's business. The tool asks the operator for
// the rate per unit they are claiming and records the figures the company
// actually put on the credit note. It never derives one from the other and it
// never fills in a percentage.
//
// ---------------------------------------------------------------------------
// GST credit notes — what this tool does and does not say
// ---------------------------------------------------------------------------
//
// Section 34 of the Central Goods and Services Tax Act, 2017 is the provision
// that governs credit notes and debit notes in India, and the tool names it,
// because it exists and it is the right reference. That is as far as the
// citation goes.
//
// The tool states NO time limit for issuing a tax credit note, NO form number,
// and NO rate. There is a statutory outer limit on when a credit note may carry
// a tax adjustment, it is tied to a return-filing date, and it has been amended;
// stating a version of it here that was current when this file was written and
// is not current when you read it would be worse than saying nothing. It is
// therefore an operator-entered parameter — see Business.CreditNoteLimit — that
// starts unrecorded and is labelled "check current rules".
//
// In the Philippines the equivalent paperwork for a sales return or allowance is
// governed by the National Internal Revenue Code and the BIR's own issuances on
// credit memoranda, which are likewise not quoted here by number.
//
// Confirm both with your accountant or your tax practitioner. This tool
// reconciles what a company owed against what it credited. It is not a tax
// filing, a return, or advice about either.
//
// ---------------------------------------------------------------------------
// Expiry handling is the part that is NOT negotiable
// ---------------------------------------------------------------------------
//
// Food past its use-by or expiry date may not be sold. That sits under the Food
// Safety and Standards Act, 2006 and its regulations in India and under the Food
// and Drug Administration's remit in the Philippines, and no commercial policy,
// no claim deadline and no accounting convenience changes it. It is why this
// tool's disposition state machine has no path from quarantined back to
// saleable, in any order of entries, and why that is the single property the
// test suite checks exhaustively rather than by example. See disposition.go.
//
// ---------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------
//
// The gate pass and debit-note layouts this tool prints are THIS TOOL'S OWN
// WORKING LAYOUTS. They are not a prescribed form, they are not reproduced from
// any published format, and they live in exactly one file — layout.go — so that
// when you check them against what your company's claims desk and your
// accountant actually want, there is one place to change. The documents say so
// on their own face.

// Sanity caps. These are not policy; they stop a mistyped or pasted figure from
// filling the data file or overflowing an integer.
const (
	// MaxTextLen caps every free-text field an operator types.
	MaxTextLen = 500
	// MaxEntries caps the ledger. A sub-stockist logs thousands of returns a
	// year, not millions; the cap exists so a broken import cannot fill a disk.
	MaxEntries = 200_000
	// MaxCompanies caps the principal list.
	MaxCompanies = 500
	// MaxReturnsPerClaim caps the lines on one claim document.
	MaxReturnsPerClaim = 2_000
	// MaxWindowDays caps a claim window at ten years, which is already absurd
	// for a returns policy and short enough that a typo is caught.
	MaxWindowDays = 3_650
	// MaxBackdateDays caps how far back an asserted event date may be set
	// relative to the day it is recorded. A van sheet written up a fortnight
	// late is ordinary; one dated three years back is somebody rewriting
	// history, so the register asks for it to be logged as what it is.
	MaxBackdateDays = 400
)
