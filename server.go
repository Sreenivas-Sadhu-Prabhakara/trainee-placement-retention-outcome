package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/trainee-placement-retention-outcome/internal/outcomes"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: one register entry at a time.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
//
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
//
// There is deliberately no DELETE route and no route that edits an entry in
// place. The register is append-only; a correction is a new entry naming the
// one it supersedes, which goes through the same POST as everything else.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another tab
	// from reading somebody's trainees.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/trainee", s.handleTrainee)
	s.mux.HandleFunc("GET /api/check-ins", s.handleCheckIns)
	s.mux.HandleFunc("GET /api/report.csv", s.handleReport)

	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type traineeRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Cohort string `json:"cohort"`
}

type marketInfo struct {
	Code          outcomes.Market `json:"code"`
	Label         string          `json:"label"`
	Currency      string          `json:"currency"`
	MinorUnitName string          `json:"minorUnitName"`
	CallingCode   string          `json:"callingCode"`
	ReportingBody string          `json:"reportingBody"`
}

type stateResponse struct {
	Today        outcomes.Date        `json:"today"`
	DataFile     string               `json:"dataFile"`
	Settings     outcomes.Settings    `json:"settings"`
	Markets      []marketInfo         `json:"markets"`
	Kinds        []outcomes.EventKind `json:"kinds"`
	Cohorts      []string             `json:"cohorts"`
	Trainees     []traineeRef         `json:"trainees"`
	Entries      int                  `json:"entries"`
	LayoutNotice string               `json:"layoutNotice"`
	ReportFile   string               `json:"reportFile"`
	// ReportColumns is the export's layout, shown in the interface so the
	// provider can see what they are about to hand over before they download
	// it — and see that it is a layout this tool made up, not a prescribed one.
	ReportColumns []string     `json:"reportColumns"`
	Defaults      defaultsInfo `json:"defaults"`
}

type defaultsInfo struct {
	RetentionWindowMonths int `json:"retentionWindowMonths"`
	CheckInLeadDays       int `json:"checkInLeadDays"`
	MaxWindowMonths       int `json:"maxWindowMonths"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:         outcomes.Today(),
		DataFile:      s.store.Path(),
		Kinds:         outcomes.AllKinds(),
		Cohorts:       []string{},
		Trainees:      []traineeRef{},
		ReportFile:    outcomes.ReportFileName(),
		ReportColumns: outcomes.ReportColumns,
		Defaults: defaultsInfo{
			RetentionWindowMonths: outcomes.DefaultRetentionWindowMonths,
			CheckInLeadDays:       outcomes.DefaultCheckInLeadDays,
			MaxWindowMonths:       outcomes.MaxRetentionWindowMonths,
		},
	}
	for _, m := range outcomes.AllMarkets() {
		out.Markets = append(out.Markets, marketInfo{
			Code: m, Label: m.Label(), Currency: m.Currency(),
			MinorUnitName: m.MinorUnitName(), CallingCode: m.CallingCode(),
			ReportingBody: m.ReportingBody(),
		})
	}
	s.store.Read(func(register *outcomes.Register) {
		out.Settings = register.Settings
		out.Entries = len(register.Events)
		out.Cohorts = append(out.Cohorts, register.Cohorts()...)
		for _, t := range register.TraineeList() {
			out.Trainees = append(out.Trainees, traineeRef{ID: t.ID, Name: t.Name, Cohort: t.Cohort})
		}
		out.LayoutNotice = outcomes.LayoutNotice(register.Settings.Market)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cohort, whole := cohortParam(r)
	var board outcomes.Board
	s.store.Read(func(register *outcomes.Register) {
		board = register.Assemble(cohort, whole, asOf)
	})
	writeJSON(w, http.StatusOK, board)
}

type traineeResponse struct {
	Trainee  *outcomes.Trainee        `json:"trainee"`
	Outcome  outcomes.TraineeOutcome  `json:"outcome"`
	Timeline []outcomes.TimelineEntry `json:"timeline"`
	Due      *outcomes.Due            `json:"due"`
}

func (s *Server) handleTrainee(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which trainee?"))
		return
	}
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var out traineeResponse
	var found bool
	s.store.Read(func(register *outcomes.Register) {
		trainee, ok := register.Trainees()[id]
		if !ok {
			return
		}
		found = true
		out.Trainee = trainee
		out.Outcome = outcomes.Assess(trainee, asOf, register.Settings.RetentionWindowMonths)
		out.Timeline = register.Timeline(id)
		// The prepared message for this one trainee, if a check-in is due.
		for _, due := range register.DueCheckIns(trainee.Cohort, false, asOf) {
			if due.TraineeID == id {
				one := due
				out.Due = &one
				break
			}
		}
	})
	if !found {
		// Not found is said plainly. A tool that answered an unknown id with an
		// empty but successful-looking page would be reporting "nothing
		// recorded" for a trainee it simply failed to look up.
		writeError(w, http.StatusNotFound, fmt.Errorf("no trainee with the id %q is on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type checkInsResponse struct {
	AsOf     outcomes.Date  `json:"asOf"`
	LeadDays int            `json:"leadDays"`
	Due      []outcomes.Due `json:"due"`
	Prepared int            `json:"prepared"`
	Sent     int            `json:"sent"`
}

func (s *Server) handleCheckIns(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cohort, whole := cohortParam(r)
	out := checkInsResponse{AsOf: asOf, Due: []outcomes.Due{}}
	s.store.Read(func(register *outcomes.Register) {
		out.LeadDays = register.Settings.CheckInLeadDays
		out.Due = append(out.Due, register.DueCheckIns(cohort, whole, asOf)...)
		board := register.Assemble(cohort, whole, asOf)
		out.Prepared, out.Sent = board.CheckInsPrepared, board.CheckInsSent
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cohort, whole := cohortParam(r)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	// The file name carries no trainee id and no trainee name: the file holds
	// personal data and its name should not announce whose.
	w.Header().Set("Content-Disposition", `attachment; filename="`+outcomes.ReportFileName()+`"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file and the provider downloads it again.
	s.store.Read(func(register *outcomes.Register) {
		board := register.Assemble(cohort, whole, asOf)
		_ = outcomes.WriteReportCSV(w, board, register.Settings)
	})
}

