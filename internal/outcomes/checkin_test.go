package outcomes

import (
	"net/url"
	"strings"
	"testing"
)

// A prepared message is a link. Nothing is sent, and nothing counts as sent
// until the person who sent it says so.
func TestPreparedIsNotSent(t *testing.T) {
	r := newRegister(t, 3)
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")
	appendOK(t, r, Event{Kind: KindCheckInPrepared, TraineeID: "T1", Channel: ChannelWhatsApp,
		OnDate: MustParseDate("2026-04-16")})

	due := r.DueCheckIns("BATCH-A", false, MustParseDate("2026-04-20"))
	if len(due) != 1 {
		t.Fatalf("%d check-ins due, want 1", len(due))
	}
	if due[0].Prepared != 1 || due[0].Sent != 0 || due[0].Unsent != 1 {
		t.Errorf("prepared=%d sent=%d unsent=%d, want 1/0/1", due[0].Prepared, due[0].Sent, due[0].Unsent)
	}

	board := r.Assemble("BATCH-A", false, MustParseDate("2026-04-20"))
	if board.CheckInsPrepared != 1 || board.CheckInsSent != 0 {
		t.Errorf("board prepared=%d sent=%d, want 1/0", board.CheckInsPrepared, board.CheckInsSent)
	}
	if board.Retained != 0 || board.CheckDue != 1 {
		t.Error("preparing a message does not make anybody retained")
	}
	if !strings.Contains(strings.Join(board.Notes, " "), "prepared") {
		t.Errorf("the gap between prepared and sent must be disclosed: %v", board.Notes)
	}

	appendOK(t, r, Event{Kind: KindCheckInSent, TraineeID: "T1", Channel: ChannelWhatsApp,
		OnDate: MustParseDate("2026-04-16")})
	board = r.Assemble("BATCH-A", false, MustParseDate("2026-04-20"))
	if board.CheckInsSent != 1 {
		t.Errorf("sent = %d after the provider marked it sent", board.CheckInsSent)
	}
	// Sent still is not answered.
	if board.CheckDue != 1 || board.Retained != 0 {
		t.Error("a sent message with no answer is still an unanswered check-in")
	}
}

func TestDueListOrdersOverdueFirst(t *testing.T) {
	r := newRegister(t, 3)
	// Overdue: the mark was 2026-04-15.
	enrol(t, r, "LATE", "Asha Devi", "BATCH-A")
	offer(t, r, "LATE", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "LATE", "2026-01-15")
	// Due soon: the mark is 2026-04-25, inside the seven-day lead.
	enrol(t, r, "SOON", "Ravi Kumar", "BATCH-A")
	offer(t, r, "SOON", "Metro Tailors", "Operator", "2026-01-10", 1100000, RelevanceRelated)
	join(t, r, "SOON", "2026-01-25")
	// Not yet: the mark is 2026-08-01, well outside the lead.
	enrol(t, r, "LATER", "Sunita Bai", "BATCH-A")
	offer(t, r, "LATER", "City Mall", "Attendant", "2026-04-20", 900000, RelevanceUnrelated)
	join(t, r, "LATER", "2026-05-01")
	// Settled: confirmed working after the mark, nothing left to ask.
	enrol(t, r, "DONE", "Geeta Rani", "BATCH-A")
	offer(t, r, "DONE", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "DONE", "2026-01-15")
	checkIn(t, r, "DONE", OutcomeWorking, "2026-04-16")

	due := r.DueCheckIns("BATCH-A", false, MustParseDate("2026-04-20"))
	var ids []string
	for _, d := range due {
		ids = append(ids, d.TraineeID)
	}
	if len(ids) != 2 || ids[0] != "LATE" || ids[1] != "SOON" {
		t.Fatalf("due list = %v, want [LATE SOON]", ids)
	}
	if !due[0].Overdue || due[1].Overdue {
		t.Errorf("overdue flags = %v / %v", due[0].Overdue, due[1].Overdue)
	}

	// An unreachable trainee stays on the list: the answer is to try again.
	checkIn(t, r, "LATE", OutcomeUnreachable, "2026-04-20")
	due = r.DueCheckIns("BATCH-A", false, MustParseDate("2026-04-21"))
	if len(due) != 2 || due[0].TraineeID != "LATE" || due[0].Retention != RetentionUnreachable {
		t.Errorf("an unreachable trainee should stay on the due list, got %+v", due)
	}
}

