# Market Return &amp; Expiry Claim to Company

A free, single-binary register for FMCG distributors and sub-stockists. Every carton the field team pulls off a retailer's shelf is logged **with its batch and the date printed on the pack**; the tool says which returns can actually be **proved** to the principal's claims desk, batches the provable ones into a company-wise claim **inside that company's own window**, prints the gate pass and the debit note, and then keeps counting the days until a credit note actually arrives.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free and open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/market-return-expiry-claim-company/>

It runs on your own machine, serves its interface from the binary itself, and keeps everything in one local JSON file. **It makes no outbound network connection of any kind.**

---

## What it does

Returns pile up in the godown in loose cartons. Nobody writes the batch down. By the time a claim reaches the company the window has closed, and half the value is written off with nothing to argue with. Five things cost the money, and the tool is built around all five.

- **Log the return where it happens.** Company, outlet, beat, SKU, **batch**, the date printed on the pack and whether that date is a *use-by/expiry* or a *best-before*, the day it was collected, the reason the outlet gave, the condition of the stock, quantity, your claim rate per unit, the tax rate off your own purchase invoice, and a note of where the photograph is kept. The photograph itself is never read or copied by this tool.

- **Say plainly what cannot be proved.** A return with **no batch recorded** is reported as **UNPROVABLE** and cannot go on a claim at all — the tool refuses it by name and says why, instead of letting it ride to be deducted later. Same for a return claimed on its expiry with no printed date recorded.

- **Judge it against the company's own window — or admit it cannot.** This tool **ships no claim window**. You record each principal's window, its *basis* (after the printed date · before the printed date · after collection · after the month end) and the circular or agreement clause you read it in, and tick that you read it there. Until you do, every deadline reads *unknown*, every document is stamped **DRAFT**, and a claim cannot be lodged. A window that has **closed** is a loud verdict with the deadline, the basis and the days late — the return stays on the register as open value, because you can still send it and argue it.

- **Four states, not two.** `logged` → `claimed` → `credit-note received` / `rejected`. A claim with nothing back is **open**, not settled and not refused, and it keeps counting days. A claim **credited in part keeps its balance open** and keeps ageing. An over-credit is flagged, never absorbed.

- **Expired stock never goes back on sale.** A return logged as expired or damaged is **quarantined for destruction**, and there is no path back to saleable — not by a later entry, not by a correction, in any order of entries. If the original record was wrong the correction is recorded and read, and the stock still stays quarantined, and the tool says exactly why.

### Also

- **Append-only register.** No edit path, no delete path, no back-dating. A correction is a **new entry** naming the one it supersedes with a reason; both stay readable for ever. The **recording time** is set by the tool; the **collection date** is yours, and the two are separate, labelled fields — the gap between them is shown.
- **Nothing is stored as a total.** Every claim figure is replayed from the returns behind it, every time it is asked for.
- **Documents.** A debit note / claim and a gate pass, both naming the returns, the window and its source. See the warning below about the layouts.
- **Exports.** The return board, the claim register, and the whole ledger — superseded entries included and marked, which is the one that is evidence.
- **A worked example** you can load into an empty register. Every name, code, circular and figure in it is made up and labelled FICTIONAL.

### Worked example

**Data &amp; settings → Load the worked example** loads a small fictional distributor with two invented principals. It shows the five situations above, including the one that matters most:

```
R-0006  6 bottles, batch B2501, expiry 90 days away, logged DAMAGED
        → quarantined
R-0007  a correction of R-0006: "re-inspected on the dock, outer cartons
        crushed, inner bottles intact and in date" — condition saleable
        → STILL QUARANTINED
        "logged as damaged ... (recorded on entry R-0006, which a later
         correction replaced; a correction cannot return quarantined stock
         to saleable)"
```

---

## Who it's for

FMCG **distributors, sub-stockists and super-stockists** in India and the Philippines whose field team pulls near-expiry, damaged and saleable returns from retailers and has to recover the credit from the principal company. The operations where the returns register is a notebook in the godown and the claim is a spreadsheet somebody rebuilds every month.

It is equally for the person in that business who has to answer two questions on the phone: *what have we still not been paid for*, and *can we prove this one*.

---

## The named rules it works with

