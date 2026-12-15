package outcomes

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// The register is append-only.
//
// A placement number is what a skilling provider gets paid and judged on, so
// the one thing this tool must not offer is a quiet way to improve it after the
// fact. There is no edit path and no delete path anywhere in this package or in
// the HTTP API in front of it: the only write is Append. A mistake is corrected
// by appending a new entry that names the entry it supersedes; both stay in the
// ledger, the superseded one visibly marked, and every count is worked out by
// replaying what is there.
//
// Two dates are kept apart and labelled apart on every entry. OnDate is what
// the provider asserts happened and when — the date on the offer letter, the
// day the trainee started. RecordedAt is this machine's clock at the moment the
// entry was appended, set by Append and never accepted from a caller. An entry
// recorded three months after the day it asserts is not forbidden; it is
// visible.

// EventKind is what an entry says happened.
type EventKind string

const (
	KindEnrolled        EventKind = "enrolled"
	KindOffer           EventKind = "offer"
	KindJoined          EventKind = "joined"
	KindNotJoined       EventKind = "not-joined"
	KindEmployerChanged EventKind = "employer-changed"
	KindExited          EventKind = "exited"
	KindEvidence        EventKind = "evidence"
	KindCheckInPrepared EventKind = "check-in-prepared"
	KindCheckInSent     EventKind = "check-in-sent"
	KindCheckInOutcome  EventKind = "check-in-outcome"
)

// AllKinds is the order the interface lists them in.
func AllKinds() []EventKind {
	return []EventKind{
		KindEnrolled, KindOffer, KindJoined, KindNotJoined, KindEmployerChanged,
		KindExited, KindEvidence, KindCheckInPrepared, KindCheckInSent, KindCheckInOutcome,
	}
}

// Relevance records whether the role a trainee was placed in has anything to do
// with the qualification they trained for. It is the provider's own assessment,
// and "unassessed" is a real answer that the dashboard reports as its own
// number rather than folding into either of the others.
type Relevance string

const (
	RelevanceRelated    Relevance = "related"
	RelevanceUnrelated  Relevance = "unrelated"
	RelevanceUnassessed Relevance = "unassessed"
)

// EvidenceKind is what was attached. Evidence is what moves a placement from
// unverified to verified, so the kinds are closed and named.
type EvidenceKind string

const (
	EvidenceOfferLetter          EvidenceKind = "offer-letter"
	EvidenceEmployerConfirmation EvidenceKind = "employer-confirmation"
	EvidenceOther                EvidenceKind = "other"
)

// Channel is how a check-in was prepared. The tool sends nothing: WhatsApp and
// SMS are links the provider taps on their own phone.
type Channel string

const (
	ChannelWhatsApp Channel = "whatsapp"
	ChannelSMS      Channel = "sms"
	ChannelCall     Channel = "call"
	ChannelInPerson Channel = "in-person"
)

// Outcome is what came back from a check-in. Unreachable — nobody answered — is
// its own outcome and is never treated as any of the others.
type Outcome string

const (
	OutcomeWorking     Outcome = "working"
	OutcomeLeft        Outcome = "left"
	OutcomeUnreachable Outcome = "unreachable"
)

// Event is one entry in the register. One flat shape keeps the store, the API
// and the timeline simple; which fields are required is decided per kind by
// Validate.
type Event struct {
	Seq        int       `json:"seq"`
	Kind       EventKind `json:"kind"`
	TraineeID  string    `json:"traineeId"`
	OnDate     Date      `json:"onDate"`
	RecordedAt time.Time `json:"recordedAt"`
	Supersedes int       `json:"supersedes,omitempty"`

	// enrolment
	Name          string `json:"name,omitempty"`
	Mobile        string `json:"mobile,omitempty"`
	Qualification string `json:"qualification,omitempty"`
	Cohort        string `json:"cohort,omitempty"`

	// placement
	Employer    string    `json:"employer,omitempty"`
	Role        string    `json:"role,omitempty"`
	SalaryMinor int64     `json:"salaryMinor,omitempty"`
	Relevance   Relevance `json:"relevance,omitempty"`

	// evidence — a reference to where the paper is kept, never a copy of it
	Evidence  EvidenceKind `json:"evidence,omitempty"`
	Reference string       `json:"reference,omitempty"`

	// check-in
	Channel Channel `json:"channel,omitempty"`
	Outcome Outcome `json:"outcome,omitempty"`

	Note string `json:"note,omitempty"`
}

