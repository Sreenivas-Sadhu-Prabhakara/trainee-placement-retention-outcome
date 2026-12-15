package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/trainee-placement-retention-outcome/internal/outcomes"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return store
}

func TestOpenStoreLeavesNothingBehindUntilSomethingIsSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the data file was created just by opening the tool: %v", err)
	}
	if err := store.Write(func(r *outcomes.Register) error {
		_, err := r.Append(outcomes.Event{Kind: outcomes.KindEnrolled, TraineeID: "T1", Name: "Asha Devi"})
		return err
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
}

// The file holds real people's names, numbers, employers and pay. Nobody but
// the account that runs the tool should be able to read it.
func TestDataFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	store := tempStore(t)
	if err := store.Write(func(r *outcomes.Register) error {
		_, err := r.Append(outcomes.Event{Kind: outcomes.KindEnrolled, TraineeID: "T1", Name: "Asha Devi"})
		return err
	}); err != nil {
		t.Fatalf("write: %v", err)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("the data file is mode %o, want 600", perm)
	}
}

func TestWriteRollsBackOnARejectedEntry(t *testing.T) {
	store := tempStore(t)
	err := store.Write(func(r *outcomes.Register) error {
		_, err := r.Append(outcomes.Event{Kind: outcomes.KindJoined, TraineeID: "NOBODY",
			OnDate: outcomes.MustParseDate("2026-01-15")})
		return err
	})
	if err == nil {
		t.Fatal("an entry for an unknown trainee should be refused")
	}
	var entries int
	store.Read(func(r *outcomes.Register) { entries = len(r.Events) })
	if entries != 0 {
		t.Errorf("%d entries after a refused write", entries)
	}
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Error("a refused write should not have created the data file")
	}
}

func TestRegisterSurvivesASaveAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *outcomes.Register) error {
		r.Settings.ProviderName = "Nirman Skilling"
		r.Settings.RetentionWindowMonths = 3
		for _, event := range []outcomes.Event{
			{Kind: outcomes.KindEnrolled, TraineeID: "T1", Name: "Asha Devi", Cohort: "BATCH-A", Mobile: "9876543210"},
			{Kind: outcomes.KindOffer, TraineeID: "T1", Employer: "Shree Garments", Role: "Operator",
				OnDate: outcomes.MustParseDate("2026-01-02"), SalaryMinor: 1250000, Relevance: outcomes.RelevanceRelated},
			{Kind: outcomes.KindJoined, TraineeID: "T1", OnDate: outcomes.MustParseDate("2026-01-15")},
			{Kind: outcomes.KindCheckInOutcome, TraineeID: "T1", Outcome: outcomes.OutcomeUnreachable,
				OnDate: outcomes.MustParseDate("2026-04-20")},
		} {
			if _, err := r.Append(event); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("write: %v", err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var board outcomes.Board
	reopened.Read(func(r *outcomes.Register) {
		board = r.Assemble("BATCH-A", false, outcomes.MustParseDate("2026-05-01"))
	})
	if board.Trainees != 1 || board.Joined != 1 || board.Unreachable != 1 || board.Retained != 0 {
		t.Errorf("board after reload: %+v", board)
	}
	if board.WindowClosed != 1 {
		t.Errorf("the unreachable trainee fell out of the denominator across a reload: %d", board.WindowClosed)
	}
	var provider string
	reopened.Read(func(r *outcomes.Register) { provider = r.Settings.ProviderName })
	if provider != "Nirman Skilling" {
		t.Errorf("settings did not survive the reload: %q", provider)
	}
}

// A register that will not parse must stop the tool, not quietly become an
// empty one. An empty board would read as "no placements", which is the exact
// failure-looking-like-success this tool exists to prevent.
func TestUnreadableDataFileIsAnErrorNotAnEmptyRegister(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file should stop the tool")
	} else if !strings.Contains(err.Error(), "not valid JSON") {
		t.Errorf("unhelpful error: %v", err)
	}
}

func TestEmptyDataFileStartsAnEmptyRegister(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("an empty file is a new register, not an error: %v", err)
	}
	var entries int
	store.Read(func(r *outcomes.Register) { entries = len(r.Events) })
	if entries != 0 {
		t.Errorf("%d entries in a new register", entries)
	}
}

// The saved file is the whole register and nothing else — no derived totals, so
// there is no stored number for a replay to disagree with.
func TestSavedFileHoldsOnlyTheLedgerAndTheSettings(t *testing.T) {
	store := tempStore(t)
	if err := store.Write(func(r *outcomes.Register) error {
		_, err := r.Append(outcomes.Event{Kind: outcomes.KindEnrolled, TraineeID: "T1", Name: "Asha Devi"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(raw, &shape); err != nil {
		t.Fatalf("the saved file is not valid JSON: %v", err)
	}
	if len(shape) != 2 || shape["events"] == nil || shape["settings"] == nil {
		t.Errorf("the file holds %d top-level keys: %v", len(shape), keysOf(shape))
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
