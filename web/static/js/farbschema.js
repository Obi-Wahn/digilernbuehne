// Farbschema (hell, dunkel oder automatisch nach Systemeinstellung).
// Die Wahl gilt nur für dieses Gerät und steht im localStorage. Lehrkraft
// und Schüler folgen standardmäßig dem System, die Tafel ist standardmäßig
// dunkel. Das Farbschema der Tafel-Kacheln legt die Lehrkraft pro Tafel fest
// (siehe applyBackground in /js/buehne.js); „auto“ heißt dort: jedes Gerät
// nach seiner eigenen Einstellung.
import { h } from "/js/client.js";

const TAFEL = location.pathname.startsWith("/tafel");
const KEY = TAFEL ? "dlb-farbschema-tafel" : "dlb-farbschema";
const STANDARD = TAFEL ? "dunkel" : "auto";
const WAHLEN = ["auto", "hell", "dunkel"];
const NAMEN = { auto: "Automatisch", hell: "Hell", dunkel: "Dunkel" };
const system = window.matchMedia("(prefers-color-scheme: dark)");

/** Gewählte Einstellung: "auto", "hell" oder "dunkel". */
export function farbschemaWahl() {
  let v = null;
  try {
    v = localStorage.getItem(KEY);
  } catch {
    // localStorage gesperrt: Standard
  }
  return WAHLEN.includes(v) ? v : STANDARD;
}

/** Tatsächlich geltendes Schema dieses Geräts: "hell" oder "dunkel". */
export function farbschema() {
  const v = farbschemaWahl();
  if (v !== "auto") return v;
  return system.matches ? "dunkel" : "hell";
}

function setzen(v) {
  try {
    localStorage.setItem(KEY, v);
  } catch {
    // nicht speicherbar: gilt dann nur bis zum Neuladen
  }
  anwenden();
}

function anwenden() {
  document.documentElement.dataset.farbschema = farbschemaWahl();
  for (const b of document.querySelectorAll(".farbschema-knopf")) beschriften(b);
  window.dispatchEvent(new CustomEvent("farbschema", { detail: farbschema() }));
}

// Selbst gezeichnete Symbole: Sonne (hell), Mond (dunkel), halber Kreis (automatisch).
const NS = "http://www.w3.org/2000/svg";
function svg(kind) {
  const s = document.createElementNS(NS, "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("class", "symbol farbschema-symbol");
  s.setAttribute("aria-hidden", "true");
  const add = (tag, attrs) => {
    const e = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
    s.append(e);
    return e;
  };
  if (kind === "hell") {
    add("circle", { cx: 12, cy: 12, r: 4.2 });
    for (let i = 0; i < 8; i++) {
      const a = (i * Math.PI) / 4;
      const p = (r) => [12 + Math.cos(a) * r, 12 + Math.sin(a) * r].map((n) => n.toFixed(2));
      const [x1, y1] = p(7);
      const [x2, y2] = p(9.6);
      add("line", { x1, y1, x2, y2 });
    }
  } else if (kind === "dunkel") {
    add("path", { d: "M19.5 14.2A8 8 0 0 1 9.8 4.5a8 8 0 1 0 9.7 9.7z" });
  } else {
    add("circle", { cx: 12, cy: 12, r: 8 });
    add("path", { d: "M12 4a8 8 0 0 1 0 16z", class: "filled" });
  }
  return s;
}

function beschriften(b) {
  const v = farbschemaWahl();
  const next = WAHLEN[(WAHLEN.indexOf(v) + 1) % WAHLEN.length];
  b.replaceChildren(svg(v), h("span", { class: "farbschema-text" }, NAMEN[v]));
  b.title = `Darstellung: ${NAMEN[v]}${v === "auto" ? " (wie das System)" : ""}. Klicken für „${NAMEN[next]}“.`;
  b.setAttribute("aria-label", `Darstellung ${NAMEN[v]}, wechseln zu ${NAMEN[next]}`);
}

/** Knopf, der zwischen Automatisch, Hell und Dunkel wechselt. */
export function farbschemaKnopf(extraClass = "") {
  const b = h("button", { type: "button", class: `farbschema-knopf small ghost ${extraClass}`.trim() });
  b.addEventListener("click", () => {
    const v = farbschemaWahl();
    setzen(WAHLEN[(WAHLEN.indexOf(v) + 1) % WAHLEN.length]);
  });
  beschriften(b);
  return b;
}

// Platzhalter in den Seiten (<span data-farbschema-knopf>) bekommen den Knopf.
for (const el of document.querySelectorAll("[data-farbschema-knopf]")) el.replaceWith(farbschemaKnopf(el.className));

system.addEventListener("change", anwenden);
// Andere Tabs desselben Geräts übernehmen die Wahl.
window.addEventListener("storage", (e) => {
  if (e.key === KEY) anwenden();
});
anwenden();
