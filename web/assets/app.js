/* CMP-08 Composition Filer — the local interface.
 *
 * Every rule lives in the Go package behind /api; this file reads the answers
 * and draws them. Amounts travel as decimal-rupee strings and are only ever
 * re-grouped as text here, never parsed into floating point.
 *
 * Everything is built with createElement and textContent, never innerHTML. */
(function () {
  "use strict";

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
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* "1234567.89" -> "₹12,34,567.89", by string grouping only. */
  function inr(amount) {
    var s = String(amount || "0.00");
    var neg = s.charAt(0) === "-";
    if (neg) s = s.slice(1);
    var parts = s.split(".");
    var whole = parts[0], frac = (parts[1] || "00");
    if (whole.length > 3) {
      var head = whole.slice(0, -3), tail = whole.slice(-3), groups = [];
      while (head.length > 2) { groups.unshift(head.slice(-2)); head = head.slice(0, -2); }
      if (head) groups.unshift(head);
      whole = groups.join(",") + "," + tail;
    }
    return (neg ? "-" : "") + "₹" + whole + "." + frac;
  }
  /* "0.5" -> 50 basis points; refuses anything but plain decimals. */
  function pctToBP(raw) {
    var s = String(raw).trim();
    if (!/^\d+(\.\d{1,2})?$/.test(s)) throw new Error("\"" + raw + "\" is not a percentage such as 1 or 0.5");
    var p = s.split(".");
    return parseInt(p[0], 10) * 100 + parseInt(((p[1] || "") + "00").slice(0, 2), 10);
  }
  function bpToPct(bp) {
    var whole = Math.floor(bp / 100), frac = bp % 100;
    if (!frac) return String(whole);
    return whole + "." + (frac < 10 ? "0" + frac : String(frac)).replace(/0$/, "");
  }
  /* Drop ".00" for input boxes, keep the exact text otherwise. */
  function plain(amount) { var s = String(amount || ""); return s === "0.00" ? "" : s.replace(/\.00$/, ""); }
  function longDate(iso) {
    if (!iso) return "";
    var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
    var p = iso.split("-");
    return parseInt(p[2], 10) + " " + months[parseInt(p[1], 10) - 1] + " " + p[0];
  }

  var STATUS = {
    "not-entered": ["Nothing entered", "amber"],
    "open": ["Quarter running", "grey"],
    "due": ["Due", "amber"],
    "overdue": ["Overdue", "red"],
    "filed": ["Filed on time", "green"],
    "filed-late": ["Filed late", "amber"]
  };
  function chip(status) {
    var s = STATUS[status] || [status, "grey"];
    return el("span", "chip " + s[1], s[0]);
  }

  var state = null;
  var report = null;

  function fy() { return byId("fy").value; }
  function asOf() { return byId("asof").value; }
  function qs(extra) {
    var q = "?fy=" + encodeURIComponent(fy());
    if (asOf()) q += "&asOf=" + encodeURIComponent(asOf());
    return q + (extra || "");
  }

  /* ---------- state: business, params, year list ---------- */

  function renderState() {
    byId("data-file").textContent = state.dataFile;
    var b = state.business;
    byId("b-name").value = b.name || "";
    byId("b-gstin").value = b.gstin || "";
    var cat = byId("b-category");
    clear(cat);
    state.categories.forEach(function (c) {
      var o = el("option", null, c.label);
      o.value = c.code;
      o.title = c.basis;
      cat.appendChild(o);
    });
    cat.value = b.category;
    byId("b-special").checked = !!b.specialState;

    var p = state.params;
    byId("p-rate").value = bpToPct(p.rateBP);
    byId("p-limit").value = plain(p.limit);
    byId("p-exempt").checked = !!p.includeExempt;
    byId("p-watch").value = p.watchPct;
    byId("p-near").value = p.nearPct;
    byId("p-interest").value = bpToPct(p.interestBP);
    byId("p-cmpday").value = p.cmp08DueDay;
    byId("p-g4month").value = p.gstr4DueMonth;
    byId("p-g4day").value = p.gstr4DueDay;
    byId("p-g4oldmonth").value = p.gstr4OldDueMonth;
    byId("p-g4oldday").value = p.gstr4OldDueDay;
    byId("p-fee").value = plain(p.lateFeePerDay);
    byId("p-feecap").value = plain(p.lateFeeCap);
    byId("p-feenil").value = plain(p.lateFeePerDayNil);
    byId("p-feecapnil").value = plain(p.lateFeeCapNil);

    var select = byId("fy"), keep = select.value || state.currentFY;
    var start = parseInt(state.currentFY, 10), years = {};
    for (var y = start + 1; y >= start - 3; y--) years[y + "-" + String((y + 1) % 100).padStart(2, "0")] = true;
    state.years.forEach(function (k) { years[k] = true; });
    clear(select);
    Object.keys(years).sort().reverse().forEach(function (k) {
      var o = el("option", null, "FY " + k + (k === state.currentFY ? " (current)" : ""));
      o.value = k;
      select.appendChild(o);
    });
    select.value = keep;
  }

  function loadState() {
    return api("GET", "api/state").then(function (s) { state = s; renderState(); });
  }

  /* ---------- the year report ---------- */

  function loadReport() {
    return api("GET", "api/report" + qs()).then(function (r) { report = r; renderReport(); });
  }

  function renderReport() {
    renderCap(report.cap);
    renderYearForm(report.input);
    renderQuarters();
    renderGSTR4(report.gstr4);
  }

  function count(label, value, tone) {
    var c = el("div", "c" + (tone ? " " + tone : ""));
    c.appendChild(el("div", "n", value));
    c.appendChild(el("div", "l", label));
    return c;
  }

  function renderCap(cap) {
    var tone = { ok: "green", watch: "amber", near: "amber", crossed: "red" }[cap.level];
    var shown = Math.min(cap.pctBP, 10000) / 100;
    var bar = byId("cap-bar");
    bar.style.width = shown + "%";
    bar.className = tone;
    byId("cap-meter").setAttribute("aria-label", "Turnover so far is " + (cap.pctBP / 100).toFixed(1) + "% of the cap");
    var counts = byId("cap-counts");
    clear(counts);
    counts.appendChild(count("Turnover this year", inr(cap.yearToDate), tone));
    counts.appendChild(count("Cap", inr(cap.limit)));
    counts.appendChild(count("Headroom left", inr(cap.headroom), tone));
    counts.appendChild(count("Year at this pace", cap.projected === "0.00" ? "—" : inr(cap.projected),
      { ok: "green", watch: "amber", near: "amber", crossed: "red", "": "" }[cap.projectedLevel || ""]));
    var list = byId("cap-messages");
    clear(list);
    cap.messages.forEach(function (m) { list.appendChild(el("li", cap.level === "crossed" || !cap.eligibleByPreceding ? "bad" : "warn", m)); });
    if (!cap.messages.length) list.appendChild(el("li", "ok", "Comfortably inside the cap so far."));
  }

  function renderYearForm(input) {
    byId("y-preceding").value = plain(input.preceding);
    byId("y-other").value = plain(input.other);
    byId("y-gstr4").value = input.gstr4FiledOn || "";
  }

  var QFIELDS = [
    ["taxable", "Taxable sales", "everything you sold that is not exempt, without app sales on which the app pays the GST"],
    ["exempt", "Exempt sales", "loose grain, fresh produce, milk and the like"]
  ];
  /* Left empty, these mean "not said", which is not the same as 0. */
  var SPLITFIELDS = [
    ["servicesTaxable", "Services in the taxable sales", "part of the figure above"],
    ["servicesExempt", "Services in the exempt sales", "part of the figure above"],
    ["ecoServices", "App sales on which the app pays the GST", "services only, such as restaurant orders on a food app; not in the figures above. Goods sold through an app stay in taxable sales"]
  ];
  var RCFIELDS = [
    ["rcValue", "Value of purchases under reverse charge"],
    ["rcIgst", "IGST on them"], ["rcCgst", "CGST on them"], ["rcSgst", "SGST / UTGST on them"], ["rcCess", "Cess on them"]
  ];

  function moneyField(id, label, hint, value) {
    var f = el("div", "field");
    var l = el("label", null, label + " ");
    l.htmlFor = id;
    if (hint) l.appendChild(el("span", "hint", hint));
    f.appendChild(l);
    var box = el("div", "inp has-pre");
    box.appendChild(el("span", "pre", "₹"));
    var input = el("input");
    input.type = "text";
    input.inputMode = "decimal";
    input.id = id;
    input.value = plain(value);
    box.appendChild(input);
    f.appendChild(box);
    return f;
  }

  /* On a phone each row is stacked, so every cell carries its column's name. */
  function labelCells(table) {
    var heads = table.tHead.rows[0].cells;
    Array.prototype.forEach.call(table.tBodies[0].rows, function (tr) {
      Array.prototype.forEach.call(tr.cells, function (td, i) { if (i && td.colSpan === 1) td.setAttribute("data-label", heads[i].textContent); });
    });
  }

  function returnTable(lines, totalToPay) {
    var t = el("table", "breakdown cmp");
    var head = el("tr");
    ["", "Value", "IGST", "CGST", "SGST/UTGST", "Cess"].forEach(function (h, i) { head.appendChild(el("th", i ? "num" : null, h)); });
    var thead = el("thead");
    thead.appendChild(head);
    t.appendChild(thead);
    var body = el("tbody");
    function row(label, r, cls) {
      var tr = el("tr", cls);
      tr.appendChild(el("td", null, label));
      [r.value, r.igst, r.cgst, r.sgst, r.cess].forEach(function (v) { tr.appendChild(el("td", "num", v === undefined ? "" : inr(v))); });
      body.appendChild(tr);
    }
    lines.forEach(function (l) { row(l.line + (/\)$/.test(l.line) ? " " : ". ") + l.description, l, l.line === "3" ? "sub" : null); });
    if (totalToPay !== undefined) {
      var total = el("tr", "total");
      total.appendChild(el("td", null, "Total to pay"));
      var cell = el("td", "num", inr(totalToPay));
      cell.colSpan = 5;
      total.appendChild(cell);
      body.appendChild(total);
    }
    t.appendChild(body);
    labelCells(t);
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    wrap.appendChild(t);
    return wrap;
  }

  function renderQuarters() {
    var holder = byId("quarters");
    clear(holder);
    report.quarters.forEach(function (c, idx) {
      var q = idx + 1, input = report.input.quarters[idx];
      var card = el("article", "quarter");
      var h = el("h3", null, "Q" + q + " · " + c.period + " ");
      h.appendChild(chip(c.status));
      card.appendChild(h);
      card.appendChild(el("p", "due", "Due " + longDate(c.dueDate) +
        (c.daysLate ? " · " + c.daysLate + " day" + (c.daysLate === 1 ? "" : "s") + " late" : "")));

      var form = el("form", "qform");
      var row = el("div", "row3");
      QFIELDS.forEach(function (f) { row.appendChild(moneyField("q" + q + "-" + f[0], f[1], f[2], input[f[0]])); });
      var paid = el("div", "field");
      var pl = el("label", null, "Filed and paid on ");
      pl.htmlFor = "q" + q + "-paidOn";
      paid.appendChild(pl);
      var pbox = el("div", "inp"), pin = el("input");
      pin.type = "date";
      pin.id = "q" + q + "-paidOn";
      pin.value = input.paidOn || "";
      pbox.appendChild(pin);
      paid.appendChild(pbox);
      row.appendChild(paid);
      form.appendChild(row);

      var split = el("details", "rc");
      if (state.business.category === "restaurant" || SPLITFIELDS.some(function (f) { return input[f[0]] !== undefined; })) split.open = true;
      split.appendChild(el("summary", null, "Services, and sales through an app that pays the GST (separate lines from 1 November 2026)"));
      var splitrow = el("div", "row3");
      SPLITFIELDS.forEach(function (f) {
        var field = moneyField("q" + q + "-" + f[0], f[1], f[2], input[f[0]]);
        if (input[f[0]] === "0.00") field.querySelector("input").value = "0";
        splitrow.appendChild(field);
      });
      split.appendChild(splitrow);
      form.appendChild(split);

      var rc = el("details", "rc");
      if (input.rcValue !== "0.00") rc.open = true;
      rc.appendChild(el("summary", null, "Purchases under reverse charge (rare for a kirana)"));
      var rcrow = el("div", "row3");
      RCFIELDS.forEach(function (f) { rcrow.appendChild(moneyField("q" + q + "-" + f[0], f[1], null, input[f[0]])); });
      rc.appendChild(rcrow);
      form.appendChild(rc);

      var buttons = el("div", "btnrow");
      var save = el("button", "btn primary", "Save Q" + q);
      save.type = "submit";
      buttons.appendChild(save);
      var dl = el("a", "btn ghost", "Download CMP-08 (JSON)");
      dl.href = "api/cmp08.json" + qs("&q=" + q);
      dl.setAttribute("download", "");
      buttons.appendChild(dl);
      form.appendChild(buttons);
      form.addEventListener("submit", function (e) { e.preventDefault(); saveQuarter(q); });
      card.appendChild(form);

      card.appendChild(returnTable(c.lines, c.totalToPay));
      card.appendChild(el("p", "workings", "Workings: tax base " + inr(c.taxBase) + " × " + c.compositionRate +
        " = CGST " + inr(c.cgstBeforeRounding) + " + SGST " + inr(c.sgstBeforeRounding) +
        ", each rounded to the rupee (CGST Act s. 170)."));
      c.notes.forEach(function (n) { card.appendChild(el("p", "qnote", n)); });
      holder.appendChild(card);
    });
  }

  /* A first look at an amount before it goes to the tool, which checks it
     again: digits, Indian or plain commas, at most two decimal places. */
  function money(id, label) {
    var v = byId(id).value.trim();
    if (!/^(₹\s*)?[\d,]*(\.\d{1,2})?$/.test(v)) throw new Error(label + ": \"" + v + "\" is not an amount in rupees, such as 1,23,456.50");
    return v || "0";
  }

  function saveQuarter(q) {
    var body = { fy: fy(), q: q, quarter: {} };
    try {
      QFIELDS.concat(RCFIELDS).forEach(function (f) { body.quarter[f[0]] = money("q" + q + "-" + f[0], "Q" + q + " " + f[1].toLowerCase()); });
      SPLITFIELDS.forEach(function (f) {
        var id = "q" + q + "-" + f[0];
        if (byId(id).value.trim()) body.quarter[f[0]] = money(id, "Q" + q + " " + f[1].toLowerCase());
      });
    } catch (err) { fail(err); return; }
    body.quarter.paidOn = byId("q" + q + "-paidOn").value;
    api("PUT", "api/quarter", body).then(function () {
      flash("Saved Q" + q + " of FY " + fy() + ".", "ok");
      return loadReport();
    }).catch(fail);
  }

  function renderGSTR4(g) {
    var box = byId("gstr4");
    clear(box);
    var h = el("p", "due", "Due " + longDate(g.dueDate) + " ");
    h.appendChild(chip(g.status));
    if (g.nilReturn) h.appendChild(el("span", "chip grey", "Nil return"));
    box.appendChild(h);
    g.warnings.forEach(function (w) { box.appendChild(el("p", "qnote", w)); });

    box.appendChild(el("h3", "sub", "Summary of self-assessed liability, as per your CMP-08s"));
    var t = el("table", "breakdown");
    var thead = el("thead"), hr = el("tr");
    ["Quarter", "Outward value", "Reverse-charge value", "Tax (all heads)", "Interest"].forEach(function (x, i) { hr.appendChild(el("th", i ? "num" : null, x)); });
    thead.appendChild(hr);
    t.appendChild(thead);
    var tb = el("tbody");
    g.selfAssessedLiabilityAsPerCMP08.concat([g.selfAssessedLiabilityTotal]).forEach(function (r, i, all) {
      var tr = el("tr", i === all.length - 1 ? "total" : null);
      tr.appendChild(el("td", null, r.period));
      tr.appendChild(el("td", "num", inr(r.outwardValueInclExempt)));
      tr.appendChild(el("td", "num", inr(r.inwardReverseChargeValue)));
      tr.appendChild(el("td", "num", headsText(r.taxPaid)));
      tr.appendChild(el("td", "num", headsText(r.interestPaid)));
      tb.appendChild(tr);
    });
    t.appendChild(tb);
    labelCells(t);
    var w1 = el("div", "tablewrap");
    w1.tabIndex = 0;
    w1.appendChild(t);
    box.appendChild(w1);

    if (g.table5Lines) {
      box.appendChild(el("h3", "sub", "Table 5, the year's totals on the lines in force from 1 November 2026"));
      box.appendChild(returnTable(g.table5Lines));
    }

    box.appendChild(el("h3", "sub", "Rate-wise outward supplies"));
    var rt = el("table", "breakdown");
    var rh = el("tr");
    ["Rate", "Taxable value", "CGST", "SGST/UTGST"].forEach(function (x, i) { rh.appendChild(el("th", i ? "num" : null, x)); });
    var rhead = el("thead");
    rhead.appendChild(rh);
    rt.appendChild(rhead);
    var rb = el("tbody");
    g.rateWiseOutwardSupplies.forEach(function (r) {
      var tr = el("tr");
      tr.appendChild(el("td", null, r.rate));
      [r.taxableValue, r.cgst, r.sgst].forEach(function (v) { tr.appendChild(el("td", "num", inr(v))); });
      rb.appendChild(tr);
    });
    rt.appendChild(rb);
    labelCells(rt);
    var w2 = el("div", "tablewrap");
    w2.tabIndex = 0;
    w2.appendChild(rt);
    box.appendChild(w2);

    var counts = el("div", "counts");
    counts.appendChild(count("Tax + interest for the year", headsText(g.taxAndInterestPayable)));
    counts.appendChild(count("Paid through CMP-08", headsText(g.paidThroughCMP08), "green"));
    var balTone = g.balanceToPay.cgst !== "0.00" || g.balanceToPay.sgst !== "0.00" || g.balanceToPay.igst !== "0.00" || g.balanceToPay.cess !== "0.00" ? "red" : "green";
    counts.appendChild(count("Still to pay", headsText(g.balanceToPay), balTone));
    counts.appendChild(count("GSTR-4 late fee", inr(g.lateFee) + (g.daysLate ? " (" + g.daysLate + " days)" : ""), g.lateFee !== "0.00" ? "red" : null));
    box.appendChild(counts);

    var buttons = el("div", "btnrow");
    var dl = el("a", "btn ghost", "Download GSTR-4 worksheet (JSON)");
    dl.href = "api/gstr4.json" + qs();
    dl.setAttribute("download", "");
    buttons.appendChild(dl);
    var pr = el("button", "btn ghost", "Print this year");
    pr.type = "button";
    pr.addEventListener("click", function () { window.print(); });
    buttons.appendChild(pr);
    box.appendChild(buttons);
  }

  /* The four heads added up as text: sum paise as integers from the strings. */
  function headsText(h) {
    var sum = 0;
    [h.igst, h.cgst, h.sgst, h.cess].forEach(function (v) {
      var p = String(v).split(".");
      sum += parseInt(p[0], 10) * 100 + parseInt(p[1] || "0", 10);
    });
    var whole = Math.floor(sum / 100), frac = sum % 100;
    return inr(whole + "." + (frac < 10 ? "0" : "") + frac);
  }

  /* ---------- forms ---------- */

  byId("business-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/business", {
      name: byId("b-name").value,
      gstin: byId("b-gstin").value,
      category: byId("b-category").value,
      specialState: byId("b-special").checked
    }).then(function (s) {
      state = s;
      renderState();
      flash("Business saved.", "ok");
      return loadReport();
    }).catch(fail);
  });

  byId("year-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body;
    try {
      body = { fy: fy(), preceding: money("y-preceding", "Last year's turnover"),
        other: money("y-other", "Other GSTINs' turnover"), gstr4FiledOn: byId("y-gstr4").value };
    } catch (err) { fail(err); return; }
    api("PUT", "api/year", body).then(function () {
      flash("Year details saved for FY " + fy() + ".", "ok");
      return loadReport();
    }).catch(fail);
  });

  byId("params-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body;
    try {
      body = {
        rateBP: pctToBP(byId("p-rate").value),
        includeExempt: byId("p-exempt").checked,
        limit: money("p-limit", "Turnover cap"),
        watchPct: parseInt(byId("p-watch").value, 10),
        nearPct: parseInt(byId("p-near").value, 10),
        cmp08DueDay: parseInt(byId("p-cmpday").value, 10),
        gstr4DueMonth: parseInt(byId("p-g4month").value, 10),
        gstr4DueDay: parseInt(byId("p-g4day").value, 10),
        gstr4OldDueMonth: parseInt(byId("p-g4oldmonth").value, 10),
        gstr4OldDueDay: parseInt(byId("p-g4oldday").value, 10),
        interestBP: pctToBP(byId("p-interest").value),
        lateFeePerDay: money("p-fee", "Late fee per day"),
        lateFeePerDayNil: money("p-feenil", "Nil late fee per day"),
        lateFeeCap: money("p-feecap", "Late fee cap"),
        lateFeeCapNil: money("p-feecapnil", "Nil late fee cap")
      };
    } catch (err) { fail(err); return; }
    api("PUT", "api/params", body).then(function (s) {
      state = s;
      renderState();
      flash("Rates and dates saved.", "ok");
      return loadReport();
    }).catch(fail);
  });

  byId("p-reset").addEventListener("click", function () {
    api("POST", "api/params/reset").then(function (s) {
      state = s;
      renderState();
      flash("Back to the starting figures for this category.", "ok");
      return loadReport();
    }).catch(fail);
  });

  byId("fy").addEventListener("change", function () { flash(""); loadReport().catch(fail); });
  byId("asof").addEventListener("change", function () { loadReport().catch(fail); });

  loadState().then(loadReport).catch(fail);
})();
