package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/trainee-placement-retention-outcome/internal/outcomes"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return NewServer(store, os.DirFS(t.TempDir()))
}

func do(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func post(t *testing.T, s *Server, entry map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, s, "POST", "/api/entry", entry)
}

func postOK(t *testing.T, s *Server, entry map[string]any) {
	t.Helper()
	rec := post(t, s, entry)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/entry %v: %d %s", entry, rec.Code, rec.Body.String())
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, into any) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("decode: %v\nbody: %s", err, rec.Body.String())
	}
}

// One batch end to end over the API: enrol, offer, join, attach evidence,
// prepare a check-in, mark it sent, record the answer.
func seedBatch(t *testing.T, s *Server) {
	t.Helper()
	postOK(t, s, map[string]any{"kind": "enrolled", "traineeId": "T1", "name": "Asha Devi",
		"cohort": "BATCH-A", "mobile": "9876543210", "qualification": "Sewing Machine Operator"})
	postOK(t, s, map[string]any{"kind": "offer", "traineeId": "T1", "employer": "Shree Garments",
		"role": "Sewing machine operator", "onDate": "2026-01-02", "salaryMajor": "12500.50",
		"relevance": "related"})
	postOK(t, s, map[string]any{"kind": "joined", "traineeId": "T1", "onDate": "2026-01-15"})
	postOK(t, s, map[string]any{"kind": "evidence", "traineeId": "T1", "evidence": "employer-confirmation",
		"onDate": "2026-01-20", "reference": "offers/2026/batch-a/07.pdf"})

	postOK(t, s, map[string]any{"kind": "enrolled", "traineeId": "T2", "name": "Ravi Kumar",
		"cohort": "BATCH-A", "mobile": "9876500000"})
	postOK(t, s, map[string]any{"kind": "offer", "traineeId": "T2", "employer": "Metro Tailors",
		"role": "Sewing machine operator", "onDate": "2026-01-05", "salaryMajor": "11000",
		"relevance": "related"})
	postOK(t, s, map[string]any{"kind": "joined", "traineeId": "T2", "onDate": "2026-01-15"})
}

