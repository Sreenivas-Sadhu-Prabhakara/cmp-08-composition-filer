package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cmp-08-composition-filer/internal/composition"
)

// maxBodyBytes caps every request body. Nothing the interface sends comes
// anywhere near it.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing is ever requested from elsewhere.
type Server struct {
	store *Store
	ui    fs.FS
	today func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. today supplies the current day, so tests can
// pin it.
func NewServer(store *Store, ui fs.FS, today func() time.Time) *Server {
	s := &Server{store: store, ui: ui, today: today, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/cmp08.json", s.handleCMP08)
	s.mux.HandleFunc("GET /api/gstr4.json", s.handleGSTR4)

	s.mux.HandleFunc("PUT /api/business", s.handlePutBusiness)
	s.mux.HandleFunc("PUT /api/params", s.handlePutParams)
	s.mux.HandleFunc("POST /api/params/reset", s.handleResetParams)
	s.mux.HandleFunc("PUT /api/quarter", s.handlePutQuarter)
	s.mux.HandleFunc("PUT /api/year", s.handlePutYear)
}

// ---------- reads ----------

type stateResponse struct {
	Today      string                     `json:"today"`
	CurrentFY  string                     `json:"currentFY"`
	DataFile   string                     `json:"dataFile"`
	Business   composition.Business       `json:"business"`
	Params     composition.Params         `json:"params"`
	Defaults   composition.Params         `json:"defaults"`
	Categories []composition.CategoryInfo `json:"categories"`
	Years      []string                   `json:"years"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := s.today()
	out := stateResponse{
		Today:      now.Format("2006-01-02"),
		CurrentFY:  composition.FYOf(now).String(),
		DataFile:   s.store.Path(),
		Categories: composition.Categories(),
		Years:      []string{},
	}
	s.store.Read(func(l *composition.Ledger) {
		out.Business = l.Business
		out.Params = l.Params
		out.Defaults = composition.DefaultParams(l.Business.Category, l.Business.SpecialState)
		for k := range l.Years {
			out.Years = append(out.Years, k)
		}
	})
	sort.Strings(out.Years)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	fy, asOf, err := s.fyAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out composition.YearReport
	s.store.Read(func(l *composition.Ledger) { out = l.Report(fy, asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCMP08(w http.ResponseWriter, r *http.Request) {
	fy, asOf, err := s.fyAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	q, err := strconv.Atoi(r.URL.Query().Get("q"))
	if err != nil || q < 1 || q > 4 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("q must be a quarter from 1 to 4"))
		return
	}
	var out composition.CMP08
	s.store.Read(func(l *composition.Ledger) { out = l.CMP08For(fy, q, asOf) })
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="CMP-08-%s-Q%d.json"`, fy, q))
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGSTR4(w http.ResponseWriter, r *http.Request) {
	fy, asOf, err := s.fyAndAsOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out composition.GSTR4
	s.store.Read(func(l *composition.Ledger) { out = l.GSTR4For(fy, asOf) })
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="GSTR-4-%s.json"`, fy))
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePutBusiness(w http.ResponseWriter, r *http.Request) {
	var in composition.Business
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(l *composition.Ledger) error { return l.SetBusiness(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutParams(w http.ResponseWriter, r *http.Request) {
	var in composition.Params
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(l *composition.Ledger) error { return l.SetParams(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleResetParams(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(l *composition.Ledger) error {
		return l.SetParams(composition.DefaultParams(l.Business.Category, l.Business.SpecialState))
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

type quarterRequest struct {
	FY      string              `json:"fy"`
	Q       int                 `json:"q"`
	Quarter composition.Quarter `json:"quarter"`
}

func (s *Server) handlePutQuarter(w http.ResponseWriter, r *http.Request) {
	var in quarterRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fy, err := composition.ParseFY(in.FY)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(l *composition.Ledger) error { return l.PutQuarter(fy, in.Q, in.Quarter) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out composition.YearReport
	s.store.Read(func(l *composition.Ledger) { out = l.Report(fy, s.today()) })
	writeJSON(w, http.StatusOK, out)
}

type yearRequest struct {
	FY string `json:"fy"`
	composition.YearMeta
}

func (s *Server) handlePutYear(w http.ResponseWriter, r *http.Request) {
	var in yearRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fy, err := composition.ParseFY(in.FY)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(l *composition.Ledger) error { return l.PutYearMeta(fy, in.YearMeta) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out composition.YearReport
	s.store.Read(func(l *composition.Ledger) { out = l.Report(fy, s.today()) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// fyAndAsOf reads the financial year (default: the current one) and the day
// to work the statuses out on (default: today).
func (s *Server) fyAndAsOf(r *http.Request) (composition.FY, time.Time, error) {
	query := r.URL.Query()
	asOf := s.today()
	if raw := strings.TrimSpace(query.Get("asOf")); raw != "" {
		parsed, err := composition.ParseDate(raw)
		if err != nil {
			return 0, time.Time{}, err
		}
		asOf = parsed
	}
	fy := composition.FYOf(asOf)
	if raw := strings.TrimSpace(query.Get("fy")); raw != "" {
		parsed, err := composition.ParseFY(raw)
		if err != nil {
			return 0, time.Time{}, err
		}
		fy = parsed
	}
	return fy, asOf, nil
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
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
