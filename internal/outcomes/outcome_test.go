package outcomes

import (
	"strings"
	"testing"
)

// ---------- fixtures ----------

func newRegister(t *testing.T, windowMonths int) *Register {
	t.Helper()
	r := New()
	r.Settings.RetentionWindowMonths = windowMonths
	r.Settings.ProviderName = "A skilling provider"
	r.Settings.CentreName = "Centre 1"
	return r
}

func appendOK(t *testing.T, r *Register, e Event) Event {
	t.Helper()
	saved, err := r.Append(e)
	if err != nil {
		t.Fatalf("append %s for %s: %v", e.Kind, e.TraineeID, err)
	}
	return saved
}

func enrol(t *testing.T, r *Register, id, name, cohort string) {
	t.Helper()
	appendOK(t, r, Event{Kind: KindEnrolled, TraineeID: id, Name: name, Cohort: cohort,
		Qualification: "Sewing Machine Operator", Mobile: "9876543210"})
}

func offer(t *testing.T, r *Register, id, employer, role, on string, salaryMinor int64, rel Relevance) {
	t.Helper()
	appendOK(t, r, Event{Kind: KindOffer, TraineeID: id, Employer: employer, Role: role,
		OnDate: MustParseDate(on), SalaryMinor: salaryMinor, Relevance: rel})
}

func join(t *testing.T, r *Register, id, on string) {
	t.Helper()
	appendOK(t, r, Event{Kind: KindJoined, TraineeID: id, OnDate: MustParseDate(on)})
}

func checkIn(t *testing.T, r *Register, id string, outcome Outcome, on string) {
	t.Helper()
	appendOK(t, r, Event{Kind: KindCheckInOutcome, TraineeID: id, Outcome: outcome, OnDate: MustParseDate(on)})
}

func evidence(t *testing.T, r *Register, id string, kind EvidenceKind, on string) {
	t.Helper()
	appendOK(t, r, Event{Kind: KindEvidence, TraineeID: id, Evidence: kind,
		OnDate: MustParseDate(on), Reference: "offers/2026/batch-a/item-07.pdf"})
}

func assess(t *testing.T, r *Register, id, asOf string) TraineeOutcome {
	t.Helper()
	trainee, ok := r.Trainees()[id]
	if !ok {
		t.Fatalf("trainee %q is not on the register", id)
	}
	return Assess(trainee, MustParseDate(asOf), r.Settings.RetentionWindowMonths)
}

// ---------- the retention decision table ----------

