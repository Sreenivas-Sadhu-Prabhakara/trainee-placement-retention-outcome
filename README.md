# Trainee Placement &amp; Retention Outcome Tracker

An append-only register of trainee placements and three-month retention outcomes for skilling providers in **India** and the **Philippines**, built so the numbers can be defended rather than flattered.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. No document is ever uploaded. Nothing is ever sent anywhere.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for micro and small businesses. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/trainee-placement-retention-outcome/>

## What it does

A skilling provider has to prove placements, and the proof is scattered across call logs, a placement officer's WhatsApp thread, a photographed offer letter and a spreadsheet nobody has opened since the batch closed. The three-month retention check — the part the scheme actually asks about — is routinely never done, because by then the batch is over and the numbers have changed.

That produces a figure with no working behind it, and one that only ever rounds in one direction: the trainee nobody could reach stays in the placed column, the offer letter that never arrived is counted anyway, and the tailoring graduate placed as a security guard is counted as placed in trade. This tool records the same facts and refuses each of those resolutions.

- **An append-only register.** Enrolment, offer, joining, employer change, exit, evidence, check-in prepared, check-in sent, check-in outcome — one entry each. There is no edit path and no delete path in the tool or in its API. A correction is a new entry naming the one it supersedes; both stay in the file, the old one visibly marked, and every count is derived by replaying the entries. No stored total exists to drift away from them.
- **Placements verified by evidence.** A placement with no offer letter and no employer confirmation is shown as **unverified** and kept out of the headline figure. Attaching the evidence is what moves it. An offer letter alone is reported as showing an offer, not attendance.
- **The three-month mark counted from the joining date**, never from the offer date, with month ends clamped (joined 30 November → mark 28 February, or the 29th in a leap year).
- **Check-ins prepared, not sent.** A `wa.me` or `sms:` link to tap on your own phone. *Prepared* and *sent* are separate counts and nothing is ever shown as sent because it was prepared.
- **Honest dashboards.** Every verdict carries the dates it was reached from. Every board discloses what it could not confirm.

### The one thing this tool will not do

**An unanswered retention check-in is not a retention.** "No response" is its own count on every board and in every export, it is never folded into retained, and it is never dropped from the denominator of the retained percentage — because dropping it would let a provider raise their retention rate by failing to reach people. The tests assert that adding an unreachable trainee moves the percentage **down**, never up, and the same for a trainee whose window closed with nothing recorded.

The retention states, each reported with its basis:

| State | What it means |
| --- | --- |
| Window still open | The mark has not arrived. Nothing counts as retained before it, even if a check-in last month found them working. |
| Retained at the mark | A check-in dated **on or after** the mark confirmed they were still working — or a recorded leaving date falls on or after the mark, so they were in work when it passed. |
| Left before the mark | A leaving date or check-in answer before the mark. A "they have left" answer dated after the mark with **no** leaving date counts here too: it is not known whether they were there at the mark, and the figure is not flattered by what is not known. |
| No response — unreachable | A check-in on or after the mark got no answer. |
| Check-in due — not checked | The mark has passed and nothing is recorded. Not checked is not retained. |
| Not placed | No joining date, so no window started. Not counted in the retention figures either way. |

### The awkward cases it handles on purpose

- **Changed employer inside the window** — retained, flagged, and reported as its own count, because whether your scheme counts it is the scheme's business.
- **Placed in a role unrelated to the qualification** — a placement; whether it is a placement *in the trade* is recorded separately as related / unrelated / not assessed, and the split is reported.
- **Offered and never joined** — counted as an offer, not a placement; starts no window.
- **Confirmed working the day before the mark** — not retention at the mark; the check stays due.
- **A placement with no salary** — counted as missing, never as nought.
- **An empty batch** — no percentages at all, not percentages of nought.

## Who it's for

NSDC and PMKVY training partners and centres in India, and TESDA-registered training centres in the Philippines — anyone with a placement mandate who has to report outcomes for a batch, and anyone who has been asked to show their working.

## The bodies and instruments it names

Only real ones, by their real names, and **no figures we could not stand behind**.

| What the tool records | Named body or instrument | What the tool does **not** do |
| --- | --- | --- |
| Placement and retention outcomes for scheme reporting, India | **NSDC** (National Skill Development Corporation) and schemes such as **PMKVY** (Pradhan Mantri Kaushal Vikas Yojana) under the **Ministry of Skill Development and Entrepreneurship** | Encodes no required placement rate, retention period, reporting format or deadline — all are set by the scheme guidelines in force |
| The qualification a trainee trained for, as text | **National Skills Qualifications Framework (NSQF)** and its **Qualification Packs / National Occupational Standards (QP/NOS)** | Ships no qualification catalogue; the QP/NOS code is text in your own records |
| TVET outcome reporting, Philippines | **TESDA** (Technical Education and Skills Development Authority), created by the **Technical Education and Skills Development Act of 1994, Republic Act No. 7796** | Encodes no TESDA reporting threshold, format or rate |
| The retention window | **This tool's own default of three months**, as a setting | Does not assert that any scheme requires three months |
| Completing a mobile number typed without a country code | ITU country calling codes **+91** (India) and **+63** (Philippines) | Does not assume it guessed right — it says what it added, beside the link |

