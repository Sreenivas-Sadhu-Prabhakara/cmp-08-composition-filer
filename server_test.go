package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cmp-08-composition-filer/internal/composition"
)

func fixedToday() time.Time { return time.Date(2025, time.August, 1, 0, 0, 0, 0, time.UTC) }

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui, fixedToday), path
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestServesInterfaceAndState(t *testing.T) {
	srv, _ := newTestServer(t)
	if rec := do(t, srv, http.MethodGet, "/", nil); rec.Code != http.StatusOK || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("GET / = %d", rec.Code)
	}
	st := decode[stateResponse](t, do(t, srv, http.MethodGet, "/api/state", nil))
	if st.Today != "2025-08-01" || st.CurrentFY != "2025-26" || st.Business.Category != composition.Trader || len(st.Categories) != 4 {
		t.Errorf("state: %+v", st)
	}
}

func TestQuarterRoundTripPersistsAndComputes(t *testing.T) {
	srv, path := newTestServer(t)
	body := map[string]any{"fy": "2025-26", "q": 1, "quarter": map[string]string{
		"taxable": "12,34,567.89", "exempt": "300000", "paidOn": "2025-07-28"}}
	rec := do(t, srv, http.MethodPut, "/api/quarter", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT quarter = %d %s", rec.Code, rec.Body)
	}
	rep := decode[composition.YearReport](t, rec)
	if rep.Quarters[0].TotalToPay != 1240600 || rep.Quarters[0].Status != composition.StatusFiledLate {
		t.Errorf("Q1 = %+v", rep.Quarters[0])
	}

	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"taxable": "1234567.89"`) {
		t.Fatalf("data file: %v\n%s", err, raw)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}

	// A second store on the same file sees the same ledger.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(l *composition.Ledger) {
		if l.Year(2025).Quarters[0].Taxable != 123456789 {
			t.Errorf("reloaded taxable = %d", l.Year(2025).Quarters[0].Taxable)
		}
	})
}

func TestDownloadsAreAttachments(t *testing.T) {
	srv, _ := newTestServer(t)
	do(t, srv, http.MethodPut, "/api/quarter", map[string]any{"fy": "2025-26", "q": 1, "quarter": map[string]string{"taxable": "100000"}})

	rec := do(t, srv, http.MethodGet, "/api/cmp08.json?fy=2025-26&q=1", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), "CMP-08-2025-26-Q1.json") {
		t.Fatalf("cmp08 = %d %v", rec.Code, rec.Header())
	}
	c := decode[composition.CMP08](t, rec)
	if c.Form != "GST CMP-08" || c.TaxPayable.CGST != 50000 {
		t.Errorf("cmp08 = %+v", c)
	}
	rec = do(t, srv, http.MethodGet, "/api/gstr4.json?fy=2025-26&asOf=2026-07-15", nil)
	g := decode[composition.GSTR4](t, rec)
	if rec.Code != http.StatusOK || g.Status != composition.StatusOverdue || g.DaysLate != 15 {
		t.Errorf("gstr4 = %d %+v", rec.Code, g)
	}
	for _, bad := range []string{"/api/cmp08.json?fy=2025-26&q=0", "/api/report?fy=nope", "/api/report?asOf=1/8/2025"} {
		if rec := do(t, srv, http.MethodGet, bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", bad, rec.Code)
		}
	}
}

func TestRejectedWritesChangeNothing(t *testing.T) {
	srv, path := newTestServer(t)
	cases := []struct {
		target string
		body   any
	}{
		{"/api/quarter", map[string]any{"fy": "2025-26", "q": 1, "quarter": map[string]any{"taxable": 100.5}}},
		{"/api/quarter", map[string]any{"fy": "2025-26", "q": 1, "quarter": map[string]string{"taxable": "-1"}}},
		{"/api/quarter", map[string]any{"fy": "2025-26", "q": 1, "quarter": map[string]string{"paidOn": "2025-06-01"}}},
		{"/api/quarter", map[string]any{"fy": "2025-26", "q": 1, "sneaky": true}},
		{"/api/business", map[string]any{"category": "trader", "gstin": "27AAPFU0939F1ZX"}},
		{"/api/params", map[string]any{"rateBP": 10000}},
		{"/api/year", map[string]any{"fy": "2025-26", "gstr4FiledOn": "2026-01-01"}},
	}
	for _, k := range cases {
		if rec := do(t, srv, http.MethodPut, k.target, k.body); rec.Code != http.StatusBadRequest {
			t.Errorf("PUT %s %v = %d", k.target, k.body, rec.Code)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a rejected write created the data file: %v", err)
	}
}

func TestBusinessParamsAndYear(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := do(t, srv, http.MethodPut, "/api/business", map[string]any{"name": "Sri Lakshmi Stores", "gstin": "27aapfu0939f1zv", "category": "restaurant"})
	st := decode[stateResponse](t, rec)
	if rec.Code != http.StatusOK || st.Business.GSTIN != "27AAPFU0939F1ZV" || st.Params.RateBP != 500 {
		t.Fatalf("business = %d %+v", rec.Code, st)
	}
	p := st.Params
	p.CMP08DueDay = 20
	st = decode[stateResponse](t, do(t, srv, http.MethodPut, "/api/params", p))
	if st.Params.CMP08DueDay != 20 {
		t.Errorf("params not saved: %+v", st.Params)
	}
	st = decode[stateResponse](t, do(t, srv, http.MethodPost, "/api/params/reset", nil))
	if st.Params.CMP08DueDay != 18 || st.Params.RateBP != 500 {
		t.Errorf("reset: %+v", st.Params)
	}
	rep := decode[composition.YearReport](t, do(t, srv, http.MethodPut, "/api/year",
		map[string]any{"fy": "2025-26", "preceding": "1,60,00,000", "other": "0", "gstr4FiledOn": ""}))
	if rep.Cap.EligibleByPrev {
		t.Errorf("cap: %+v", rep.Cap)
	}
	st = decode[stateResponse](t, do(t, srv, http.MethodGet, "/api/state", nil))
	if len(st.Years) != 1 || st.Years[0] != "2025-26" {
		t.Errorf("years = %v", st.Years)
	}
}

// A data file written by the version before December 2026 opens with the same
// figures, keeps every setting, and is not rewritten by being opened.
func TestOpensFileOfPublishedVersion(t *testing.T) {
	const saved = `{
  "business": {"name": "Annapoorna", "gstin": "", "category": "restaurant", "specialState": false},
  "params": {"rateBP": 500, "includeExempt": true, "limit": "15000000.00", "watchPct": 70, "nearPct": 90, "cmp08DueDay": 20,
    "gstr4DueMonth": %s, "gstr4DueDay": %s, "interestBP": 1800, "lateFeePerDay": "50.00", "lateFeePerDayNil": "20.00",
    "lateFeeCap": "2000.00", "lateFeeCapNil": "500.00"},
  "years": {"2025-26": {"quarters": [
    {"taxable": "800000.00", "exempt": "200000.00", "rcValue": "0.00", "rcIgst": "0.00", "rcCgst": "0.00", "rcSgst": "0.00", "rcCess": "0.00", "paidOn": "2025-07-15"},
    {"taxable": "0.00", "exempt": "0.00", "rcValue": "0.00", "rcIgst": "0.00", "rcCgst": "0.00", "rcSgst": "0.00", "rcCess": "0.00", "paidOn": ""},
    {"taxable": "0.00", "exempt": "0.00", "rcValue": "0.00", "rcIgst": "0.00", "rcCgst": "0.00", "rcSgst": "0.00", "rcCess": "0.00", "paidOn": ""},
    {"taxable": "0.00", "exempt": "0.00", "rcValue": "0.00", "rcIgst": "0.00", "rcCgst": "0.00", "rcSgst": "0.00", "rcCess": "0.00", "paidOn": ""}],
    "preceding": "0.00", "other": "0.00", "gstr4FiledOn": ""}}
}`
	for _, k := range []struct{ month, day, oldMonth, oldDay int }{
		{6, 30, 4, 30}, // the old default, never touched: the older years get their own date
		{7, 31, 7, 31}, // a date the owner had typed stays in force for every year
	} {
		path := filepath.Join(t.TempDir(), "ledger.json")
		raw := strings.Replace(strings.Replace(saved, "%s", strconv.Itoa(k.month), 1), "%s", strconv.Itoa(k.day), 1)
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		store, err := OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		store.Read(func(l *composition.Ledger) {
			p := l.Params
			if p.WatchPct != 70 || p.CMP08DueDay != 20 || p.GSTR4DueMonth != k.month || p.GSTR4OldDueMonth != k.oldMonth || p.GSTR4OldDueDay != k.oldDay {
				t.Errorf("params %+v", p)
			}
			c := l.CMP08For(2025, 1, fixedToday())
			if c.TaxPayable.Total() != 5000000 || c.OldOutward == nil || c.OldOutward.Value != 100000000 || len(c.Lines) != 4 {
				t.Errorf("Q1 %+v", c)
			}
		})
		if after, _ := os.ReadFile(path); string(after) != raw {
			t.Error("opening the file changed it")
		}
	}
}
