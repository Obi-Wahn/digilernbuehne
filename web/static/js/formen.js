// Formen erkennen: Aus einem freihändigen Strich wird eine gerade Linie,
// ein Dreieck, ein Viereck bzw. Rechteck oder ein Kreis bzw. eine Ellipse.
// Das Whiteboard fragt hier nach, wenn die Lehrkraft den Stift am Ende eines
// Strichs kurz stillhält.
//
// Punkte kommen wie im Whiteboard als flache Liste x, y, Druck, x, y, Druck, …
// Das Ergebnis hat dieselbe Form; geschlossene Formen enden wieder an ihrem
// ersten Punkt, damit auch der Radierer die letzte Seite trifft.

const RESAMPLE = 96; // so viele gleichmäßig verteilte Punkte für die Prüfung
const ELLIPSE_STEPS = 72; // Ecken, aus denen Kreis und Ellipse gezeichnet werden
const MIN_LINE = 200; // kürzere Striche (Einheiten, Fläche = 10000 breit) bleiben, wie sie sind
const MIN_SHAPE = 350;

const DEG = Math.PI / 180;

/** Winkel auf ein Vielfaches von 15° einrasten, wenn er nah genug dran ist. */
export function snapAngle(a, tolerance = 4 * DEG) {
  const step = 15 * DEG;
  const near = Math.round(a / step) * step;
  return Math.abs(a - near) <= tolerance ? near : a;
}

/** Gerade Linie von (x0, y0) zu (x1, y1), Winkel eingerastet. */
export function straightLine(x0, y0, x1, y1, p) {
  const len = Math.hypot(x1 - x0, y1 - y0);
  const a = snapAngle(Math.atan2(y1 - y0, x1 - x0));
  // Beim Einrasten bleibt die Länge entlang der neuen Richtung erhalten.
  const d = len * Math.cos(a - Math.atan2(y1 - y0, x1 - x0));
  return [x0, y0, p, Math.round(x0 + Math.cos(a) * d), Math.round(y0 + Math.sin(a) * d), p].map(Math.round);
}

/**
 * Erkennt eine Form. Liefert null (Strich bleibt frei) oder
 * { form: "linie" | "dreieck" | "viereck" | "rechteck" | "quadrat" | "kreis" | "ellipse", pts }.
 */
export function recognize(flat) {
  const n = Math.floor(flat.length / 3);
  if (n < 2) return null;
  const raw = [];
  const press = [];
  for (let i = 0; i < n; i++) {
    raw.push([flat[i * 3], flat[i * 3 + 1]]);
    press.push(flat[i * 3 + 2]);
  }
  const p = median(press);
  const box = bounds(raw);
  const diag = Math.hypot(box.w, box.h);
  if (diag < MIN_LINE) return null;
  const length = pathLength(raw);
  const first = raw[0];
  const last = raw[n - 1];
  const chord = Math.hypot(last[0] - first[0], last[1] - first[1]);
  // Abstand zwischen Anfang und Ende; über den Anfang hinaus Gezogenes zählt nicht.
  const closed = trimOverlap(raw);
  const end = closed[closed.length - 1];
  const gap = Math.hypot(end[0] - first[0], end[1] - first[1]);

  // Offen: nur eine gerade Linie kommt in Frage.
  if (gap > 0.25 * diag) {
    if (!isLine(raw, length, chord)) return null;
    return { form: "linie", pts: straightLine(first[0], first[1], last[0], last[1], p) };
  }
  if (diag < MIN_SHAPE) return null;

  // Geschlossen: Was über den Anfang hinaus gezogen wurde, abschneiden.
  const pts = resample(closed, RESAMPLE);
  const ell = fitEllipse(pts, diag);
  const poly = fitPolygon(pts, diag);
  if (poly && poly.error < 0.035 && poly.error < ell.error * 1.1) return polygonResult(poly.corners, p);
  if (ell.error < 0.04) return ellipseResult(ell, p);
  return null;
}

// ---------- Linie ----------

function isLine(pts, length, chord) {
  if (length > chord * 1.25) return false; // Hin und her, Bogen oder Haken
  const [ax, ay] = pts[0];
  const [bx, by] = pts[pts.length - 1];
  let max = 0;
  let sum = 0;
  for (const [x, y] of pts) {
    const d = Math.abs((bx - ax) * (ay - y) - (ax - x) * (by - ay)) / chord;
    max = Math.max(max, d);
    sum += d;
  }
  return max <= 0.08 * chord && sum / pts.length <= 0.035 * chord;
}

