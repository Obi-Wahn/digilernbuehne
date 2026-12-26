// Fertige Formen für das Formen-Menü des Whiteboards: Koordinatensystem,
// Zahlenstrahl, Tabelle und Sprechblase, alle selbst berechnet.
//
// Jede Form wird ein einziger Strich aus geraden Stücken, damit Radierer und
// Rückgängig sie als Ganzes behandeln. Punkte sind wie im Whiteboard eine
// flache Liste x, y, Druck. Ein Punkt mit Druck 0 heißt: hier neu ansetzen,
// ohne Linie vom Punkt davor (siehe joined in formen.js).

const P = 50; // Druck: ergibt genau die gewählte Strichbreite
const RASTER = 400; // Raster des Papiers (Breite der Fläche / 25, wie im CSS)

export const MAX_CELLS = 12; // Zeilen bzw. Spalten einer Tabelle

/** id, Name und übliche Größe, wenn die Form nur abgelegt wird. */
export const VORLAGEN = [
  { id: "koordinaten", name: "Koordinatensystem", w: 4800, h: 4000 },
  { id: "koordinaten-positiv", name: "Koordinaten, nur positiv", w: 4400, h: 3600 },
  { id: "zahlenstrahl", name: "Zahlenstrahl", w: 4800, h: 400 },
  { id: "tabelle", name: "Tabelle", w: 4800, h: 2400 },
  { id: "sprechblase", name: "Sprechblase", w: 3200, h: 2000 },
];

/** Abstand und Versatz der Linien des Papiers, an denen Formen einrasten. */
function grid(paper) {
  if (paper === "karo") return { gx: RASTER / 2, gy: RASTER / 2, off: 0 };
  if (paper === "punkte") return { gx: RASTER, gy: RASTER, off: RASTER / 2 };
  if (paper === "linien") return { gx: 1, gy: RASTER, off: 0 };
  return { gx: 1, gy: 1, off: 0 };
}

/** Teilstücke [[x, y], …] zu einer Punktliste verbinden. */
function join(paths) {
  const out = [];
  paths.forEach((path, k) => path.forEach(([x, y], i) => out.push(Math.round(x), Math.round(y), k > 0 && i === 0 ? 0 : P)));
  return out;
}

/** Pfeilspitze an (x, y) in Richtung (dx, dy), Länge len. */
function tip(x, y, dx, dy, len) {
  const w = len * 0.55;
  return [[x - dx * len - dy * w, y - dy * len + dx * w], [x, y], [x - dx * len + dy * w, y - dy * len - dx * w]];
}

/**
 * Berechnet eine Form in einem Rechteck.
 * box: { x, y, w, h }; opt: { size, paper, rows, cols, mirror }
 */
export function vorlage(id, box, opt = {}) {
  const size = opt.size || 50;
  const g = grid(opt.paper);
  const sx = (v) => Math.round((v - g.off) / g.gx) * g.gx + g.off;
  const sy = (v) => Math.round((v - g.off) / g.gy) * g.gy + g.off;
  const head = 110 + size * 1.6;
  const tick = 60 + size * 0.7; // halbe Länge eines Teilstrichs
  let { x, y, w, h } = box;

  switch (id) {
    case "koordinaten":
    case "koordinaten-positiv": {
      const positive = id !== "koordinaten";
      // Der Ursprung liegt auf dem Papierraster, die Teilstriche dann auch.
      const step = Math.min(w, h) >= 2400 ? RASTER : RASTER / 2;
      const ox = sx(positive ? x + step : x + w / 2);
      const oy = sy(positive ? y + h - step : y + h / 2);
      const paths = [
        [[x, oy], [x + w, oy]], tip(x + w, oy, 1, 0, head),
        [[ox, y + h], [ox, y]], tip(ox, y, 0, -1, head),
      ];
      // Teilstriche mit etwas Abstand zu Pfeilspitze und Achsenende.
      const room = head + tick / 2;
      for (let i = positive ? 1 : -Math.floor((ox - x - tick) / step); ox + i * step <= x + w - room; i++) {
        if (i) paths.push([[ox + i * step, oy - tick], [ox + i * step, oy + tick]]);
      }
      for (let i = positive ? 1 : -Math.floor((y + h - oy - tick) / step); oy - i * step >= y + room; i++) {
        if (i) paths.push([[ox - tick, oy - i * step], [ox + tick, oy - i * step]]);
      }
      return join(paths);
    }
    case "zahlenstrahl": {
      // Zehn gleiche Schritte (elf Teilstriche), jeder fünfte länger.
      const cy = sy(y + h / 2);
      const unit = opt.paper === "karo" || opt.paper === "punkte" ? g.gx : 10;
      const step = Math.max(unit, Math.floor(w / 12 / unit) * unit);
      const x0 = sx(x + (w - step * 10) / 2);
      const paths = [[[x0 - step, cy], [x0 + step * 11, cy]], tip(x0 + step * 11, cy, 1, 0, Math.min(head, step * 0.8))];
      for (let i = 0; i <= 10; i++) {
        const t = i % 5 ? tick : tick * 1.7;
        paths.push([[x0 + i * step, cy - t], [x0 + i * step, cy + t]]);
      }
      return join(paths);
    }
    case "tabelle": {
      const rows = cells(opt.rows, 4);
      const cols = cells(opt.cols, 3);
      const x0 = sx(x);
      const y0 = sy(y);
      const x1 = Math.max(x0 + g.gx, sx(x + w));
      const y1 = Math.max(y0 + g.gy, sy(y + h));
      const paths = [[[x0, y0], [x1, y0], [x1, y1], [x0, y1], [x0, y0]]];
      for (let c = 1; c < cols; c++) {
        const cx = x0 + ((x1 - x0) * c) / cols;
        paths.push([[cx, y0], [cx, y1]]);
      }
      for (let r = 1; r < rows; r++) {
        const cy = y0 + ((y1 - y0) * r) / rows;
        paths.push([[x0, cy], [x1, cy]]);
      }
      return join(paths);
    }
    case "sprechblase": {
      // Abgerundetes Rechteck, unten der Zipfel (gespiegelt: rechts).
      const bh = h * 0.78;
      const r = Math.min(w, bh) * 0.24;
      const pts = [];
      const corner = (cx, cy, from) => {
        for (let i = 0; i <= 8; i++) {
          const a = ((from + (i / 8) * 90) * Math.PI) / 180;
          pts.push([cx + Math.cos(a) * r, cy + Math.sin(a) * r]);
        }
      };
      corner(x + r, y + r, 180);
      corner(x + w - r, y + r, 270);
      corner(x + w - r, y + bh - r, 0);
      pts.push([x + r + (w - 2 * r) * 0.35, y + bh], [x + w * 0.12, y + h], [x + r + (w - 2 * r) * 0.08, y + bh]);
      corner(x + r, y + bh - r, 90);
      pts.push(pts[0]);
      return join([opt.mirror ? pts.map(([px, py]) => [2 * x + w - px, py]) : pts]);
    }
    default:
      return [];
  }
}

/** Anzahl der Zeilen bzw. Spalten: ganze Zahl von 1 bis MAX_CELLS. */
export function cells(v, fallback) {
  const n = Math.round(Number(v));
  return n >= 1 ? Math.min(n, MAX_CELLS) : fallback;
}