func TestSalaryIsParsedServerSideIntoMinorUnits(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	var board outcomes.Board
	decode(t, do(t, s, "GET", "/api/board?cohort=BATCH-A&asOf=2026-02-01", nil), &board)
	var found bool
	for _, row := range board.Rows {
		if row.TraineeID == "T1" {
			found = true
			if row.SalaryMinor != 1250050 {
				t.Errorf("salary = %d, want 1250050 paise for 12,500.50", row.SalaryMinor)
			}
		}
	}
	if !found {
		t.Fatal("T1 is not on the board")
	}
	if board.MinorUnitName != "paise" || board.Currency != "INR" {
		t.Errorf("unit = %q currency = %q", board.MinorUnitName, board.Currency)
	}

	// A salary with three decimals is refused rather than rounded.
	rec := post(t, s, map[string]any{"kind": "offer", "traineeId": "T2", "employer": "Metro Tailors",
		"role": "Operator", "onDate": "2026-02-01", "salaryMajor": "11000.555"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a salary with three decimals returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "two decimal places") {
		t.Errorf("unhelpful error: %s", rec.Body.String())
	}
}

// The API has no way to change or remove an entry. This is asserted rather than
// assumed, because it is the property the whole register rests on.
func TestThereIsNoEditOrDeleteRoute(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	for _, attempt := range []struct{ method, target string }{
		{"DELETE", "/api/entry?seq=1"},
		{"DELETE", "/api/entry"},
		{"PUT", "/api/entry"},
		{"PATCH", "/api/entry"},
		{"DELETE", "/api/trainee?id=T1"},
		{"POST", "/api/board"},
	} {
		rec := do(t, s, attempt.method, attempt.target, map[string]any{"kind": "enrolled", "traineeId": "T1"})
		if rec.Code == http.StatusOK {
			t.Errorf("%s %s succeeded; the register is append-only", attempt.method, attempt.target)
		}
	}

	var state stateResponse
	decode(t, do(t, s, "GET", "/api/state", nil), &state)
	if state.Entries != 7 {
		t.Errorf("entries = %d, want 7 — nothing should have been removed", state.Entries)
	}
}

// Correcting an entry goes through the same append, and both entries stay.
func TestCorrectionOverTheAPI(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	// The joining date was typed wrong. Correct entry 3.
	postOK(t, s, map[string]any{"kind": "joined", "traineeId": "T1", "onDate": "2026-01-20",
		"supersedes": 3, "note": "joining date was a week out"})

	var out traineeResponse
	decode(t, do(t, s, "GET", "/api/trainee?id=T1&asOf=2026-05-01", nil), &out)
	if out.Outcome.JoinedOn.String() != "2026-01-20" {
		t.Errorf("joined on %s after the correction", out.Outcome.JoinedOn)
	}
	if out.Outcome.MarkOn.String() != "2026-04-20" {
		t.Errorf("the mark moved with the correction to %s, want 2026-04-20", out.Outcome.MarkOn)
	}
	var superseded, live int
	for _, entry := range out.Timeline {
		if entry.Live {
			live++
		} else {
			superseded++
		}
	}
	if superseded != 1 {
		t.Errorf("%d superseded entries in the timeline, want 1 — the original must still be there", superseded)
	}
	if live != 4 {
		t.Errorf("%d live entries, want 4", live)
	}
}

func TestUnknownTraineeIsANotFoundNotAnEmptyPage(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)
	rec := do(t, s, "GET", "/api/trainee?id=NOBODY", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 — a lookup miss must be loud", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "no trainee with the id") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestCheckInsArePreparedThenMarkedSent(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	var due checkInsResponse
	decode(t, do(t, s, "GET", "/api/check-ins?cohort=BATCH-A&asOf=2026-04-20", nil), &due)
	if len(due.Due) != 2 {
		t.Fatalf("%d check-ins due, want 2", len(due.Due))
	}
	if due.Prepared != 0 || due.Sent != 0 {
		t.Errorf("prepared=%d sent=%d before anything was prepared", due.Prepared, due.Sent)
	}
	first := due.Due[0]
	if !strings.HasPrefix(first.WhatsAppLink, "https://wa.me/91") {
		t.Errorf("whatsapp link = %q", first.WhatsAppLink)
	}
	if first.Message == "" {
		t.Error("no message was prepared")
	}

	postOK(t, s, map[string]any{"kind": "check-in-prepared", "traineeId": first.TraineeID,
		"channel": "whatsapp", "onDate": "2026-04-20"})
	decode(t, do(t, s, "GET", "/api/check-ins?cohort=BATCH-A&asOf=2026-04-20", nil), &due)
	if due.Prepared != 1 || due.Sent != 0 {
		t.Errorf("prepared=%d sent=%d; preparing is not sending", due.Prepared, due.Sent)
	}

	postOK(t, s, map[string]any{"kind": "check-in-sent", "traineeId": first.TraineeID,
		"channel": "whatsapp", "onDate": "2026-04-20"})
	decode(t, do(t, s, "GET", "/api/check-ins?cohort=BATCH-A&asOf=2026-04-20", nil), &due)
	if due.Prepared != 1 || due.Sent != 1 {
		t.Errorf("prepared=%d sent=%d after the provider marked it sent", due.Prepared, due.Sent)
	}

	// Still not answered, so still not retained.
	var board outcomes.Board
	decode(t, do(t, s, "GET", "/api/board?cohort=BATCH-A&asOf=2026-04-20", nil), &board)
	if board.Retained != 0 || board.CheckDue != 2 {
		t.Errorf("retained=%d checkDue=%d; a sent message is not an answer", board.Retained, board.CheckDue)
	}
}

// The API's headline and counts must keep an unreachable trainee visible and in
// the denominator, exactly as the domain does.
func TestBoardOverTheAPIKeepsUnreachableInTheDenominator(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)
	postOK(t, s, map[string]any{"kind": "check-in-outcome", "traineeId": "T1",
		"outcome": "working", "onDate": "2026-04-20"})
	postOK(t, s, map[string]any{"kind": "check-in-outcome", "traineeId": "T2",
		"outcome": "unreachable", "onDate": "2026-04-20"})

	var board outcomes.Board
	decode(t, do(t, s, "GET", "/api/board?cohort=BATCH-A&asOf=2026-05-01", nil), &board)
	if board.Retained != 1 || board.Unreachable != 1 || board.WindowClosed != 2 {
		t.Fatalf("retained=%d unreachable=%d closed=%d, want 1/1/2",
			board.Retained, board.Unreachable, board.WindowClosed)
	}
	if board.RetainedTenths != 500 {
		t.Errorf("retained = %s, want 50.0%%", outcomes.FormatTenths(board.RetainedTenths))
	}
	if !strings.Contains(board.Headline, "no response") {
		t.Errorf("headline = %s", board.Headline)
	}
	if !strings.Contains(strings.Join(board.Notes, " "), "stay in the denominator") {
		t.Errorf("notes = %v", board.Notes)
	}
}