// Register is the whole data file: the provider's settings and the ledger.
type Register struct {
	Settings Settings `json:"settings"`
	Events   []Event  `json:"events"`
}

// New starts an empty register.
func New() *Register {
	return &Register{Settings: DefaultSettings(), Events: []Event{}}
}

// Normalise repairs what a hand-edited data file may have left out: missing
// settings, events out of order, duplicate or absent sequence numbers.
func (r *Register) Normalise() {
	r.Settings = r.Settings.Normalise()
	if r.Events == nil {
		r.Events = []Event{}
	}
	sort.SliceStable(r.Events, func(i, j int) bool { return r.Events[i].Seq < r.Events[j].Seq })
	for i := range r.Events {
		r.Events[i].Seq = i + 1
		r.Events[i].TraineeID = strings.TrimSpace(r.Events[i].TraineeID)
		if r.Events[i].Relevance == "" && r.Events[i].Kind == KindOffer {
			r.Events[i].Relevance = RelevanceUnassessed
		}
	}
}

// Append validates an entry and adds it to the end of the ledger. The sequence
// number and the recording time are this tool's to set; whatever a caller put
// in them is discarded.
func (r *Register) Append(in Event) (Event, error) {
	in.Seq = len(r.Events) + 1
	in.RecordedAt = time.Now().UTC().Truncate(time.Second)
	if err := r.validate(in); err != nil {
		return Event{}, err
	}
	in = tidy(in)
	r.Events = append(r.Events, in)
	return in, nil
}

func tidy(e Event) Event {
	e.TraineeID = strings.TrimSpace(e.TraineeID)
	e.Name = strings.TrimSpace(e.Name)
	e.Mobile = strings.TrimSpace(e.Mobile)
	e.Qualification = strings.TrimSpace(e.Qualification)
	e.Cohort = strings.TrimSpace(e.Cohort)
	e.Employer = strings.TrimSpace(e.Employer)
	e.Role = strings.TrimSpace(e.Role)
	e.Reference = strings.TrimSpace(e.Reference)
	e.Note = strings.TrimSpace(e.Note)
	return e
}

// Superseded reports the sequence number of the entry that corrected this one,
// or nought. The ledger is walked rather than indexed because a correction can
// itself be corrected.
func (r *Register) Superseded(seq int) int {
	for _, e := range r.Events {
		if e.Supersedes == seq {
			return e.Seq
		}
	}
	return 0
}

// Live reports whether an entry still counts: it has not been superseded by a
// later one.
func (r *Register) Live(seq int) bool { return r.Superseded(seq) == 0 }

func (r *Register) find(seq int) (Event, bool) {
	for _, e := range r.Events {
		if e.Seq == seq {
			return e, true
		}
	}
	return Event{}, false
}

