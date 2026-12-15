package outcomes

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func readReport(t *testing.T, r *Register, cohort string, whole bool, asOf string) [][]string {
	t.Helper()
	board := r.Assemble(cohort, whole, MustParseDate(asOf))
	var buf bytes.Buffer
	if err := WriteReportCSV(&buf, board, r.Settings.Normalise()); err != nil {
		t.Fatalf("write report: %v", err)
	}
	reader := csv.NewReader(&buf)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("the report is not valid CSV: %v", err)
	}
	return rows
}

// The very first thing anybody opening the file sees has to be that the layout
// is this tool's own and not a prescribed one.
func TestReportLeadsWithTheLayoutWarning(t *testing.T) {
	rows := readReport(t, mixedBatch(t), "BATCH-A", false, "2026-06-01")
	if len(rows) == 0 {
		t.Fatal("empty report")
	}
	if rows[0][0] != ReportBanner {
		t.Errorf("the first line is %q, not the banner", rows[0][0])
	}
	if !strings.Contains(ReportBanner, "NOT A PRESCRIBED FORMAT") {
		t.Errorf("the banner has stopped saying what it has to say: %q", ReportBanner)
	}
	if !strings.Contains(LayoutNotice(India), "NSDC") || !strings.Contains(LayoutNotice(Philippines), "TESDA") {
		t.Error("the layout notice should name the body whose requirements to check against")
	}
}

func TestReportCarriesEveryTraineeAndTheDenominator(t *testing.T) {
	r := mixedBatch(t)
	rows := readReport(t, r, "BATCH-A", false, "2026-06-01")

	headerIndex := -1
	for i, row := range rows {
		if len(row) > 1 && row[0] == ReportColumns[0] && row[1] == ReportColumns[1] {
			headerIndex = i
			break
		}
	}
	if headerIndex < 0 {
		t.Fatal("the column header row is missing")
	}
	header := rows[headerIndex]
	if len(header) != len(ReportColumns) {
		t.Fatalf("the header has %d columns, the layout has %d", len(header), len(ReportColumns))
	}
	data := rows[headerIndex+1:]
	if len(data) != 8 {
		t.Fatalf("%d trainee rows, want 8 — every trainee on the board is in the report", len(data))
	}
	for i, row := range data {
		if len(row) != len(ReportColumns) {
			t.Fatalf("row %d has %d cells, want %d", i, len(row), len(ReportColumns))
		}
	}

	// The summary block has to carry the denominator and say what is in it.
	summary := map[string]string{}
	for _, row := range rows[:headerIndex] {
		if len(row) == 2 {
			summary[row[0]] = row[1]
		}
	}
	if got := summary["retained percentage"]; got != "60.0%" {
		t.Errorf("retained percentage = %q, want 60.0%%", got)
	}
	if got := summary["retained percentage denominator"]; !strings.Contains(got, "unreachable and the unchecked included") {
		t.Errorf("denominator cell = %q", got)
	}
	if got := summary["no response — unreachable"]; got != "1" {
		t.Errorf("unreachable = %q, want 1", got)
	}
	if got := summary["placements recorded but unverified"]; got != "1" {
		t.Errorf("unverified = %q, want 1", got)
	}
	if got := summary["reporting body to check this layout against"]; got != "NSDC" {
		t.Errorf("reporting body = %q", got)
	}
}

// Salary goes out in both forms with the unit named, because a column of
// integers with no unit is a column somebody will read as rupees.
func TestReportStatesTheSalaryUnit(t *testing.T) {
	r := mixedBatch(t)
	rows := readReport(t, r, "BATCH-A", false, "2026-06-01")
	header, data := splitReport(t, rows)

	minor := column(header, "salary_minor_units")
	major := column(header, "salary_major_units")
	unit := column(header, "minor_unit")
	currency := column(header, "currency")

	var checked, missing int
	for _, row := range data {
		switch row[minor] {
		case "not recorded":
			missing++
			if row[major] != "not recorded" {
				t.Errorf("a missing salary must not be printed as a number: %q", row[major])
			}
		case "":
			t.Error("a salary cell is blank; it should say what it means")
		default:
			checked++
			if row[unit] != "paise" || row[currency] != "INR" {
				t.Errorf("unit = %q, currency = %q", row[unit], row[currency])
			}
			if row[minor] == "1250000" && row[major] != "12500.00" {
				t.Errorf("12,50,000 paise printed as %q", row[major])
			}
		}
	}
	// Six of the eight rows carry a salary: the five placements that have one
	// and the offer that was never taken up, which also had a figure on it.
	// The board's own salary statistics count only the placements, and that
	// difference is checked in TestSalaryStaysInMinorUnits.
	if checked != 6 || missing != 2 {
		t.Errorf("%d salary cells filled, %d not recorded, want 6 and 2", checked, missing)
	}
}

