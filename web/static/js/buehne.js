// Die Bühne: Fläche der Tafel, auf der die Werkzeuge frei liegen.
// Position und Größe kommen vom Server als Anteile der Bühne (0 bis 1).
// Wird von der Tafel und von der Vorschau der Lehrkraft genutzt.
import { h } from "/js/client.js";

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