func (r *Register) validate(e Event) error {
	if e.TraineeID == "" {
		return fmt.Errorf("every entry names the trainee it is about")
	}
	if len(e.TraineeID) > 64 {
		return fmt.Errorf("that trainee id is too long")
	}

	if e.Supersedes != 0 {
		original, ok := r.find(e.Supersedes)
		if !ok {
			return fmt.Errorf("entry %d is not in this register, so nothing can supersede it", e.Supersedes)
		}
		if original.Kind != e.Kind {
			return fmt.Errorf("entry %d is a %s entry; a correction has to be the same kind", e.Supersedes, original.Kind)
		}
		if strings.TrimSpace(original.TraineeID) != strings.TrimSpace(e.TraineeID) {
			return fmt.Errorf("entry %d is about another trainee", e.Supersedes)
		}
		if already := r.Superseded(e.Supersedes); already != 0 {
			return fmt.Errorf("entry %d was already corrected by entry %d; correct that one instead", e.Supersedes, already)
		}
	}

	// Nothing but an enrolment may be recorded against a trainee the register
	// has never heard of. A placement filed under a mistyped id would
	// otherwise sit in the file counting towards nothing and showing up
	// nowhere, which is exactly the kind of silent loss this tool exists to
	// stop.
	if e.Kind != KindEnrolled && e.Supersedes == 0 {
		if _, known := r.Trainees()[e.TraineeID]; !known {
			return fmt.Errorf("no trainee with the id %q is on the register; enrol them first", e.TraineeID)
		}
	}

	switch e.Kind {
	case KindEnrolled:
		if e.Name == "" {
			return fmt.Errorf("an enrolment needs the trainee's name")
		}
		if e.Supersedes == 0 {
			if _, known := r.Trainees()[strings.TrimSpace(e.TraineeID)]; known {
				return fmt.Errorf("trainee %q is already on the register; correct the enrolment entry instead of adding a second one", strings.TrimSpace(e.TraineeID))
			}
		}
	case KindOffer:
		if e.Employer == "" {
			return fmt.Errorf("an offer needs the employer's name")
		}
		if e.Role == "" {
			return fmt.Errorf("an offer needs the role offered — it is what the relevance to the qualification is judged on")
		}
		if e.OnDate.Zero() {
			return fmt.Errorf("an offer needs the date on the offer letter")
		}
		if e.SalaryMinor < 0 {
			return fmt.Errorf("a salary cannot be negative")
		}
		switch e.Relevance {
		case RelevanceRelated, RelevanceUnrelated, RelevanceUnassessed, "":
		default:
			return fmt.Errorf("%q is not a relevance: use related, unrelated or unassessed", e.Relevance)
		}
	case KindJoined:
		if e.OnDate.Zero() {
			return fmt.Errorf("a joining entry needs the day the trainee actually started — the three-month mark is counted from it, not from the offer date")
		}
	case KindNotJoined, KindExited:
		if e.OnDate.Zero() {
			return fmt.Errorf("a %s entry needs the date it happened", e.Kind)
		}
	case KindEmployerChanged:
		if e.Employer == "" {
			return fmt.Errorf("a change of employer needs the new employer's name")
		}
		if e.OnDate.Zero() {
			return fmt.Errorf("a change of employer needs the date of the change")
		}
	case KindEvidence:
		switch e.Evidence {
		case EvidenceOfferLetter, EvidenceEmployerConfirmation, EvidenceOther:
		default:
			return fmt.Errorf("%q is not evidence this tool records: use offer-letter, employer-confirmation or other", e.Evidence)
		}
		if e.Reference == "" {
			return fmt.Errorf("evidence needs a reference saying where the document is kept — this tool stores no copy of it")
		}
	case KindCheckInPrepared, KindCheckInSent:
		switch e.Channel {
		case ChannelWhatsApp, ChannelSMS, ChannelCall, ChannelInPerson:
		default:
			return fmt.Errorf("%q is not a channel: use whatsapp, sms, call or in-person", e.Channel)
		}
		if e.OnDate.Zero() {
			return fmt.Errorf("a check-in entry needs the date")
		}
	case KindCheckInOutcome:
		switch e.Outcome {
		case OutcomeWorking, OutcomeLeft, OutcomeUnreachable:
		default:
			return fmt.Errorf("%q is not an outcome: use working, left or unreachable", e.Outcome)
		}
		if e.OnDate.Zero() {
			return fmt.Errorf("a check-in outcome needs the date of the answer, or of the day you gave up reaching them")
		}
	default:
		return fmt.Errorf("%q is not an entry this register keeps", e.Kind)
	}
	return nil
}