// Nothing in the report may read as a bare verdict: every state travels with
// the reason it was reached.
func TestReportCarriesTheBasisForEveryVerdict(t *testing.T) {
	rows := readReport(t, mixedBatch(t), "BATCH-A", false, "2026-06-01")
	header, data := splitReport(t, rows)

	retention := column(header, "retention_state")
	retentionBasis := column(header, "retention_basis")
	verification := column(header, "verification")
	verificationBasis := column(header, "verification_basis")

	var sawUnverified, sawUnreachable bool
	for _, row := range data {
		if strings.TrimSpace(row[retentionBasis]) == "" {
			t.Errorf("a retention state with no basis: %q", row[retention])
		}
		if strings.TrimSpace(row[verificationBasis]) == "" {
			t.Errorf("a verification state with no basis: %q", row[verification])
		}
		if row[verification] == "UNVERIFIED" {
			sawUnverified = true
		}
		if strings.HasPrefix(row[retention], string(RetentionUnreachable)) {
			sawUnreachable = true
			if !strings.Contains(row[retentionBasis], "No response is not a retention") {
				t.Errorf("the unreachable row does not say what it means: %q", row[retentionBasis])
			}
		}
	}
	if !sawUnverified {
		t.Error("the unverified placement is not marked UNVERIFIED in the report")
	}
	if !sawUnreachable {
		t.Error("the unreachable trainee is not in the report")
	}
}

// The export's own name must not announce whose data is in it.
func TestReportFileNameCarriesNoIdentifier(t *testing.T) {
	name := ReportFileName()
	if name != "placement-outcome-report.csv" {
		t.Errorf("file name = %q", name)
	}
	r := mixedBatch(t)
	for id := range r.Trainees() {
		if strings.Contains(name, id) {
			t.Errorf("the file name carries a trainee id: %q", name)
		}
	}
	for _, trainee := range r.TraineeList() {
		if trainee.Name != "" && strings.Contains(strings.ToLower(name), strings.ToLower(firstName(trainee.Name))) {
			t.Errorf("the file name carries a trainee name: %q", name)
		}
	}
}

func TestEmptyReportSaysSoRatherThanLookingClean(t *testing.T) {
	rows := readReport(t, New(), "", true, "2026-06-01")
	joined := strings.Join(flatten(rows), " ")
	if !strings.Contains(joined, "no closed window yet") {
		t.Errorf("an empty report must not print a percentage: %s", joined)
	}
	if !strings.Contains(joined, "An empty board is not a clean one") {
		t.Errorf("an empty report must say it is empty: %s", joined)
	}
}

// ---------- helpers ----------

func splitReport(t *testing.T, rows [][]string) (header []string, data [][]string) {
	t.Helper()
	for i, row := range rows {
		if len(row) > 1 && row[0] == ReportColumns[0] && row[1] == ReportColumns[1] {
			return row, rows[i+1:]
		}
	}
	t.Fatal("the column header row is missing")
	return nil, nil
}

func column(header []string, name string) int {
	for i, got := range header {
		if got == name {
			return i
		}
	}
	panic("no column named " + name)
}

func flatten(rows [][]string) []string {
	out := []string{}
	for _, row := range rows {
		out = append(out, row...)
	}
	return out
}

// Who made the offer and who the trainee is with now are two different
// companies once a change has been recorded, and the report keeps them apart.
func TestReportKeepsTheOfferEmployerApartFromTheCurrentOne(t *testing.T) {
	rows := readReport(t, mixedBatch(t), "BATCH-A", false, "2026-06-01")
	header, data := splitReport(t, rows)
	id := column(header, "trainee_id")
	atOffer := column(header, "employer_at_offer")
	now := column(header, "employer_now")

	var checked bool
	for _, row := range data {
		if row[id] != "T8" { // T8 moved from Shree Garments to Novel Apparels
			continue
		}
		checked = true
		if row[atOffer] != "Shree Garments" {
			t.Errorf("employer_at_offer = %q, want the company that made the offer", row[atOffer])
		}
		if row[now] != "Novel Apparels" {
			t.Errorf("employer_now = %q, want the company they moved to", row[now])
		}
	}
	if !checked {
		t.Fatal("the trainee who changed employer is not in the report")
	}
}
