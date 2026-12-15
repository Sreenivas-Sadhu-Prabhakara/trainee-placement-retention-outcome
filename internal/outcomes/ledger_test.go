package outcomes

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// There is no edit and no delete. A correction is a new entry that names the
// one it replaces, and both stay in the file.
func TestCorrectionSupersedesWithoutErasing(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	wrong := appendOK(t, r, Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree Garments",
		Role: "Sewing machine operator", OnDate: MustParseDate("2026-01-02"), SalaryMinor: 1250000,
		Relevance: RelevanceRelated})

	// The salary was typed in rupees instead of paise. Correct it.
	appendOK(t, r, Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree Garments",
		Role: "Sewing machine operator", OnDate: MustParseDate("2026-01-02"), SalaryMinor: 1250000,
		Relevance: RelevanceRelated, Supersedes: wrong.Seq, Note: "salary was entered in rupees"})

	if len(r.Events) != 3 {
		t.Fatalf("the register holds %d entries; a correction adds one, it does not replace one", len(r.Events))
	}
	if r.Live(wrong.Seq) {
		t.Error("the superseded entry should no longer count")
	}
	timeline := r.Timeline("T1")
	if len(timeline) != 3 {
		t.Fatalf("timeline has %d entries, want 3", len(timeline))
	}
	var sawSuperseded bool
	for _, entry := range timeline {
		if entry.Seq == wrong.Seq {
			sawSuperseded = true
			if entry.Live {
				t.Error("the superseded entry is shown as live")
			}
			if entry.SupersededBy != 3 {
				t.Errorf("supersededBy = %d, want 3", entry.SupersededBy)
			}
		}
	}
	if !sawSuperseded {
		t.Error("the superseded entry has vanished from the timeline")
	}

	// A correction of a correction has to name the live entry.
	if _, err := r.Append(Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree Garments",
		Role: "Operator", OnDate: MustParseDate("2026-01-02"), Supersedes: wrong.Seq}); err == nil {
		t.Error("superseding an already-superseded entry should be refused")
	} else if !strings.Contains(err.Error(), "already corrected") {
		t.Errorf("unhelpful error: %v", err)
	}
}

