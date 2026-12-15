package outcomes

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// THIS FILE IS THE ONLY PLACE THE REPORT LAYOUT EXISTS.
//
// The column list below is THIS TOOL'S OWN WORKING LAYOUT. It is not a
// prescribed reporting format and it is not a copy of one. We did not have the
// current prescribed field layout for NSDC placement reporting in India, or for
// TESDA outcome reporting in the Philippines, and we are not going to invent
// one: a CSV that looks like an official return but is not is worse than a
// plainly unofficial one, because somebody will file it.
//
// So the layout is:
//   - stated as this tool's own in the interface, in the README, on the
//     explainer page, and on the first line of the file itself;
//   - kept in this one file, so that mapping it to the format your scheme
//     actually prescribes is one edit in one place;
//   - built to carry the facts a report of this kind needs — who, which batch,
//     which employer, which role, what salary, when they joined, whether it is
//     verified, and what is known at the retention mark — rather than to match
//     any particular grid.
//
// Check it against the current requirements of your scheme before you submit
// anything built from it.

// ReportBanner is written as the first line of the export and shown above the
// download button. It is deliberately impossible to miss.
const ReportBanner = "NOT A PRESCRIBED FORMAT — this column layout is this tool's own working layout, not an official reporting format. Check it against the current reporting requirements of your scheme before you submit anything built from it."

// ReportColumns is the layout. One row per trainee.
var ReportColumns = []string{
	"cohort",
	"trainee_id",
	"trainee_name",
	"qualification",
	"offer_date",
	"employer_at_offer",
	"role",
	"role_relevance_to_qualification",
	"joining_date",
	"employer_now",
	"salary_minor_units",
	"salary_major_units",
	"currency",
	"minor_unit",
	"placement_state",
	"placement_basis",
	"verification",
	"evidence_on_file",
	"verification_basis",
	"retention_window_months",
	"retention_mark_date",
	"retention_window_closed",
	"retention_state",
	"retention_basis",
	"employer_changed_in_window",
	"check_ins_prepared",
	"check_ins_marked_sent",
	"last_check_in_outcome",
	"last_check_in_date",
}

// WriteReportCSV writes the board as one CSV: the banner, the provider's own
// header block, the column names, then one row per trainee.
//
// Every trainee on the board is written, including the ones with no placement
// and the ones who could not be reached. There is no filter here and there will
// not be one: a report that can be narrowed to the good rows is a report nobody
// can trust.
func WriteReportCSV(w io.Writer, board Board, settings Settings) error {
	out := csv.NewWriter(w)

	if err := out.Write([]string{ReportBanner}); err != nil {
		return err
	}
	header := [][]string{
		{"provider", settings.ProviderName},
		{"centre", settings.CentreName},
		{"market", string(settings.Market) + " — " + settings.Market.Label()},
		{"reporting body to check this layout against", settings.Market.ReportingBody()},
		{"board as at", board.AsOf.String()},
		{"batch", pick(board.WholeCentre, "every batch on the register", orUnrecorded(board.Cohort))},
		{"retention window", strconv.Itoa(board.WindowMonths) + " months from the joining date"},
		{"trainees on this board", strconv.Itoa(board.Trainees)},
		{"placements recorded", strconv.Itoa(board.Joined)},
		{"placements verified by evidence", strconv.Itoa(board.Verified)},
		{"placements recorded but unverified", strconv.Itoa(board.Unverified)},
		{"retention windows closed", strconv.Itoa(board.WindowClosed)},
		{"retained at the mark", strconv.Itoa(board.Retained)},
		{"left before the mark", strconv.Itoa(board.Left)},
		{"no response — unreachable", strconv.Itoa(board.Unreachable)},
		{"window closed, never checked", strconv.Itoa(board.CheckDue)},
		{"retained percentage", percentCell(board.RetainedTenths, board.RetainedKnown)},
		{"retained percentage denominator", strconv.Itoa(board.WindowClosed) + " — every closed window, the unreachable and the unchecked included"},
		{"headline", board.Headline},
	}
	for _, note := range board.Notes {
		header = append(header, []string{"note", note})
	}
	header = append(header, []string{})
	for _, row := range header {
		if err := out.Write(row); err != nil {
			return err
		}
	}

	if err := out.Write(ReportColumns); err != nil {
		return err
	}
	for _, row := range board.Rows {
		if err := out.Write(reportRow(row, board, settings)); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func reportRow(row TraineeOutcome, board Board, settings Settings) []string {
	salaryMinor, salaryMajor := "not recorded", "not recorded"
	if row.HasSalary {
		salaryMinor = strconv.FormatInt(row.SalaryMinor, 10)
		salaryMajor = FormatMinor(row.SalaryMinor)
	}
	evidence := "none"
	if len(row.EvidenceKinds) > 0 {
		kinds := make([]string, 0, len(row.EvidenceKinds))
		for _, k := range row.EvidenceKinds {
			kinds = append(kinds, string(k))
		}
		evidence = strings.Join(kinds, " + ")
	}
	changed := "no"
	if row.EmployerChangedInWindow {
		changed = "yes — " + row.EmployerChangeNote
	}
	lastOutcome := "none recorded"
	if row.LastOutcome != "" {
		lastOutcome = string(row.LastOutcome)
	}
	return []string{
		row.Cohort,
		row.TraineeID,
		row.Name,
		row.Qualification,
		dateCell(row.OfferOn),
		orUnrecorded(row.OfferEmployer),
		row.Role,
		string(row.Relevance),
		dateCell(row.JoinedOn),
		orUnrecorded(row.Employer),
		salaryMinor,
		salaryMajor,
		board.Currency,
		settings.Market.MinorUnitName(),
		string(row.Placement),
		row.PlacementBasis,
		pick(row.Verified, "verified", "UNVERIFIED"),
		evidence,
		row.VerificationBasis,
		strconv.Itoa(row.WindowMonths),
		dateCell(row.MarkOn),
		pick(row.WindowClosed, "closed", "open"),
		string(row.Retention) + " — " + row.Retention.Label(),
		row.RetentionBasis,
		changed,
		strconv.Itoa(row.CheckInsPrepared),
		strconv.Itoa(row.CheckInsSent),
		lastOutcome,
		dateCell(row.LastOutcomeOn),
	}
}

func dateCell(d Date) string {
	if d.Zero() {
		return "not recorded"
	}
	return d.String()
}

func percentCell(tenths int, known bool) string {
	if !known {
		return "no closed window yet — there is no percentage to give, and it is not nought"
	}
	return FormatTenths(tenths)
}

// ReportFileName is the name the export downloads as. It carries no trainee id
// and no trainee name — the file holds personal data and its name should not
// announce whose.
func ReportFileName() string { return "placement-outcome-report.csv" }

// LayoutNotice is the sentence the interface and the explainer page must both
// carry next to anything built from ReportColumns.
func LayoutNotice(market Market) string {
	return fmt.Sprintf("This CSV layout is this tool's own working layout, not a prescribed reporting format. We did not have the current prescribed field layout for %s reporting, so none is claimed here. Check the columns against the reporting requirements in force for your scheme before you submit anything built from this file.",
		market.ReportingBody())
}
