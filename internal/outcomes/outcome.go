package outcomes

import (
	"fmt"
	"strings"
)

// This file decides, for one trainee and one date, what actually happened — and
// then adds those decisions up for a batch.
//
// The whole design turns on two refusals.
//
// A placement with no evidence attached is reported as unverified and is kept
// out of the headline figure. It is not hidden and it is not deleted; it simply
// does not count as a proven placement until an offer letter or an employer's
// confirmation is recorded against it.
//
// A retention check-in that nobody answered is NOT a retention. "Unreachable"
// is its own state, it is counted in its own column, and it stays in the
// denominator of the retained percentage. A trainee who cannot be contacted can
// never make the retention figure look better — which is the only property that
// makes the figure worth reporting at all.

// PlacementState is where a trainee got to.
type PlacementState string

const (
	PlacementNoOffer   PlacementState = "no-offer"
	PlacementOffered   PlacementState = "offered"
	PlacementNotJoined PlacementState = "not-joined"
	PlacementJoined    PlacementState = "joined"
)

// RetentionState is what is known about the trainee at the retention mark.
type RetentionState string

const (
	RetentionNotPlaced   RetentionState = "not-placed"
	RetentionWindowOpen  RetentionState = "window-open"
	RetentionCheckDue    RetentionState = "check-due"
	RetentionRetained    RetentionState = "retained"
	RetentionLeft        RetentionState = "left"
	RetentionUnreachable RetentionState = "unreachable"
)

// Label is how a state is written in the interface and the report, in words
// that cannot be mistaken for each other.
func (s RetentionState) Label() string {
	switch s {
	case RetentionNotPlaced:
		return "not placed"
	case RetentionWindowOpen:
		return "window still open"
	case RetentionCheckDue:
		return "check-in due — not checked"
	case RetentionRetained:
		return "retained at the mark"
	case RetentionLeft:
		return "left before the mark"
	case RetentionUnreachable:
		return "no response — unreachable"
	}
	return string(s)
}

// TraineeOutcome is one trainee's standing on a given date, with the reason for
// every verdict written out. No state is reported as a bare word anywhere in
// this tool: the basis travels with it into the interface and into the CSV.
type TraineeOutcome struct {
	TraineeID     string `json:"traineeId"`
	Name          string `json:"name"`
	Cohort        string `json:"cohort"`
	Qualification string `json:"qualification"`

	Placement      PlacementState `json:"placement"`
	PlacementBasis string         `json:"placementBasis"`

	Verified          bool           `json:"verified"`
	EvidenceKinds     []EvidenceKind `json:"evidenceKinds"`
	VerificationBasis string         `json:"verificationBasis"`

	// OfferEmployer is who made the offer; Employer is who they are with now,
	// which is a different company once a change has been recorded.
	OfferEmployer string    `json:"offerEmployer"`
	Employer      string    `json:"employer"`
	Role          string    `json:"role"`
	Relevance     Relevance `json:"relevance"`
	SalaryMinor   int64     `json:"salaryMinor"`
	HasSalary     bool      `json:"hasSalary"`

	OfferOn      Date `json:"offerOn"`
	JoinedOn     Date `json:"joinedOn"`
	MarkOn       Date `json:"markOn"`
	WindowMonths int  `json:"windowMonths"`
	DaysToMark   int  `json:"daysToMark"`
	WindowClosed bool `json:"windowClosed"`

	Retention      RetentionState `json:"retention"`
	RetentionBasis string         `json:"retentionBasis"`

	EmployerChangedInWindow bool   `json:"employerChangedInWindow"`
	EmployerChangeNote      string `json:"employerChangeNote,omitempty"`
	RetainedThenLeft        bool   `json:"retainedThenLeft"`

	CheckInsPrepared int     `json:"checkInsPrepared"`
	CheckInsSent     int     `json:"checkInsSent"`
	LastOutcome      Outcome `json:"lastOutcome,omitempty"`
	LastOutcomeOn    Date    `json:"lastOutcomeOn"`
}

