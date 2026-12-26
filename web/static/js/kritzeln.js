// Durch Drüberkritzeln löschen: Wer mit dem Stift schnell über Geschriebenes
// hin und her kritzelt, löscht die überkritzelten Striche.
//
// Schreiben, Schraffieren und Ausmalen sollen nichts löschen. Deshalb müssen
// zwei Dinge zusammenkommen:
//   1. Der Strich selbst ist eine schnelle Kritzelei (kritzelei): mehrmals
//      dicht hin und her, mit Tempo.
//   2. Darunter liegen Striche, die sie zum großen Teil überdeckt
//      (ueberkritzelt). Umrisse, die nur am Rand berührt werden, bleiben,
//      ebenso lange Linien, von denen nur ein Stück überkritzelt ist.
//
// Punkte kommen wie im Whiteboard als flache Liste x, y, Druck, x, y, Druck, …
// Bei Formen aus mehreren Teilen heißt Druck 0 „neu ansetzen“: Vor diesem
// Punkt liegt keine Linie.

const MIN_LEGS = 5; // so oft muss es mindestens hin oder her gehen
const MIN_LEG_PX = 12; // kürzere Bewegungen (Bildschirmpunkte) sind keine Kritzelei
const MIN_LEGS_PER_S = 4; // Tempo: Hin- und Herbewegungen pro Sekunde …
const MIN_PX_PER_S = 250; // … und Weg pro Sekunde (Handschrift ist kürzer und langsamer)
// Über große Formen geht es weiter hin und her, also seltener, aber mit viel Weg.
const WIDE_LEGS_PER_S = 2.5;
const WIDE_PX_PER_S = 1000;
const TRIM = 0.06; // Wendestellen zählen nicht, dort liegen beim Ausmalen die Umrisse
const GAP = 2.6; // größte Lücke zwischen zwei Bahnen (in mittleren Bahnabständen)
const EDGE = 0.3; // so weit (in Bahnabständen) zählt der Rand der Kritzelei mit
const COVERED = 0.4; // dieser Anteil eines Strichs muss überkritzelt sein

/**
 * Prüft, ob ein Strich eine schnelle Kritzelei ist. ms ist seine Dauer,
 * scale sind Bildschirmpunkte pro Einheit. Liefert null oder eine
 * Beschreibung für ueberkritzelt().
 */
export function kritzelei(flat, ms, scale) {
  const raw = toPoints(flat);
  if (raw.length < MIN_LEGS + 1) return null;
  // Hauptrichtung: Hin und Her zählt gleich, deshalb der doppelte Winkel.
  let c2 = 0;
  let s2 = 0;
  let length = 0;
  for (let i = 1; i < raw.length; i++) {
    const dx = raw[i][0] - raw[i - 1][0];
    const dy = raw[i][1] - raw[i - 1][1];
    const l = Math.hypot(dx, dy);
    const a = 2 * Math.atan2(dy, dx);
    c2 += l * Math.cos(a);
    s2 += l * Math.sin(a);
    length += l;
  }
  // Ohne klare Richtung ist es kein Hin und Her, sondern z. B. ein Kringel.
  if (!length || Math.hypot(c2, s2) < 0.4 * length) return null;
  const angle = Math.atan2(s2, c2) / 2;
  const frame = { cos: Math.cos(angle), sin: Math.sin(angle) };
  const pts = turn(raw, frame);

  const legs = splitLegs(pts, MIN_LEG_PX / scale);
  if (legs.length < MIN_LEGS) return null;
  const seconds = Math.max(ms, 1) / 1000;
  const often = legs.length / seconds;
  const speed = (length * scale) / seconds;
  const fast = often >= MIN_LEGS_PER_S && speed >= MIN_PX_PER_S;
  if (!fast && !(often >= WIDE_LEGS_PER_S && speed >= WIDE_PX_PER_S)) return null;

  // Mehrmals eingekreist: Die Bahnen liegen nur oben und unten, die Mitte ist leer.
  const leg = median(legs.map((l) => l.hi - l.lo));
  const mids = legs.map((l) => median(l.pts.map((p) => p[1]))).sort((a, b) => a - b);
  const range = mids[mids.length - 1] - mids[0];
  if (range > 0.15 * leg && largestGap(mids) > 0.55 * range) return null;
  // An den Wendestellen liegen die Bahnen paarweise, dort ist jede zweite
  // Lücke doppelt so groß wie im Mittel.
  const gap = Math.min(0.6 * leg, Math.max((GAP * range) / (legs.length - 1), 0.15 * leg));
  return { frame, legs, leg, gap, box: bounds(pts) };
}

