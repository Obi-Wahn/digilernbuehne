// Auswählen im Whiteboard: Welche Striche hat die Lehrkraft umkreist, und
// welchen Platz nehmen sie ein? Reine Rechnung ohne Browser-Objekte.
//
// Punkte kommen wie im Whiteboard als flache Liste x, y, Druck, x, y, Druck, …
import { joined } from "/js/formen.js";

// So viel eines Strichs muss in der Schlinge liegen. Knapp umkreiste Wörter
// zählen damit noch, eine Tabelle rund um das umkreiste Wort aber nicht.
const SHARE = 0.5;
// Abstand der Proben entlang eines Strichs, in Einheiten.
const STEP = 100;
// Bilder und Texte: so viele Proben je Richtung, um die umkreiste Fläche zu schätzen.
const GRID = 8;

/** Striche, deren zwei Punkte die Ecken eines Kastens sind: Bilder und Texte. */
export const isBox = (s) => s.kind === "bild" || s.kind === "text";

/**
 * Striche, die überwiegend in der Schlinge liegen. loop sind Punkte [x, y];
 * die Schlinge schließt sich vom letzten zum ersten Punkt von selbst.
 */
export function umkreist(loop, strokes) {
  if (loop.length < 3) return [];
  const b = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
  for (const [x, y] of loop) extend(b, x, y);
  const inside = (x, y) => x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 && inLoop(loop, x, y);
  return strokes.filter((s) => share(s, inside) >= SHARE).map((s) => s.id);
}

/** Rahmen um die Striche samt Strichbreite, null ohne Striche. */
export function rahmen(strokes) {
  const b = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
  for (const s of strokes) {
    const pad = isBox(s) ? 0 : s.size / 2;
    for (let i = 0; i + 1 < s.pts.length; i += 3) {
      extend(b, s.pts[i] - pad, s.pts[i + 1] - pad);
      extend(b, s.pts[i] + pad, s.pts[i + 1] + pad);
    }
  }
  return b.x0 <= b.x1 ? b : null;
}

/** Anteil der Länge eines Strichs, für den inside gilt. */
function share(s, inside) {
  const pts = s.pts;
  if (pts.length < 3) return 0;
  let all = 0;
  let hit = 0;
  if (isBox(s)) {
    // Bei Bildern und Texten zählt die Fläche, nicht der Weg zwischen den zwei Ecken.
    for (let i = 0; i < GRID * GRID; i++) {
      const u = ((i % GRID) + 0.5) / GRID;
      const v = (Math.floor(i / GRID) + 0.5) / GRID;
      if (inside(pts[0] + u * (pts[3] - pts[0]), pts[1] + v * (pts[4] - pts[1]))) hit++;
    }
    return hit / (GRID * GRID);
  }
  for (let i = 1; i < pts.length / 3; i++) {
    if (s.straight && !joined(pts, i)) continue;
    const x0 = pts[i * 3 - 3];
    const y0 = pts[i * 3 - 2];
    const dx = pts[i * 3] - x0;
    const dy = pts[i * 3 + 1] - y0;
    const len = Math.hypot(dx, dy);
    const n = Math.ceil(len / STEP);
    for (let k = 0; k < n; k++) {
      const t = (k + 0.5) / n;
      all += len / n;
      if (inside(x0 + t * dx, y0 + t * dy)) hit += len / n;
    }
  }
  // Ein einzelner Punkt hat keine Länge.
  return all ? hit / all : Number(inside(pts[0], pts[1]));
}

/** Liegt (x, y) in der Schlinge? Gezählt werden die Kreuzungen nach rechts. */
function inLoop(loop, x, y) {
  let odd = false;
  for (let i = 0, j = loop.length - 1; i < loop.length; j = i++) {
    const [ax, ay] = loop[i];
    const [bx, by] = loop[j];
    if (ay > y !== by > y && x < ax + ((bx - ax) * (y - ay)) / (by - ay)) odd = !odd;
  }
  return odd;
}

function extend(b, x, y) {
  b.x0 = Math.min(b.x0, x);
  b.y0 = Math.min(b.y0, y);
  b.x1 = Math.max(b.x1, x);
  b.y1 = Math.max(b.y1, y);
}