| Rule | How the tool uses it |
| --- | --- |
| **The company's own returns policy / distributor agreement** | The source of truth for the claim window. Its basis, its days and the document reference are typed in from it, shown beside every deadline it produces, printed on every claim document, and **snapshotted onto a claim when it is lodged** so a later policy change cannot rewrite what was already judged. The tool ships none of it. |
| **India: Central Goods and Services Tax Act, 2017, section 34 (credit and debit notes)** | Named, because it is the provision that governs credit and debit notes. The tool records whether the company's credit note carried a tax adjustment or was a financial credit note, and keeps its figures exactly as the company stated them. **It states no form number, no time limit and no rate.** |
| **The credit-note time limit** | There is a statutory outer limit on when a credit note may still carry a tax adjustment, it is tied to a return-filing date, and it has been amended. **This tool states no figure for it.** It is a user-entered parameter under *Data &amp; settings*, labelled *check current rules*, and printed on documents as your figure with your source. |
| **GST rate on the worked example only: 5% on biscuits (HSN 1905), noodles (1902), sauces (2103) and fruit juice (2009) from 22 September 2025, Notification 9/2025-Central Tax (Rate)** | Used only by the fictional worked example (`exampleTaxBp` in `internal/returns/example.go`), whose stock is all dated after that day. A real return takes the rate printed on the original purchase invoice, so stock invoiced before 22 September 2025 keeps its 12% or 18%. Source: [West Bengal Commercial Taxes consolidated GST rate chart of goods](https://comtax.wb.gov.in/GST/GST_PPU/CONSOLIDATED%20GST%20RATE%20CHART%20OF%20GOODS_20260416.pdf), Schedule I serials 119, 123, 133, 139, read 29 Dec 2026. |
| **Philippines: National Internal Revenue Code and the BIR's issuances on credit memoranda** | The equivalent paperwork for a sales return or allowance. Referenced, not quoted by number and not encoded. Check current rules. |
| **Food safety: Food Safety and Standards Act, 2006 (India); the FDA's remit (Philippines)** | Food past its use-by or expiry date may not be sold. This is the only rule in the tool that is **not** an editable parameter: quarantine has no route back to saleable, in any sequence of entries, and the test suite proves that by enumeration rather than by example. *Best before* is treated as a quality date, not a safety one — stock past it is held for your decision and said to be held, never quarantined on the date alone. |

### Where this tool deliberately asserts nothing

- **No claim window.** Not a default, not a starting point, not a suggestion. A company starts with *not recorded*, and an unrecorded window reads *unknown* — never *in time*.
- **No settlement rate or percentage.** Whether a company credits at full invoice value, at a percentage or net of a handling deduction is the agreement's business.
- **No tax rate.** Every rate comes off your own purchase invoice: the rate that invoice was billed at, even if the rate has changed since.
- **No time limit, form number or rate under section 34.** See above.

Every one of these lives in one file, [`internal/returns/params.go`](internal/returns/params.go), with the reasoning written out.

---

## ⚠ About the printed documents

**The gate pass and the debit note this tool prints are THIS TOOL'S OWN WORKING LAYOUTS.** They are not a prescribed form, they are not reproduced from any published format, circular or rule, and no authority has approved them. They live in exactly one file — [`internal/returns/layout.go`](internal/returns/layout.go) — and they say all of this on their own face every time they are printed.

Before you use either for anything that matters, check it against:

- what your principal's claims desk actually asks for (many insist on their own format or their own portal); and
- what your accountant says a debit note of yours must carry under the tax law that applies to you.

---

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o market-return-expiry-claim-company .
./market-return-expiry-claim-company

# or run it straight from the source directory
go run .

# choose a different port or data file
./market-return-expiry-claim-company -addr 127.0.0.1:8137 -data ~/returns.json

# the checks
gofmt -l .      # must print nothing
go vet ./...
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

**Start here:** *Companies &amp; windows* → add your principal and record its claim window from its own returns circular. Nothing can be logged until a company exists, and no claim can be lodged until its window is confirmed. That is on purpose.

---

## What it stores, and who can read it

One JSON file at the path given by `-data`, printed when the tool starts and shown in the interface. It holds your outlets, batch codes, quantities, rates, claim values, the companies you deal with and the note of where each photograph is kept.

- It is written with **owner-only permissions (0600)**: on this machine, **you (the account that runs the tool) and the machine's administrator (root) can read it, and nobody else can**. Anyone with physical access to the disk or to an unencrypted backup of it can also read it — the file is plain JSON and is not encrypted. If the directory you point `-data` at is a synced folder (iCloud, Drive, Dropbox) or a shared network volume, then whoever can read that folder can read your register; keep it on local disk if that matters.
- It is written **atomically** — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had. Back it up by copying that one file.
- **No photograph is ever uploaded, read or stored.** Each return holds a *reference* — a path or a sentence in your own words — to where the photograph is kept. The tool never opens it, and no export contains it.
- **No export carries a photograph or a path to one**; the exports record only whether a reference exists.
- Nothing else leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and no connection to any company portal or government system.
- If the data file is corrupt, the tool **refuses to start** rather than opening an empty register on top of it. An empty claim ledger that looks like a working one is the worst thing this program could do.

---

## Scope and accuracy — what it does **not** do

- **It does not know any company's returns policy.** It knows what you typed in, and it says so beside every deadline. A company with no window recorded produces *unknown*, and a return it cannot date produces *no deadline* — never a reassuring one.
- **It is not a stock register.** It records what came back and where that stock stands; it does not hold your godown inventory, does not do FEFO picking and does not value your shelf. For that, see [FIFO/FEFO Batch &amp; Expiry Inventory](https://sreenivas-sadhu-prabhakara.github.io/fifo-fefo-batch-expiry-inventory/).
- **It is not a traceability system.** It does not trace a batch up to its supplier lot or down to every customer, and it runs no recall drill. For that, see [Batch Traceability &amp; Mock-Recall Register](https://sreenivas-sadhu-prabhakara.github.io/batch-traceability-mock-recall-register/).
- **It does not handle trade schemes.** Slabs, buy-X-get-Y, QPS targets and the credit notes that settle them are a different reconciliation. For that, see [Scheme Settle — Trade Claim Tracker](https://sreenivas-sadhu-prabhakara.github.io/scheme-settle-trade-claim-tracker/). This tool is only about market returns and the expiry claim.
- **It files nothing and sends nothing.** It does not submit a claim, email a company, post to a portal, or raise a document on any tax system. It prints paper for you to send yourself.
- **It is not tax advice and not legal advice.** Section 34 of the CGST Act is named because it exists; nothing in this tool decides how it applies to you.
- **It makes no one compliant, certified or eligible.** A green claim window on this screen is this tool's reading of a policy you typed in. The company's claims desk decides what it pays.
- **It knows only what you typed.** A return nobody logged cannot appear. A batch typed wrongly stays wrong. An empty register is reported as **empty**, never as clear.

---

## Licence

MIT. See [LICENSE](LICENSE).