// Assess works out one trainee's placement and retention standing as at asOf,
// using a retention window of windowMonths measured from the joining date.
func Assess(t *Trainee, asOf Date, windowMonths int) TraineeOutcome {
	if windowMonths <= 0 {
		windowMonths = DefaultRetentionWindowMonths
	}
	out := TraineeOutcome{
		TraineeID: t.ID, Name: t.Name, Cohort: t.Cohort, Qualification: t.Qualification,
		OfferEmployer: t.OfferEmployer, Employer: t.Employer, Role: t.Role, Relevance: t.Relevance,
		SalaryMinor: t.SalaryMinor, HasSalary: t.HasSalary,
		OfferOn: t.OfferOn, JoinedOn: t.JoinedOn, WindowMonths: windowMonths,
		CheckInsPrepared: t.CheckInsPrepared, CheckInsSent: t.CheckInsSent,
		EvidenceKinds: []EvidenceKind{},
	}
	if out.Relevance == "" {
		out.Relevance = RelevanceUnassessed
	}
	if out.Employer == "" {
		out.Employer = t.OfferEmployer
	}

	assessPlacement(t, &out)
	assessVerification(t, &out)
	assessRetention(t, &out, asOf, windowMonths)
	return out
}

func assessPlacement(t *Trainee, out *TraineeOutcome) {
	switch {
	case t.Name == "":
		out.Placement = PlacementNoOffer
		out.PlacementBasis = "This trainee id appears on entries in the data file but has no enrolment entry, so there is no name against it. Check the data file: an entry has been filed under an id the register does not know."
	case t.NotJoined:
		out.Placement = PlacementNotJoined
		out.PlacementBasis = fmt.Sprintf("Offered a place by %s on %s, recorded as not joined on %s%s. An offer that was not taken up is not a placement and is not counted as one.",
			orUnrecorded(t.OfferEmployer), orUnrecorded(t.OfferOn.String()), orUnrecorded(t.NotJoinedOn.String()), noteSuffix(t.NotJoinedNote))
	case !t.JoinedOn.Zero():
		out.Placement = PlacementJoined
		out.PlacementBasis = fmt.Sprintf("Joined %s as %s on %s. The three-month mark is counted from this joining date, not from the offer date%s.",
			orUnrecorded(out.Employer), orUnrecorded(out.Role), t.JoinedOn.String(), offerDateSuffix(t))
	case t.HasOffer:
		out.Placement = PlacementOffered
		out.PlacementBasis = fmt.Sprintf("Offered a place by %s as %s on %s. No joining date is recorded, so this is an offer and not yet a placement.",
			orUnrecorded(t.OfferEmployer), orUnrecorded(t.Role), orUnrecorded(t.OfferOn.String()))
	default:
		out.Placement = PlacementNoOffer
		out.PlacementBasis = "No offer is recorded for this trainee."
	}
}

func offerDateSuffix(t *Trainee) string {
	if t.OfferOn.Zero() || t.JoinedOn.Zero() {
		return ""
	}
	gap := DaysBetween(t.OfferOn, t.JoinedOn)
	if gap == 0 {
		return " (the offer is dated the same day)"
	}
	return fmt.Sprintf(" (the offer is dated %s, %s earlier)", t.OfferOn, plural(gap, "day", "days"))
}

func assessVerification(t *Trainee, out *TraineeOutcome) {
	var offerLetter, confirmation, other bool
	for _, ev := range t.Evidence {
		out.EvidenceKinds = append(out.EvidenceKinds, ev.Kind)
		switch ev.Kind {
		case EvidenceOfferLetter:
			offerLetter = true
		case EvidenceEmployerConfirmation:
			confirmation = true
		default:
			other = true
		}
	}
	out.Verified = offerLetter || confirmation

	if out.Placement != PlacementJoined {
		switch {
		case out.Verified:
			out.VerificationBasis = "Evidence is on file, but there is no placement here to verify yet."
		default:
			out.VerificationBasis = "Not applicable: there is no placement to verify."
		}
		// Verification only means something against a placement.
		out.Verified = false
		return
	}

	switch {
	case confirmation && offerLetter:
		out.VerificationBasis = "Verified: an offer letter and the employer's own confirmation are both on file."
	case confirmation:
		out.VerificationBasis = "Verified: the employer's confirmation is on file."
	case offerLetter:
		out.VerificationBasis = "Verified by an offer letter. An offer letter shows a job was offered; an employer's confirmation is what shows the trainee is actually working there. Ask for one."
	case other:
		out.VerificationBasis = "Unverified: the only evidence on file is filed as \"other\". An offer letter or the employer's confirmation is what verifies a placement. Counted separately from the verified figure."
	default:
		out.VerificationBasis = "Unverified: no offer letter and no employer confirmation is recorded. This placement is shown, and is deliberately kept out of the verified figure until evidence is attached."
	}
}

