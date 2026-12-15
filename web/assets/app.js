/* Trainee Placement & Retention Outcome Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the retention rule, the verification rule or the salary arithmetic to
 * drift out of step with the one that is tested. In particular the percentages
 * are computed in Go, in integers, and printed here as they arrive.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a trainee's name, an employer and a note are whatever somebody typed, and
 * they go into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null) return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  // fillSelect keeps the current choice only if it is still one of the options.
  // Setting a select to a value it does not have leaves it on no option at all,
  // which on the batch picker would silently change "the whole centre" into
  // "the trainees with no batch recorded" — a different question with a
  // different answer.
  function fillSelect(select, options, keepValue) {
    var previous = keepValue ? select.value : null;
    var stillThere = false;
    clear(select);
    options.forEach(function (pair) {
      var option = document.createElement("option");
      option.value = pair[0];
      option.textContent = pair[1];
      select.appendChild(option);
      if (pair[0] === previous) stillThere = true;
    });
    if (stillThere) select.value = previous;
  }

  function orDash(value) { return value === "" || value === undefined || value === null ? "—" : String(value); }

  /* ---------- state the page keeps ---------- */

  var state = null;     // the last /api/state payload
  var board = null;     // the last /api/board payload

  function currentCohort() {
    var select = byId("cohort");
    return select && select.value !== "\u0000" ? select.value : null;
  }

  function scope(extra) {
    var params = {};
    var cohort = currentCohort();
    // No cohort parameter at all means the whole centre; an empty one means the
    // trainees with no batch recorded, which is a different question.
    if (cohort !== null) params.cohort = cohort;
    var asOf = byId("asof").value;
    if (asOf) params.asOf = asOf;
    if (extra) Object.keys(extra).forEach(function (key) { params[key] = extra[key]; });
    return params;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "checkins") loadCheckIns().catch(fail);
    if (name === "trainee") loadTrainee().catch(fail);
    if (name === "report") drawReport();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the outcome board ---------- */

  var RETENTION_TONE = {
    "retained": "green",
    "left": "red",
    "unreachable": "amber",
    "check-due": "amber",
    "window-open": "tool",
    "not-placed": ""
  };

  function count(host, tone, number, label) {
    var box = el("div", "c" + (tone ? " " + tone : ""));
    box.appendChild(el("div", "n", number));
    box.appendChild(el("div", "l", label));
    host.appendChild(box);
  }

  function rate(host, label, tenths, known, denominator) {
    var box = el("div", "rate");
    box.appendChild(el("div", "k", label));
    if (known) {
      box.appendChild(el("div", "v", formatTenths(tenths)));
    } else {
      box.appendChild(el("div", "v none", "no figure — the count it would be out of is empty"));
    }
    box.appendChild(el("div", "d", denominator));
    host.appendChild(box);
  }

  // The percentage arrives from Go as tenths of a per cent. Printing it is the
  // only arithmetic this file does.
  function formatTenths(tenths) {
    var sign = tenths < 0 ? "-" : "";
    var abs = Math.abs(tenths);
    return sign + Math.floor(abs / 10) + "." + (abs % 10) + "%";
  }

  function drawBoard() {
    var host = byId("board-headline");
    clear(host);
    var headline = el("div", "headline");
    headline.appendChild(el("p", "k", "As at " + board.asOf + " · " +
      (board.wholeCentre ? "every batch" : "batch " + (board.cohort || "with no batch recorded"))));
    headline.appendChild(el("p", "v", board.headline));
    host.appendChild(headline);

    var counts = byId("board-counts");
    clear(counts);
    count(counts, "grey", board.trainees, "trainees");
    count(counts, "tool", board.verified, "placements verified");
    count(counts, board.unverified ? "amber" : "grey", board.unverified, "placements unverified");
    count(counts, "grey", board.notJoined, "offered, never joined");
    count(counts, "green", board.retained, "retained at the mark");
    count(counts, board.left ? "red" : "grey", board.left, "left before the mark");
    count(counts, board.unreachable ? "amber" : "grey", board.unreachable, "no response");
    count(counts, board.checkDue ? "amber" : "grey", board.checkDue, "never checked");
    count(counts, "grey", board.windowOpen, "window still open");

    var rates = byId("board-rates");
    clear(rates);
    var grid = el("div", "rates");
    rate(grid, "Placed, of everyone on this board", board.placedTenths, board.placedKnown,
      board.joined + " joined, out of " + board.trainees + " trainees");
    rate(grid, "Verified placements, of everyone", board.verifiedTenths, board.verifiedKnown,
      board.verified + " with an offer letter or employer confirmation on file, out of " + board.trainees +
      " trainees. The " + board.unverified + " unverified are not in this figure.");
    rate(grid, "Retained at the " + board.windowMonths + "-month mark", board.retainedTenths, board.retainedKnown,
      board.retained + " retained, out of " + board.windowClosed + " whose window has closed — which includes the " +
      board.unreachable + " with no response and the " + board.checkDue +
      " never checked. Not reaching somebody can never improve this figure.");
    rates.appendChild(grid);

    var notes = byId("board-notes");
    clear(notes);
    var list = el("ul", "notes");
    board.notes.forEach(function (note, index) {
      var item = el("li", index === board.notes.length - 1 ? "plain" : null, note);
      list.appendChild(item);
    });
    notes.appendChild(list);

    var salary = byId("board-salary");
    clear(salary);
    var facts = el("dl", "facts");
    function fact(key, value) {
      var box = el("div");
      box.appendChild(el("dt", null, key));
      box.appendChild(el("dd", null, value));
      facts.appendChild(box);
    }
    fact("Salaries recorded", board.salariesRecorded + " of " + board.joined + " placements");
    fact("Not recorded", board.salariesMissing + " — counted as missing, never as nought");
    if (board.salaryKnown) {
      fact("Median monthly", board.currency + " " + formatMinor(board.medianMinor));
      fact("Mean monthly", board.currency + " " + formatMinor(board.meanMinor) + " (rounded to the nearest " +
        board.minorUnitName.replace(/s$/, "") + ", half away from zero)");
      fact("Stored as", board.medianMinor + " " + board.minorUnitName + " — whole minor units, never a decimal fraction");
    } else {
      fact("Median and mean", "no salary has been recorded, so there is no figure");
    }
    salary.appendChild(facts);

    drawBoardTable();
  }

  // Minor units are integers. Formatting them is string work, not division.
  function formatMinor(minor) {
    var sign = minor < 0 ? "-" : "";
    var abs = Math.abs(minor);
    var major = Math.floor(abs / 100);
    var rest = abs % 100;
    return sign + major + "." + (rest < 10 ? "0" + rest : rest);
  }

  function drawBoardTable() {
    var body = byId("board-table").querySelector("tbody");
    clear(body);
    byId("board-empty").hidden = board.rows.length > 0;
    byId("board-table").hidden = board.rows.length === 0;

    board.rows.forEach(function (row) {
      var tr = document.createElement("tr");
      if (row.retention === "left") tr.className = "bad";
      else if (row.retention === "unreachable" || row.retention === "check-due" || (row.placement === "joined" && !row.verified)) tr.className = "warn";

      var who = el("td", "who2");
      who.appendChild(el("span", "nm", row.name || "(no enrolment entry)"));
      who.appendChild(el("span", "sub2", row.traineeId + (row.qualification ? " · " + row.qualification : "")));
      tr.appendChild(who);

      var placement = el("td");
      placement.appendChild(el("span", "chip " + (row.placement === "joined" ? "green" : row.placement === "not-joined" ? "red" : ""), row.placement));
      if (row.employer) placement.appendChild(el("span", "sub2", row.employer));
      tr.appendChild(placement);

      var evidence = el("td");
      evidence.appendChild(el("span", "chip " + (row.verified ? "green" : "amber"),
        row.placement === "joined" ? (row.verified ? "verified" : "unverified") : "n/a"));
      if (row.evidenceKinds.length) evidence.appendChild(el("span", "sub2", row.evidenceKinds.join(" + ")));
      tr.appendChild(evidence);

      tr.appendChild(el("td", null, row.placement === "joined" ? row.relevance : "—"));
      tr.appendChild(el("td", "mono", orDash(row.joinedOn)));
      tr.appendChild(el("td", "mono", orDash(row.markOn)));

      var retention = el("td");
      retention.appendChild(el("span", "chip " + (RETENTION_TONE[row.retention] || ""), row.retention));
      if (row.employerChangedInWindow) retention.appendChild(el("span", "sub2", "changed employer in the window"));
      if (row.retainedThenLeft) retention.appendChild(el("span", "sub2", "left after the mark"));
      tr.appendChild(retention);

      var tally = el("td", "mono", row.checkInsSent + " sent");
      tally.appendChild(el("span", "sub2", row.checkInsPrepared + " prepared"));
      tr.appendChild(tally);

      var acts = el("td", "acts");
      var open = el("button", null, "Open");
      open.type = "button";
      open.addEventListener("click", function () {
        byId("trainee-pick").value = row.traineeId;
        show("trainee");
      });
      acts.appendChild(open);
      tr.appendChild(acts);

      body.appendChild(tr);
    });
  }

  function loadBoard() {
    return api("GET", "api/board" + query(scope())).then(function (fresh) {
      board = fresh;
      drawBoard();
      return fresh;
    });
  }

  /* ---------- one trainee ---------- */

  var KIND_LABEL = {
    "enrolled": "Enrolled",
    "offer": "Offer",
    "joined": "Joined",
    "not-joined": "Did not join",
    "employer-changed": "Changed employer",
    "exited": "Left the job",
    "evidence": "Evidence attached",
    "check-in-prepared": "Check-in prepared",
    "check-in-sent": "Check-in marked sent",
    "check-in-outcome": "Check-in outcome"
  };

  function verdict(host, tone, label, value, basis) {
    var box = el("div", "verdict " + (tone || ""));
    box.appendChild(el("p", "k", label));
    box.appendChild(el("p", "v", value));
    box.appendChild(el("p", "basis", basis));
    host.appendChild(box);
  }

  function drawTrainee(payload) {
    var host = byId("trainee-body");
    clear(host);
    var row = payload.outcome;

    verdict(host, row.placement === "joined" ? "green" : row.placement === "not-joined" ? "red" : "amber",
      "Placement", row.placement, row.placementBasis);
    verdict(host, row.placement !== "joined" ? "" : (row.verified ? "green" : "amber"),
      "Evidence", row.placement === "joined" ? (row.verified ? "verified" : "unverified") : "not applicable",
      row.verificationBasis);
    verdict(host, RETENTION_TONE[row.retention] || "",
      "At the " + row.windowMonths + "-month mark", row.retention, row.retentionBasis);
    if (row.employerChangedInWindow) {
      verdict(host, "amber", "Employer changed inside the window", row.employer, row.employerChangeNote);
    }

    var facts = el("dl", "facts");
    function fact(key, value) {
      var box = el("div");
      box.appendChild(el("dt", null, key));
      box.appendChild(el("dd", null, value));
      facts.appendChild(box);
    }
    fact("Trainee id", row.traineeId);
    fact("Batch", orDash(row.cohort));
    fact("Qualification", orDash(row.qualification));
    fact("Employer", orDash(row.employer));
    fact("Role", orDash(row.role));
    fact("Role fit", row.relevance);
    fact("Offer dated", orDash(row.offerOn));
    fact("Joined", orDash(row.joinedOn));
    fact("Three-month mark", orDash(row.markOn));
    fact("Salary", row.hasSalary
      ? (board ? board.currency + " " + formatMinor(row.salaryMinor) + " (" + row.salaryMinor + " " + board.minorUnitName + ")"
               : formatMinor(row.salaryMinor))
      : "not recorded");
    fact("Check-ins prepared", row.checkInsPrepared);
    fact("Check-ins marked sent", row.checkInsSent);
    host.appendChild(facts);

    if (payload.due) {
      host.appendChild(el("h3", "sub", "A check-in is due"));
      host.appendChild(checkInCard(payload.due));
    }

    host.appendChild(el("h3", "sub", "Every entry recorded about this trainee"));
    var note = el("p", "hint", "Entries are never edited or removed. A superseded entry is shown struck through with the correction that replaced it. The second date on each entry is when this tool recorded it, which is this machine's clock.");
    host.appendChild(note);

    var list = el("ul", "ledger");
    payload.timeline.forEach(function (entry) {
      var item = el("li", entry.live ? null : "dead");
      var top = el("div", "top");
      top.appendChild(el("span", "seq", "#" + entry.seq));
      top.appendChild(el("span", "kind", KIND_LABEL[entry.kind] || entry.kind));
      if (entry.onDate) top.appendChild(el("span", "mono", entry.onDate));
      if (!entry.live) top.appendChild(el("span", "chip red", "superseded by #" + entry.supersededBy));
      if (entry.supersedes) top.appendChild(el("span", "chip tool", "corrects #" + entry.supersedes));
      item.appendChild(top);

      var detail = [];
      if (entry.name) detail.push(entry.name);
      if (entry.mobile) detail.push(entry.mobile);
      if (entry.qualification) detail.push(entry.qualification);
      if (entry.cohort) detail.push("batch " + entry.cohort);
      if (entry.employer) detail.push(entry.employer);
      if (entry.role) detail.push(entry.role);
      if (entry.salaryMinor) detail.push(entry.salaryMinor + " minor units");
      if (entry.relevance) detail.push("role " + entry.relevance);
      if (entry.evidence) detail.push(entry.evidence);
      if (entry.reference) detail.push("kept at " + entry.reference);
      if (entry.channel) detail.push("by " + entry.channel);
      if (entry.outcome) detail.push("answer: " + entry.outcome);
      if (entry.note) detail.push(entry.note);
      if (detail.length) item.appendChild(el("p", "detail", detail.join(" · ")));

      var lag = entry.recordedDaysAfter;
      var stamp = el("span", "stamp" + (lag > 30 ? " lagging" : ""),
        "recorded " + String(entry.recordedAt).slice(0, 10) +
        (lag > 0 ? " — " + lag + " days after the date it gives" : lag < 0 ? " — before the date it gives" : " — the same day"));
      item.appendChild(stamp);
      list.appendChild(item);
    });
    host.appendChild(list);
  }

  function loadTrainee() {
    var id = byId("trainee-pick").value;
    if (!id) {
      clear(byId("trainee-body"));
      byId("trainee-body").appendChild(el("p", "empty", "No trainee is on the register yet."));
      return Promise.resolve(null);
    }
    var params = { id: id };
    var asOf = byId("asof").value;
    if (asOf) params.asOf = asOf;
    return api("GET", "api/trainee" + query(params)).then(drawTrainee);
  }

  byId("trainee-pick").addEventListener("change", function () { loadTrainee().catch(fail); });

  /* ---------- retention check-ins ---------- */

  function checkInCard(due) {
    var card = el("div", "ci" + (due.overdue ? " overdue" : ""));
    var top = el("div", "top");
    top.appendChild(el("span", "nm", due.name || due.traineeId));
    top.appendChild(el("span", "chip " + (RETENTION_TONE[due.retention] || ""), due.retention));
    top.appendChild(el("span", "mono", "mark " + due.markOn));
    top.appendChild(el("span", "sub2", due.daysToMark >= 0
      ? due.daysToMark + " days to the mark"
      : (-due.daysToMark) + " days past the mark"));
    card.appendChild(top);
    card.appendChild(el("p", "linknote", (due.employer ? due.employer + " · " : "") + "joined " + due.joinedOn));
    card.appendChild(el("p", "basis", due.retentionBasis));

    card.appendChild(el("p", "msg", due.message));
    card.appendChild(el("p", "linknote" + (due.whatsAppLink ? "" : " bad"), due.linkNote));

    var row = el("div", "btnrow");
    if (due.whatsAppLink) {
      var wa = el("a", "btn ghost", "Open in WhatsApp");
      wa.href = due.whatsAppLink;
      wa.target = "_blank";
      wa.rel = "noopener noreferrer";
      row.appendChild(wa);
      var sms = el("a", "btn ghost", "Open in SMS");
      sms.href = due.smsLink;
      row.appendChild(sms);
    }
    row.appendChild(actionButton("Mark prepared", "btn ghost", {
      kind: "check-in-prepared", traineeId: due.traineeId, channel: "whatsapp", onDate: today()
    }));
    row.appendChild(actionButton("I sent it", "btn primary", {
      kind: "check-in-sent", traineeId: due.traineeId, channel: "whatsapp", onDate: today()
    }));
    card.appendChild(row);

    var answers = el("div", "btnrow");
    answers.appendChild(actionButton("They are still working", "btn ghost", {
      kind: "check-in-outcome", traineeId: due.traineeId, outcome: "working", onDate: today()
    }));
    answers.appendChild(actionButton("They have left", "btn ghost", {
      kind: "check-in-outcome", traineeId: due.traineeId, outcome: "left", onDate: today()
    }));
    answers.appendChild(actionButton("No response", "btn ghost", {
      kind: "check-in-outcome", traineeId: due.traineeId, outcome: "unreachable", onDate: today()
    }));
    card.appendChild(answers);

    var tally = el("p", "tally");
    tally.appendChild(document.createTextNode(due.prepared + " prepared · " + due.sent + " marked sent"));
    if (due.unsent > 0) {
      tally.appendChild(document.createTextNode(" · "));
      tally.appendChild(el("b", null, due.unsent + " prepared and not sent"));
    }
    card.appendChild(tally);
    return card;
  }

  function today() {
    return state && state.today ? state.today : "";
  }

  function actionButton(label, className, entry) {
    var button = el("button", className, label);
    button.type = "button";
    button.addEventListener("click", function () {
      button.disabled = true;
      api("POST", "api/entry" + query(scope()), entry)
        .then(function (payload) {
          flash("Entry #" + payload.entry.seq + " appended. Nothing was sent by this tool.", "ok");
          return refresh();
        })
        .catch(fail)
        .then(function () { button.disabled = false; });
    });
    return button;
  }

  function loadCheckIns() {
    return api("GET", "api/check-ins" + query(scope())).then(function (payload) {
      var counts = byId("checkin-counts");
      clear(counts);
      count(counts, "grey", payload.due.length, "check-ins due");
      count(counts, "tool", payload.prepared, "prepared");
      count(counts, payload.prepared > payload.sent ? "amber" : "green", payload.sent, "marked sent");
      count(counts, payload.prepared - payload.sent ? "amber" : "grey", payload.prepared - payload.sent, "prepared, not sent");

      var host = byId("checkin-body");
      clear(host);
      byId("checkin-empty").hidden = payload.due.length > 0;
      payload.due.forEach(function (due) { host.appendChild(checkInCard(due)); });
      return payload;
    });
  }

  /* ---------- the report tab ---------- */

  function drawReport() {
    var warning = byId("layout-warning");
    clear(warning);
    warning.appendChild(el("strong", null, "This layout is this tool's own. "));
    warning.appendChild(document.createTextNode(state ? state.layoutNotice : ""));
    byId("report-link").href = "api/report.csv" + query(scope());
    if (state) byId("report-link").setAttribute("download", state.reportFile);

    var summary = byId("report-summary");
    clear(summary);
    var list = el("ul", "notes");
    [
      "The provider, centre, market and the date the board was taken.",
      "The retention window used, in months, and that it runs from the joining date.",
      "Trainees, placements, placements verified and placements unverified.",
      "Retained, left before the mark, no response, and never checked — as four separate counts.",
      "The retained percentage, and a cell naming exactly what its denominator contains.",
      "Every disclosure note from the board, so the file cannot be read without them."
    ].forEach(function (line) { list.appendChild(el("li", "plain", line)); });
    summary.appendChild(list);

    var host = byId("report-columns");
    clear(host);
    if (!state || !state.reportColumns) return;
    var grid = el("div", "cols2");
    state.reportColumns.forEach(function (name) { grid.appendChild(el("div", null, name)); });
    host.appendChild(grid);
  }

  /* ---------- record an entry ---------- */

  var FIELDS = {
    "enrolled":          { show: ["f-enrolled", "f-enrolled2"], date: "Date training was completed, if you record it (optional)",
                           help: "Enrol the trainee first. Everything else is recorded against the id you give here, and this tool refuses an entry for an id it has never seen rather than filing it where nobody will find it." },
    "offer":             { show: ["f-employer", "f-salary"], date: "Date on the offer letter",
                           help: "An offer is not a placement. It becomes one when you record the day the trainee actually started." },
    "joined":            { show: ["f-employer"], date: "The day the trainee actually started work",
                           help: "This is the date the retention window is counted from — never the offer date. Leave the employer empty to use the one on the offer." },
    "not-joined":        { show: [], date: "The day you learned they would not be joining",
                           help: "An offer that was not taken up stays on the register and is counted as an offer, not as a placement." },
    "employer-changed":  { show: ["f-employer"], date: "The day they changed employer",
                           help: "A change inside the window is flagged on the board: the trainee may be in work at the mark but not with the employer who made the placement." },
    "exited":            { show: [], date: "The day they left the job",
                           help: "A leaving date before the mark means not retained. A leaving date on or after it means they were in work at the mark and left afterwards, and the board says so." },
    "evidence":          { show: ["f-evidence"], date: "Date on the document",
                           help: "An offer letter or the employer's confirmation is what moves a placement from unverified to verified. Nothing is uploaded: record where you keep the document." },
    "check-in-prepared": { show: ["f-channel"], date: "The day you prepared it",
                           help: "Preparing a message is not sending it, and this tool never counts it as sent." },
    "check-in-sent":     { show: ["f-channel"], date: "The day you sent it",
                           help: "Only you can honestly record this, because only you sent it." },
    "check-in-outcome":  { show: ["f-outcome"], date: "The day they answered, or the day you gave up reaching them",
                           help: "No response is its own outcome. It is never recorded as a retention and it stays in the denominator of the retained percentage." }
  };

  var ALL_FIELD_GROUPS = ["f-enrolled", "f-enrolled2", "f-employer", "f-salary", "f-evidence", "f-channel", "f-outcome"];

  function syncEntryForm() {
    var kind = byId("e-kind").value;
    var spec = FIELDS[kind] || { show: [], date: "Date it happened", help: "" };
    ALL_FIELD_GROUPS.forEach(function (id) {
      byId(id).hidden = spec.show.indexOf(id) < 0;
    });
    byId("l-ondate").textContent = spec.date;
    byId("entry-help").textContent = spec.help;
    byId("f-trainee-pick").hidden = kind === "enrolled";
    if (state) {
      var market = null;
      state.markets.forEach(function (m) { if (m.code === state.settings.market) market = m; });
      if (market) {
        byId("h-salary").textContent = "in whole " + market.currency + ", e.g. 12500.50 — stored as whole " + market.minorUnitName;
      }
    }
  }

  byId("e-kind").addEventListener("change", syncEntryForm);
  byId("e-trainee-pick").addEventListener("change", function () {
    if (this.value) byId("e-trainee").value = this.value;
  });

  byId("entry-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var kind = byId("e-kind").value;
    var entry = { kind: kind, traineeId: byId("e-trainee").value.trim() };
    var onDate = byId("e-ondate").value;
    if (onDate) entry.onDate = onDate;
    var note = byId("e-note").value.trim();
    if (note) entry.note = note;
    var supersedes = byId("e-supersedes").value;
    if (supersedes) entry.supersedes = Number(supersedes);

    if (kind === "enrolled") {
      entry.name = byId("e-name").value.trim();
      entry.mobile = byId("e-mobile").value.trim();
      entry.qualification = byId("e-qual").value.trim();
      entry.cohort = byId("e-cohort").value.trim();
    }
    if (kind === "offer" || kind === "joined" || kind === "employer-changed") {
      entry.employer = byId("e-employer").value.trim();
      entry.role = byId("e-role").value.trim();
    }
    if (kind === "offer") {
      var salary = byId("e-salary").value.trim();
      if (salary) entry.salaryMajor = salary;
      entry.relevance = byId("e-relevance").value;
    }
    if (kind === "evidence") {
      entry.evidence = byId("e-evidence").value;
      entry.reference = byId("e-reference").value.trim();
    }
    if (kind === "check-in-prepared" || kind === "check-in-sent") entry.channel = byId("e-channel").value;
    if (kind === "check-in-outcome") entry.outcome = byId("e-outcome").value;

    api("POST", "api/entry" + query(scope()), entry)
      .then(function (payload) {
        flash("Entry #" + payload.entry.seq + " appended. It cannot be edited or removed; a correction is a new entry naming this one.", "ok");
        byId("e-supersedes").value = "";
        byId("e-note").value = "";
        return refresh();
      })
      .catch(fail);
  });

  byId("entry-form").addEventListener("reset", function () {
    window.setTimeout(syncEntryForm, 0);
  });

  /* ---------- settings ---------- */

  function drawSettings() {
    byId("s-provider").value = state.settings.providerName || "";
    byId("s-centre").value = state.settings.centreName || "";
    byId("s-market").value = state.settings.market;
    byId("s-window").value = state.settings.retentionWindowMonths;
    byId("s-lead").value = state.settings.checkInLeadDays;
    byId("data-file").textContent = state.dataFile.split("/").pop();
    byId("data-file-full").textContent = state.dataFile;
    var host = byId("entry-count");
    clear(host);
    host.appendChild(el("p", "hint", state.entries + " entries are in the register."));
  }

  byId("settings-save").addEventListener("click", function () {
    api("PUT", "api/settings", {
      providerName: byId("s-provider").value.trim(),
      centreName: byId("s-centre").value.trim(),
      market: byId("s-market").value,
      retentionWindowMonths: Number(byId("s-window").value),
      checkInLeadDays: Number(byId("s-lead").value)
    })
      .then(function (fresh) {
        state = fresh;
        drawSettings();
        flash("Settings saved. Every mark and every count on the board has been worked out again.", "ok");
        return refresh(true);
      })
      .catch(fail);
  });

  /* ---------- wiring ---------- */

  function drawPickers() {
    var cohorts = [["\u0000", "The whole centre"]];
    state.cohorts.forEach(function (cohort) {
      cohorts.push([cohort, cohort || "— no batch recorded —"]);
    });
    fillSelect(byId("cohort"), cohorts, true);

    var trainees = [];
    state.trainees.forEach(function (trainee) {
      trainees.push([trainee.id, trainee.id + " · " + (trainee.name || "(no name)") +
        (trainee.cohort ? " · " + trainee.cohort : "")]);
    });
    fillSelect(byId("trainee-pick"), trainees.length ? trainees : [["", "— nobody is on the register yet —"]], true);
    fillSelect(byId("e-trainee-pick"), [["", "— pick one —"]].concat(trainees), true);
  }

  function refresh(settingsOnly) {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      drawPickers();
      drawSettings();
      syncEntryForm();
      if (settingsOnly === true) return loadBoard();
      return loadBoard().then(function () {
        if (!byId("panel-checkins").hidden) return loadCheckIns();
        if (!byId("panel-trainee").hidden) return loadTrainee();
        if (!byId("panel-report").hidden) drawReport();
        return null;
      });
    });
  }

  byId("cohort").addEventListener("change", function () {
    loadBoard().catch(fail);
    if (!byId("panel-checkins").hidden) loadCheckIns().catch(fail);
    if (!byId("panel-report").hidden) drawReport();
  });

  byId("asof").addEventListener("change", function () {
    loadBoard().catch(fail);
    if (!byId("panel-checkins").hidden) loadCheckIns().catch(fail);
    if (!byId("panel-trainee").hidden) loadTrainee().catch(fail);
    if (!byId("panel-report").hidden) drawReport();
  });

  api("GET", "api/state")
    .then(function (fresh) {
      state = fresh;
      byId("asof").value = fresh.today;
      byId("e-ondate").value = fresh.today;
      fillSelect(byId("e-kind"), fresh.kinds.map(function (kind) {
        return [kind, KIND_LABEL[kind] || kind];
      }));
      fillSelect(byId("s-market"), fresh.markets.map(function (market) {
        return [market.code, market.label];
      }));
      return refresh();
    })
    .catch(function (err) {
      flash("The tool could not be reached: " + (err.message || err), "bad");
    });
})();
