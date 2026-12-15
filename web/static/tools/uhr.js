// Frontend der Uhr. Die analoge Uhr ist selbst als SVG gezeichnet.
import { abschnitt, h, serverNow } from "/js/client.js";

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

export function mount(el, role, ctx) {
  el.classList.add("uhr", `uhr-${role}`);
  const clock = analogClock();
  const digital = h("div", { class: "digital" });
  const date = h("div", { class: "date muted" });
  el.append(h("div", { class: "uhr-top" }, clock.svg, h("div", { class: "uhr-zeit" }, digital, date)));

  let analogBox;
  if (role === "lehrkraft") {
    analogBox = h("input", { type: "checkbox", onchange: (e) => ctx.action("analog", { on: e.target.checked }) });
    // Nur Darstellung: gleich offen, mit der Uhr als Vorschau.
    const darstellung = abschnitt("darstellung", ...el.childNodes, h("label", { class: "inline" }, analogBox, " Analoge Uhr zeigen"));
    darstellung.open = true;
    el.append(darstellung);
  }

  function tick() {
    const d = new Date(serverNow());
    clock.set(d);
    digital.textContent = timeFmt.format(d);
    date.textContent = dateFmt.format(d);
  }
  const interval = setInterval(tick, 1000);
  tick();

  return {
    update(v) {
      if (!v) return;
      clock.svg.style.display = v.analog ? "" : "none";
      el.classList.toggle("no-analog", !v.analog);
      if (analogBox) analogBox.checked = v.analog;
    },
    destroy() {
      clearInterval(interval);
    },
  };
}