/**
 * IDs der Striche, die die Kritzelei k (aus kritzelei()) überdeckt.
 * strokes: Striche des Whiteboards, ohne die Kritzelei selbst.
 */
export function ueberkritzelt(k, strokes) {
  const out = [];
  let touched = false;
  for (const s of strokes) {
    const pts = turn(toPoints(s.pts), k.frame);
    const parts = splitParts(s, pts);
    if (!pts.length) continue;
    const box = bounds(pts);
    if (box.x1 < k.box.x0 || box.x0 > k.box.x1 || box.y1 < k.box.y0 || box.y0 > k.box.y1) continue;
    if (isOutlineAround(pts, box, k.box)) continue;
    // Kleines wie i-Punkte darf auch an den Wendestellen liegen.
    const small = Math.hypot(box.x1 - box.x0, box.y1 - box.y0) < 0.3 * k.leg;
    const samples = parts.flatMap((p) => along(p, k.leg / 20));
    const inside = samples.filter((q) => isCovered(q, k, small ? 0 : TRIM)).length;
    if (inside < COVERED * samples.length) continue;
    // Ein Buchstabenstrich kann genau zwischen zwei Bahnen liegen. Es reicht,
    // wenn die Kritzelei irgendeinen der Striche kreuzt.
    touched ||= parts.some((p) => crosses(p, k.legs, s.size));
    out.push(s.id);
  }
  return touched ? out : [];
}

/** Zerlegt den Weg an den Wendestellen; Wackler unter min zählen nicht. */
function splitLegs(pts, min) {
  const cuts = [0];
  let dir = 0;
  let ext = 0; // bisher weitester Punkt in der aktuellen Richtung
  for (let i = 1; i < pts.length; i++) {
    const d = pts[i][0] - pts[ext][0];
    if (!dir) {
      if (Math.abs(d) >= min) {
        dir = Math.sign(d);
        ext = i;
      }
    } else if (d * dir >= 0) {
      ext = i;
    } else if (-d * dir >= min) {
      cuts.push(ext);
      dir = -dir;
      ext = i;
    }
  }
  if (dir) cuts.push(ext);
  const legs = [];
  for (let i = 1; i < cuts.length; i++) {
    const part = pts.slice(cuts[i - 1], cuts[i] + 1);
    const b = bounds(part);
    legs.push({ pts: part, lo: b.x0, hi: b.x1 });
  }
  return legs;
}

/** Liegt q zwischen den Bahnen der Kritzelei (ohne deren Enden)? */
function isCovered([x, y], k, trim) {
  const ys = [];
  for (const l of k.legs) {
    const cut = trim * (l.hi - l.lo);
    if (x < l.lo + cut || x > l.hi - cut) continue;
    for (let i = 1; i < l.pts.length; i++) {
      const [ax, ay] = l.pts[i - 1];
      const [bx, by] = l.pts[i];
      if (ax === bx || x < Math.min(ax, bx) || x > Math.max(ax, bx)) continue;
      ys.push(ay + ((by - ay) * (x - ax)) / (bx - ax));
      break;
    }
  }
  if (ys.length < 2) return false;
  ys.sort((a, b) => a - b);
  const lo = ys[0];
  const hi = ys[ys.length - 1];
  // Fast auf einer Linie hin und her: etwas Höhe dazugeben. Bei weiten Bahnen
  // zählt auch ein Stück daneben, bei dichten der äußerste Rand gar nicht:
  // Dort liegen beim Ausmalen die Umrisse.
  const spacing = Math.min((hi - lo) / (ys.length - 1), 0.6 * k.leg);
  const half = Math.max((hi - lo) / 2 + EDGE * spacing - 0.05 * Math.min(hi - lo, k.leg), 0.15 * k.leg);
  if (Math.abs(y - (lo + hi) / 2) > half) return false;
  // Große Lücke zwischen zwei Bahnen: Dort wurde nicht gekritzelt, oder beim
  // Ausmalen reichen nur einzelne Bahnen bis über den Umriss.
  const next = ys.findIndex((v) => v >= y);
  return next <= 0 || ys[next] - ys[next - 1] <= k.gap;
}