func assessRetention(t *Trainee, out *TraineeOutcome, asOf Date, windowMonths int) {
	if out.Placement != PlacementJoined {
		out.Retention = RetentionNotPlaced
		out.RetentionBasis = "There is no joining date, so no retention window has started. Nobody who was never placed is counted in the retention figures, either way."
		return
	}

	mark := AddMonths(t.JoinedOn, windowMonths)
	out.MarkOn = mark
	out.DaysToMark = DaysBetween(asOf, mark)
	out.WindowClosed = asOf.OnOrAfter(mark)

	window := fmt.Sprintf("joined %s, %d-month mark %s", t.JoinedOn, windowMonths, mark)

	for _, change := range t.EmployerChanges {
		if !change.OnDate.Before(t.JoinedOn) && !change.OnDate.After(mark) {
			out.EmployerChangedInWindow = true
			out.EmployerChangeNote = fmt.Sprintf("Changed employer to %s on %s, inside the window. Retention here means still in work at the mark; if your scheme counts retention with the placement employer only, this one does not qualify — check the guidelines in force.",
				change.Employer, change.OnDate)
		}
	}

	// A leaving date before the mark settles it whatever the as-of date is: the
	// window cannot be passed by somebody who had already gone.
	if left, on := firstOutcomeBefore(t, OutcomeLeft, mark); left {
		out.Retention = RetentionLeft
		out.RetentionBasis = fmt.Sprintf("A check-in on %s found the trainee had left, %s before the %d-month mark (%s).",
			on, plural(DaysBetween(on, mark), "day", "days"), windowMonths, window)
		out.LastOutcome, out.LastOutcomeOn = lastOutcome(t)
		return
	}
	if !t.ExitedOn.Zero() && t.ExitedOn.Before(mark) {
		out.Retention = RetentionLeft
		out.RetentionBasis = fmt.Sprintf("Recorded as having left on %s, %s short of the %d-month mark (%s)%s.",
			t.ExitedOn, plural(DaysBetween(t.ExitedOn, mark), "day", "days"), windowMonths, window, noteSuffix(t.ExitNote))
		out.LastOutcome, out.LastOutcomeOn = lastOutcome(t)
		return
	}

	out.LastOutcome, out.LastOutcomeOn = lastOutcome(t)

	if !out.WindowClosed {
		out.Retention = RetentionWindowOpen
		out.RetentionBasis = fmt.Sprintf("The %d-month mark falls on %s, %s away (%s). Nothing is counted as retained before the mark is reached%s.",
			windowMonths, mark, plural(out.DaysToMark, "day", "days"), window, confirmedEarlySuffix(t, mark))
		return
	}

	if working, on := lastOutcomeFrom(t, OutcomeWorking, mark); working {
		out.Retention = RetentionRetained
		out.RetentionBasis = fmt.Sprintf("A check-in on %s, %s after the trainee joined, confirmed they were still working. That is on or after the %d-month mark of %s, so retention at the mark is confirmed.",
			on, plural(DaysBetween(t.JoinedOn, on), "day", "days"), windowMonths, mark)
		return
	}
	if !t.ExitedOn.Zero() && t.ExitedOn.OnOrAfter(mark) {
		out.Retention = RetentionRetained
		out.RetainedThenLeft = true
		out.RetentionBasis = fmt.Sprintf("Recorded as having left on %s, which is on or after the %d-month mark of %s — so the trainee was still in work at the mark, and left afterwards (%s).",
			t.ExitedOn, windowMonths, mark, window)
		return
	}
	if left, on := lastOutcomeFrom(t, OutcomeLeft, mark); left {
		out.Retention = RetentionLeft
		out.RetentionBasis = fmt.Sprintf("A check-in on %s, on or after the %d-month mark of %s, found the trainee had left — but no leaving date is recorded, so it is not known whether they were still in work at the mark. Counted as not retained until a leaving date is added, because the figure should not be flattered by what is not known (%s).",
			on, windowMonths, mark, window)
		return
	}
	if unreachable, on := lastOutcomeFrom(t, OutcomeUnreachable, mark); unreachable {
		out.Retention = RetentionUnreachable
		out.RetentionBasis = fmt.Sprintf("A check-in on %s, on or after the %d-month mark of %s, got no response. No response is not a retention: this trainee is counted as unreachable and stays in the denominator of the retained percentage (%s).",
			on, windowMonths, mark, window)
		return
	}

	out.Retention = RetentionCheckDue
	out.RetentionBasis = fmt.Sprintf("The %d-month mark passed on %s, %s ago, and no check-in on or after that date has an outcome recorded. Not checked is not retained (%s)%s.",
		windowMonths, mark, plural(-out.DaysToMark, "day", "days"), window, preparedSuffix(t, mark))
}

