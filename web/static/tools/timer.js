// Frontend des Timers: Countdown, Stoppuhr und „bis Uhrzeit“.
// Der Server schickt nur Zeitpunkte bzw. Restzeiten; die Anzeige wird hier
// lokal hochgezählt. Der Gong wird im Browser erzeugt (siehe /js/klang.js).
import { abschnitt, h, kurz, serverNow, formatDuration } from "/js/client.js";
import { gong } from "/js/klang.js";

const PRESETS = [1, 3, 5, 10, 15, 20];
const MODES = [
  ["countdown", "Countdown"],
  ["stoppuhr", "Stoppuhr"],
  ["bis", "Bis Uhrzeit"],
];
const SVG = "http://www.w3.org/2000/svg";
const clockFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });

function svg(tag, attrs = {}) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

/** Stoppuhr: m:ss,z (mit Zehnteln) bzw. ab einer Stunde h:mm:ss. */
// Uhrzeit als „HH:MM“ für ein <input type="time">.
function hhmm(ms) {
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function stopwatchText(ms) {
  if (ms >= 3600000) return formatDuration(Math.floor(ms / 1000) * 1000);
  const tenths = Math.floor(ms / 100);
  const m = Math.floor(tenths / 600);
  const sec = String(Math.floor((tenths % 600) / 10)).padStart(2, "0");
  return `${m}:${sec},${tenths % 10}`;
}

export function mount(el, role, ctx) {
  let view = null;
  let gongFor = 0;

  // Kreis: Hintergrundring und Fortschrittsring, die Zahl liegt darüber.
  const ringFill = svg("circle", { cx: 50, cy: 50, r: 44, pathLength: 100, class: "timer-ring-fill", transform: "rotate(-90 50 50)" });
  const ring = svg("svg", { viewBox: "0 0 100 100", class: "timer-ring", "aria-hidden": "true" });
  ring.append(svg("circle", { cx: 50, cy: 50, r: 44, class: "timer-ring-bg" }), ringFill);

  const display = h("div", { class: "timer-display", role: "timer", "aria-live": "off" }, "–:––");
  const caption = h("div", { class: "timer-caption" });
  const center = h("div", { class: "timer-center" }, display, caption);
  const face = h("div", { class: "timer-face" }, ring, center);
  const bar = h("div", { class: "timer-bar-fill" });
  const barWrap = h("div", { class: "timer-bar" }, bar);
  const status = h("div", { class: "timer-status" });
  el.classList.add("timer", `timer-${role}`);
  el.append(face, barWrap, status);

  // ---- Bedienung für die Lehrkraft ----
  let startBtn, resetBtn, modeBtns, countdownBox, untilBox, styleSel, soundBox, darstellung;
  let syncUntil = () => {};
  if (role === "lehrkraft") {
    modeBtns = MODES.map(([id, label]) =>
      h("button", { class: "small seg", "data-mode": id, onclick: () => ctx.action("mode", { mode: id }) }, label),
    );
    startBtn = h("button", { class: "primary", onclick: () => ctx.action(view?.running ? "pause" : "start") }, "Start");
    resetBtn = h("button", { onclick: () => ctx.action("reset") }, "Zurücksetzen");

    const minutesInput = h("input", { type: "number", min: "0.5", max: "1440", step: "0.5", value: "5", "aria-label": "Minuten", class: "timer-minutes" });
    countdownBox = h("div", {},
      h("div", { class: "row presets" },
        PRESETS.map((m) => h("button", { class: "small", onclick: () => ctx.action("set", { seconds: m * 60 }) }, `${m} min`)),
      ),
      h("form", {
        class: "row",
        onsubmit: (e) => {
          e.preventDefault();
          const min = parseFloat(minutesInput.value.replace(",", "."));
          if (min > 0) ctx.action("set", { seconds: Math.round(min * 60) });
        },
      }, minutesInput, h("span", {}, "Minuten"), h("button", { type: "submit" }, "Setzen")),
    );

    const timeInput = h("input", { type: "time", required: true, "aria-label": "Uhrzeit" });
    const untilBtn = h("button", { type: "submit" }, "Setzen");
    const labelInput = h("input", { placeholder: "z. B. Pause", maxlength: "60", "aria-label": "Beschriftung", class: "grow" });
    untilBox = h("form", {
      class: "row",
      onsubmit: (e) => {
        e.preventDefault();
        // Uhrzeit unverändert: nur die Beschriftung ändern, der Lauf bleibt.
        if (view?.targetAt && timeInput.value === hhmm(view.targetAt)) {
          ctx.action("label", { label: labelInput.value });
          return;
        }
        const [hh, mm] = timeInput.value.split(":").map(Number);
        if (Number.isNaN(hh) || Number.isNaN(mm)) return;
        // Uhrzeit des Lehrkraft-Geräts; liegt sie schon hinter uns, ist morgen gemeint.
        const at = new Date(serverNow());
        at.setHours(hh, mm, 0, 0);
        if (at.getTime() <= serverNow()) at.setDate(at.getDate() + 1);
        ctx.action("until", { at: at.getTime(), label: labelInput.value });
      },
    }, h("span", {}, "Bis"), timeInput, labelInput, untilBtn);

    // Läuft schon ein „Bis Uhrzeit“, stehen Uhrzeit und Beschriftung in den
    // Feldern und lassen sich nachträglich ändern. Was gerade getippt wird,
    // bleibt stehen.
    let shownKey = null;
    syncUntil = () => {
      const key = view?.targetAt ? `${view.targetAt}|${view.label || ""}` : "";
      untilBtn.textContent = view?.targetAt ? "Ändern" : "Setzen";
      if (key === shownKey || untilBox.contains(document.activeElement)) return;
      shownKey = key;
      timeInput.value = view?.targetAt ? hhmm(view.targetAt) : "";
      labelInput.value = view?.targetAt ? view.label || "" : "";
    };

    styleSel = h("select", { "aria-label": "Darstellung", onchange: (e) => ctx.action("options", { style: e.target.value }) },
      h("option", { value: "kreis" }, "Kreis"),
      h("option", { value: "balken" }, "Balken"),
    );
    soundBox = h("input", { type: "checkbox", onchange: (e) => ctx.action("options", { sound: e.target.checked }) });

    darstellung = abschnitt("darstellung",
      h("label", { class: "inline" }, "Form ", styleSel),
      h("div", { class: "row" },
        h("label", { class: "inline" }, soundBox, " Gong am Ende (auf der Tafel)"),
        h("button", { class: "small ghost", type: "button", onclick: () => gong() }, "Gong anhören"),
      ),
    );
    // Die Anzeige steht oben im Abschnitt „Bedienen“.
    el.append(
      abschnitt("bedienen",
        ...el.childNodes,
        h("div", { class: "row segmented" }, modeBtns),
        h("div", { class: "row" }, startBtn, resetBtn),
        countdownBox,
        untilBox,
      ),
      darstellung,
    );
  }

  function remaining() {
    if (!view) return 0;
    if (view.mode === "bis") return view.targetAt ? Math.max(0, view.targetAt - serverNow()) : 0;
    return view.running ? Math.max(0, view.endsAt - serverNow()) : view.remainingMs;
  }

  function elapsed() {
    if (!view) return 0;
    return view.running ? Math.max(0, serverNow() - view.startedAt) : view.elapsedMs;
  }

  function render() {
    if (!view) return;
    const mode = view.mode || "countdown";
    el.dataset.mode = mode;
    el.dataset.style = view.style || "kreis";
    // Im Kreis steht der Hinweis (z. B. „Pausiert“) im Ring, damit der Ring
    // die ganze Höhe der Kachel nutzen kann; beim Balken darunter.
    const statusHome = el.dataset.style === "kreis" ? center : barWrap.parentNode;
    if (status.parentNode !== statusHome) {
      if (statusHome === center) center.append(status);
      else barWrap.after(status);
    }

    let text, pct, done = false, paused = false, statusText = "", captionText = "";
    if (mode === "stoppuhr") {
      const ms = elapsed();
      text = stopwatchText(ms);
      pct = ((ms % 60000) / 60000) * 100; // Ring läuft einmal pro Minute herum
      paused = !view.running && ms > 0;
      statusText = paused ? "Angehalten" : "";
    } else if (mode === "bis") {
      const rest = remaining();
      text = view.targetAt ? formatDuration(rest) : "–:––";
      // „Time-Timer“-Prinzip: voller Kreis = eine Stunde.
      pct = Math.min(100, (rest / 3600000) * 100);
      done = !!view.targetAt && rest <= 0;
      captionText = view.targetAt ? `bis ${clockFmt.format(new Date(view.targetAt))} Uhr` : "Uhrzeit wählen";
      statusText = done ? (view.label ? `${view.label}!` : "Es ist so weit!") : view.label || "";
    } else {
      const rest = remaining();
      text = formatDuration(rest);
      pct = view.durationMs > 0 ? (rest / view.durationMs) * 100 : 0;
      done = view.running && rest <= 0;
      paused = !view.running && rest < view.durationMs && rest > 0;
      statusText = done ? "Die Zeit ist um!" : paused ? "Pausiert" : "";
    }

    display.textContent = text;
    display.classList.toggle("long", text.length > 6);
    caption.textContent = captionText;
    pct = Math.max(0, Math.min(100, pct));
    ringFill.setAttribute("stroke-dasharray", `${pct} 100`);
    // Bei vollem Kreis würden sich die runden Enden oben überlappen.
    ringFill.classList.toggle("full", pct >= 99.5);
    bar.style.width = `${pct}%`;
    el.classList.toggle("done", done);
    el.classList.toggle("paused", paused);
    el.classList.toggle("warn", !done && mode !== "stoppuhr" && remaining() > 0 && remaining() <= 60000 && (view.running || mode === "bis"));
    status.textContent = statusText;

    if (startBtn) {
      for (const b of modeBtns) b.classList.toggle("active", b.dataset.mode === mode);
      const canRun = mode !== "bis";
      startBtn.hidden = !canRun;
      const fresh = mode === "stoppuhr" ? elapsed() === 0 : remaining() >= view.durationMs || remaining() <= 0;
      startBtn.textContent = view.running ? "Pause" : fresh ? "Start" : "Weiter";
      resetBtn.textContent = mode === "bis" ? "Beenden" : "Zurücksetzen";
      countdownBox.hidden = mode !== "countdown";
      untilBox.hidden = mode !== "bis";
      syncUntil();
      if (document.activeElement !== styleSel) styleSel.value = view.style || "kreis";
      soundBox.checked = !!view.sound;
      kurz(darstellung, `${view.style === "balken" ? "Balken" : "Kreis"} · Gong ${view.sound ? "an" : "aus"}`);
    }

    // Gong nur auf der Tafel, einmal pro Ablauf.
    const endKey = mode === "bis" ? view.targetAt : view.endsAt;
    if (done && role === "tafel" && view.sound && endKey && gongFor !== endKey) {
      gongFor = endKey;
      gong({ times: 2 });
    }
  }

  const interval = setInterval(render, 100);

  return {
    update(v) {
      // Beim ersten Zustand nicht nachträglich gongen, wenn die Zeit schon lange um ist.
      if (!view && v) {
        const key = v.mode === "bis" ? v.targetAt : v.endsAt;
        const ended = v.mode === "bis" ? v.targetAt && v.targetAt < serverNow() - 5000 : v.running && v.endsAt < serverNow() - 5000;
        if (ended) gongFor = key;
      }
      view = v;
      render();
    },
    destroy() {
      clearInterval(interval);
    },
  };
}