func TestCorrectionMustMatchKindAndTrainee(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	enrol(t, r, "T2", "Ravi Kumar", "BATCH-A")
	first := appendOK(t, r, Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree Garments",
		Role: "Operator", OnDate: MustParseDate("2026-01-02"), Relevance: RelevanceRelated})

	cases := []struct {
		name  string
		event Event
		want  string
	}{
		{"another trainee", Event{Kind: KindOffer, TraineeID: "T2", Employer: "X", Role: "Y",
			OnDate: MustParseDate("2026-01-02"), Supersedes: first.Seq}, "another trainee"},
		{"another kind", Event{Kind: KindJoined, TraineeID: "T1",
			OnDate: MustParseDate("2026-01-15"), Supersedes: first.Seq}, "same kind"},
		{"an entry that is not there", Event{Kind: KindOffer, TraineeID: "T1", Employer: "X", Role: "Y",
			OnDate: MustParseDate("2026-01-02"), Supersedes: 99}, "not in this register"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := r.Append(tc.event); err == nil {
				t.Fatal("expected a refusal")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

// The recording time is this machine's clock and is never taken from the
// caller. Back-dating a record is exactly what this register has to make
// impossible.
func TestRecordedAtIsTheToolsOwnClock(t *testing.T) {
	r := newRegister(t, 3)
	before := time.Now().UTC().Add(-2 * time.Second)
	saved := appendOK(t, r, Event{Kind: KindEnrolled, TraineeID: "T1", Name: "Asha Devi",
		RecordedAt: time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC)})
	if saved.RecordedAt.Before(before) {
		t.Errorf("recordedAt = %s; a caller must not be able to set it", saved.RecordedAt)
	}
	if saved.Seq != 1 {
		t.Errorf("seq = %d, want 1 — the register numbers its own entries", saved.Seq)
	}

	// An entry about something that happened earlier is fine, and the gap is
	// visible rather than hidden.
	appendOK(t, r, Event{Kind: KindJoined, TraineeID: "T1", OnDate: AddDays(Today(), -40)})
	timeline := r.Timeline("T1")
	last := timeline[len(timeline)-1]
	if last.RecordedDaysAfter != 40 {
		t.Errorf("recordedDaysAfter = %d, want 40 — a late record is shown as a late record", last.RecordedDaysAfter)
	}
}

func TestEntryForAnUnknownTraineeIsRefusedLoudly(t *testing.T) {
	r := newRegister(t, 3)
	_, err := r.Append(Event{Kind: KindJoined, TraineeID: "TYPO", OnDate: MustParseDate("2026-01-15")})
	if err == nil {
		t.Fatal("a placement filed under an unknown trainee id must be refused, not swallowed")
	}
	if !strings.Contains(err.Error(), "enrol them first") {
		t.Errorf("the error should say what to do: %v", err)
	}
	if len(r.Events) != 0 {
		t.Errorf("a refused entry must not be in the register; %d entries", len(r.Events))
	}
}

func TestEnrollingTheSameTraineeTwiceIsRefused(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	if _, err := r.Append(Event{Kind: KindEnrolled, TraineeID: "T1", Name: "Asha D"}); err == nil {
		t.Fatal("two enrolments for one id would make two trainees out of one person")
	} else if !strings.Contains(err.Error(), "correct the enrolment entry") {
		t.Errorf("the error should point at the correction path: %v", err)
	}
	// Correcting the enrolment is the way to change a name or a number.
	appendOK(t, r, Event{Kind: KindEnrolled, TraineeID: "T1", Name: "Asha Devi Kumari",
		Cohort: "BATCH-A", Mobile: "+919876543210", Supersedes: 1})
	if got := r.Trainees()["T1"].Name; got != "Asha Devi Kumari" {
		t.Errorf("name = %q after the correction", got)
	}
	if got := r.Trainees()["T1"].Mobile; got != "+919876543210" {
		t.Errorf("mobile = %q after the correction", got)
	}
}

func TestValidationRefusesIncompleteEntries(t *testing.T) {
	cases := []struct {
		name  string
		event Event
		want  string
	}{
		{"no trainee", Event{Kind: KindEnrolled, Name: "Asha"}, "names the trainee"},
		{"enrolment with no name", Event{Kind: KindEnrolled, TraineeID: "T9"}, "trainee's name"},
		{"offer with no employer", Event{Kind: KindOffer, TraineeID: "T1", Role: "Operator",
			OnDate: MustParseDate("2026-01-02")}, "employer's name"},
		{"offer with no role", Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree",
			OnDate: MustParseDate("2026-01-02")}, "role offered"},
		{"offer with no date", Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree",
			Role: "Operator"}, "date on the offer letter"},
		{"negative salary", Event{Kind: KindOffer, TraineeID: "T1", Employer: "Shree", Role: "Operator",
			OnDate: MustParseDate("2026-01-02"), SalaryMinor: -1}, "cannot be negative"},
		{"joined with no date", Event{Kind: KindJoined, TraineeID: "T1"}, "actually started"},
		{"evidence with no reference", Event{Kind: KindEvidence, TraineeID: "T1",
			Evidence: EvidenceOfferLetter}, "where the document is kept"},
		{"evidence of an unknown kind", Event{Kind: KindEvidence, TraineeID: "T1",
			Evidence: "screenshot", Reference: "x"}, "not evidence this tool records"},
		{"check-in with no channel", Event{Kind: KindCheckInPrepared, TraineeID: "T1",
			OnDate: MustParseDate("2026-04-16")}, "not a channel"},
		{"outcome with no outcome", Event{Kind: KindCheckInOutcome, TraineeID: "T1",
			OnDate: MustParseDate("2026-04-16")}, "not an outcome"},
		{"an invented kind", Event{Kind: "placement-confirmed", TraineeID: "T1"}, "not an entry this register keeps"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRegister(t, 3)
			enrol(t, r, "T1", "Asha Devi", "BATCH-A")
			if _, err := r.Append(tc.event); err == nil {
				t.Fatal("expected a refusal")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

// The data file is plain JSON and has to survive a round trip, including the
// dates, which are written as ISO strings rather than as objects.
func TestRegisterRoundTripsThroughJSON(t *testing.T) {
	r := mixedBatch(t)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(raw), `"onDate":"2026-01-15"`) {
		t.Errorf("dates should be written as ISO strings; got %s", firstBytes(raw))
	}
	loaded := New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	loaded.Normalise()
	before := r.Assemble("", true, MustParseDate("2026-06-01"))
	after := loaded.Assemble("", true, MustParseDate("2026-06-01"))
	if before.Retained != after.Retained || before.Unreachable != after.Unreachable ||
		before.WindowClosed != after.WindowClosed || before.Verified != after.Verified {
		t.Errorf("the board changed across a save and load:\n before %+v\n after %+v", before, after)
	}
}

func firstBytes(raw []byte) string {
	if len(raw) > 300 {
		return string(raw[:300])
	}
	return string(raw)
}

// A hand-edited file with an entry under an id that was never enrolled must not
// lose the entry silently: the trainee appears with no name so the row is
// plainly wrong on the board.
func TestOrphanEntryShowsUpRatherThanVanishing(t *testing.T) {
	r := New()
	r.Events = []Event{{Seq: 1, Kind: KindJoined, TraineeID: "GHOST", OnDate: MustParseDate("2026-01-15")}}
	r.Normalise()
	board := r.Assemble("", true, MustParseDate("2026-06-01"))
	if board.Trainees != 1 {
		t.Fatalf("trainees = %d, want 1 — the orphan entry must still be visible", board.Trainees)
	}
	row := board.Rows[0]
	if row.Placement != PlacementNoOffer || !strings.Contains(row.PlacementBasis, "no enrolment entry") {
		t.Errorf("the row should say what is wrong with it: %s", row.PlacementBasis)
	}
	if board.Joined != 0 {
		t.Error("an entry with no trainee behind it must not count as a placement")
	}
}

func TestNormaliseRenumbersAHandEditedFile(t *testing.T) {
	r := New()
	r.Events = []Event{
		{Seq: 7, Kind: KindJoined, TraineeID: "T1", OnDate: MustParseDate("2026-01-15")},
		{Seq: 2, Kind: KindEnrolled, TraineeID: "T1", Name: "Asha Devi"},
	}
	r.Normalise()
	if r.Events[0].Kind != KindEnrolled || r.Events[0].Seq != 1 || r.Events[1].Seq != 2 {
		t.Errorf("entries were not put back in order: %+v", r.Events)
	}
	if r.Settings.RetentionWindowMonths != DefaultRetentionWindowMonths {
		t.Errorf("settings were not filled in: %+v", r.Settings)
	}
}

func TestSettingsValidation(t *testing.T) {
	cases := []struct {
		name     string
		settings Settings
		wantErr  string
	}{
		{"fine", Settings{Market: India, RetentionWindowMonths: 3, CheckInLeadDays: 7}, ""},
		{"no window", Settings{Market: India, RetentionWindowMonths: 0}, "between 1 and 60"},
		{"absurd window", Settings{Market: India, RetentionWindowMonths: 600}, "between 1 and 60"},
		{"bad market", Settings{Market: "XX", RetentionWindowMonths: 3}, "not a market"},
		{"bad lead", Settings{Market: India, RetentionWindowMonths: 3, CheckInLeadDays: -1}, "between 0 and 365"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.settings.Validate()
			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tc.wantErr != "" && err == nil:
				t.Error("expected a refusal")
			case tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr):
				t.Errorf("error %q does not mention %q", err, tc.wantErr)
			}
		})
	}
}