// ---------- the one write ----------

// entryRequest is a register entry as the interface sends it. salaryMajor is
// the amount as it was typed — "12500.50" — which the server turns into minor
// units with the one tested parser, so no part of the interface does money
// arithmetic.
type entryRequest struct {
	outcomes.Event
	SalaryMajor string `json:"salaryMajor"`
}

type entryResponse struct {
	Entry outcomes.Event `json:"entry"`
	Board outcomes.Board `json:"board"`
}

func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entry := in.Event
	if strings.TrimSpace(in.SalaryMajor) != "" {
		minor, err := outcomes.ParseMajorToMinor(in.SalaryMajor)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		entry.SalaryMinor = minor
	}

	var out entryResponse
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *outcomes.Register) error {
		saved, err := register.Append(entry)
		if err != nil {
			return err
		}
		out.Entry = saved
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cohort, whole := cohortParam(r)
	s.store.Read(func(register *outcomes.Register) {
		out.Board = register.Assemble(cohort, whole, asOf)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in outcomes.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	market, err := outcomes.ParseMarket(string(in.Market))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Market = market
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *outcomes.Register) error {
		register.Settings = in.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look back — "what did this batch
// look like when we reported in April?" — or forward.
func asOfParam(r *http.Request) (outcomes.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return outcomes.Today(), nil
	}
	parsed, err := outcomes.ParseDate(raw)
	if err != nil {
		return outcomes.Date{}, err
	}
	if parsed.Zero() {
		return outcomes.Today(), nil
	}
	return parsed, nil
}

// cohortParam reads the batch being asked about. An absent cohort parameter
// means the whole centre; an explicitly empty one means the trainees with no
// batch recorded, which is a different question, so the two are distinguished
// by presence.
func cohortParam(r *http.Request) (cohort string, wholeCentre bool) {
	values := r.URL.Query()
	if !values.Has("cohort") {
		return "", true
	}
	return strings.TrimSpace(values.Get("cohort")), false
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