// The whole tool turns on this table. Every row is a situation a skilling
// provider actually has in their batch, and the column that matters is the one
// that says what the trainee counts as — because the wrong answer in any of
// these rows is a retention figure that reads better than the truth.
func TestRetentionStates(t *testing.T) {
	// Joined 15 January 2026, so the three-month mark is 15 April 2026.
	const joined = "2026-01-15"
	const mark = "2026-04-15"

	cases := []struct {
		name        string
		build       func(t *testing.T, r *Register)
		asOf        string
		want        RetentionState
		wantInBasis string
	}{
		{
			name:  "window still open, nothing asked yet",
			build: func(t *testing.T, r *Register) {},
			asOf:  "2026-03-01", want: RetentionWindowOpen,
			wantInBasis: "mark falls on 2026-04-15",
		},
		{
			name:  "mark reached with no check-in at all is NOT retained",
			build: func(t *testing.T, r *Register) {},
			asOf:  "2026-04-15", want: RetentionCheckDue,
			wantInBasis: "Not checked is not retained",
		},
		{
			name: "confirmed working on the mark itself",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeWorking, mark)
			},
			asOf: mark, want: RetentionRetained,
			wantInBasis: "retention at the mark is confirmed",
		},
		{
			name: "confirmed working the day BEFORE the mark is not retention at the mark",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeWorking, "2026-04-14")
			},
			asOf: "2026-05-01", want: RetentionCheckDue,
			wantInBasis: "no check-in on or after that date",
		},
		{
			name: "no response after the mark is unreachable, never retained",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeUnreachable, "2026-04-20")
			},
			asOf: "2026-05-01", want: RetentionUnreachable,
			wantInBasis: "No response is not a retention",
		},
		{
			name: "no response before the mark leaves the check still due",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeUnreachable, "2026-03-20")
			},
			asOf: "2026-05-01", want: RetentionCheckDue,
			wantInBasis: "Not checked is not retained",
		},
		{
			name: "unreachable first, then reached after the mark and working",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeUnreachable, "2026-04-16")
				checkIn(t, r, "T1", OutcomeWorking, "2026-04-28")
			},
			asOf: "2026-05-01", want: RetentionRetained,
			wantInBasis: "confirmed they were still working",
		},
		{
			name: "working after the mark, then unreachable later, stays retained",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeWorking, "2026-04-16")
				checkIn(t, r, "T1", OutcomeUnreachable, "2026-06-01")
			},
			asOf: "2026-07-01", want: RetentionRetained,
			wantInBasis: "2026-04-16",
		},
		{
			name: "left before the mark",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeLeft, "2026-03-02")
			},
			asOf: "2026-05-01", want: RetentionLeft,
			wantInBasis: "before the 3-month mark",
		},
		{
			name: "left before the mark settles it even while the window is open",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeLeft, "2026-03-02")
			},
			asOf: "2026-03-10", want: RetentionLeft,
			wantInBasis: "had left",
		},
		{
			name: "an exit dated before the mark",
			build: func(t *testing.T, r *Register) {
				appendOK(t, r, Event{Kind: KindExited, TraineeID: "T1", OnDate: MustParseDate("2026-02-28"),
					Note: "went home to the village"})
			},
			asOf: "2026-05-01", want: RetentionLeft,
			wantInBasis: "short of the 3-month mark",
		},
		{
			name: "an exit dated after the mark means they were there at the mark",
			build: func(t *testing.T, r *Register) {
				appendOK(t, r, Event{Kind: KindExited, TraineeID: "T1", OnDate: MustParseDate("2026-05-10")})
			},
			asOf: "2026-06-01", want: RetentionRetained,
			wantInBasis: "left afterwards",
		},
		{
			name: "left, reported after the mark with no leaving date, is not retained",
			build: func(t *testing.T, r *Register) {
				checkIn(t, r, "T1", OutcomeLeft, "2026-04-20")
			},
			asOf: "2026-05-01", want: RetentionLeft,
			wantInBasis: "no leaving date is recorded",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRegister(t, 3)
			enrol(t, r, "T1", "Asha Devi", "BATCH-A")
			offer(t, r, "T1", "Shree Garments", "Sewing machine operator", "2025-12-20", 1250000, RelevanceRelated)
			join(t, r, "T1", joined)
			tc.build(t, r)

			got := assess(t, r, "T1", tc.asOf)
			if got.Retention != tc.want {
				t.Errorf("retention = %q, want %q\nbasis: %s", got.Retention, tc.want, got.RetentionBasis)
			}
			if got.MarkOn.String() != mark {
				t.Errorf("mark = %s, want %s", got.MarkOn, mark)
			}
			if !strings.Contains(got.RetentionBasis, tc.wantInBasis) {
				t.Errorf("basis does not explain itself:\n  got  %s\n  want it to contain %q", got.RetentionBasis, tc.wantInBasis)
			}
			if got.RetentionBasis == "" {
				t.Error("every verdict carries its reason; this one is bare")
			}
		})
	}
}