/** Geschlossener Umriss, in dem die Kritzelei liegt: Hier wird ausgemalt. */
function isOutlineAround(pts, b, k) {
  const first = pts[0];
  const last = pts[pts.length - 1];
  const diag = Math.hypot(b.x1 - b.x0, b.y1 - b.y0);
  if (pts.length < 4 || Math.hypot(last[0] - first[0], last[1] - first[1]) > 0.2 * diag) return false;
  const px = 0.1 * (k.x1 - k.x0);
  const py = 0.1 * (k.y1 - k.y0);
  return b.x0 <= k.x0 + px && b.x1 >= k.x1 - px && b.y0 <= k.y0 + py && b.y1 >= k.y1 - py;
}

/** Kreuzt oder berührt die Kritzelei den Strich? */
function crosses(pts, legs, size) {
  for (const l of legs) {
    for (let i = 1; i < l.pts.length; i++) {
      const a = l.pts[i - 1];
      const b = l.pts[i];
      if (pts.length === 1 && pointDist(pts[0], a, b) <= size) return true;
      for (let j = 1; j < pts.length; j++) {
        const c = pts[j - 1];
        const d = pts[j];
        if (side(a, b, c) * side(a, b, d) <= 0 && side(c, d, a) * side(c, d, b) <= 0) return true;
      }
    }
  }
  return false;
}

// ---------- Hilfen ----------

function toPoints(flat) {
  const out = [];
  for (let i = 0; i + 1 < flat.length; i += 3) out.push([flat[i], flat[i + 1]]);
  return out;
}

/** Teile einer Form, zwischen denen neu angesetzt wird (sonst ein Teil). */
function splitParts(s, pts) {
  if (!s.straight || !(s.pts[2] > 0)) return [pts];
  const parts = [[]];
  pts.forEach((p, i) => {
    if (i && s.pts[i * 3 + 2] === 0) parts.push([]);
    parts[parts.length - 1].push(p);
  });
  return parts;
}

/** Dreht Punkte so, dass die Kritzelei entlang der x-Achse hin und her geht. */
function turn(pts, { cos, sin }) {
  return pts.map(([x, y]) => [x * cos + y * sin, y * cos - x * sin]);
}

function bounds(pts) {
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (const [x, y] of pts) {
    x0 = Math.min(x0, x); y0 = Math.min(y0, y);
    x1 = Math.max(x1, x); y1 = Math.max(y1, y);
  }
  return { x0, y0, x1, y1 };
}

/** Gleichmäßig verteilte Punkte, damit die Länge zählt und nicht das Tempo. */
function along(pts, step) {
  const out = [pts[0]];
  for (let i = 1; i < pts.length; i++) {
    const [ax, ay] = pts[i - 1];
    const [bx, by] = pts[i];
    const n = Math.max(1, Math.round(Math.hypot(bx - ax, by - ay) / step));
    for (let j = 1; j <= n; j++) out.push([ax + ((bx - ax) * j) / n, ay + ((by - ay) * j) / n]);
  }
  return out;
}

function median(list) {
  return [...list].sort((a, b) => a - b)[Math.floor(list.length / 2)];
}

function largestGap(sorted) {
  let gap = 0;
  for (let i = 1; i < sorted.length; i++) gap = Math.max(gap, sorted[i] - sorted[i - 1]);
  return gap;
}

/** Auf welcher Seite der Geraden durch a und b liegt c (Vorzeichen)? */
function side(a, b, c) {
  return Math.sign((b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]));
}

function pointDist([px, py], [ax, ay], [bx, by]) {
  const dx = bx - ax;
  const dy = by - ay;
  const len = dx * dx + dy * dy;
  const t = len ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / len)) : 0;
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}
