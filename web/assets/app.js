/* Market Return & Expiry Claim to Company — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the window arithmetic, the disposition rules or the claim states to drift
 * out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * an outlet name, a batch code or a note is whatever the operator typed, and it
 * goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node && node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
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

  /* ---------- state ---------- */

  var state = null;     // last /api/state
  var board = null;     // last /api/board
  var claims = [];      // last /api/claims
  var symbol = "₹";

  function asOf() { return byId("asof").value || undefined; }
  function q(extra) {
    var parts = [];
    var params = Object.assign({ asOf: asOf() }, extra || {});
    Object.keys(params).forEach(function (k) {
      if (params[k] === undefined || params[k] === null || params[k] === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  /* Money arrives as whole minor units. The major-unit string is built by
     integer arithmetic, never by dividing a float. */
  function major(minor) {
    var n = Number(minor) || 0;
    var sign = n < 0 ? "-" : "";
    n = Math.abs(n);
    var whole = Math.floor(n / 100);
    var frac = n % 100;
    return sign + whole.toLocaleString("en-IN") + "." + (frac < 10 ? "0" : "") + frac;
  }
  function money(minor) { return symbol + " " + major(minor); }

  function chip(text, tone) { return el("span", "chip" + (tone ? " " + tone : ""), text); }

  function stateTone(s) {
    if (s === "rejected") return "bad";
    if (s === "credit-note-received") return "ok";
    if (s === "claimed") return "warn";
    return "";
  }
  function windowTone(s) {
    if (s === "closed") return "bad";
    if (s === "unknown" || s === "undatable") return "warn";
    if (s === "in-window" || s === "no-window") return "ok";
    return "";
  }
  function dispTone(s) {
    if (s === "quarantined") return "bad";
    if (s === "destroyed") return "warn";
    if (s === "saleable") return "ok";
    return "";
  }

  function fillSelect(select, options, selected) {
    if (!select) return;
    clear(select);
    options.forEach(function (o) {
      var node = el("option", null, o.label);
      node.value = o.value;            /* always explicit: an option with no value submits its label */
      if (selected !== undefined && o.value === selected) node.selected = true;
      select.appendChild(node);
    });
  }

  function fillList(list, values) {
    if (!list) return;
    clear(list);
    (values || []).forEach(function (v) {
      var node = el("option");
      node.value = v;
      list.appendChild(node);
    });
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    ["today", "returns", "log", "build", "claims", "companies", "data"].forEach(function (t) {
      var panel = byId("panel-" + t);
      if (panel) panel.hidden = t !== name;
    });
    document.querySelectorAll(".tabs button").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name));
    });
    if (name === "build") refreshClaimable();
  }

  /* ---------- today ---------- */

  function renderToday() {
    var s = board.summary;
    var alerts = byId("alerts");
    clear(alerts);
    (s.alerts || []).forEach(function (a) {
      alerts.appendChild(el("p", "alert " + a.level, a.text));
    });

    var money$ = byId("money");
    clear(money$);
    function tile(label, value, sub, tone) {
      var card = el("div", "c" + (tone ? " " + tone : ""));
      card.appendChild(el("div", "l", label));
      card.appendChild(el("div", "n", value));
      if (sub) card.appendChild(el("div", "s", sub));
      money$.appendChild(card);
    }
    tile("Still owed to you", money(s.openMinor), "across claims with no credit note yet", s.openMinor > 0 ? "amber" : "grey");
    tile("Unprovable", money(s.unprovableMinor), s.unprovableCount + " return(s) with no batch or date", s.unprovableCount ? "red" : "grey");
    tile("Window closed", money(s.windowClosedMinor), s.windowClosedCount + " return(s) past the deadline", s.windowClosedCount ? "red" : "grey");
    tile("Window unknown", money(s.windowUnsureMinor), s.windowUnsureCount + " return(s) this tool cannot date", s.windowUnsureCount ? "amber" : "grey");
    tile("Logged, not claimed", money(s.loggedMinor), s.counts.logged + " return(s)", s.counts.logged ? "amber" : "grey");
    tile("Credited so far", money(s.creditedMinor), "credit notes actually received", "green");
    tile("Refused", money(s.rejectedMinor), "value the companies turned down", s.rejectedMinor ? "red" : "grey");
    tile("Quarantined", String(s.quarantinedUnits), s.quarantinedCount + " return(s), " + s.destroyedCount + " disposed of", s.quarantinedCount ? "amber" : "grey");

    var tbody = byId("ageing").querySelector("tbody");
    clear(tbody);
    (s.ageing || []).forEach(function (b) {
      var tr = el("tr");
      tr.appendChild(el("td", null, b.band));
      tr.appendChild(el("td", "num", b.claims));
      tr.appendChild(el("td", "num", money(b.openMinor)));
      tbody.appendChild(tr);
    });

    var note = byId("empty-note");
    if (s.empty) {
      note.textContent = "This register is empty. That is not the same as clear: nothing above says anything about the cartons in your godown, only that nothing has been logged.";
      note.hidden = false;
    } else {
      note.hidden = true;
    }
  }

  /* ---------- return register ---------- */

  function renderBoard() {
    var tbody = byId("board").querySelector("tbody");
    clear(tbody);
    if (!board.rows.length) {
      var tr = el("tr");
      var td = el("td", "empty", "No returns are logged. An empty register is not a clean one.");
      td.colSpan = 9;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    board.rows.forEach(function (row) {
      var r = row.return;
      var tr = el("tr");

      tr.appendChild(el("td", null, row.id));

      var who = el("td");
      who.appendChild(el("span", null, row.companyName));
      who.appendChild(el("span", "sub2", r.outlet + (r.outletCode ? " [" + r.outletCode + "]" : "")));
      who.appendChild(el("span", "sub2", "collected " + r.returnedOn + (row.logLagDays > 0 ? " · logged " + row.logLagDays + " day(s) later" : "")));
      tr.appendChild(who);

      var sku = el("td");
      sku.appendChild(el("span", null, r.sku));
      if (r.batch) {
        sku.appendChild(el("span", "sub2", "batch " + r.batch));
      } else {
        sku.appendChild(chip("NO BATCH", "bad"));
      }
      sku.appendChild(el("span", "sub2", r.qty + " " + r.unit));
      tr.appendChild(sku);

      var date = el("td");
      date.appendChild(el("span", null, r.dateKind === "none-printed" ? "none printed" : r.packDate));
      date.appendChild(el("span", "sub2", r.dateKind));
      tr.appendChild(date);

      var where = el("td");
      where.appendChild(chip(row.disposition.state, dispTone(row.disposition.state)));
      where.appendChild(el("span", "sub2 why", row.disposition.why));
      tr.appendChild(where);

      var win = el("td");
      win.appendChild(chip(row.window.state, windowTone(row.window.state)));
      if (row.window.deadline) win.appendChild(el("span", "sub2", "by " + row.window.deadline));
      if (row.window.state === "closed") win.appendChild(el("span", "sub2", row.window.daysLate + " day(s) late"));
      tr.appendChild(win);

      var st = el("td");
      st.appendChild(chip(row.state, stateTone(row.state)));
      if (row.claimId) st.appendChild(el("span", "sub2", row.claimId + " · " + row.claimDocNo));
      if (row.daysOutstanding > 0) st.appendChild(el("span", "sub2", row.daysOutstanding + " day(s) open"));
      tr.appendChild(st);

      tr.appendChild(el("td", "num", money(row.value.totalMinor)));

      var act = el("td");
      var open = el("button", "btn ghost", "Open");
      open.type = "button";
      open.addEventListener("click", function () { openReturn(row.id); });
      act.appendChild(open);
      tr.appendChild(act);

      tbody.appendChild(tr);
    });
  }

  function openReturn(id) {
    api("GET", "/api/return" + q({ id: id })).then(function (payload) {
      var host = byId("return-detail");
      clear(host);
      var row = payload.row, r = row.return;

      var card = el("div", "detail");
      card.appendChild(el("h3", null, row.id + " · " + r.sku + " · " + r.outlet));

      if (row.disposition.state === "quarantined" || row.disposition.state === "destroyed") {
        var warn = el("div", "quarantine");
        warn.appendChild(el("h4", null, "NOT FOR RESALE — " + row.disposition.state));
        warn.appendChild(el("p", null, row.disposition.why));
        if (row.disposition.blockedWhy) warn.appendChild(el("p", null, row.disposition.blockedWhy));
        card.appendChild(warn);
      }

      var dl = el("dl");
      function kv(k, v) { dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
      kv("Company", row.companyName + " [" + r.company + "]");
      kv("Collected from the outlet on", r.returnedOn);
      kv("Recorded by this tool at", row.recordedAt + (row.logLagDays > 0 ? " — " + row.logLagDays + " day(s) after collection" : ""));
      kv("Batch", r.batch || "NOT RECORDED");
      kv("Printed date", r.dateKind === "none-printed" ? "none printed on the pack" : r.packDate + " (" + r.dateKind + ")");
      kv("Condition when collected", r.condition);
      kv("Reason the outlet gave", r.reason);
      kv("Quantity", r.qty + " " + r.unit);
      kv("Rate per unit", money(row.value.rateMinor));
      kv("Taxable value", money(row.value.taxableMinor));
      kv("Tax at " + row.value.taxRateBp / 100 + "%", money(row.value.taxMinor));
      kv("Total claimed on this line", money(row.value.totalMinor));
      kv("Photograph", r.photoRef || "no reference recorded");
      card.appendChild(dl);

      card.appendChild(el("h4", null, "Can this be proved to the company?"));
      var proof = el("p", "alert " + (row.proof.provable ? "info" : "bad"), row.proof.why);
      card.appendChild(proof);

      card.appendChild(el("h4", null, "The claim window"));
      var v = el("div", "verdict " + row.window.state);
      v.appendChild(el("div", "k", row.window.state + (row.window.deadline ? " · deadline " + row.window.deadline : "")));
      v.appendChild(el("p", null, row.window.why));
      card.appendChild(v);

      card.appendChild(el("h4", null, "Every version of this record"));
      var list = el("ul", "lineage");
      payload.lineage.forEach(function (entry) {
        var li = el("li", entry.id === row.id && !row.superseded ? "live" : null);
        li.appendChild(el("span", "when", entry.recordedAt));
        li.appendChild(el("span", null, " " + entry.id + (entry.supersedes ? " (supersedes " + entry.supersedes + ")" : " (original)")));
        if (entry.reason) li.appendChild(el("div", null, "why: " + entry.reason));
        if (entry.note) li.appendChild(el("div", null, entry.note));
        li.appendChild(el("div", null, entry.return.qty + " " + entry.return.unit + " · " + entry.return.condition + " · batch " + (entry.return.batch || "none")));
        list.appendChild(li);
      });
      card.appendChild(list);

      if (payload.disposal) {
        card.appendChild(el("h4", null, "Disposal"));
        card.appendChild(el("p", null, payload.disposal.disposal.method + " on " + payload.disposal.disposal.doneOn));
      }

      card.appendChild(correctionForm(row));
      if (row.disposition.state === "quarantined") card.appendChild(disposalForm(row));

      host.appendChild(card);
      card.scrollIntoView({ block: "nearest" });
    }).catch(fail);
  }

  function correctionForm(row) {
    var box = el("div");
    box.appendChild(el("h4", null, "Correct this record"));
    box.appendChild(el("p", "hint", "A correction is a new entry. This one stays in the ledger, readable, marked superseded. A correction cannot take stock out of quarantine."));

    var grid = el("div", "row3");
    var qty = el("input"); qty.type = "number"; qty.min = "1"; qty.step = "1"; qty.value = row.return.qty;
    var batch = el("input"); batch.type = "text"; batch.value = row.return.batch;
    var cond = el("select");
    fillSelect(cond, state.conditions, row.return.condition);

    [["Quantity", qty], ["Batch / lot code", batch], ["Condition", cond]].forEach(function (pair) {
      var field = el("div", "field");
      field.appendChild(el("label", null, pair[0]));
      field.appendChild(pair[1]);
      grid.appendChild(field);
    });
    box.appendChild(grid);

    var reasonField = el("div", "field");
    reasonField.appendChild(el("label", null, "Why this correction is being made (required)"));
    var reason = el("input"); reason.type = "text";
    reasonField.appendChild(reason);
    box.appendChild(reasonField);

    var btnrow = el("div", "btnrow");
    var save = el("button", "btn primary", "Record the correction");
    save.type = "button";
    save.addEventListener("click", function () {
      var body = Object.assign({}, row.return, {
        qty: Number(qty.value),
        batch: batch.value.trim(),
        condition: cond.value
      });
      api("POST", "/api/entry", {
        kind: "return", supersedes: row.id, reason: reason.value.trim(), return: body
      }).then(function (saved) {
        flash("Correction recorded as " + saved.id + ". " + row.id + " stays in the ledger.", "ok");
        return reload().then(function () { openReturn(saved.id); });
      }).catch(fail);
    });
    btnrow.appendChild(save);
    box.appendChild(btnrow);
    return box;
  }

  function disposalForm(row) {
    var box = el("div");
    box.appendChild(el("h4", null, "Record what was done with the quarantined stock"));
    var grid = el("div", "row3");
    var method = el("select");
    fillSelect(method, state.methods, "destroyed");
    var when = el("input"); when.type = "date"; when.value = state.today;
    var qty = el("input"); qty.type = "number"; qty.min = "1"; qty.step = "1"; qty.value = row.return.qty;
    [["Method", method], ["Done on", when], ["Quantity", qty]].forEach(function (pair) {
      var field = el("div", "field");
      field.appendChild(el("label", null, pair[0]));
      field.appendChild(pair[1]);
      grid.appendChild(field);
    });
    box.appendChild(grid);

    var grid2 = el("div", "row2");
    var witness = el("input"); witness.type = "text";
    var docref = el("input"); docref.type = "text";
    [["Witnessed by", witness], ["Destruction certificate / gate pass reference", docref]].forEach(function (pair) {
      var field = el("div", "field");
      field.appendChild(el("label", null, pair[0]));
      field.appendChild(pair[1]);
      grid2.appendChild(field);
    });
    box.appendChild(grid2);

    var btnrow = el("div", "btnrow");
    var save = el("button", "btn primary", "Record the disposal");
    save.type = "button";
    save.addEventListener("click", function () {
      api("POST", "/api/entry", {
        kind: "disposal",
        disposal: {
          returnId: row.id, method: method.value, doneOn: when.value,
          qty: Number(qty.value), witness: witness.value.trim(), docRef: docref.value.trim()
        }
      }).then(function (saved) {
        flash("Disposal recorded as " + saved.id + ".", "ok");
        return reload().then(function () { openReturn(row.id); });
      }).catch(fail);
    });
    btnrow.appendChild(save);
    box.appendChild(btnrow);
    return box;
  }

  /* ---------- claims ---------- */

  function renderClaims() {
    var tbody = byId("claims").querySelector("tbody");
    clear(tbody);
    if (!claims.length) {
      var tr = el("tr");
      var td = el("td", "empty", "No claims have been lodged. Nothing is recovered until one is.");
      td.colSpan = 10;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    claims.forEach(function (c) {
      var tr = el("tr");
      var idCell = el("td");
      idCell.appendChild(el("span", null, c.id));
      idCell.appendChild(el("span", "sub2", c.docNo));
      if (c.draft) idCell.appendChild(chip("DRAFT", "draft"));
      tr.appendChild(idCell);
      tr.appendChild(el("td", null, c.companyName));
      tr.appendChild(el("td", null, c.lodgedOn));
      tr.appendChild(el("td", "num", major(c.claimedTotalMinor)));
      tr.appendChild(el("td", "num", major(c.creditedTotalMinor)));
      tr.appendChild(el("td", "num", major(c.rejectedMinor)));
      tr.appendChild(el("td", "num", major(c.openMinor)));
      tr.appendChild(el("td", "num", c.openMinor > 0 ? String(c.daysOutstanding) : "—"));
      var st = el("td");
      st.appendChild(chip(c.state, stateTone(c.state)));
      tr.appendChild(st);
      var act = el("td");
      var open = el("button", "btn ghost", "Open");
      open.type = "button";
      open.addEventListener("click", function () { openClaim(c.id); });
      act.appendChild(open);
      tr.appendChild(act);
      tbody.appendChild(tr);
    });
  }

  function openClaim(id) {
    api("GET", "/api/claim" + q({ id: id })).then(function (c) {
      var host = byId("claim-detail");
      clear(host);
      var card = el("div", "detail");
      var head = el("h3", null, c.id + " · " + c.companyName + " · " + c.docNo);
      card.appendChild(head);
      if (c.draft) card.appendChild(chip("DRAFT — the window was never confirmed", "draft"));

      (c.flags || []).forEach(function (f) {
        card.appendChild(el("p", "alert " + (f.indexOf("OPEN") >= 0 || f.indexOf("OVER") >= 0 || f.indexOf("DRAFT") >= 0 ? "bad" : "warn"), f));
      });

      var dl = el("dl");
      function kv(k, v) { dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
      kv("Lodged with the company on", c.lodgedOn);
      kv("Recorded by this tool at", c.recordedAt);
      kv("Claim window applied", c.window.basis + " · " + c.window.days + " day(s)");
      kv("Read from", c.window.source || "no source named");
      kv("Confirmed against their policy", c.window.confirmed ? "yes" : "NO — this claim is a draft");
      kv("Claimed (taxable + tax)", money(c.claimedTaxableMinor) + " + " + money(c.claimedTaxMinor) + " = " + money(c.claimedTotalMinor));
      kv("Credit notes received", money(c.creditedTotalMinor));
      kv("Value refused", money(c.rejectedMinor));
      kv("Still open", money(c.openMinor) + (c.openMinor > 0 ? " after " + c.daysOutstanding + " day(s) — " + c.ageBand : ""));
      if (c.overCreditedMinor > 0) kv("Over-credited", money(c.overCreditedMinor));
      kv("At risk on the window", money(c.atRiskMinor));
      card.appendChild(dl);

      card.appendChild(el("h4", null, "The returns behind these figures"));
      var table = el("table", "breakdown");
      var thead = el("thead");
      var hrow = el("tr");
      ["Entry", "Outlet / SKU", "Batch", "Printed date", "Qty", "Taxable", "Tax", "Total", "Window"].forEach(function (h) {
        hrow.appendChild(el("th", h === "Qty" || h === "Taxable" || h === "Tax" || h === "Total" ? "num" : null, h));
      });
      thead.appendChild(hrow);
      table.appendChild(thead);
      var tb = el("tbody");
      c.lines.forEach(function (line) {
        var tr = el("tr");
        tr.appendChild(el("td", null, line.returnId));
        var who = el("td");
        who.appendChild(el("span", null, line.return.outlet));
        who.appendChild(el("span", "sub2", line.return.sku));
        tr.appendChild(who);
        tr.appendChild(el("td", null, line.return.batch || "none"));
        tr.appendChild(el("td", null, line.return.dateKind === "none-printed" ? "none" : line.return.packDate));
        tr.appendChild(el("td", "num", line.return.qty));
        tr.appendChild(el("td", "num", major(line.value.taxableMinor)));
        tr.appendChild(el("td", "num", major(line.value.taxMinor)));
        tr.appendChild(el("td", "num", major(line.value.totalMinor)));
        var win = el("td");
        win.appendChild(chip(line.window.state, windowTone(line.window.state)));
        win.appendChild(el("span", "sub2 why", line.window.why));
        tr.appendChild(win);
        tb.appendChild(tr);
      });
      table.appendChild(tb);
      var wrap = el("div", "tablewrap");
      wrap.appendChild(table);
      card.appendChild(wrap);

      card.appendChild(el("h4", null, "What came back"));
      if (!c.settlements.length) {
        card.appendChild(el("p", "alert bad", "Nothing. No credit note and no refusal — this claim is unanswered, not settled."));
      } else {
        var list = el("ul", "lineage");
        c.settlements.forEach(function (s) {
          var li = el("li", s.superseded ? null : "live");
          li.appendChild(el("span", "when", s.recordedAt));
          var text = s.outcome === "credit-note"
            ? " credit note " + s.cnNumber + " dated " + s.cnDate + " for " + money(s.totalMinor) + (s.taxCredit ? " (with tax adjustment)" : " (financial, no tax)")
            : " refused " + money(s.rejected);
          li.appendChild(el("span", null, text + (s.superseded ? " — superseded" : "")));
          if (s.reason) li.appendChild(el("div", null, "reason: " + s.reason));
          list.appendChild(li);
        });
        card.appendChild(list);
      }

      card.appendChild(settlementForm(c));
      card.appendChild(documentButtons(c));
      host.appendChild(card);
      card.scrollIntoView({ block: "nearest" });
    }).catch(fail);
  }

  function settlementForm(c) {
    var box = el("div");
    box.appendChild(el("h4", null, "Record what the company sent back"));
    box.appendChild(el("p", "hint", "Enter the figures exactly as they appear on the company's credit note. This tool never recomputes them from the claim."));

    var outcome = el("select");
    fillSelect(outcome, [
      { value: "credit-note", label: "a credit note" },
      { value: "rejected", label: "a refusal" }
    ], "credit-note");

    var cnNumber = el("input"); cnNumber.type = "text";
    var cnDate = el("input"); cnDate.type = "date"; cnDate.value = state.today;
    var taxable = el("input"); taxable.type = "text"; taxable.inputMode = "decimal"; taxable.placeholder = "0.00";
    var tax = el("input"); tax.type = "text"; tax.inputMode = "decimal"; tax.placeholder = "0.00";
    var rejected = el("input"); rejected.type = "text"; rejected.inputMode = "decimal"; rejected.placeholder = "0.00";
    var taxCredit = el("input"); taxCredit.type = "checkbox"; taxCredit.checked = true;
    var reason = el("input"); reason.type = "text";

    function field(label, node, hint) {
      var f = el("div", "field");
      var l = el("label", null, label);
      if (hint) l.appendChild(el("span", "hint", " " + hint));
      f.appendChild(l);
      f.appendChild(node);
      return f;
    }

    var creditBox = el("div");
    var g1 = el("div", "row3");
    g1.appendChild(field("Their credit-note number", cnNumber));
    g1.appendChild(field("Dated", cnDate));
    var tcField = el("div", "field check");
    var tcLabel = el("label");
    tcLabel.appendChild(taxCredit);
    tcLabel.appendChild(el("span", null, " It carried a tax adjustment (not a financial credit note)"));
    tcField.appendChild(tcLabel);
    g1.appendChild(tcField);
    creditBox.appendChild(g1);
    var g2 = el("div", "row2");
    g2.appendChild(field("Taxable value on their note", taxable, symbol));
    g2.appendChild(field("Tax on their note", tax, symbol));
    creditBox.appendChild(g2);

    var rejectBox = el("div");
    rejectBox.hidden = true;
    var g3 = el("div", "row2");
    g3.appendChild(field("Value they refused", rejected, symbol));
    g3.appendChild(field("Their reason (required)", reason));
    rejectBox.appendChild(g3);

    outcome.addEventListener("change", function () {
      creditBox.hidden = outcome.value !== "credit-note";
      rejectBox.hidden = outcome.value !== "rejected";
    });

    box.appendChild(field("What came back", outcome));
    box.appendChild(creditBox);
    box.appendChild(rejectBox);

    var btnrow = el("div", "btnrow");
    var save = el("button", "btn primary", "Record it");
    save.type = "button";
    save.addEventListener("click", function () {
      var body = { claimId: c.id, outcome: outcome.value };
      var entry = { kind: "settlement", settlement: body };
      if (outcome.value === "credit-note") {
        body.cnNumber = cnNumber.value.trim();
        body.cnDate = cnDate.value;
        body.taxCredit = taxCredit.checked;
        body.taxableMinor = toMinor(taxable.value);
        body.taxMinor = toMinor(tax.value);
      } else {
        body.rejectedMinor = toMinor(rejected.value);
        entry.reason = reason.value.trim();
      }
      api("POST", "/api/entry", entry).then(function (saved) {
        flash("Recorded as " + saved.id + ".", "ok");
        return reload().then(function () { openClaim(c.id); });
      }).catch(fail);
    });
    btnrow.appendChild(save);

    if (!c.withdrawn) {
      var withdraw = el("button", "btn ghost", "Withdraw this claim");
      withdraw.type = "button";
      withdraw.addEventListener("click", function () {
        var why = window.prompt("Why is this claim being withdrawn? The original stays in the ledger with this reason beside it.");
        if (!why) return;
        api("POST", "/api/entry", {
          kind: "claim", supersedes: c.id, reason: why,
          claim: Object.assign({}, { company: c.company, lodgedOn: c.lodgedOn, docNo: c.docNo, returnIds: c.lines.map(function (l) { return l.returnId; }), appliedWindow: c.window, withdrawn: true })
        }).then(function (saved) {
          flash("Claim withdrawn on entry " + saved.id + ". Its returns are back on the register as logged.", "ok");
          return reload().then(function () { clear(byId("claim-detail")); });
        }).catch(fail);
      });
      btnrow.appendChild(withdraw);
    }
    box.appendChild(btnrow);
    return box;
  }

  function documentButtons(c) {
    var box = el("div");
    box.appendChild(el("h4", null, "Print"));
    box.appendChild(el("p", "hint", state.layoutDisclosure));
    var btnrow = el("div", "btnrow");
    [["debit-note", "Debit note / claim"], ["gate-pass", "Gate pass"]].forEach(function (pair) {
      var b = el("button", "btn ghost", pair[1]);
      b.type = "button";
      b.addEventListener("click", function () {
        api("GET", "/api/document" + q({ id: c.id, doc: pair[0] })).then(function (text) {
          var existing = box.querySelector(".doc");
          if (existing) existing.remove();
          box.appendChild(el("pre", "doc", text));
        }).catch(fail);
      });
      btnrow.appendChild(b);
    });
    box.appendChild(btnrow);
    return box;
  }

  /* ---------- build a claim ---------- */

  function refreshClaimable() {
    var code = byId("b-company").value;
    var ready = byId("b-ready").querySelector("tbody");
    var blocked = byId("b-blocked");
    var winBox = byId("b-window");
    clear(ready); clear(blocked); clear(winBox);
    if (!code) {
      blocked.appendChild(el("p", "empty", "Add a principal company first."));
      return;
    }
    var company = (state.companies || []).filter(function (c) { return c.code === code; })[0];
    if (company) {
      var v = el("div", "verdict " + (company.window.confirmed ? "in-window" : "unknown"));
      v.appendChild(el("div", "k", "claim window for " + company.name));
      v.appendChild(el("p", null, company.window.basis === "not-recorded"
        ? "No claim window is recorded for this company. This tool will not guess one, and will not lodge a claim it cannot date. Record the window under Companies & windows."
        : company.window.basis + " · " + company.window.days + " day(s) · read from: " + (company.window.source || "no source named") +
          (company.window.confirmed ? "" : " — NOT CONFIRMED, so claims for this company are blocked and every document would be stamped DRAFT.")));
      winBox.appendChild(v);
    }

    api("GET", "/api/claimable" + q({ company: code })).then(function (payload) {
      (payload.ready || []).forEach(function (row) {
        var tr = el("tr");
        var pick = el("td", "pickcell");
        var box = el("input");
        box.type = "checkbox";
        box.value = row.id;
        box.setAttribute("data-pick", "1");
        box.checked = row.window.state === "in-window" || row.window.state === "no-window";
        pick.appendChild(box);
        tr.appendChild(pick);
        tr.appendChild(el("td", null, row.id));
        var who = el("td");
        who.appendChild(el("span", null, row.return.outlet));
        who.appendChild(el("span", "sub2", row.return.sku + " · " + row.return.qty + " " + row.return.unit));
        tr.appendChild(who);
        tr.appendChild(el("td", null, row.return.batch));
        var win = el("td");
        win.appendChild(chip(row.window.state, windowTone(row.window.state)));
        win.appendChild(el("span", "sub2 why", row.window.why));
        tr.appendChild(win);
        tr.appendChild(el("td", "num", major(row.value.totalMinor)));
        ready.appendChild(tr);
      });
      if (!(payload.ready || []).length) {
        var tr2 = el("tr");
        var td = el("td", "empty", "Nothing of this company's is logged and provable today.");
        td.colSpan = 6;
        tr2.appendChild(td);
        ready.appendChild(tr2);
      }

      if (!(payload.blocked || []).length) {
        blocked.appendChild(el("p", "empty", "Nothing is blocked."));
      } else {
        (payload.blocked || []).forEach(function (row) {
          var p = el("p", "alert bad");
          p.appendChild(el("strong", null, row.id + " · " + row.return.sku + " · " + row.return.outlet + " · " + money(row.value.totalMinor) + " — "));
          p.appendChild(el("span", null, payload.why[row.id] || row.proof.why));
          blocked.appendChild(p);
        });
      }
    }).catch(fail);
  }

  function lodgeClaim() {
    var picked = [];
    byId("b-ready").querySelectorAll("input[data-pick]").forEach(function (box) {
      if (box.checked) picked.push(box.value);
    });
    if (!picked.length) { flash("Tick at least one return to claim for.", "bad"); return; }
    api("POST", "/api/entry", {
      kind: "claim",
      note: byId("b-note").value.trim(),
      claim: {
        company: byId("b-company").value,
        lodgedOn: byId("b-lodged").value,
        docNo: byId("b-docno").value.trim(),
        returnIds: picked
      }
    }).then(function (saved) {
      flash("Claim " + saved.id + " lodged with " + picked.length + " return(s).", "ok");
      byId("b-docno").value = "";
      byId("b-note").value = "";
      return reload().then(function () { showTab("claims"); openClaim(saved.id); });
    }).catch(fail);
  }

  /* ---------- companies ---------- */

  function renderCompanies() {
    var host = byId("company-list");
    clear(host);
    if (!state.companies.length) {
      host.appendChild(el("p", "empty", "No principal company is on this register yet. Nothing can be logged until one is."));
      return;
    }
    state.companies.forEach(function (c) {
      var card = el("div", "companycard");
      var top = el("div", "top");
      top.appendChild(el("span", "name", c.name));
      top.appendChild(el("span", "code", c.code));
      if (!c.window.confirmed) top.appendChild(chip("WINDOW UNCONFIRMED", "draft"));
      card.appendChild(top);
      card.appendChild(el("p", null, c.window.basis === "not-recorded"
        ? "No claim window recorded. This tool cannot say whether any of this company's returns are in time."
        : c.window.basis.replace(/-/g, " ") + (c.window.days ? " · " + c.window.days + " day(s)" : "")));
      card.appendChild(el("p", "src", "read from: " + (c.window.source || "no source named") + (c.window.effectiveFrom ? " · in force from " + c.window.effectiveFrom : "")));
      if (c.taxId) card.appendChild(el("p", "src", "GSTIN/TIN " + c.taxId));
      if (c.desk) card.appendChild(el("p", "src", "claims desk: " + c.desk));
      if (c.notes) card.appendChild(el("p", "src", c.notes));

      var btnrow = el("div", "btnrow");
      var edit = el("button", "btn ghost", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillCompanyForm(c); });
      btnrow.appendChild(edit);
      var del = el("button", "btn ghost", "Remove");
      del.type = "button";
      del.addEventListener("click", function () {
        api("DELETE", "/api/company?code=" + encodeURIComponent(c.code)).then(function () {
          flash(c.code + " removed.", "ok");
          return reload();
        }).catch(fail);
      });
      btnrow.appendChild(del);
      card.appendChild(btnrow);
      host.appendChild(card);
    });
  }

  function fillCompanyForm(c) {
    byId("c-code").value = c ? c.code : "";
    byId("c-name").value = c ? c.name : "";
    byId("c-taxid").value = c ? (c.taxId || "") : "";
    byId("c-desk").value = c ? (c.desk || "") : "";
    byId("c-basis").value = c ? c.window.basis : "not-recorded";
    byId("c-days").value = c ? c.window.days : 0;
    byId("c-source").value = c ? (c.window.source || "") : "";
    byId("c-from").value = c ? (c.window.effectiveFrom || "") : "";
    byId("c-confirmed").checked = c ? !!c.window.confirmed : false;
    byId("c-notes").value = c ? (c.notes || "") : "";
  }

  function saveCompany() {
    api("PUT", "/api/company", {
      code: byId("c-code").value.trim(),
      name: byId("c-name").value.trim(),
      taxId: byId("c-taxid").value.trim(),
      desk: byId("c-desk").value.trim(),
      notes: byId("c-notes").value.trim(),
      window: {
        basis: byId("c-basis").value,
        days: Number(byId("c-days").value) || 0,
        source: byId("c-source").value.trim(),
        effectiveFrom: byId("c-from").value,
        confirmed: byId("c-confirmed").checked
      }
    }).then(function (saved) {
      flash(saved.name + " saved.", "ok");
      fillCompanyForm(null);
      return reload();
    }).catch(fail);
  }

  /* ---------- log a return ---------- */

  /* toMinor parses a typed amount into whole minor units with integer
     arithmetic. The server parses it again and is the authority; this is only
     so the request carries the integer the data model holds. */
  function toMinor(raw) {
    var s = String(raw === undefined || raw === null ? "" : raw).trim().replace(/,/g, "");
    if (s === "") return 0;
    var negative = s.charAt(0) === "-";
    if (negative || s.charAt(0) === "+") s = s.slice(1);
    if (!/^\d*(\.\d{0,2})?$/.test(s)) throw new Error("\"" + raw + "\" is not an amount this tool can hold exactly: use at most two decimal places");
    var parts = s.split(".");
    var whole = parts[0] === "" ? 0 : parseInt(parts[0], 10);
    var frac = parts.length > 1 ? (parts[1] + "00").slice(0, 2) : "00";
    var minor = whole * 100 + parseInt(frac, 10);
    return negative ? -minor : minor;
  }

  function saveReturn() {
    var rate, taxBp;
    try {
      rate = toMinor(byId("r-rate").value);
      taxBp = toMinor(byId("r-tax").value);
    } catch (e) { fail(e); return; }

    api("POST", "/api/entry", {
      kind: "return",
      note: byId("r-note").value.trim(),
      return: {
        company: byId("r-company").value,
        outlet: byId("r-outlet").value.trim(),
        outletCode: byId("r-outlet-code").value.trim(),
        beat: byId("r-beat").value.trim(),
        sku: byId("r-sku").value.trim(),
        skuName: byId("r-sku-name").value.trim(),
        batch: byId("r-batch").value.trim(),
        dateKind: byId("r-datekind").value,
        packDate: byId("r-packdate").value,
        returnedOn: byId("r-returned").value,
        reason: byId("r-reason").value,
        condition: byId("r-condition").value,
        qty: Number(byId("r-qty").value),
        unit: byId("r-unit").value.trim(),
        rateMinor: rate,
        taxRateBp: taxBp,
        photoRef: byId("r-photo").value.trim()
      }
    }).then(function (saved) {
      var proofNote = saved.return.batch ? "" : " It has NO BATCH recorded, so it is unprovable and cannot go on a claim.";
      flash("Logged as " + saved.id + "." + proofNote, saved.return.batch ? "ok" : "bad");
      byId("r-batch").value = "";
      byId("r-sku").value = "";
      byId("r-sku-name").value = "";
      byId("r-qty").value = "1";
      byId("r-note").value = "";
      byId("r-photo").value = "";
      return reload();
    }).catch(fail);
  }

  /* ---------- settings ---------- */

  function renderSettings() {
    byId("s-name").value = state.business.name || "";
    byId("s-taxid").value = state.business.taxId || "";
    byId("s-address").value = state.business.address || "";
    byId("s-currency").value = state.business.currency || "INR";
    var limit = state.business.creditNoteLimit || {};
    byId("s-cn-days").value = limit.days || 0;
    byId("s-cn-source").value = limit.source || "";
    byId("s-cn-confirmed").checked = !!limit.confirmed;
    byId("data-file-note").textContent =
      "One JSON file at " + state.dataFile + ", written with owner-only permissions and replaced atomically. " +
      "It holds your outlets, batches, claim values and the note of where each photograph is kept. No photograph is ever read or copied by this tool, and nothing in the file is sent anywhere. Back it up by copying that one file.";
    byId("layout-note").textContent = state.layoutDisclosure;
  }

  function saveSettings() {
    api("PUT", "/api/settings", {
      name: byId("s-name").value.trim(),
      taxId: byId("s-taxid").value.trim(),
      address: byId("s-address").value.trim(),
      place: "",
      currency: byId("s-currency").value,
      creditNoteLimit: {
        days: Number(byId("s-cn-days").value) || 0,
        source: byId("s-cn-source").value.trim(),
        confirmed: byId("s-cn-confirmed").checked
      }
    }).then(function (payload) {
      state = payload;
      symbol = state.business.currency === "PHP" ? "₱" : "₹";
      flash("Settings saved.", "ok");
      return reload();
    }).catch(fail);
  }

  /* ---------- load ---------- */

  function reload() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      symbol = state.business.currency === "PHP" ? "₱" : "₹";
      byId("data-file").textContent = state.dataFile.split("/").pop();
      byId("data-file").title = state.dataFile;
      byId("r-rate-sym").textContent = symbol;

      var codes = state.companies.map(function (c) { return { value: c.code, label: c.name + " [" + c.code + "]" }; });
      var keepR = byId("r-company").value, keepB = byId("b-company").value;
      fillSelect(byId("r-company"), codes, keepR);
      fillSelect(byId("b-company"), codes, keepB);
      fillSelect(byId("r-condition"), state.conditions, byId("r-condition").value || "expired");
      fillSelect(byId("r-reason"), state.reasons, byId("r-reason").value || "expired");
      fillSelect(byId("r-datekind"), state.dateKinds, byId("r-datekind").value || "expiry");
      fillSelect(byId("c-basis"), state.bases, byId("c-basis").value || "not-recorded");
      fillList(byId("outlets"), state.outlets);
      fillList(byId("skus"), state.skus);
      fillList(byId("beats"), state.beats);

      if (!byId("r-returned").value) byId("r-returned").value = state.today;
      if (!byId("b-lodged").value) byId("b-lodged").value = state.today;

      renderCompanies();
      renderSettings();

      var query = q();
      byId("x-returns").href = "/api/returns.csv" + query;
      byId("x-claims").href = "/api/claims.csv" + query;

      return Promise.all([
        api("GET", "/api/board" + query),
        api("GET", "/api/claims" + query)
      ]);
    }).then(function (payloads) {
      board = payloads[0];
      claims = payloads[1].claims || [];
      renderToday();
      renderBoard();
      renderClaims();
      if (!byId("panel-build").hidden) refreshClaimable();
    });
  }

  /* ---------- theme ---------- */

  function wireTheme() {
    var root = document.documentElement;
    function stored() { try { return localStorage.getItem("omsme-theme"); } catch (e) { return null; } }
    function current() {
      var t = root.getAttribute("data-theme");
      if (t) return t;
      return (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) ? "dark" : "light";
    }
    function paint(b) {
      if (!b) return;
      var dark = current() === "dark";
      b.textContent = dark ? "☀ Light" : "☾ Dark";
      b.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
    }
    var button = document.querySelector("[data-themer]");
    if (!button) return;
    paint(button);
    button.addEventListener("click", function () {
      var next = current() === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      try { localStorage.setItem("omsme-theme", next); } catch (e) { /* private mode */ }
      paint(button);
    });
    if (window.matchMedia) {
      window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function () {
        if (!stored()) paint(button);
      });
    }
  }

  /* ---------- wire up ---------- */

  document.querySelectorAll(".tabs button").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
  });
  byId("asof").addEventListener("change", function () { reload().catch(fail); });
  byId("asof-reset").addEventListener("click", function () {
    byId("asof").value = "";
    reload().catch(fail);
  });
  byId("r-save").addEventListener("click", saveReturn);
  byId("c-save").addEventListener("click", saveCompany);
  byId("c-clear").addEventListener("click", function () { fillCompanyForm(null); });
  byId("s-save").addEventListener("click", saveSettings);
  byId("b-company").addEventListener("change", refreshClaimable);
  byId("b-lodge").addEventListener("click", lodgeClaim);
  byId("load-example").addEventListener("click", function () {
    api("POST", "/api/example").then(function () {
      flash("The worked example is loaded. Every name, code and figure in it is made up.", "ok");
      return reload();
    }).catch(fail);
  });

  wireTheme();
  reload().catch(fail);
})();