// ---------- replay ----------

// EmployerChange is a move recorded inside or after the retention window.
type EmployerChange struct {
	Seq      int    `json:"seq"`
	OnDate   Date   `json:"onDate"`
	Employer string `json:"employer"`
	Role     string `json:"role,omitempty"`
}

// EvidenceRef is evidence attached to a placement. The document itself is not
// here and never will be: Reference is the provider's own note of where it is.
type EvidenceRef struct {
	Seq       int          `json:"seq"`
	Kind      EvidenceKind `json:"kind"`
	OnDate    Date         `json:"onDate"`
	Reference string       `json:"reference"`
}

// CheckInRecord is one answer, or one failure to get one.
type CheckInRecord struct {
	Seq     int     `json:"seq"`
	OnDate  Date    `json:"onDate"`
	Outcome Outcome `json:"outcome"`
	Note    string  `json:"note,omitempty"`
}

// Trainee is the current state of one trainee, built by replaying the ledger.
// Nothing here is stored: it is derived every time it is asked for, so a
// correction appended today changes every number that depended on it.
type Trainee struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Mobile        string `json:"mobile,omitempty"`
	Qualification string `json:"qualification,omitempty"`
	Cohort        string `json:"cohort,omitempty"`
	CompletedOn   Date   `json:"completedOn"`

	// the current offer, if any
	HasOffer      bool      `json:"hasOffer"`
	OfferOn       Date      `json:"offerOn"`
	OfferEmployer string    `json:"offerEmployer,omitempty"`
	Role          string    `json:"role,omitempty"`
	SalaryMinor   int64     `json:"salaryMinor"`
	HasSalary     bool      `json:"hasSalary"`
	Relevance     Relevance `json:"relevance"`

	JoinedOn      Date   `json:"joinedOn"`
	Employer      string `json:"employer,omitempty"`
	NotJoined     bool   `json:"notJoined"`
	NotJoinedOn   Date   `json:"notJoinedOn"`
	NotJoinedNote string `json:"notJoinedNote,omitempty"`

	EmployerChanges []EmployerChange `json:"employerChanges"`
	ExitedOn        Date             `json:"exitedOn"`
	ExitNote        string           `json:"exitNote,omitempty"`

	Evidence []EvidenceRef `json:"evidence"`

	CheckInsPrepared int             `json:"checkInsPrepared"`
	CheckInsSent     int             `json:"checkInsSent"`
	CheckIns         []CheckInRecord `json:"checkIns"`

	Seqs []int `json:"seqs"`
}

// Trainees replays the live entries into the current state of every trainee.
func (r *Register) Trainees() map[string]*Trainee {
	out := map[string]*Trainee{}
	for _, e := range r.Events {
		if !r.Live(e.Seq) {
			continue
		}
		id := strings.TrimSpace(e.TraineeID)
		t := out[id]
		if t == nil {
			// An entry for a trainee with no enrolment can only come from a
			// hand-edited file, because Append refuses one. It is not dropped
			// quietly: the trainee appears with no name, so the register shows
			// a row that plainly needs attention.
			t = &Trainee{ID: id, Relevance: RelevanceUnassessed,
				EmployerChanges: []EmployerChange{}, Evidence: []EvidenceRef{}, CheckIns: []CheckInRecord{}}
			out[id] = t
		}
		t.Seqs = append(t.Seqs, e.Seq)
		apply(t, e)
	}
	return out
}

