package outcomes

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// This tool sends nothing.
//
// It has no account with WhatsApp, no SMS gateway, no mail server and no
// outbound network connection of any kind. What it does is work out who is due
// a retention check-in, write the message, and hand over a wa.me or sms: link
// for the provider to tap on their own phone. The message leaves from their own
// number, in their own name.
//
// Because of that, "prepared" and "sent" are two different things and are
// counted as two different things. Preparing a message appends a
// check-in-prepared entry. Marking it sent — which only the person who sent it
// can honestly do — appends a check-in-sent entry. Nothing in this tool ever
// shows a message as sent on the strength of having prepared it.

// Due is one trainee's check-in as the interface lists it.
type Due struct {
	TraineeID  string `json:"traineeId"`
	Name       string `json:"name"`
	Cohort     string `json:"cohort"`
	Employer   string `json:"employer"`
	JoinedOn   Date   `json:"joinedOn"`
	MarkOn     Date   `json:"markOn"`
	DaysToMark int    `json:"daysToMark"`
	// Overdue is set once the mark has passed with no outcome recorded.
	Overdue bool `json:"overdue"`

	Prepared int `json:"prepared"`
	Sent     int `json:"sent"`
	// Unsent is prepared minus sent, and is shown as its own number: a message
	// prepared and never sent is the commonest way a retention figure goes
	// missing.
	Unsent int `json:"unsent"`

	Retention      RetentionState `json:"retention"`
	RetentionBasis string         `json:"retentionBasis"`

	Message      string `json:"message"`
	Mobile       string `json:"mobile"`
	WhatsAppLink string `json:"whatsAppLink"`
	SMSLink      string `json:"smsLink"`
	// LinkNote says what the tool had to assume to build the links, or why it
	// could not build them. An empty mobile number is reported here rather than
	// producing a link that goes nowhere.
	LinkNote string `json:"linkNote"`
}

// DueCheckIns lists the trainees whose retention check-in is due on asOf, worst
// first: overdue before upcoming, and inside each the earliest mark first.
//
// A trainee is due when the mark is within the lead time or already past and no
// outcome has been recorded on or after the mark. Somebody who has already been
// confirmed working at the mark, or recorded as having left, is not on the list
// — there is nothing left to ask them.
func (r *Register) DueCheckIns(cohort string, wholeCentre bool, asOf Date) []Due {
	settings := r.Settings.Normalise()
	out := []Due{}
	for _, t := range r.TraineeList() {
		if !wholeCentre && t.Cohort != cohort {
			continue
		}
		row := Assess(t, asOf, settings.RetentionWindowMonths)
		if row.Retention != RetentionCheckDue && row.Retention != RetentionUnreachable && row.Retention != RetentionWindowOpen {
			continue
		}
		if row.Retention == RetentionWindowOpen && row.DaysToMark > settings.CheckInLeadDays {
			continue
		}
		due := Due{
			TraineeID: t.ID, Name: t.Name, Cohort: t.Cohort, Employer: row.Employer,
			JoinedOn: row.JoinedOn, MarkOn: row.MarkOn, DaysToMark: row.DaysToMark,
			Overdue:  row.Retention == RetentionCheckDue || row.Retention == RetentionUnreachable,
			Prepared: t.CheckInsPrepared, Sent: t.CheckInsSent,
			Unsent:         t.CheckInsPrepared - t.CheckInsSent,
			Retention:      row.Retention,
			RetentionBasis: row.RetentionBasis,
			Mobile:         t.Mobile,
		}
		due.Message = CheckInMessage(t, row, settings)
		due.WhatsAppLink, due.SMSLink, due.LinkNote = Links(t.Mobile, due.Message, settings.Market)
		out = append(out, due)
	}
	// Overdue first, then by how close the mark is.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Overdue != out[j].Overdue {
			return out[i].Overdue
		}
		return out[i].MarkOn.Before(out[j].MarkOn)
	})
	return out
}

// CheckInMessage writes the message the provider will send. It carries no
// salary, no employer reference number and no scheme identifier — only what the
// trainee needs in order to know who is asking and about what.
func CheckInMessage(t *Trainee, row TraineeOutcome, settings Settings) string {
	from := strings.TrimSpace(settings.CentreName)
	if from == "" {
		from = strings.TrimSpace(settings.ProviderName)
	}
	var b strings.Builder
	if t.Name != "" {
		fmt.Fprintf(&b, "Hello %s, ", firstName(t.Name))
	} else {
		b.WriteString("Hello, ")
	}
	if from != "" {
		fmt.Fprintf(&b, "this is %s. ", from)
	}
	if !row.JoinedOn.Zero() {
		fmt.Fprintf(&b, "It is about %d months since you started", settings.RetentionWindowMonths)
		if row.Employer != "" {
			fmt.Fprintf(&b, " at %s", row.Employer)
		}
		fmt.Fprintf(&b, " on %s. ", row.JoinedOn)
	}
	b.WriteString("Are you still working there? A one-word reply is enough — yes, or no. ")
	b.WriteString("We record it as part of our training outcomes and it helps the trainees who come after you.")
	return b.String()
}

func firstName(full string) string {
	fields := strings.Fields(full)
	if len(fields) == 0 {
		return full
	}
	return fields[0]
}

// Links builds the wa.me and sms: links for a message. Nothing is opened and
// nothing is called: these are strings for the provider to tap.
//
// A number typed in national form is completed with the market's country
// calling code, and the note says so — a number completed with the wrong code
// reaches nobody, and the provider is the only one who can tell.
func Links(mobile, message string, market Market) (whatsApp, sms, note string) {
	digits, note := normaliseMobile(mobile, market)
	if digits == "" {
		return "", "", note
	}
	encoded := url.QueryEscape(message)
	whatsApp = "https://wa.me/" + digits + "?text=" + encoded
	// Android reads ?body=, iOS reads &body=. The single-question-mark form is
	// the one both have handled for years; the note tells the provider to paste
	// the message if their handset drops it.
	sms = "sms:+" + digits + "?body=" + encoded
	return whatsApp, sms, note
}

// normaliseMobile strips everything that is not a digit and completes a
// national-form number with the market's calling code. It refuses to guess at a
// number that is too short to be one: a dead link is worse than an honest
// "no number recorded", because a dead link looks like a check-in that was made.
func normaliseMobile(mobile string, market Market) (digits, note string) {
	raw := strings.TrimSpace(mobile)
	if raw == "" {
		return "", "No mobile number is recorded for this trainee, so there is no link to tap. Add one with a correction to the enrolment entry, or check in by phone or in person and record the outcome."
	}
	plus := strings.HasPrefix(raw, "+")
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits = b.String()
	if len(digits) < 7 {
		return "", fmt.Sprintf("%q is too short to be a mobile number, so no link was built. Correct the enrolment entry.", raw)
	}
	if plus {
		return digits, "The number was given with a country code and is used as it stands."
	}
	code := market.CallingCode()
	if code == "" {
		return digits, "The number was given without a country code and this market has none recorded, so it is used as it stands. Check that the link opens the right number."
	}
	if strings.HasPrefix(digits, code) && len(digits) > len(code)+6 {
		return digits, fmt.Sprintf("The number already begins with the country code +%s and is used as it stands.", code)
	}
	trimmed := strings.TrimPrefix(digits, "0")
	return code + trimmed, fmt.Sprintf("The number was typed without a country code, so +%s was added for %s. Check that is right before you send.", code, market.Label())
}
