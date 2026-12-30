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
    applyTileColor(el, layout, id);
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
  ["Fächer", [
    ["musik", "Musik", true], ["sport", "Sport"], ["kunst", "Kunst", true],
  ]],
  ["Orte und Natur", [
    ["unterwasser", "Unterwasser"], ["wald", "Wald", true], ["berge", "Berge", true],
    ["dschungel", "Dschungel"], ["stadt", "Stadt bei Nacht"],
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

/**
 * Farbige Themen für alle Kacheln; die Farben stehen in app.css
 * ([data-kachel]). light = helle Kacheln mit dunkler Schrift.
 */
export const BOARD_THEMES = [
  ["tafelgruen", "Tafelgrün"], ["nachtblau", "Nachtblau"], ["aubergine", "Aubergine"],
  ["sand", "Sand", true], ["mint", "Mint", true], ["himmel", "Himmel", true],
];
const THEME_LIGHT = new Map(BOARD_THEMES.map(([key, , light]) => [key, !!light]));

/** Wählbare Farben einer einzelnen Kachel ("" = wie das Farbschema), siehe app.css [data-farbe]. */
export const TILE_COLORS = [
  ["", "Wie das Farbschema"], ["blau", "Blau"], ["gruen", "Grün"], ["gelb", "Gelb"], ["orange", "Orange"],
  ["rot", "Rot"], ["pink", "Pink"], ["lila", "Lila"],
];

/**
 * Geltendes Farbschema der Kacheln, "hell" oder "dunkel": "auto" heißt nach
 * Einstellung dieses Geräts, ein Thema nach seiner Helligkeit.
 */
export function boardScheme(bg) {
  const s = bg?.scheme;
  if (s === "hell" || s === "dunkel") return s;
  if (s === "auto") return farbschema();
  if (THEME_LIGHT.has(s)) return THEME_LIGHT.get(s) ? "hell" : "dunkel";
  return "dunkel";
}

/** Farbiges Thema der Kacheln oder "" für Dunkel/Hell. */
export function boardTheme(bg) {
  return THEME_LIGHT.has(bg?.scheme) ? bg.scheme : "";
}

/** Setzt nur das Farbschema der Kacheln auf el (ohne Hintergrund), z. B. für die Liste auf dem Handy. */
export function applyTileScheme(el, bg) {
  if (!el) return;
  el.dataset.tafel = boardScheme(bg);
  el.dataset.kachel = boardTheme(bg);
}

/** Setzt die eigene Farbe einer Kachel auf ihre Hülle el. */
export function applyTileColor(el, layout, id) {
  const c = layout?.colors?.[id] || "";
  if ((el.dataset.farbe || "") !== c) el.dataset.farbe = c;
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
  el.dataset.kachel = boardTheme(bg);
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