// ---------- Kreis und Ellipse ----------

function fitEllipse(pts, diag) {
  // Hauptachsen aus der Streuung der Punkte.
  const [cx0, cy0] = centroid(pts);
  let sxx = 0;
  let syy = 0;
  let sxy = 0;
  for (const [x, y] of pts) {
    sxx += (x - cx0) ** 2;
    syy += (y - cy0) ** 2;
    sxy += (x - cx0) * (y - cy0);
  }
  let angle = 0.5 * Math.atan2(2 * sxy, sxx - syy);
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  // Ausdehnung entlang der Achsen; Mitte ist die Mitte der Ausdehnung.
  let u0 = Infinity, u1 = -Infinity, v0 = Infinity, v1 = -Infinity;
  for (const [x, y] of pts) {
    const u = (x - cx0) * cos + (y - cy0) * sin;
    const v = -(x - cx0) * sin + (y - cy0) * cos;
    u0 = Math.min(u0, u); u1 = Math.max(u1, u);
    v0 = Math.min(v0, v); v1 = Math.max(v1, v);
  }
  const a = (u1 - u0) / 2;
  const b = (v1 - v0) / 2;
  const mu = (u0 + u1) / 2;
  const mv = (v0 + v1) / 2;
  const cx = cx0 + mu * cos - mv * sin;
  const cy = cy0 + mu * sin + mv * cos;
  if (a < 1 || b < 1) return { error: Infinity };
  let err = 0;
  for (const [x, y] of pts) {
    const u = (x - cx) * cos + (y - cy) * sin;
    const v = -(x - cx) * sin + (y - cy) * cos;
    const r = Math.hypot(u / a, v / b);
    err += Math.abs(r - 1) * Math.hypot(u, v) / Math.max(r, 1e-6);
  }
  // Fast rund: Kreis. Fast waagerecht oder senkrecht: genau ausrichten.
  const round = Math.max(a, b) / Math.min(a, b) < 1.2;
  const straight = snapAngle(angle, 10 * DEG);
  if (Math.abs(straight / (90 * DEG) - Math.round(straight / (90 * DEG))) < 1e-9) angle = straight;
  return { error: err / pts.length / diag, cx, cy, a, b, angle, round };
}

function ellipseResult(e, p) {
  const out = [];
  const r = (e.a + e.b) / 2;
  const a = e.round ? r : e.a;
  const b = e.round ? r : e.b;
  const cos = Math.cos(e.angle);
  const sin = Math.sin(e.angle);
  for (let i = 0; i <= ELLIPSE_STEPS; i++) {
    const t = (i / ELLIPSE_STEPS) * 2 * Math.PI;
    const u = a * Math.cos(t);
    const v = b * Math.sin(t);
    out.push(Math.round(e.cx + u * cos - v * sin), Math.round(e.cy + u * sin + v * cos), p);
  }
  return { form: e.round ? "kreis" : "ellipse", pts: out };
}

// ---------- Dreieck und Viereck ----------