func apply(t *Trainee, e Event) {
	switch e.Kind {
	case KindEnrolled:
		t.Name, t.Mobile = e.Name, e.Mobile
		t.Qualification, t.Cohort = e.Qualification, e.Cohort
		t.CompletedOn = e.OnDate
	case KindOffer:
		t.HasOffer = true
		t.OfferOn, t.OfferEmployer, t.Role = e.OnDate, e.Employer, e.Role
		t.SalaryMinor, t.HasSalary = e.SalaryMinor, e.SalaryMinor > 0
		t.Relevance = e.Relevance
		if t.Relevance == "" {
			t.Relevance = RelevanceUnassessed
		}
		// A fresh offer reopens a trainee who had turned the last one down.
		t.NotJoined, t.NotJoinedOn, t.NotJoinedNote = false, Date{}, ""
	case KindJoined:
		t.JoinedOn = e.OnDate
		t.NotJoined = false
		if e.Employer != "" {
			t.Employer = e.Employer
		} else if t.Employer == "" {
			t.Employer = t.OfferEmployer
		}
		if e.Role != "" {
			t.Role = e.Role
		}
	case KindNotJoined:
		t.NotJoined, t.NotJoinedOn, t.NotJoinedNote = true, e.OnDate, e.Note
		t.JoinedOn = Date{}
	case KindEmployerChanged:
		t.EmployerChanges = append(t.EmployerChanges, EmployerChange{
			Seq: e.Seq, OnDate: e.OnDate, Employer: e.Employer, Role: e.Role})
		t.Employer = e.Employer
		if e.Role != "" {
			t.Role = e.Role
		}
	case KindExited:
		t.ExitedOn, t.ExitNote = e.OnDate, e.Note
	case KindEvidence:
		t.Evidence = append(t.Evidence, EvidenceRef{
			Seq: e.Seq, Kind: e.Evidence, OnDate: e.OnDate, Reference: e.Reference})
	case KindCheckInPrepared:
		t.CheckInsPrepared++
	case KindCheckInSent:
		t.CheckInsSent++
	case KindCheckInOutcome:
		t.CheckIns = append(t.CheckIns, CheckInRecord{
			Seq: e.Seq, OnDate: e.OnDate, Outcome: e.Outcome, Note: e.Note})
	}
}

// TraineeList is every trainee in a stable order: by cohort, then by id.
func (r *Register) TraineeList() []*Trainee {
	byID := r.Trainees()
	out := make([]*Trainee, 0, len(byID))
	for _, t := range byID {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Cohort != out[j].Cohort {
			return out[i].Cohort < out[j].Cohort
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Cohorts is every batch name on the register, in order. A trainee with no
// cohort recorded appears under the empty name, which the interface shows as
// "no batch recorded" rather than hiding.
func (r *Register) Cohorts() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range r.TraineeList() {
		if !seen[t.Cohort] {
			seen[t.Cohort] = true
			out = append(out, t.Cohort)
		}
	}
	sort.Strings(out)
	return out
}

// TimelineEntry is one ledger entry as the interface shows it, with the two
// dates kept apart and the correction visible.
type TimelineEntry struct {
	Event
	Live         bool `json:"live"`
	SupersededBy int  `json:"supersededBy,omitempty"`
	// RecordedDaysAfter is how long after the day it asserts the entry was
	// actually recorded. Nought is same-day; a large number is not an error,
	// but it is the first thing an auditor asks about and it is shown.
	RecordedDaysAfter int `json:"recordedDaysAfter"`
}

// Timeline is every entry about one trainee, superseded ones included.
func (r *Register) Timeline(traineeID string) []TimelineEntry {
	id := strings.TrimSpace(traineeID)
	out := []TimelineEntry{}
	for _, e := range r.Events {
		if strings.TrimSpace(e.TraineeID) != id {
			continue
		}
		by := r.Superseded(e.Seq)
		days := 0
		if !e.OnDate.Zero() && !e.RecordedAt.IsZero() {
			recorded := NewDate(e.RecordedAt.Year(), e.RecordedAt.Month(), e.RecordedAt.Day())
			days = DaysBetween(e.OnDate, recorded)
		}
		out = append(out, TimelineEntry{Event: e, Live: by == 0, SupersededBy: by, RecordedDaysAfter: days})
	}
	return out
}