func TestLinksArePreparedNeverCalled(t *testing.T) {
	r := newRegister(t, 3)
	r.Settings.CentreName = "Nirman Skill Centre"
	enrol(t, r, "T1", "Asha Devi", "BATCH-A")
	offer(t, r, "T1", "Shree Garments", "Operator", "2026-01-02", 1250000, RelevanceRelated)
	join(t, r, "T1", "2026-01-15")

	due := r.DueCheckIns("BATCH-A", false, MustParseDate("2026-04-20"))[0]
	if !strings.HasPrefix(due.WhatsAppLink, "https://wa.me/919876543210?text=") {
		t.Errorf("whatsapp link = %q", due.WhatsAppLink)
	}
	if !strings.HasPrefix(due.SMSLink, "sms:+919876543210?body=") {
		t.Errorf("sms link = %q", due.SMSLink)
	}
	if !strings.Contains(due.LinkNote, "+91 was added") {
		t.Errorf("the tool must say it completed the number: %q", due.LinkNote)
	}

	// The message says who is asking and about what, and carries no salary.
	for _, want := range []string{"Asha", "Nirman Skill Centre", "Shree Garments", "2026-01-15", "still working"} {
		if !strings.Contains(due.Message, want) {
			t.Errorf("the message does not mention %q: %s", want, due.Message)
		}
	}
	if strings.Contains(due.Message, "12500") || strings.Contains(due.Message, "1250000") {
		t.Errorf("a check-in message must not carry the salary: %s", due.Message)
	}

	// The message in the link is the message that is shown.
	parsed, err := url.Parse(due.WhatsAppLink)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Query().Get("text"); got != due.Message {
		t.Errorf("the link carries a different message than the one shown:\n link %q\n shown %q", got, due.Message)
	}
}

func TestMobileNumberHandling(t *testing.T) {
	cases := []struct {
		name     string
		mobile   string
		market   Market
		want     string
		wantNote string
	}{
		{"national form, India", "9876543210", India, "919876543210", "+91 was added"},
		{"leading zero dropped", "09876543210", India, "919876543210", "+91 was added"},
		{"already international", "+91 98765 43210", India, "919876543210", "used as it stands"},
		{"Philippine national form", "09171234567", Philippines, "639171234567", "+63 was added"},
		{"already has the code", "639171234567", Philippines, "639171234567", "already begins with"},
		{"punctuation", "(0987) 654-3210", India, "919876543210", "+91 was added"},
		{"nothing recorded", "", India, "", "No mobile number is recorded"},
		{"far too short", "12345", India, "", "too short"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			whatsApp, sms, note := Links(tc.mobile, "hello", tc.market)
			if tc.want == "" {
				if whatsApp != "" || sms != "" {
					t.Errorf("a number this tool cannot use must produce no link, got %q / %q", whatsApp, sms)
				}
			} else {
				if whatsApp != "https://wa.me/"+tc.want+"?text=hello" {
					t.Errorf("whatsapp = %q, want the number %s", whatsApp, tc.want)
				}
				if sms != "sms:+"+tc.want+"?body=hello" {
					t.Errorf("sms = %q", sms)
				}
			}
			if !strings.Contains(note, tc.wantNote) {
				t.Errorf("note = %q, want it to mention %q", note, tc.wantNote)
			}
		})
	}
}

func TestCheckInMessageWithoutAName(t *testing.T) {
	r := New()
	r.Settings = r.Settings.Normalise()
	trainee := &Trainee{ID: "T1", JoinedOn: MustParseDate("2026-01-15"), Employer: "Shree Garments"}
	row := Assess(trainee, MustParseDate("2026-04-20"), 3)
	message := CheckInMessage(trainee, row, r.Settings)
	if strings.Contains(message, "Hello ,") {
		t.Errorf("a missing name must not leave a hole in the message: %q", message)
	}
	if !strings.HasPrefix(message, "Hello, ") {
		t.Errorf("message = %q", message)
	}
}
