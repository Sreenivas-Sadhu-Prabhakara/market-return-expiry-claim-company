package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/market-return-expiry-claim-company/internal/returns"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: one ledger entry at a time.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
//
// Everything is same-origin: the interface is served out of the binary and
// talks to /api on the same loopback address. There is no other origin involved
// and no outbound request of any kind.
//
// There is deliberately no edit endpoint and no delete endpoint for the ledger.
// The only way anything gets in is POST /api/entry, which appends; a correction
// is an entry that supersedes another and carries its reason.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another tab
	// from reading somebody's outlets and claim values.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/claims", s.handleClaims)
	s.mux.HandleFunc("GET /api/claim", s.handleClaim)
	s.mux.HandleFunc("GET /api/return", s.handleReturn)
	s.mux.HandleFunc("GET /api/claimable", s.handleClaimable)
	s.mux.HandleFunc("GET /api/document", s.handleDocument)
	s.mux.HandleFunc("GET /api/returns.csv", s.handleReturnsCSV)
	s.mux.HandleFunc("GET /api/claims.csv", s.handleClaimsCSV)
	s.mux.HandleFunc("GET /api/ledger.csv", s.handleLedgerCSV)

	s.mux.HandleFunc("POST /api/entry", s.handleAppend)
	s.mux.HandleFunc("PUT /api/company", s.handlePutCompany)
	s.mux.HandleFunc("DELETE /api/company", s.handleDeleteCompany)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/example", s.handleExample)
}

// ---------------------------------------------------------------------------
// reads
// ---------------------------------------------------------------------------

