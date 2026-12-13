// Die Bühne: Fläche der Tafel, auf der die Werkzeuge frei liegen.
// Position und Größe kommen vom Server als Anteile der Bühne (0 bis 1).
// Wird von der Tafel und von der Vorschau der Lehrkraft genutzt.
import { h } from "/js/client.js";
import { farbschema } from "/js/farbschema.js";

/** Hülle eines Werkzeugs auf der Bühne. */
export function stageSlot(id, body) {
  return h("div", { class: "stage-slot", "data-tool": id }, h("section", { class: `board-tool tool-${id}` }, body));
}

/** Setzt Position und Größe einer Hülle. */
export function placeSlot(el, r) {
  if (!el || !r) return;
  el.style.left = `${r.x * 100}%`;
  el.style.top = `${r.y * 100}%`;
  el.style.width = `${r.w * 100}%`;
  el.style.height = `${r.h * 100}%`;
}

/** Legt alle angezeigten Werkzeuge an ihren Platz (Reihenfolge = Stapel). */
export function applyLayout(host, shown, layout, skip) {
  if (!layout) return;
  shown.forEach((id, i) => {
    const el = host.mounted.get(id)?.el;
    if (!el) return;
    el.style.zIndex = String(i + 1);
    if (id !== skip) placeSlot(el, layout.rects[id]);
  });
}

/**
 * Lässt ein Rechteck am Raster einrasten und hält es auf der Bühne.
 * Entspricht der Prüfung auf dem Server (internal/room/layout.go).
 */
export function snapRect(r, grid) {
  let { x, y, w, h: ht } = r;
  let minW = 0.04;
  let minH = 0.04;
  if (grid?.on) {
    const cw = 1 / grid.cols;
    const ch = 1 / grid.rows;
    w = Math.round(w / cw) * cw;
    ht = Math.round(ht / ch) * ch;
    x = Math.round(x / cw) * cw;
    y = Math.round(y / ch) * ch;
    minW = cw;
    minH = ch;
  }
  w = Math.min(1, Math.max(minW, w));
  ht = Math.min(1, Math.max(minH, ht));
  x = Math.min(1 - w, Math.max(0, x));
  y = Math.min(1 - ht, Math.max(0, y));
  const round = (v) => Math.round(v * 10000) / 10000;
  return { x: round(x), y: round(y), w: round(w), h: round(ht) };
}

/** Wählbare Hintergründe; die Farben selbst stehen in app.css ([data-bg]). */
export const BG_COLORS = [
  ["standard", "Standard (passend zum Farbschema)"], ["dunkel", "Dunkel"], ["tafelgruen", "Tafelgrün"], ["blau", "Blau"], ["lila", "Lila"],
  ["hellgrau", "Hellgrau"], ["weiss", "Weiß"], ["sand", "Sand"], ["mint", "Mint"],
];
export const BG_PATTERNS = [["", "Keins"], ["karo", "Karo"], ["linien", "Linien"], ["punkte", "Punkte"]];
const LIGHT = new Set(["hellgrau", "weiss", "sand", "mint"]);

/**
 * Mitgelieferte Motive, selbst gezeichnet (SVG in /hintergruende, CSS in
 * app.css [data-motiv]). Sie schmücken vor allem die Ränder, damit die
 * Werkzeuge in der Mitte gut lesbar bleiben. light = heller Grund.
 */
export const BG_MOTIF_GROUPS = [
  ["Schule", [
    ["kreidetafel", "Kreidetafel"], ["schreibtisch", "Schreibtisch", true],
    ["entdecken", "Entdecken"], ["heft", "Rechenheft", true],
  ]],
  ["Jahreszeiten", [
    ["fruehling", "Frühling", true], ["sommer", "Sommer", true],
    ["herbst", "Herbst", true], ["winter", "Winter"],
  ]],
  ["Feste", [
    ["weihnachten", "Weihnachten"], ["ostern", "Ostern", true], ["fasching", "Fasching"],
    ["halloween", "Halloween"], ["silvester", "Silvester"], ["geburtstag", "Geburtstag", true],
  ]],
];
const LIGHT_MOTIFS = new Set(BG_MOTIF_GROUPS.flatMap(([, list]) => list.filter((m) => m[2]).map((m) => m[0])));

/** Farbschemata der Tafel-Kacheln (wählt die Lehrkraft pro Tafel). */
export const BOARD_SCHEMES = [
  ["dunkel", "Dunkel"], ["hell", "Hell"], ["auto", "Automatisch"],
];

/** Geltendes Farbschema der Kacheln: "auto" heißt nach Einstellung dieses Geräts. */
export function boardScheme(bg) {
  const s = bg?.scheme;
  return s === "hell" || s === "dunkel" ? s : s === "auto" ? farbschema() : "dunkel";
}

// Zuletzt gesetzte Hintergründe, damit „auto“ einem Wechsel des Geräts folgt.
const applied = new Map();
window.addEventListener("farbschema", () => {
  for (const [el, bg] of applied) {
    if (el.isConnected) applyBackground(el, bg);
    else applied.delete(el);
  }
});

/** Setzt den Hintergrund der Bühne (Farbe, Muster oder eigenes Bild) und das Farbschema der Kacheln auf el. */
export function applyBackground(el, bg) {
  if (!el) return;
  applied.set(el, bg);
  const scheme = boardScheme(bg);
  el.dataset.tafel = scheme;
  const color = bg?.color || "standard";
  el.dataset.bg = color;
  const motif = bg?.image ? "" : bg?.motif || "";
  el.dataset.motiv = motif;
  el.dataset.pattern = bg?.image || motif ? "" : bg?.pattern || "";
  el.classList.toggle("bg-light", !bg?.image && (motif ? LIGHT_MOTIFS.has(motif) : color === "standard" ? scheme === "hell" : LIGHT.has(color)));
  el.classList.toggle("bg-image", !!bg?.image);
  el.classList.toggle("bg-motif", !!motif);
  // Nur eigene Adressen vom Server (/api/rooms/…), nie fremde.
  const img = bg?.image && bg.image.startsWith("/api/rooms/") ? bg.image : "";
  el.style.backgroundImage = img ? `url("${img.replace(/["\\]/g, "")}")` : "";
}
