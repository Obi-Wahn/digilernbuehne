// Frontend von „Uhr und Ablauf“. Die analoge Uhr ist selbst als SVG
// gezeichnet. Der laufende Abschnitt des Ablaufs wird hervorgehoben.
import { h, serverNow } from "/js/client.js";

const SVG = "http://www.w3.org/2000/svg";
const timeFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
const dateFmt = new Intl.DateTimeFormat("de-DE", { weekday: "long", day: "numeric", month: "long" });

function s(tag, attrs = {}) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

function analogClock() {
  const svg = s("svg", { viewBox: "0 0 200 200", class: "analog", "aria-hidden": "true" });
  svg.append(s("circle", { cx: 100, cy: 100, r: 94, class: "face" }));
  for (let i = 0; i < 60; i++) {
    const big = i % 5 === 0;
    svg.append(s("line", { x1: 100, y1: 10, x2: 100, y2: big ? 26 : 17, class: big ? "tick big" : "tick", transform: `rotate(${i * 6} 100 100)` }));
  }
  const hour = s("line", { x1: 100, y1: 112, x2: 100, y2: 55, class: "hand hour" });
  const minute = s("line", { x1: 100, y1: 116, x2: 100, y2: 28, class: "hand minute" });
  const second = s("line", { x1: 100, y1: 122, x2: 100, y2: 22, class: "hand second" });
  svg.append(hour, minute, second, s("circle", { cx: 100, cy: 100, r: 4, class: "pin" }));
  return {
    svg,
    set(d) {
      const sec = d.getSeconds();
      const min = d.getMinutes() + sec / 60;
      const hr = (d.getHours() % 12) + min / 60;
      hour.setAttribute("transform", `rotate(${hr * 30} 100 100)`);
      minute.setAttribute("transform", `rotate(${min * 6} 100 100)`);
      second.setAttribute("transform", `rotate(${sec * 6} 100 100)`);
    },
  };
}

const toMin = (hhmm) => {
  const [h, m] = hhmm.split(":").map(Number);
  return h * 60 + m;
};

/** Index des laufenden Abschnitts oder -1. Ohne Endzeit endet ein Abschnitt mit dem nächsten. */
function currentIndex(plan, d) {
  const now = d.getHours() * 60 + d.getMinutes();
  let idx = -1;
  plan.forEach((e, i) => {
    const start = toMin(e.start);
    const end = e.end ? toMin(e.end) : i + 1 < plan.length ? toMin(plan[i + 1].start) : 24 * 60;
    if (now >= start && now < end) idx = i;
  });
  return idx;
}

export function planToText(plan) {
  return plan.map((e) => `${e.start}${e.end ? "-" + e.end : ""} ${e.text}`).join("\n");
}

export function mount(el, role, ctx) {
  el.classList.add("uhr", `uhr-${role}`);
  const clock = analogClock();
  const digital = h("div", { class: "digital" });
  const date = h("div", { class: "date muted" });
  const list = h("ol", { class: "ablauf" });
  el.append(h("div", { class: "uhr-top" }, clock.svg, h("div", {}, digital, date)), list);

  let view = { analog: true, plan: [] };
  let analogBox, planIn, planState, dirty = false;
  if (role === "lehrkraft") {
    analogBox = h("input", { type: "checkbox", onchange: (e) => ctx.action("analog", { on: e.target.checked }) });
    planIn = h("textarea", { rows: "6", placeholder: "08:00-08:45 Mathematik\n08:45-09:30 Deutsch\n09:30 Pause", "aria-label": "Ablauf, eine Zeile pro Abschnitt" });
    planState = h("span", { class: "muted small-text" });
    planIn.addEventListener("input", () => { dirty = true; planState.textContent = "Noch nicht übernommen"; });
    el.append(
      h("label", { class: "inline" }, analogBox, " Analoge Uhr zeigen"),
      h("form", { class: "uhr-form", onsubmit: (e) => { e.preventDefault(); ctx.action("plan", { text: planIn.value }); dirty = false; planState.textContent = ""; } },
        h("p", { class: "small-text muted" }, "Ablauf: eine Zeile pro Abschnitt, z. B. „08:00-08:45 Mathematik“."),
        planIn,
        h("div", { class: "row" }, h("button", { class: "primary", type: "submit" }, "Ablauf übernehmen"), planState),
      ),
    );
  }

  let lastIdx = null;
  function tick() {
    const d = new Date(serverNow());
    clock.set(d);
    digital.textContent = timeFmt.format(d);
    date.textContent = dateFmt.format(d);
    const idx = currentIndex(view.plan, d);
    if (idx !== lastIdx) renderPlan(idx);
  }

  function renderPlan(idx) {
    lastIdx = idx;
    list.hidden = view.plan.length === 0;
    list.replaceChildren(
      ...view.plan.map((e, i) =>
        h("li", { class: i === idx ? "now" : i < idx ? "past" : "" },
          h("span", { class: "time" }, e.end ? `${e.start}–${e.end}` : e.start),
          h("span", { class: "what" }, e.text),
        ),
      ),
    );
  }

  const interval = setInterval(tick, 1000);
  tick();

  return {
    update(v) {
      if (!v) return;
      view = v;
      clock.svg.style.display = v.analog ? "" : "none";
      el.classList.toggle("no-analog", !v.analog);
      if (analogBox) analogBox.checked = v.analog;
      if (planIn && !dirty) planIn.value = planToText(v.plan);
      renderPlan(currentIndex(v.plan, new Date(serverNow())));
    },
    destroy() {
      clearInterval(interval);
    },
  };
}