## Scheme-ready reports: read this before you file anything

> **The export's column layout is this tool's own working layout. It is not a prescribed reporting format and it is not a copy of one.**

We did not have the current prescribed field layout for NSDC placement reporting in India, or for TESDA outcome reporting in the Philippines, and we did not invent one: a CSV that looks like an official return but is not is worse than a plainly unofficial one, because somebody will file it.

So the layout is stated as this tool's own in the interface, in this README, on the explainer page, and **on the first line of the exported file itself**. It lives in exactly one source file, `internal/outcomes/report.go`, so mapping it onto the format your scheme actually prescribes is one edit in one place. **Check it against the reporting requirements in force for your scheme before you submit anything built from it.**

The export carries every trainee on the board — the unplaced, the unverified and the unreachable included — one row each with the basis for every verdict beside it, and a summary block naming exactly what the retained percentage's denominator contains. There is no filter and there will not be one.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o trainee-placement-retention-outcome .
./trainee-placement-retention-outcome

# or run it straight from the source directory
go run .

# choose a different port or data file
./trainee-placement-retention-outcome -addr 127.0.0.1:20281 -data ~/batch-outcomes.json
```

Then open <http://127.0.0.1:20281/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:20281` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./trainee-placement-retention-outcome-data.json` | Path to the local data file. |

Run the tests with `go test ./...`. Gates: `gofmt -l .` empty, `go vet ./...`, `go test ./...`.

Start under **Settings &amp; data** by naming your centre and choosing your market and retention window. Then enrol a trainee under **Record an entry**, and record the offer and the joining date.

## Money and arithmetic

Salaries are **integer minor units** — paise in India, centavos in the Philippines — never a binary float. ₹12,500.50 is stored as `1250050`; the unit is named in the data model, the API, the interface and every CSV column heading. An amount typed with three decimal places is refused rather than silently rounded. Means round **half away from zero** in integers. Percentages are computed as tenths of a per cent in integers, so the figure on the board, the figure in the export and the figure in a test are the same number.

## Where your data is stored, and who can read it

One JSON file at the path given by `-data`, printed when the tool starts and shown in the interface. It holds **trainees' names, mobile numbers, employers, roles and salaries** — personal data about real people, and employment data about them.

- It is written with **owner-only permissions (mode 600)** and written atomically: a temporary file in the same directory, then renamed into place, so an interrupted write cannot corrupt what you already had.
- **Who can read it:** the operating-system account that runs this tool; anyone with administrator or root rights on that machine; and anyone holding a copy of the file or of your backups. Nobody else, and nothing over a network. Back it up by copying that one file, and treat the copy exactly as you treat the file.
- **No trainee's name or id is printed to the terminal, written to a log, or put in the name of an exported file.** The export is always `placement-outcome-report.csv` whoever is in it. Its *contents* carry names, employers and salaries, because a report without them is no use — so the downloaded file is personal data and belongs wherever you keep personal data.
- **No document is uploaded or stored.** Evidence carries a reference to where you keep the offer letter or the employer's confirmation. The tool never reads it, copies it or sends it anywhere.
- **No outbound network call of any kind.** No account, no telemetry, no analytics, no update check, no third-party script or font, no connection to any scheme portal. The `wa.me` and `sms:` links are strings for you to tap; the tool does not open them and does not know whether you did.

## Tranche payments are a different tool's job

Milestone and tranche reconciliation against a scheme's payment terms is not done here, and the placement evidence this register holds is an input to it. This tool produces the outcomes; the companion tool reconciles the tranches:

<https://sreenivas-sadhu-prabhakara.github.io/skilling-scheme-batch-milestone-payment/>

## Scope and accuracy — what it does NOT do

- **It states no threshold.** No required placement rate, no minimum retention percentage, no tranche split, no reporting deadline and no form number appears anywhere in it. Those are set by the guidelines of the scheme you are under, and they change.
- **It does not make anybody compliant, certified or eligible**, and it never says so. It has no connection to NSDC, the Skill India system, TESDA or anything else.
- **It knows only what you typed in.** A trainee you did not enter cannot appear; a date typed wrongly stays wrong. An empty board is not a clean one, and the tool says that in words rather than showing a reassuring nought.
- **It holds no qualification catalogue, no fee table and no cost model.**
- **It does not claim to be tamper-evident.** The register is append-only in the tool's own code paths; anybody who can edit the data file can edit the data file. There is no hash chain here, so that phrase is not used.
- **The report layout is this tool's own** — see above.

Confirm the reporting format, the retention period and any required rate with the scheme you report under — your NSDC or MSDE scheme guidelines in India, your TESDA requirements in the Philippines — before you act on anything here.

MIT licensed.