// The mark is counted from the day the trainee started work. Counting it from
// the offer date would close the window early and turn a check-in that is
// actually due into one that looks done.
func TestMarkIsCountedFromJoiningNotOffer(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Ravi Kumar", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Sewing machine operator", "2025-11-01", 1200000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")

	got := assess(t, r, "T1", "2026-02-05")
	if got.MarkOn.String() != "2026-04-15" {
		t.Fatalf("mark = %s, want 2026-04-15 (three months after joining, not after the 2025-11-01 offer)", got.MarkOn)
	}
	// Three months after the OFFER is 2026-02-01, already past the as-of date.
	// If the tool had used the offer date, this trainee would read as a closed
	// window needing a check-in, or worse as retained.
	if got.Retention != RetentionWindowOpen {
		t.Fatalf("retention = %q, want window-open; the window runs from the joining date", got.Retention)
	}
	if !strings.Contains(got.PlacementBasis, "not from the offer date") {
		t.Errorf("the placement basis should say which date the mark runs from: %s", got.PlacementBasis)
	}
}

// A month-end joining date must clamp rather than roll into the next month.
func TestMarkClampsToShortMonths(t *testing.T) {
	cases := []struct{ joined, mark string }{
		{"2026-11-30", "2027-02-28"},
		{"2027-11-29", "2028-02-29"}, // the mark lands in a leap February
		{"2026-01-31", "2026-04-30"},
		{"2026-01-15", "2026-04-15"},
	}
	for _, tc := range cases {
		r := newRegister(t, 3)
		enrol(t, r, "T1", "Asha Devi", "BATCH-A")
		offer(t, r, "T1", "Shree Garments", "Operator", tc.joined, 1000000, RelevanceRelated)
		join(t, r, "T1", tc.joined)
		got := assess(t, r, "T1", tc.joined)
		if got.MarkOn.String() != tc.mark {
			t.Errorf("joined %s: mark = %s, want %s", tc.joined, got.MarkOn, tc.mark)
		}
	}
}

// ---------- the property that makes the figure worth reporting ----------

// An unreachable trainee must appear as unreachable, must stay in the
// denominator, and must never make the retained percentage go up. This is the
// defect that would make the whole tool dishonest, so it is asserted directly.
func TestUnreachableTraineeNeverImprovesTheRetainedPercentage(t *testing.T) {
	// Four trainees, all joined on the same day, all placed, three confirmed
	// working after the mark.
	build := func(t *testing.T, withUnreachable bool) Board {
		t.Helper()
		r := newRegister(t, 3)
		for _, id := range []string{"T1", "T2", "T3"} {
			enrol(t, r, id, "Trainee "+id, "BATCH-A")
			offer(t, r, id, "Shree Garments", "Sewing machine operator", "2026-01-02", 1250000, RelevanceRelated)
			join(t, r, id, "2026-01-15")
			evidence(t, r, id, EvidenceEmployerConfirmation, "2026-01-20")
			checkIn(t, r, id, OutcomeWorking, "2026-04-20")
		}
		if withUnreachable {
			enrol(t, r, "T4", "Trainee T4", "BATCH-A")
			offer(t, r, "T4", "Shree Garments", "Sewing machine operator", "2026-01-02", 1250000, RelevanceRelated)
			join(t, r, "T4", "2026-01-15")
			evidence(t, r, "T4", EvidenceEmployerConfirmation, "2026-01-20")
			checkIn(t, r, "T4", OutcomeUnreachable, "2026-04-20")
		}
		return r.Assemble("BATCH-A", false, MustParseDate("2026-05-01"))
	}

	without := build(t, false)
	with := build(t, true)

	if !without.RetainedKnown || without.RetainedTenths != 1000 {
		t.Fatalf("three of three retained should be 100.0%%, got %s", FormatTenths(without.RetainedTenths))
	}
	if with.Unreachable != 1 {
		t.Errorf("unreachable = %d, want 1 — no response is its own category", with.Unreachable)
	}
	if with.Retained != 3 {
		t.Errorf("retained = %d, want 3 — the unreachable trainee is not retained", with.Retained)
	}
	if with.WindowClosed != 4 {
		t.Errorf("denominator = %d, want 4 — the unreachable trainee stays in it", with.WindowClosed)
	}
	if with.RetainedTenths >= without.RetainedTenths {
		t.Errorf("adding an unreachable trainee moved the retained percentage from %s to %s; it must never improve",
			FormatTenths(without.RetainedTenths), FormatTenths(with.RetainedTenths))
	}
	if with.RetainedTenths != 750 {
		t.Errorf("retained = %s, want 75.0%% (3 of 4, the unreachable one counted)", FormatTenths(with.RetainedTenths))
	}
	if !strings.Contains(strings.Join(with.Notes, " "), "stay in the denominator") {
		t.Errorf("the board must say what it did with the unreachable trainee; notes were %v", with.Notes)
	}
	if !strings.Contains(with.Headline, "no response") {
		t.Errorf("the headline must name the unconfirmed trainees: %s", with.Headline)
	}
}

