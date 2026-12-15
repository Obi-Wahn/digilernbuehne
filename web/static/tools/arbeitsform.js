// Frontend von „Arbeitsform und Ampel“. Alle Symbole sind hier selbst als
// SVG gezeichnet (Kreise und Bögen), es werden keine fremden Icons genutzt.
import { abschnitt, h } from "/js/client.js";

const SVG = "http://www.w3.org/2000/svg";

export const FORMS = {
  still: "Stillarbeit",
  partner: "Partnerarbeit",
  gruppe: "Gruppenarbeit",
  plenum: "Gespräch",
};
export const LIGHTS = {
  rot: "Ruhe",
  gelb: "Flüstern",
  gruen: "Sprechen erlaubt",
};

function s(tag, attrs = {}, ...children) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  el.append(...children);
  return el;
}

// Eine Person: Kopf als Kreis, Oberkörper als Halbellipse.
function person(cx, cy, size) {
  const r = size * 0.28;
  const w = size * 0.5;
  return s("g", {},
    s("circle", { cx, cy: cy - size * 0.32, r }),
    s("path", { d: `M ${cx - w} ${cy + size * 0.55} a ${w} ${size * 0.55} 0 0 1 ${2 * w} 0 Z` }),
  );
}

/** Zeichnet das Symbol einer Arbeitsform. */
// Ausschnitt je Symbol: eng um die Zeichnung, damit es seine Fläche ausfüllt.
const VIEW = {
  still: "22 17 56 64",
  partner: "8 26 84 50",
  gruppe: "13 12 74 77",
  plenum: "6 12 94 72",
};

export function formIcon(form) {
  const svg = s("svg", { viewBox: VIEW[form] || "0 0 100 100", class: "af-icon", "aria-hidden": "true" });
  switch (form) {
    case "still":
      svg.append(person(50, 50, 52));
      break;
    case "partner":
      svg.append(person(30, 52, 40), person(70, 52, 40));
      break;
    case "gruppe":
      svg.append(person(28, 30, 26), person(72, 30, 26), person(28, 72, 26), person(72, 72, 26));
      break;
    case "plenum":
      svg.append(
        person(28, 60, 40),
        s("path", { d: "M 52 14 h 38 a 8 8 0 0 1 8 8 v 22 a 8 8 0 0 1 -8 8 h -24 l -12 10 v -10 h -2 a 8 8 0 0 1 -8 -8 v -22 a 8 8 0 0 1 8 -8 Z" }),
        s("circle", { cx: 61, cy: 33, r: 3.5, class: "cut" }),
        s("circle", { cx: 71, cy: 33, r: 3.5, class: "cut" }),
        s("circle", { cx: 81, cy: 33, r: 3.5, class: "cut" }),
      );
      break;
  }
  return svg;
}

/** Zeichnet eine Ampel; active ist rot, gelb, gruen oder leer. */
export function trafficLight(active) {
  const svg = s("svg", { viewBox: "0 0 40 100", class: "ampel", "aria-hidden": "true" });
  svg.append(s("rect", { x: 2, y: 2, width: 36, height: 96, rx: 10, class: "ampel-box" }));
  ["rot", "gelb", "gruen"].forEach((c, i) => {
    svg.append(s("circle", { cx: 20, cy: 19 + i * 31, r: 12, class: `lamp lamp-${c}${c === active ? " on" : ""}` }));
  });
  return svg;
}

export function mount(el, role, ctx) {
  el.classList.add("arbeitsform", `arbeitsform-${role}`);
  const formBox = h("div", { class: "af-form" });
  const lightBox = h("div", { class: "af-light" });
  const display = h("div", { class: "af-display" }, formBox, lightBox);
  el.append(display);

  let formBtns = [], lightBtns = [];
  if (role === "lehrkraft") {
    formBtns = Object.entries(FORMS).map(([id, label]) =>
      h("button", { class: "af-btn", "data-v": id, onclick: () => ctx.action("form", { value: current.form === id ? "" : id }) }, formIcon(id), h("span", {}, label)),
    );
    lightBtns = Object.entries(LIGHTS).map(([id, label]) =>
      h("button", { class: `af-btn light-${id}`, "data-v": id, onclick: () => ctx.action("light", { value: current.light === id ? "" : id }) }, h("span", { class: `dot dot-${id}` }), h("span", {}, label)),
    );
    // Die Lehrkraft braucht keine große Vorschau, die Knöpfe zeigen den Zustand.
    display.hidden = true;
    el.append(abschnitt("bedienen",
      h("p", { class: "small-text muted" }, "Arbeitsform (nochmal klicken blendet aus)"),
      h("div", { class: "af-buttons" }, formBtns),
      h("p", { class: "small-text muted" }, "Ampel"),
      h("div", { class: "af-buttons" }, lightBtns),
    ));
  }

  let current = { form: "", light: "" };
  return {
    update(v) {
      if (!v) return;
      current = v;
      for (const b of formBtns) b.classList.toggle("active", b.dataset.v === v.form);
      for (const b of lightBtns) b.classList.toggle("active", b.dataset.v === v.light);
      formBox.hidden = !v.form;
      formBox.replaceChildren(...(v.form ? [formIcon(v.form), h("p", {}, FORMS[v.form])] : []));
      lightBox.hidden = !v.light;
      lightBox.replaceChildren(...(v.light ? [trafficLight(v.light), h("p", {}, LIGHTS[v.light])] : []));
      el.classList.toggle("empty", !v.form && !v.light);
      el.classList.toggle("both", !!v.form && !!v.light);
    },
  };
}