func TestReportDownloadHasNoIdentifierInItsName(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)
	rec := do(t, s, "GET", "/api/report.csv?cohort=BATCH-A&asOf=2026-05-01", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	disposition := rec.Header().Get("Content-Disposition")
	if !strings.Contains(disposition, `filename="placement-outcome-report.csv"`) {
		t.Errorf("Content-Disposition = %q", disposition)
	}
	for _, identifier := range []string{"T1", "T2", "Asha", "Ravi"} {
		if strings.Contains(disposition, identifier) {
			t.Errorf("the download name carries %q: %q", identifier, disposition)
		}
	}
	body := rec.Body.String()
	// The banner has commas in it, so the CSV writer quotes the field.
	if !strings.HasPrefix(strings.TrimPrefix(body, `"`), "NOT A PRESCRIBED FORMAT") {
		t.Errorf("the report does not lead with the layout warning: %.120s", body)
	}
	if !strings.Contains(body, "Asha Devi") {
		t.Error("the report should carry the trainee rows")
	}
}

func TestSettingsChangeTheWindowAndAreValidated(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	var state stateResponse
	decode(t, do(t, s, "PUT", "/api/settings", map[string]any{
		"providerName": "Nirman Skilling", "centreName": "Centre 1",
		"market": "PH", "retentionWindowMonths": 6, "checkInLeadDays": 14,
	}), &state)
	if state.Settings.RetentionWindowMonths != 6 || state.Settings.Market != outcomes.Philippines {
		t.Fatalf("settings = %+v", state.Settings)
	}
	if state.Markets[1].Currency != "PHP" {
		t.Errorf("market info = %+v", state.Markets[1])
	}

	var board outcomes.Board
	decode(t, do(t, s, "GET", "/api/board?cohort=BATCH-A&asOf=2026-05-01", nil), &board)
	if board.WindowMonths != 6 || board.WindowClosed != 0 || board.WindowOpen != 2 {
		t.Errorf("the six-month window did not take effect: %+v", board)
	}
	if board.MinorUnitName != "centavos" {
		t.Errorf("minor unit = %q after switching to PH", board.MinorUnitName)
	}

	for _, bad := range []map[string]any{
		{"market": "XX", "retentionWindowMonths": 3, "checkInLeadDays": 7},
		{"market": "IN", "retentionWindowMonths": 0, "checkInLeadDays": 7},
		{"market": "IN", "retentionWindowMonths": 600, "checkInLeadDays": 7},
		{"market": "IN", "retentionWindowMonths": 3, "checkInLeadDays": -5},
	} {
		if rec := do(t, s, "PUT", "/api/settings", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("settings %v returned %d, want 400", bad, rec.Code)
		}
	}
}

func TestBadRequestsAreRefusedWithAReason(t *testing.T) {
	s := testServer(t)
	seedBatch(t, s)

	cases := []struct {
		name   string
		method string
		target string
		body   any
		want   string
	}{
		{"an entry for nobody", "POST", "/api/entry",
			map[string]any{"kind": "joined", "traineeId": "GHOST", "onDate": "2026-01-15"}, "enrol them first"},
		{"an invented kind", "POST", "/api/entry",
			map[string]any{"kind": "placed-and-verified", "traineeId": "T1"}, "not an entry this register keeps"},
		{"a field this tool does not know", "POST", "/api/entry",
			map[string]any{"kind": "joined", "traineeId": "T1", "onDate": "2026-01-15", "verified": true}, "could not read the request"},
		{"an impossible date", "POST", "/api/entry",
			map[string]any{"kind": "joined", "traineeId": "T1", "onDate": "2027-02-29"}, "not a date in YYYY-MM-DD form"},
		{"a bad as-of date", "GET", "/api/board?asOf=not-a-date", nil, "not a date"},
		{"no trainee id", "GET", "/api/trainee", nil, "which trainee"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, s, tc.method, tc.target, tc.body)
			if rec.Code == http.StatusOK {
				t.Fatalf("expected a refusal, got 200: %s", rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("body %s does not mention %q", rec.Body.String(), tc.want)
			}
		})
	}
}

func TestStateCarriesTheLayoutWarning(t *testing.T) {
	s := testServer(t)
	var state stateResponse
	decode(t, do(t, s, "GET", "/api/state", nil), &state)
	if !strings.Contains(state.LayoutNotice, "own working layout") {
		t.Errorf("layoutNotice = %q", state.LayoutNotice)
	}
	if !strings.Contains(state.LayoutNotice, "NSDC") {
		t.Errorf("the notice should name the body to check against: %q", state.LayoutNotice)
	}
	if state.ReportFile != "placement-outcome-report.csv" {
		t.Errorf("reportFile = %q", state.ReportFile)
	}
	if state.DataFile == "" {
		t.Error("the interface has to be able to say which file it is editing")
	}
}

func TestResponsesCarryTheHeadersALocalToolStillNeeds(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}