// confirmedEarlySuffix names a "still working" answer that came in before the
// mark. It is worth knowing and it is not retention: the question is whether
// the trainee is in work AT the mark, and the mark has not arrived.
func confirmedEarlySuffix(t *Trainee, mark Date) string {
	if working, on := lastOutcomeBefore(t, OutcomeWorking, mark); working {
		return fmt.Sprintf(", though a check-in on %s found them working", on)
	}
	if unreachable, on := lastOutcomeBefore(t, OutcomeUnreachable, mark); unreachable {
		return fmt.Sprintf(". A check-in on %s got no response; try again at the mark", on)
	}
	return ""
}

func preparedSuffix(t *Trainee, mark Date) string {
	switch {
	case t.CheckInsPrepared == 0:
		return ". No check-in has been prepared for this trainee"
	case t.CheckInsSent == 0:
		return fmt.Sprintf(". %s been prepared and none marked as sent — a prepared message is not a sent one",
			plural(t.CheckInsPrepared, "check-in has", "check-ins have"))
	default:
		return fmt.Sprintf(". %s prepared, %d marked as sent, no outcome recorded yet",
			plural(t.CheckInsPrepared, "check-in", "check-ins"), t.CheckInsSent)
	}
}

func firstOutcomeBefore(t *Trainee, want Outcome, mark Date) (bool, Date) {
	for _, c := range t.CheckIns {
		if c.Outcome == want && c.OnDate.Before(mark) {
			return true, c.OnDate
		}
	}
	return false, Date{}
}

func lastOutcomeBefore(t *Trainee, want Outcome, mark Date) (bool, Date) {
	found, on := false, Date{}
	for _, c := range t.CheckIns {
		if c.Outcome == want && c.OnDate.Before(mark) {
			found, on = true, c.OnDate
		}
	}
	return found, on
}

// lastOutcomeFrom finds the latest answer of a given kind dated on or after the
// mark. On or after is the whole point: an answer from before the mark says
// nothing about whether the trainee was still there when the mark arrived.
func lastOutcomeFrom(t *Trainee, want Outcome, mark Date) (bool, Date) {
	found, on := false, Date{}
	for _, c := range t.CheckIns {
		if c.Outcome == want && c.OnDate.OnOrAfter(mark) {
			found, on = true, c.OnDate
		}
	}
	return found, on
}

func lastOutcome(t *Trainee) (Outcome, Date) {
	if len(t.CheckIns) == 0 {
		return "", Date{}
	}
	last := t.CheckIns[len(t.CheckIns)-1]
	return last.Outcome, last.OnDate
}

func orUnrecorded(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(not recorded)"
	}
	return s
}

func noteSuffix(note string) string {
	if strings.TrimSpace(note) == "" {
		return ""
	}
	return " — " + strings.TrimSpace(note)
}