function fitPolygon(pts, diag) {
  // Ecken grob finden (Douglas-Peucker auf dem geschlossenen Weg).
  const far = farthestFrom(pts, 0);
  let idx = [
    ...simplify(pts, 0, far, 0.06 * diag),
    ...simplify([...pts, pts[0]], far, pts.length, 0.06 * diag).map((i) => i % pts.length),
  ];
  idx = [...new Set(idx)].sort((x, y) => x - y);
  // Fast gerade „Ecken“ und Ecken dicht beieinander entfernen.
  for (;;) {
    if (idx.length < 3) return null;
    let worst = -1;
    let worstTurn = Infinity;
    for (let k = 0; k < idx.length; k++) {
      const a = pts[idx[(k - 1 + idx.length) % idx.length]];
      const b = pts[idx[k]];
      const c = pts[idx[(k + 1) % idx.length]];
      const turn = Math.hypot(a[0] - b[0], a[1] - b[1]) < 0.12 * diag ? 0 : turnAngle(a, b, c);
      if (turn < worstTurn) {
        worstTurn = turn;
        worst = k;
      }
    }
    if (worstTurn >= 35 * DEG) break;
    idx.splice(worst, 1);
  }
  if (idx.length < 3 || idx.length > 4) return null;
  // Jede Seite als Ausgleichsgerade, Ecken als Schnittpunkte: genauer als
  // die gezeichneten Eckpunkte, die meist etwas abgerundet sind.
  const lines = idx.map((from, k) => {
    const to = idx[(k + 1) % idx.length];
    const side = [];
    const count = (to - from + pts.length) % pts.length;
    for (let j = Math.ceil(count * 0.15); j <= Math.floor(count * 0.85); j++) side.push(pts[(from + j) % pts.length]);
    return fitLine(side.length >= 2 ? side : [pts[from], pts[to]]);
  });
  const corners = lines.map((l, k) => intersect(lines[(k - 1 + lines.length) % lines.length], l) || pts[idx[k]]);
  // Schnittpunkte weit weg (fast parallele Seiten) passen nicht.
  const box = bounds(pts);
  for (const [x, y] of corners) {
    if (x < box.x - 0.3 * diag || x > box.x + box.w + 0.3 * diag || y < box.y - 0.3 * diag || y > box.y + box.h + 0.3 * diag) return null;
  }
  return { corners, error: polygonError(pts, corners) / diag };
}

function polygonResult(corners, p) {
  let pts = corners;
  let form = corners.length === 3 ? "dreieck" : "viereck";
  if (corners.length === 4) {
    const rect = toRectangle(corners);
    if (rect) ({ pts, form } = rect);
  }
  const out = [];
  for (const [x, y] of [...pts, pts[0]]) out.push(Math.round(x), Math.round(y), p);
  return { form, pts: out };
}

/** Viereck mit fast rechten Winkeln wird ein genaues Rechteck (oder Quadrat). */
function toRectangle(c) {
  for (let k = 0; k < 4; k++) {
    const turn = turnAngle(c[(k + 3) % 4], c[k], c[(k + 1) % 4]);
    if (Math.abs(turn - 90 * DEG) > 13 * DEG) return null;
  }
  // Richtung: Mittel der Seitenrichtungen (modulo 90°), eingerastet.
  let sx = 0;
  let sy = 0;
  for (let k = 0; k < 4; k++) {
    const a = Math.atan2(c[(k + 1) % 4][1] - c[k][1], c[(k + 1) % 4][0] - c[k][0]);
    sx += Math.cos(4 * a);
    sy += Math.sin(4 * a);
  }
  let angle = Math.atan2(sy, sx) / 4;
  angle = snapAngle(angle, 8 * DEG);
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const us = c.map(([x, y]) => x * cos + y * sin).sort((a, b) => a - b);
  const vs = c.map(([x, y]) => -x * sin + y * cos).sort((a, b) => a - b);
  // Gegenüberliegende Seiten mitteln.
  const u0 = (us[0] + us[1]) / 2;
  const u1 = (us[2] + us[3]) / 2;
  let v0 = (vs[0] + vs[1]) / 2;
  let v1 = (vs[2] + vs[3]) / 2;
  let u0f = u0;
  let u1f = u1;
  let form = "rechteck";
  const w = u1 - u0;
  const hgt = v1 - v0;
  if (Math.abs(w - hgt) < 0.1 * Math.max(w, hgt)) {
    const s = (w + hgt) / 2;
    const mu = (u0 + u1) / 2;
    const mv = (v0 + v1) / 2;
    u0f = mu - s / 2;
    u1f = mu + s / 2;
    v0 = mv - s / 2;
    v1 = mv + s / 2;
    form = "quadrat";
  }
  const back = (u, v) => [u * cos - v * sin, u * sin + v * cos];
  return { form, pts: [back(u0f, v0), back(u1f, v0), back(u1f, v1), back(u0f, v1)] };
}

// ---------- Hilfen ----------

function median(list) {
  const s = [...list].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)] ?? 50;
}

function bounds(pts) {
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (const [x, y] of pts) {
    x0 = Math.min(x0, x); y0 = Math.min(y0, y);
    x1 = Math.max(x1, x); y1 = Math.max(y1, y);
  }
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
}

function pathLength(pts) {
  let l = 0;
  for (let i = 1; i < pts.length; i++) l += Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]);
  return l;
}