type option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type stateResponse struct {
	Today     returns.Date      `json:"today"`
	DataFile  string            `json:"dataFile"`
	Business  returns.Business  `json:"business"`
	Companies []returns.Company `json:"companies"`

	Outlets []string `json:"outlets"`
	SKUs    []string `json:"skus"`
	Beats   []string `json:"beats"`

	// Vocabularies come from the Go package so the interface never keeps a
	// second copy of a value that the server validates. Every option carries an
	// explicit value, which is how an option label never arrives as a value.
	Conditions []option `json:"conditions"`
	Reasons    []option `json:"reasons"`
	DateKinds  []option `json:"dateKinds"`
	Bases      []option `json:"bases"`
	Methods    []option `json:"methods"`
	States     []option `json:"states"`

	LayoutDisclosure string `json:"layoutDisclosure"`
	MaxBackdateDays  int    `json:"maxBackdateDays"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:            returns.Today(),
		DataFile:         s.store.Path(),
		Companies:        []returns.Company{},
		LayoutDisclosure: returns.LayoutDisclosure,
		MaxBackdateDays:  returns.MaxBackdateDays,
	}
	for _, c := range []returns.Condition{returns.CondExpired, returns.CondDamaged, returns.CondNearExpiry, returns.CondSaleable} {
		out.Conditions = append(out.Conditions, option{string(c), c.Label()})
	}
	for _, c := range []returns.ReturnReason{
		returns.ReasonExpired, returns.ReasonNearExpiry, returns.ReasonDamaged, returns.ReasonLeaking,
		returns.ReasonNotSold, returns.ReasonRangeChange, returns.ReasonWrongSupply, returns.ReasonOutletClosed, returns.ReasonOther,
	} {
		out.Reasons = append(out.Reasons, option{string(c), c.Label()})
	}
	out.DateKinds = []option{
		{string(returns.DateExpiry), "use by / expiry — food past it may not be sold"},
		{string(returns.DateBestBefore), "best before — a quality date, your decision"},
		{string(returns.DateNonePrinted), "no date printed on the pack"},
	}
	for _, b := range []returns.WindowBasis{
		returns.BasisNotRecorded, returns.BasisNoWindow, returns.BasisAfterPackDate,
		returns.BasisBeforePackDate, returns.BasisAfterReturn, returns.BasisAfterReturnMonthEnd,
	} {
		out.Bases = append(out.Bases, option{string(b), b.Label(0)})
	}
	for _, m := range []returns.DisposalMethod{
		returns.DisposalDestroyed, returns.DisposalDenatured, returns.DisposalToCompany, returns.DisposalToRecycler,
	} {
		out.Methods = append(out.Methods, option{string(m), string(m)})
	}
	for _, st := range returns.AllClaimStates() {
		out.States = append(out.States, option{string(st), st.Label()})
	}

	s.store.Read(func(reg *returns.Register) {
		out.Business = reg.Business
		out.Companies = append(out.Companies, reg.Companies...)
		out.Outlets = reg.Outlets()
		out.SKUs = reg.SKUs()
		out.Beats = reg.Beats()
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf    returns.Date        `json:"asOf"`
	Rows    []returns.ReturnRow `json:"rows"`
	Summary returns.Summary     `json:"summary"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: asOf, Rows: []returns.ReturnRow{}}
	s.store.Read(func(reg *returns.Register) {
		out.Rows = append(out.Rows, reg.Board(asOf)...)
		out.Summary = reg.Summarise(asOf)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleClaims(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := struct {
		AsOf   returns.Date        `json:"asOf"`
		Claims []returns.ClaimView `json:"claims"`
	}{AsOf: asOf, Claims: []returns.ClaimView{}}
	s.store.Read(func(reg *returns.Register) {
		out.Claims = append(out.Claims, reg.ClaimBoard(asOf)...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleClaim(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	var view returns.ClaimView
	found := false
	s.store.Read(func(reg *returns.Register) { view, found = reg.ClaimViewOf(id, asOf) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no claim %q on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleReturn(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	out := struct {
		Row      returns.ReturnRow `json:"row"`
		Lineage  []returns.Entry   `json:"lineage"`
		Disposal *returns.Entry    `json:"disposal,omitempty"`
	}{Lineage: []returns.Entry{}}
	found := false
	s.store.Read(func(reg *returns.Register) {
		out.Row, found = reg.RowFor(id, asOf)
		if !found {
			return
		}
		for _, version := range reg.Lineage(id) {
			if e, ok := reg.Entry(version); ok {
				out.Lineage = append(out.Lineage, e)
			}
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no return %q on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleClaimable(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("company")))
	if code == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("name the company to look at"))
		return
	}
	var out returns.Claimable
	known := false
	s.store.Read(func(reg *returns.Register) {
		_, known = reg.Company(code)
		out = reg.ClaimableFor(code, asOf)
	})
	if !known {
		// A company that is not on the register is reported as such, never as
		// a company with nothing to claim.
		writeError(w, http.StatusNotFound, fmt.Errorf("%q is not a company on this register, so this tool can say nothing about what is claimable from it", code))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	kind, err := returns.ParseDocumentKind(r.URL.Query().Get("doc"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))

	// Rendered into memory first so that a failure is a JSON error with a
	// status code, rather than half a document behind a 200.
	var buf strings.Builder
	var renderErr error
	s.store.Read(func(reg *returns.Register) { renderErr = reg.WriteDocument(&buf, kind, id, asOf) })
	if renderErr != nil {
		writeError(w, http.StatusNotFound, renderErr)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// The filename carries the claim's own reference and nothing about an
	// outlet or a person.
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", string(kind)+"-"+id+".txt"))
	_, _ = io.WriteString(w, buf.String())
}

func (s *Server) handleReturnsCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var buf strings.Builder
	var fail error
	s.store.Read(func(reg *returns.Register) {
		fail = returns.WriteReturnsCSV(&buf, reg.Board(asOf), reg.Business.Currency)
	})
	s.serveCSV(w, "market-returns.csv", buf.String(), fail)
}

func (s *Server) handleClaimsCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var buf strings.Builder
	var fail error
	s.store.Read(func(reg *returns.Register) {
		fail = returns.WriteClaimsCSV(&buf, reg.ClaimBoard(asOf), reg.Business.Currency)
	})
	s.serveCSV(w, "return-claims.csv", buf.String(), fail)
}

func (s *Server) handleLedgerCSV(w http.ResponseWriter, r *http.Request) {
	var buf strings.Builder
	var fail error
	s.store.Read(func(reg *returns.Register) { fail = returns.WriteLedgerCSV(&buf, reg) })
	s.serveCSV(w, "return-ledger.csv", buf.String(), fail)
}

// serveCSV writes a fully-rendered export, so an encoding failure is still a
// proper error rather than a truncated file behind a 200.
func (s *Server) serveCSV(w http.ResponseWriter, name, body string, fail error) {
	if fail != nil {
		writeError(w, http.StatusInternalServerError, fail)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	_, _ = io.WriteString(w, body)
}

// ---------------------------------------------------------------------------
// writes
// ---------------------------------------------------------------------------

// handleAppend is the only way anything reaches the ledger. There is no PUT and
// no DELETE for an entry, by design.
func (s *Server) handleAppend(w http.ResponseWriter, r *http.Request) {
	var in returns.Entry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved returns.Entry
	if err := s.store.Write(func(reg *returns.Register) error {
		var err error
		saved, err = reg.Append(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutCompany(w http.ResponseWriter, r *http.Request) {
	var in returns.Company
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved returns.Company
	if err := s.store.Write(func(reg *returns.Register) error {
		var err error
		saved, err = reg.PutCompany(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteCompany(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if err := s.store.Write(func(reg *returns.Register) error { return reg.RemoveCompany(code) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": strings.ToUpper(strings.TrimSpace(code))})
}

type settingsRequest struct {
	Name            string                   `json:"name"`
	TaxID           string                   `json:"taxId"`
	Address         string                   `json:"address"`
	Place           string                   `json:"place"`
	Currency        string                   `json:"currency"`
	CreditNoteLimit *returns.CreditNoteLimit `json:"creditNoteLimit"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	currency, err := returns.ParseCurrency(in.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *returns.Register) error {
		reg.Business.Name = strings.TrimSpace(in.Name)
		reg.Business.TaxID = strings.TrimSpace(in.TaxID)
		reg.Business.Address = strings.TrimSpace(in.Address)
		reg.Business.Place = strings.TrimSpace(in.Place)
		reg.Business.Currency = currency
		if in.CreditNoteLimit != nil {
			limit := *in.CreditNoteLimit
			limit.Source = strings.TrimSpace(limit.Source)
			if limit.Days < 0 || limit.Days > 3650 {
				return fmt.Errorf("a credit-note time limit of %d days is not a figure this tool will hold", limit.Days)
			}
			if limit.Confirmed && limit.Source == "" {
				return fmt.Errorf("a time limit cannot be confirmed without naming where you read it — this tool states none of its own")
			}
			reg.Business.CreditNoteLimit = limit
		}
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleExample(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(reg *returns.Register) error { return reg.LoadExample() }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------------------------------------------------------------------------
// plumbing
// ---------------------------------------------------------------------------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "will this window still
// be open on the 25th?" — or back.
func asOfParam(r *http.Request) (returns.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return returns.Today(), nil
	}
	parsed, err := returns.ParseDate(raw)
	if err != nil {
		return returns.Date{}, err
	}
	if parsed.Zero() {
		return returns.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