// The same property for the trainee nobody got round to checking.
func TestUncheckedTraineeStaysInTheDenominator(t *testing.T) {
	r := newRegister(t, 3)
	for _, id := range []string{"T1", "T2"} {
		enrol(t, r, id, "Trainee "+id, "BATCH-A")
		offer(t, r, id, "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
		join(t, r, id, "2026-01-15")
		evidence(t, r, id, EvidenceEmployerConfirmation, "2026-01-20")
	}
	checkIn(t, r, "T1", OutcomeWorking, "2026-04-20")

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-05-01"))
	if board.CheckDue != 1 {
		t.Errorf("checkDue = %d, want 1", board.CheckDue)
	}
	if board.WindowClosed != 2 || board.Retained != 1 || board.RetainedTenths != 500 {
		t.Errorf("retained %d of %d = %s, want 1 of 2 = 50.0%%",
			board.Retained, board.WindowClosed, FormatTenths(board.RetainedTenths))
	}
}

// The counts have to partition. If a trainee can fall out of one of these sums
// they can fall out of a denominator, and that is how a percentage lies.
func TestBoardCountsPartition(t *testing.T) {
	r := mixedBatch(t)
	board := r.Assemble("", true, MustParseDate("2026-06-01"))

	if sum := board.NoOffer + board.Offered + board.NotJoined + board.Joined; sum != board.Trainees {
		t.Errorf("placement states sum to %d, but there are %d trainees", sum, board.Trainees)
	}
	if sum := board.Retained + board.Left + board.Unreachable + board.CheckDue; sum != board.WindowClosed {
		t.Errorf("closed-window states sum to %d, but %d windows are closed", sum, board.WindowClosed)
	}
	if sum := board.WindowOpen + board.WindowClosed; sum != board.Joined {
		t.Errorf("open plus closed windows is %d, but %d trainees joined", sum, board.Joined)
	}
	if sum := board.Verified + board.Unverified; sum != board.Joined {
		t.Errorf("verified plus unverified is %d, but %d trainees joined", sum, board.Joined)
	}
	if sum := board.Related + board.Unrelated + board.Unassessed; sum != board.Joined {
		t.Errorf("relevance states sum to %d, but %d trainees joined", sum, board.Joined)
	}
	if sum := board.SalariesRecorded + board.SalariesMissing; sum != board.Joined {
		t.Errorf("salary recorded plus missing is %d, but %d trainees joined", sum, board.Joined)
	}
	if len(board.Rows) != board.Trainees {
		t.Errorf("%d rows for %d trainees", len(board.Rows), board.Trainees)
	}
}

// mixedBatch is one batch with every shape of outcome in it.
func mixedBatch(t *testing.T) *Register {
	t.Helper()
	r := newRegister(t, 3)

	// Placed, verified, confirmed working after the mark.
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Sewing machine operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")
	evidence(t, r, "T1", EvidenceOfferLetter, "2026-01-02")
	evidence(t, r, "T1", EvidenceEmployerConfirmation, "2026-04-20")
	checkIn(t, r, "T1", OutcomeWorking, "2026-04-20")

	// Placed, no evidence at all — unverified.
	enrol(t, r, "T2", "Ravi Kumar", "BATCH-A")
	offer(t, r, "T2", "Metro Tailors", "Sewing machine operator", "2026-01-05", 1100000, RelevanceRelated)
	join(t, r, "T2", "2026-01-20")
	checkIn(t, r, "T2", OutcomeWorking, "2026-04-25")

	// Placed in a role with nothing to do with the qualification.
	enrol(t, r, "T3", "Sunita Bai", "BATCH-A")
	offer(t, r, "T3", "City Mall", "Housekeeping attendant", "2026-01-08", 900000, RelevanceUnrelated)
	join(t, r, "T3", "2026-01-22")
	evidence(t, r, "T3", EvidenceEmployerConfirmation, "2026-01-25")
	checkIn(t, r, "T3", OutcomeUnreachable, "2026-05-02")

	// Offered and never joined.
	enrol(t, r, "T4", "Mohan Lal", "BATCH-A")
	offer(t, r, "T4", "Shree Garments", "Sewing machine operator", "2026-01-02", 1250000, RelevanceRelated)
	appendOK(t, r, Event{Kind: KindNotJoined, TraineeID: "T4", OnDate: MustParseDate("2026-01-16"),
		Note: "took a job nearer home"})

	// Offered, joining date not recorded yet.
	enrol(t, r, "T5", "Priya Singh", "BATCH-A")
	offer(t, r, "T5", "Metro Tailors", "Sewing machine operator", "2026-05-20", 1150000, RelevanceUnassessed)

	// No offer recorded at all.
	enrol(t, r, "T6", "Imran Khan", "BATCH-A")

	// Placed, left inside the window.
	enrol(t, r, "T7", "Geeta Rani", "BATCH-A")
	offer(t, r, "T7", "Shree Garments", "Sewing machine operator", "2026-01-02", 0, RelevanceRelated)
	join(t, r, "T7", "2026-01-15")
	evidence(t, r, "T7", EvidenceOfferLetter, "2026-01-02")
	appendOK(t, r, Event{Kind: KindExited, TraineeID: "T7", OnDate: MustParseDate("2026-03-01")})

	// Placed, changed employer inside the window, still working at the mark.
	enrol(t, r, "T8", "Lakshmi N", "BATCH-A")
	offer(t, r, "T8", "Shree Garments", "Sewing machine operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T8", "2026-01-15")
	evidence(t, r, "T8", EvidenceEmployerConfirmation, "2026-01-20")
	appendOK(t, r, Event{Kind: KindEmployerChanged, TraineeID: "T8", Employer: "Novel Apparels",
		Role: "Sewing machine operator", OnDate: MustParseDate("2026-03-05")})
	checkIn(t, r, "T8", OutcomeWorking, "2026-04-16")

	return r
}

func TestMixedBatchReportsEachShapeSeparately(t *testing.T) {
	board := mixedBatch(t).Assemble("BATCH-A", false, MustParseDate("2026-06-01"))

	want := map[string]int{
		"trainees": 8, "joined": 5, "offered": 1, "notJoined": 1, "noOffer": 1,
		"verified": 4, "unverified": 1,
		"related": 4, "unrelated": 1, "unassessed": 0,
		"retained": 3, "left": 1, "unreachable": 1, "checkDue": 0,
		"windowClosed": 5, "windowOpen": 0,
		"retainedWithEmployerChange": 1,
		"salariesRecorded":           4, "salariesMissing": 1,
	}
	got := map[string]int{
		"trainees": board.Trainees, "joined": board.Joined, "offered": board.Offered,
		"notJoined": board.NotJoined, "noOffer": board.NoOffer,
		"verified": board.Verified, "unverified": board.Unverified,
		"related": board.Related, "unrelated": board.Unrelated, "unassessed": board.Unassessed,
		"retained": board.Retained, "left": board.Left, "unreachable": board.Unreachable,
		"checkDue": board.CheckDue, "windowClosed": board.WindowClosed, "windowOpen": board.WindowOpen,
		"retainedWithEmployerChange": board.RetainedWithEmployerChange,
		"salariesRecorded":           board.SalariesRecorded, "salariesMissing": board.SalariesMissing,
	}
	for key, wantValue := range want {
		if got[key] != wantValue {
			t.Errorf("%s = %d, want %d", key, got[key], wantValue)
		}
	}
	// 3 retained of 5 closed windows.
	if board.RetainedTenths != 600 {
		t.Errorf("retained = %s, want 60.0%%", FormatTenths(board.RetainedTenths))
	}
	notes := strings.Join(board.Notes, "\n")
	for _, must := range []string{
		"no offer letter and no employer confirmation",
		"could not be reached",
		"unrelated to the qualification",
		"no salary recorded",
		"changed employer inside the window",
		"no required placement rate and no required retention rate",
	} {
		if !strings.Contains(notes, must) {
			t.Errorf("the board does not disclose %q\nnotes:\n%s", must, notes)
		}
	}
}

// A placement with no evidence is shown, and is kept out of the verified
// figure. The provider gets paid on placements, so this is the number they have
// an incentive to inflate, and the tool holds the line structurally.
func TestUnverifiedPlacementIsShownButNotCounted(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")

	row := assess(t, r, "T1", "2026-02-01")
	if row.Placement != PlacementJoined {
		t.Fatalf("placement = %q, want joined — an unverified placement is still shown", row.Placement)
	}
	if row.Verified {
		t.Error("a placement with no evidence must not read as verified")
	}
	if !strings.Contains(row.VerificationBasis, "no offer letter and no employer confirmation") {
		t.Errorf("the basis must say what is missing: %s", row.VerificationBasis)
	}

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-02-01"))
	if board.Joined != 1 || board.Verified != 0 || board.Unverified != 1 {
		t.Errorf("joined=%d verified=%d unverified=%d, want 1/0/1", board.Joined, board.Verified, board.Unverified)
	}
	if !strings.Contains(board.Headline, "0 of 1 trainee have a verified placement") {
		t.Errorf("the headline must lead with the verified count: %s", board.Headline)
	}

	// Evidence is what moves it.
	evidence(t, r, "T1", EvidenceOfferLetter, "2026-01-02")
	row = assess(t, r, "T1", "2026-02-01")
	if !row.Verified {
		t.Error("an offer letter on file should verify the placement")
	}
	if !strings.Contains(row.VerificationBasis, "employer's confirmation is what shows") {
		t.Errorf("an offer letter alone should say what it does and does not show: %s", row.VerificationBasis)
	}

	// Evidence filed as "other" does not verify anything on its own.
	r2 := newRegister(t, 3)
	enrol(t, r2, "T9", "Ravi Kumar", "BATCH-A")
	offer(t, r2, "T9", "Metro Tailors", "Operator", "2026-01-02", 1100000, RelevanceRelated)
	join(t, r2, "T9", "2026-01-15")
	evidence(t, r2, "T9", EvidenceOther, "2026-01-16")
	if row := assess(t, r2, "T9", "2026-02-01"); row.Verified {
		t.Errorf("evidence filed as \"other\" must not verify a placement: %s", row.VerificationBasis)
	}
}

func TestOfferWithoutJoiningIsNotAPlacement(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T4", "Mohan Lal", "BATCH-A")
	offer(t, r, "T4", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	appendOK(t, r, Event{Kind: KindNotJoined, TraineeID: "T4", OnDate: MustParseDate("2026-01-16"),
		Note: "took a job nearer home"})

	row := assess(t, r, "T4", "2026-06-01")
	if row.Placement != PlacementNotJoined {
		t.Fatalf("placement = %q, want not-joined", row.Placement)
	}
	if row.Retention != RetentionNotPlaced {
		t.Fatalf("retention = %q, want not-placed", row.Retention)
	}
	if !row.MarkOn.Zero() {
		t.Errorf("a trainee who never joined has no three-month mark, got %s", row.MarkOn)
	}
	if !strings.Contains(row.PlacementBasis, "not a placement") {
		t.Errorf("the basis must say so plainly: %s", row.PlacementBasis)
	}

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-06-01"))
	if board.Joined != 0 || board.NotJoined != 1 || board.WindowClosed != 0 {
		t.Errorf("joined=%d notJoined=%d closed=%d, want 0/1/0", board.Joined, board.NotJoined, board.WindowClosed)
	}
	if board.RetainedKnown {
		t.Error("with no closed window there is no retention percentage to report")
	}
	if !strings.Contains(board.Headline, "no retention figure to give") {
		t.Errorf("the headline must not imply a rate: %s", board.Headline)
	}

	// A fresh offer reopens the trainee rather than leaving them not-joined.
	offer(t, r, "T4", "Metro Tailors", "Operator", "2026-02-01", 1150000, RelevanceRelated)
	join(t, r, "T4", "2026-02-10")
	if row := assess(t, r, "T4", "2026-06-01"); row.Placement != PlacementJoined {
		t.Errorf("a later offer and joining should place the trainee, got %q: %s", row.Placement, row.PlacementBasis)
	}
}

func TestEmployerChangeInsideTheWindowIsFlagged(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T8", "Lakshmi N", "BATCH-A")
	offer(t, r, "T8", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T8", "2026-01-15")
	appendOK(t, r, Event{Kind: KindEmployerChanged, TraineeID: "T8", Employer: "Novel Apparels",
		OnDate: MustParseDate("2026-03-05")})
	checkIn(t, r, "T8", OutcomeWorking, "2026-04-16")

	row := assess(t, r, "T8", "2026-05-01")
	if row.Retention != RetentionRetained {
		t.Fatalf("retention = %q, want retained — they were in work at the mark", row.Retention)
	}
	if !row.EmployerChangedInWindow {
		t.Fatal("a change of employer inside the window must be flagged")
	}
	if row.Employer != "Novel Apparels" {
		t.Errorf("employer = %q, want the one they are at now", row.Employer)
	}
	if !strings.Contains(row.EmployerChangeNote, "check the guidelines in force") {
		t.Errorf("the note must not decide for the provider: %s", row.EmployerChangeNote)
	}

	// A change after the mark is not a change inside the window.
	r2 := newRegister(t, 3)
	enrol(t, r2, "T9", "Lakshmi N", "BATCH-A")
	offer(t, r2, "T9", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r2, "T9", "2026-01-15")
	appendOK(t, r2, Event{Kind: KindEmployerChanged, TraineeID: "T9", Employer: "Novel Apparels",
		OnDate: MustParseDate("2026-05-05")})
	checkIn(t, r2, "T9", OutcomeWorking, "2026-04-16")
	if row := assess(t, r2, "T9", "2026-06-01"); row.EmployerChangedInWindow {
		t.Error("a change after the mark is outside the window")
	}
}

func TestUnrelatedRoleIsCountedSeparately(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T3", "Sunita Bai", "BATCH-A")
	offer(t, r, "T3", "City Mall", "Housekeeping attendant", "2026-01-08", 900000, RelevanceUnrelated)
	join(t, r, "T3", "2026-01-22")
	evidence(t, r, "T3", EvidenceEmployerConfirmation, "2026-01-25")

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-02-01"))
	if board.Joined != 1 || board.Unrelated != 1 || board.Related != 0 {
		t.Errorf("joined=%d related=%d unrelated=%d, want 1/0/1", board.Joined, board.Related, board.Unrelated)
	}
	if !strings.Contains(strings.Join(board.Notes, " "), "unrelated to the qualification") {
		t.Errorf("the split must be disclosed: %v", board.Notes)
	}
}

func TestEmptyBoardDoesNotReadAsAllClear(t *testing.T) {
	board := New().Assemble("", true, MustParseDate("2026-06-01"))
	if board.Trainees != 0 {
		t.Fatalf("trainees = %d on an empty register", board.Trainees)
	}
	if board.RetainedKnown || board.PlacedKnown || board.VerifiedKnown {
		t.Error("an empty register has no percentages, not percentages of nought")
	}
	if !strings.Contains(board.Headline, "not the same as nothing having happened") {
		t.Errorf("an empty board must say it is empty: %s", board.Headline)
	}
	if len(board.Notes) == 0 || !strings.Contains(board.Notes[0], "An empty board is not a clean one") {
		t.Errorf("notes = %v", board.Notes)
	}
}

func TestSalaryStaysInMinorUnits(t *testing.T) {
	r := newRegister(t, 3)
	// 12,500.50 and 11,000.00 a month, in paise.
	salaries := []int64{1250050, 1100000, 900000}
	for i, salary := range salaries {
		id := string(rune('A' + i))
		enrol(t, r, id, "Trainee "+id, "BATCH-A")
		offer(t, r, id, "Shree Garments", "Operator", "2026-01-02", salary, RelevanceRelated)
		join(t, r, id, "2026-01-15")
	}
	// A fourth with no salary recorded at all.
	enrol(t, r, "D", "Trainee D", "BATCH-A")
	offer(t, r, "D", "Shree Garments", "Operator", "2026-01-02", 0, RelevanceRelated)
	join(t, r, "D", "2026-01-15")

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-02-01"))
	if board.SalariesRecorded != 3 || board.SalariesMissing != 1 {
		t.Fatalf("recorded=%d missing=%d, want 3/1", board.SalariesRecorded, board.SalariesMissing)
	}
	if board.MedianMinor != 1100000 {
		t.Errorf("median = %d paise, want 1100000", board.MedianMinor)
	}
	// (1250050 + 1100000 + 900000) / 3 = 1083350 exactly.
	if board.MeanMinor != 1083350 {
		t.Errorf("mean = %d paise, want 1083350", board.MeanMinor)
	}
	if board.Currency != "INR" || board.MinorUnitName != "paise" {
		t.Errorf("currency=%q unit=%q, want INR/paise", board.Currency, board.MinorUnitName)
	}
	if FormatMinor(board.MedianMinor) != "11000.00" {
		t.Errorf("formatted median = %q", FormatMinor(board.MedianMinor))
	}
}

func TestCohortFilterKeepsBatchesApart(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")
	checkIn(t, r, "T1", OutcomeWorking, "2026-04-20")

	enrol(t, r, "T2", "Ravi Kumar", "BATCH-B")
	offer(t, r, "T2", "Metro Tailors", "Operator", "2026-01-05", 1100000, RelevanceRelated)
	join(t, r, "T2", "2026-01-20")
	checkIn(t, r, "T2", OutcomeUnreachable, "2026-04-25")

	a := r.Assemble("BATCH-A", false, MustParseDate("2026-05-01"))
	if a.Trainees != 1 || a.Retained != 1 || a.Unreachable != 0 {
		t.Errorf("BATCH-A: trainees=%d retained=%d unreachable=%d", a.Trainees, a.Retained, a.Unreachable)
	}
	whole := r.Assemble("", true, MustParseDate("2026-05-01"))
	if whole.Trainees != 2 || whole.Retained != 1 || whole.Unreachable != 1 {
		t.Errorf("whole centre: trainees=%d retained=%d unreachable=%d", whole.Trainees, whole.Retained, whole.Unreachable)
	}
	if got := r.Cohorts(); len(got) != 2 || got[0] != "BATCH-A" || got[1] != "BATCH-B" {
		t.Errorf("cohorts = %v", got)
	}
}

func TestRetentionWindowSettingChangesTheMark(t *testing.T) {
	r := newRegister(t, 6)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")
	checkIn(t, r, "T1", OutcomeWorking, "2026-04-20")

	row := assess(t, r, "T1", "2026-05-01")
	if row.MarkOn.String() != "2026-07-15" {
		t.Fatalf("mark = %s, want 2026-07-15 at a six-month window", row.MarkOn)
	}
	if row.Retention != RetentionWindowOpen {
		t.Fatalf("retention = %q, want window-open — the April check-in is before a six-month mark", row.Retention)
	}
	if !strings.Contains(row.RetentionBasis, "found them working") {
		t.Errorf("the basis should still mention the early confirmation: %s", row.RetentionBasis)
	}
}