function centroid(pts) {
  let x = 0;
  let y = 0;
  for (const p of pts) {
    x += p[0];
    y += p[1];
  }
  return [x / pts.length, y / pts.length];
}

/** Gleichmäßig verteilte Punkte, damit langsam gezogene Stellen nicht mehr zählen. */
function resample(pts, count) {
  const total = pathLength(pts);
  if (!total) return [pts[0]];
  const step = total / count;
  const out = [pts[0]];
  let need = step;
  let done = 0;
  for (let i = 1; i < pts.length && out.length < count; i++) {
    const [ax, ay] = pts[i - 1];
    const [bx, by] = pts[i];
    const seg = Math.hypot(bx - ax, by - ay);
    while (seg > 0 && done + seg >= need && out.length < count) {
      const t = (need - done) / seg;
      out.push([ax + (bx - ax) * t, ay + (by - ay) * t]);
      need += step;
    }
    done += seg;
  }
  return out;
}

/** Schneidet ab, was nach dem Schließen über den Anfang hinaus gezogen wurde. */
function trimOverlap(pts) {
  const n = pts.length;
  const [sx, sy] = pts[0];
  let best = n - 1;
  let bestD = Infinity;
  for (let i = Math.floor(n * 0.6); i < n; i++) {
    const d = Math.hypot(pts[i][0] - sx, pts[i][1] - sy);
    if (d < bestD) {
      bestD = d;
      best = i;
    }
  }
  return pts.slice(0, best + 1);
}

function farthestFrom(pts, i) {
  let best = i;
  let bestD = -1;
  for (let j = 0; j < pts.length; j++) {
    const d = Math.hypot(pts[j][0] - pts[i][0], pts[j][1] - pts[i][1]);
    if (d > bestD) {
      bestD = d;
      best = j;
    }
  }
  return best;
}

/** Douglas-Peucker: Stellen zwischen a und b (b ausgeschlossen), die als Ecke bleiben. */
function simplify(pts, a, b, eps) {
  let worst = -1;
  let worstD = 0;
  for (let i = a + 1; i < b; i++) {
    const d = segDist(pts[i], pts[a], pts[b]);
    if (d > worstD) {
      worstD = d;
      worst = i;
    }
  }
  if (worstD <= eps) return [a];
  return [...simplify(pts, a, worst, eps), ...simplify(pts, worst, b, eps)];
}

function segDist([px, py], [ax, ay], [bx, by]) {
  const dx = bx - ax;
  const dy = by - ay;
  const len = dx * dx + dy * dy;
  const t = len ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / len)) : 0;
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}

/** Wie stark der Weg an b abknickt (0 = geradeaus). */
function turnAngle(a, b, c) {
  const a1 = Math.atan2(b[1] - a[1], b[0] - a[0]);
  const a2 = Math.atan2(c[1] - b[1], c[0] - b[0]);
  let d = Math.abs(a2 - a1);
  if (d > Math.PI) d = 2 * Math.PI - d;
  return d;
}

/** Ausgleichsgerade: Punkt und Richtung. */
function fitLine(pts) {
  const [cx, cy] = centroid(pts);
  let sxx = 0;
  let syy = 0;
  let sxy = 0;
  for (const [x, y] of pts) {
    sxx += (x - cx) ** 2;
    syy += (y - cy) ** 2;
    sxy += (x - cx) * (y - cy);
  }
  const a = 0.5 * Math.atan2(2 * sxy, sxx - syy);
  return { x: cx, y: cy, dx: Math.cos(a), dy: Math.sin(a) };
}

function intersect(l1, l2) {
  const det = l1.dx * l2.dy - l1.dy * l2.dx;
  if (Math.abs(det) < 0.2) return null; // fast parallel
  const t = ((l2.x - l1.x) * l2.dy - (l2.y - l1.y) * l2.dx) / det;
  return [l1.x + t * l1.dx, l1.y + t * l1.dy];
}

function polygonError(pts, corners) {
  let sum = 0;
  for (const q of pts) {
    let d = Infinity;
    for (let k = 0; k < corners.length; k++) d = Math.min(d, segDist(q, corners[k], corners[(k + 1) % corners.length]));
    sum += d;
  }
  return sum / pts.length;
}