func plural(n int, one, many string) string {
	if n == 1 || n == -1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// ---------- the batch board ----------

// Board is the honest outcome dashboard for a batch, or for every batch.
//
// Every count here is a count of trainees, and the counts partition cleanly:
// NoOffer + Offered + NotJoined + Joined is the whole batch, and Retained +
// Left + Unreachable + CheckDue is exactly WindowClosed. Those two identities
// are asserted in the tests, because they are what stops a trainee quietly
// dropping out of a denominator.
type Board struct {
	AsOf         Date   `json:"asOf"`
	Cohort       string `json:"cohort"`
	WholeCentre  bool   `json:"wholeCentre"`
	WindowMonths int    `json:"windowMonths"`

	Trainees int `json:"trainees"`

	NoOffer   int `json:"noOffer"`
	Offered   int `json:"offered"`
	NotJoined int `json:"notJoined"`
	Joined    int `json:"joined"`

	Verified   int `json:"verified"`
	Unverified int `json:"unverified"`

	Related    int `json:"related"`
	Unrelated  int `json:"unrelated"`
	Unassessed int `json:"unassessed"`

	WindowOpen   int `json:"windowOpen"`
	WindowClosed int `json:"windowClosed"`
	Retained     int `json:"retained"`
	Left         int `json:"left"`
	Unreachable  int `json:"unreachable"`
	CheckDue     int `json:"checkDue"`

	RetainedWithEmployerChange int `json:"retainedWithEmployerChange"`
	RetainedThenLeft           int `json:"retainedThenLeft"`

	CheckInsPrepared int `json:"checkInsPrepared"`
	CheckInsSent     int `json:"checkInsSent"`

	PlacedTenths   int  `json:"placedTenths"`
	PlacedKnown    bool `json:"placedKnown"`
	VerifiedTenths int  `json:"verifiedTenths"`
	VerifiedKnown  bool `json:"verifiedKnown"`
	RetainedTenths int  `json:"retainedTenths"`
	RetainedKnown  bool `json:"retainedKnown"`

	SalariesRecorded int    `json:"salariesRecorded"`
	SalariesMissing  int    `json:"salariesMissing"`
	MedianMinor      int64  `json:"medianMinor"`
	MeanMinor        int64  `json:"meanMinor"`
	SalaryKnown      bool   `json:"salaryKnown"`
	Currency         string `json:"currency"`
	MinorUnitName    string `json:"minorUnitName"`

	Headline string   `json:"headline"`
	Notes    []string `json:"notes"`

	Rows []TraineeOutcome `json:"rows"`
}

// Assemble builds the board for a cohort — pass wholeCentre for every batch.
func (r *Register) Assemble(cohort string, wholeCentre bool, asOf Date) Board {
	months := r.Settings.Normalise().RetentionWindowMonths
	market := r.Settings.Normalise().Market
	board := Board{
		AsOf: asOf, Cohort: cohort, WholeCentre: wholeCentre, WindowMonths: months,
		Currency: market.Currency(), MinorUnitName: market.MinorUnitName(),
		Rows: []TraineeOutcome{}, Notes: []string{},
	}

	salaries := []int64{}
	for _, t := range r.TraineeList() {
		if !wholeCentre && t.Cohort != cohort {
			continue
		}
		row := Assess(t, asOf, months)
		board.Rows = append(board.Rows, row)
		board.Trainees++
		board.CheckInsPrepared += t.CheckInsPrepared
		board.CheckInsSent += t.CheckInsSent

		switch row.Placement {
		case PlacementNoOffer:
			board.NoOffer++
		case PlacementOffered:
			board.Offered++
		case PlacementNotJoined:
			board.NotJoined++
		case PlacementJoined:
			board.Joined++
			if row.Verified {
				board.Verified++
			} else {
				board.Unverified++
			}
			switch row.Relevance {
			case RelevanceRelated:
				board.Related++
			case RelevanceUnrelated:
				board.Unrelated++
			default:
				board.Unassessed++
			}
			if row.HasSalary {
				board.SalariesRecorded++
				salaries = append(salaries, row.SalaryMinor)
			} else {
				board.SalariesMissing++
			}
		}

		switch row.Retention {
		case RetentionWindowOpen:
			board.WindowOpen++
		case RetentionRetained:
			board.Retained++
			board.WindowClosed++
			if row.EmployerChangedInWindow {
				board.RetainedWithEmployerChange++
			}
			if row.RetainedThenLeft {
				board.RetainedThenLeft++
			}
		case RetentionLeft:
			board.Left++
			board.WindowClosed++
		case RetentionUnreachable:
			board.Unreachable++
			board.WindowClosed++
		case RetentionCheckDue:
			board.CheckDue++
			board.WindowClosed++
		}
	}

	board.PlacedTenths, board.PlacedKnown = Tenths(board.Joined, board.Trainees)
	board.VerifiedTenths, board.VerifiedKnown = Tenths(board.Verified, board.Trainees)
	// The denominator is every trainee whose window has closed — the retained,
	// those who left, those who could not be reached, and those nobody has
	// checked. Dropping the last two would make the percentage go up by not
	// doing the work, which is the defect this tool is built to avoid.
	board.RetainedTenths, board.RetainedKnown = Tenths(board.Retained, board.WindowClosed)
	board.MedianMinor, board.SalaryKnown = MedianMinor(salaries)
	board.MeanMinor, _ = MeanMinor(salaries)

	board.Headline = headline(board)
	board.Notes = notes(board)
	return board
}

// word is the singular or plural form on its own, without the number.
func word(n int, one, many string) string {
	if n == 1 || n == -1 {
		return one
	}
	return many
}

func pick(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}

func headline(b Board) string {
	if b.Trainees == 0 {
		return "No trainees are on this board. Nothing has been recorded — which is not the same as nothing having happened."
	}
	placed := fmt.Sprintf("%d of %s %s a verified placement",
		b.Verified, plural(b.Trainees, "trainee", "trainees"), word(b.Verified, "has", "have"))
	if b.Unverified > 0 {
		placed += fmt.Sprintf(", plus %d recorded but unverified", b.Unverified)
	}
	if !b.RetainedKnown {
		return placed + ". No retention window has closed yet, so there is no retention figure to give."
	}
	retained := fmt.Sprintf(". Retained at the %d-month mark: %d of %d whose window has closed (%s)",
		b.WindowMonths, b.Retained, b.WindowClosed, FormatTenths(b.RetainedTenths))
	unknown := b.Unreachable + b.CheckDue
	if unknown > 0 {
		retained += fmt.Sprintf(" — %d of those %d %s not confirmed either way (%d no response, %d never checked) and %s counted in the denominator",
			unknown, b.WindowClosed, word(unknown, "is", "are"), b.Unreachable, b.CheckDue, word(unknown, "is", "are"))
	}
	return placed + retained + "."
}

func notes(b Board) []string {
	out := []string{}
	if b.Trainees == 0 {
		return append(out, "An empty board is not a clean one. Add the batch and its trainees before reading anything into these figures.")
	}
	if b.Unverified > 0 {
		out = append(out, fmt.Sprintf("%d of the %d recorded placements %s no offer letter and no employer confirmation attached. They are shown on the board and are deliberately not counted in the verified figure.",
			b.Unverified, b.Joined, word(b.Unverified, "has", "have")))
	}
	if b.Unreachable > 0 {
		out = append(out, fmt.Sprintf("%d %s could not be reached at the retention check-in. No response is not a retention: they are counted as unreachable and they stay in the denominator, so failing to reach somebody can never improve the retained percentage.",
			b.Unreachable, word(b.Unreachable, "trainee", "trainees")))
	}
	if b.CheckDue > 0 {
		out = append(out, fmt.Sprintf("%d %s passed the %d-month mark with no check-in outcome recorded at all. Not checked is not retained, and they are in the denominator too.",
			b.CheckDue, word(b.CheckDue, "trainee has", "trainees have"), b.WindowMonths))
	}
	if b.CheckInsPrepared > b.CheckInsSent {
		out = append(out, fmt.Sprintf("%d check-in %s been prepared and %d marked as sent. This tool sends nothing: a prepared message is a link you tap on your own phone, and it counts as sent only when you say it was.",
			b.CheckInsPrepared, word(b.CheckInsPrepared, "message has", "messages have"), b.CheckInsSent))
	}
	if b.Unrelated > 0 {
		out = append(out, fmt.Sprintf("%d %s in a role recorded as unrelated to the qualification trained for. Whether your scheme counts those as placements is set by its own guidelines — this tool counts them as placements and reports the split rather than deciding for you.",
			b.Unrelated, word(b.Unrelated, "placement is", "placements are")))
	}
	if b.Unassessed > 0 {
		out = append(out, fmt.Sprintf("%d %s no judgement recorded on whether the role relates to the qualification. Unassessed is counted as neither related nor unrelated.",
			b.Unassessed, word(b.Unassessed, "placement has", "placements have")))
	}
	if b.SalariesMissing > 0 {
		out = append(out, fmt.Sprintf("%d of the %d placements %s no salary recorded. The median and mean are worked out over the %d that do, and a missing salary is not counted as nought.",
			b.SalariesMissing, b.Joined, word(b.SalariesMissing, "has", "have"), b.SalariesRecorded))
	}
	if b.RetainedWithEmployerChange > 0 {
		out = append(out, fmt.Sprintf("%d of the retained %s employer inside the window. They were in work at the mark, but not with the employer who made the placement — report them according to the guidelines your scheme is running under.",
			b.RetainedWithEmployerChange, word(b.RetainedWithEmployerChange, "trainee changed", "trainees changed")))
	}
	out = append(out, "This board states no required placement rate and no required retention rate, because this tool encodes no scheme threshold. Check the figures here against the guidelines in force for your scheme.")
	return out
}
