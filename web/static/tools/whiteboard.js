// Frontend des Whiteboards. Die Lehrkraft zeichnet mit Stift, Finger oder
// Maus, Tafel und Schülergeräte zeigen die Striche live.
//
// Eingabe über Pointer Events: Apple Pencil (iPad) und Surface-Stift melden
// sich als pointerType "pen" mit Druckstärke. Sobald ein Stift erkannt wurde,
// zeichnet nur noch der Stift, damit die aufliegende Hand keine Striche
// macht. Die Radiertaste des Surface-Stifts radiert.
//
// Striche kommen als Live-Nachrichten (begin/points/end/remove/add/clear/all)
// und werden auf ein Canvas gezeichnet. Fertige Striche liegen auf einer
// zwischengespeicherten Ebene, nur Striche, die gerade entstehen, werden
// bei jedem Bild neu gezeichnet.
import { h } from "/js/client.js";
import { farbschema } from "/js/farbschema.js";

const WIDTH = 10000; // Breite der Fläche in Einheiten (wie im Go-Teil)
const PREFS_KEY = "dlb-whiteboard";

/** Farben: Namen der CSS-Variablen, damit sie zum Farbschema der Tafel passen. */
export const COLORS = [
  ["fg", "Schwarz oder Weiß (je nach Farbschema)"], ["rot", "Rot"], ["blau", "Blau"], ["gruen", "Grün"],
  ["gelb", "Gelb"], ["orange", "Orange"], ["lila", "Lila"], ["pink", "Pink"],
];
const SIZES = [["fein", 25], ["mittel", 50], ["dick", 100]];
const MARKER_FACTOR = 3.5;
const PAPERS = [["", "Leer"], ["karo", "Karo"], ["linien", "Linien"], ["punkte", "Punkte"]];

/** Breite eines Strichs bei Druck p (0 bis 100). */
function widthAt(size, p) {
  return size * (0.3 + 1.4 * (p / 100));
}

// ---------- Modell und Zeichnen ----------

class Surface {
  constructor(box) {
    this.box = box;
    this.canvas = h("canvas", { class: "wb-canvas", "aria-hidden": "true" });
    box.append(this.canvas);
    this.ctx = this.canvas.getContext("2d");
    this.base = document.createElement("canvas"); // fertige Striche
    this.strokes = [];
    this.byId = new Map();
    this.active = new Set(); // Striche, die gerade entstehen
    this.drawn = 0; // so viele Striche liegen schon auf der Ebene base
    this.baseDirty = true;
    this.frame = 0;
    this.W = 0;
    this.H = 0;
    this.scale = 1;
    this.offX = 0;
    this.offY = 0;
    this.fixedAspect = 0;
    this.extent = { x: WIDTH, y: 0 };
    this.palette = {};
    this.ro = new ResizeObserver(() => this.resize());
    this.ro.observe(box);
  }

  destroy() {
    this.ro.disconnect();
    if (this.frame) cancelAnimationFrame(this.frame);
  }

  resize() {
    const r = this.box.getBoundingClientRect();
    const W = Math.max(1, Math.round(r.width));
    const H = Math.max(1, Math.round(r.height));
    if (W === this.W && H === this.H) return;
    this.W = W;
    this.H = H;
    const dpr = Math.min(window.devicePixelRatio || 1, 3);
    this.dpr = dpr;
    for (const c of [this.canvas, this.base]) {
      c.width = Math.round(W * dpr);
      c.height = Math.round(H * dpr);
    }
    this.canvas.style.width = `${W}px`;
    this.canvas.style.height = `${H}px`;
    // Raster des Papiers wächst mit der Fläche.
    this.box.style.setProperty("--wb-raster", `${(W / 25).toFixed(2)}px`);
    this.updateScale();
    this.invalidate();
  }

  /** Maßstab: Breite der Fläche = WIDTH; ragt etwas heraus, wird alles kleiner. */
  updateScale() {
    if (!this.W) return;
    // Im Vollbild gilt die Form der Kachel auf der Tafel (fixedAspect),
    // sonst die Form der Fläche selbst.
    const pageH = this.fixedAspect ? WIDTH / this.fixedAspect : (WIDTH * this.H) / this.W;
    const ex = Math.max(WIDTH, this.extent.x);
    const ey = Math.max(pageH, this.extent.y);
    const s = Math.min(this.W / ex, this.H / ey);
    // Hat die Fläche eine andere Form als der Inhalt, mittig zeigen.
    const offX = Math.max(0, (this.W - ex * s) / 2);
    const offY = this.fixedAspect ? Math.max(0, (this.H - ey * s) / 2) : 0;
    if (Math.abs(s - this.scale) > 1e-9 || Math.abs(offX - this.offX) > 0.5 || Math.abs(offY - this.offY) > 0.5) {
      this.scale = s;
      this.offX = offX;
      this.offY = offY;
      this.baseDirty = true;
    }
  }

  /** Einheiten pro CSS-Pixel bei der aktuellen Größe (für die Eingabe). */
  toUnits(px, py) {
    return [Math.round((px - this.offX) / this.scale), Math.round((py - this.offY) / this.scale)];
  }

  grow(s, from = 0) {
    const pad = s.size;
    for (let i = from * 3; i < s.pts.length; i += 3) {
      if (s.pts[i] + pad > this.extent.x) this.extent.x = s.pts[i] + pad;
      if (s.pts[i + 1] + pad > this.extent.y) this.extent.y = s.pts[i + 1] + pad;
    }
  }

  recomputeExtent() {
    this.extent = { x: WIDTH, y: 0 };
    for (const s of this.strokes) this.grow(s);
  }

  readPalette() {
    // Ohne Platz im Dokument gibt es keine Farben; später erneut lesen.
    if (!this.box.isConnected) return false;
    const cs = getComputedStyle(this.box);
    const p = {};
    for (const [name] of COLORS) {
      p[name] = cs.getPropertyValue(`--${name}`).trim() || "#888";
      p[`marker-${name}`] = cs.getPropertyValue(`--wb-marker-${name}`).trim() || p[name];
    }
    const changed = Object.keys(p).some((n) => p[n] !== this.palette[n]);
    this.palette = p;
    return changed;
  }

  /** Farbschema kann sich geändert haben (wird bei jedem Zustand geprüft). */
  refreshColors() {
    if (this.readPalette()) this.invalidate();
  }

  invalidate() {
    this.baseDirty = true;
    this.schedule();
  }

  schedule() {
    if (!this.frame) this.frame = requestAnimationFrame(() => this.render());
  }

  // Live-Nachrichten anwenden. Alles ist so gebaut, dass doppelte
  // Nachrichten (eigenes Echo vom Server) nichts verdoppeln.
  apply(m) {
    switch (m?.op) {
      case "all":
        this.strokes = (m.strokes || []).map(norm);
        this.byId = new Map(this.strokes.map((s) => [s.id, s]));
        this.active.clear();
        this.recomputeExtent();
        break;
      case "begin": {
        if (!m.stroke || this.byId.has(m.stroke.id)) return;
        const s = norm(m.stroke);
        this.strokes.push(s);
        this.byId.set(s.id, s);
        this.active.add(s.id);
        this.grow(s);
        break;
      }
      case "points": {
        const s = this.byId.get(m.id);
        if (!s || !Array.isArray(m.pts)) return;
        const have = s.pts.length / 3;
        const skip = have - m.from;
        if (skip < 0 || skip * 3 >= m.pts.length) return;
        s.pts.push(...m.pts.slice(skip * 3));
        this.grow(s, have);
        if (!this.active.has(s.id)) this.baseDirty = true;
        break;
      }
      case "end":
        this.finish(m.id);
        break;
      case "remove": {
        const gone = new Set(m.ids || []);
        this.strokes = this.strokes.filter((s) => !gone.has(s.id));
        for (const id of gone) {
          this.byId.delete(id);
          this.active.delete(id);
        }
        this.recomputeExtent();
        this.baseDirty = true;
        break;
      }
      case "add":
        for (const it of m.items || []) {
          if (!it.stroke || this.byId.has(it.stroke.id)) continue;
          const s = norm(it.stroke);
          this.strokes.splice(Math.min(it.index, this.strokes.length), 0, s);
          this.byId.set(s.id, s);
          this.grow(s);
        }
        this.baseDirty = true;
        break;
      case "clear":
        this.strokes = [];
        this.byId.clear();
        this.active.clear();
        this.recomputeExtent();
        this.baseDirty = true;
        break;
      default:
        return;
    }
    this.updateScale();
    this.schedule();
  }

  /** Strich ist fertig: auf die Ebene der fertigen Striche legen. */
  finish(id) {
    if (!this.active.delete(id)) return;
    const i = this.strokes.findIndex((s) => s.id === id);
    // Nur anhängen, wenn kein fertiger Strich darüber liegt; sonst neu aufbauen.
    if (!this.baseDirty && i >= 0 && this.strokes.slice(i + 1).every((s) => this.active.has(s.id))) {
      this.drawStroke(this.baseCtx(), this.strokes[i]);
    } else {
      this.baseDirty = true;
    }
    this.schedule();
  }

  baseCtx() {
    const c = this.base.getContext("2d");
    c.setTransform(this.dpr * this.scale, 0, 0, this.dpr * this.scale, this.dpr * this.offX, this.dpr * this.offY);
    return c;
  }

  render() {
    this.frame = 0;
    if (!this.W) return;
    if (this.baseDirty) {
      this.baseDirty = false;
      // Die Fläche kann umgezogen sein (z. B. auf die Schülerbühne) oder das
      // Farbschema hat gewechselt.
      this.readPalette();
      const b = this.base.getContext("2d");
      b.setTransform(1, 0, 0, 1, 0, 0);
      b.clearRect(0, 0, this.base.width, this.base.height);
      const c = this.baseCtx();
      for (const s of this.strokes) if (!this.active.has(s.id)) this.drawStroke(c, s);
    }
    const ctx = this.ctx;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.drawImage(this.base, 0, 0);
    if (this.active.size) {
      ctx.setTransform(this.dpr * this.scale, 0, 0, this.dpr * this.scale, this.dpr * this.offX, this.dpr * this.offY);
      for (const s of this.strokes) if (this.active.has(s.id)) this.drawStroke(ctx, s);
    }
  }

  drawStroke(ctx, s, palette = this.palette) {
    const pts = s.pts;
    const n = pts.length / 3;
    if (!n) return;
    const color = (s.kind === "marker" && palette[`marker-${s.color}`]) || palette[s.color] || palette.fg;
    ctx.save();
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = color;
    ctx.fillStyle = color;
    if (s.kind === "marker") {
      // Textmarker: gleich breit, durchscheinend, ein einziger Pfad, damit
      // sich der Strich nicht selbst abdunkelt.
      ctx.globalAlpha = 0.42;
      ctx.lineWidth = s.size;
      ctx.beginPath();
      ctx.moveTo(pts[0], pts[1]);
      if (n === 1) ctx.lineTo(pts[0] + 0.1, pts[1]);
      smoothPath(ctx, pts, n);
      ctx.stroke();
    } else if (n === 1) {
      ctx.beginPath();
      ctx.arc(pts[0], pts[1], widthAt(s.size, pts[2]) / 2, 0, Math.PI * 2);
      ctx.fill();
    } else {
      // Stift: Breite folgt dem Druck, deshalb Stück für Stück.
      let px = pts[0];
      let py = pts[1];
      for (let i = 1; i < n; i++) {
        const x = pts[i * 3];
        const y = pts[i * 3 + 1];
        const last = i === n - 1;
        const mx = last ? x : (x + pts[i * 3 + 3]) / 2;
        const my = last ? y : (y + pts[i * 3 + 4]) / 2;
        ctx.lineWidth = widthAt(s.size, (pts[i * 3 - 1] + pts[i * 3 + 2]) / 2);
        ctx.beginPath();
        ctx.moveTo(px, py);
        ctx.quadraticCurveTo(x, y, mx, my);
        ctx.stroke();
        px = mx;
        py = my;
      }
    }
    ctx.restore();
  }

  /** Striche, die der Radierer an Punkt (x, y) mit Radius r berührt. */
  hits(x, y, r) {
    const out = [];
    for (const s of this.strokes) {
      const pad = r + (s.kind === "marker" ? s.size : widthAt(s.size, 100)) / 2;
      const pts = s.pts;
      for (let i = 0; i < pts.length; i += 3) {
        const x0 = pts[i];
        const y0 = pts[i + 1];
        const x1 = i + 3 < pts.length ? pts[i + 3] : x0;
        const y1 = i + 3 < pts.length ? pts[i + 4] : y0;
        if (segDist(x, y, x0, y0, x1, y1) <= pad) {
          out.push(s.id);
          break;
        }
      }
    }
    return out;
  }

  /** Zeichnet alles als Bild (für „Als Bild speichern“). */
  toBlob(background, cb) {
    const W = 2400;
    const ratio = this.W && this.H ? this.H / this.W : 0.625;
    const c = document.createElement("canvas");
    c.width = W;
    c.height = Math.round(W * ratio);
    const ctx = c.getContext("2d");
    ctx.fillStyle = background;
    ctx.fillRect(0, 0, c.width, c.height);
    // Papier mitspeichern (wie im CSS: Raster = Breite / 25, Karo halb so groß).
    const paper = this.box.dataset.papier || "";
    if (paper) {
      const g = W / 25;
      ctx.fillStyle = ctx.strokeStyle = getComputedStyle(this.box).getPropertyValue("--wb-linie").trim() || "rgba(128, 128, 128, .28)";
      ctx.lineWidth = 2;
      ctx.beginPath();
      if (paper === "karo") {
        for (let x = g / 2; x < W; x += g / 2) ctx.rect(Math.round(x), 0, 2, c.height);
        for (let y = g / 2; y < c.height; y += g / 2) ctx.rect(0, Math.round(y), W, 2);
        ctx.fill();
      } else if (paper === "linien") {
        for (let y = g; y < c.height; y += g) ctx.rect(0, Math.round(y) - 2, W, 2);
        ctx.fill();
      } else if (paper === "punkte") {
        for (let y = g / 2; y < c.height; y += g) for (let x = g / 2; x < W; x += g) {
          ctx.moveTo(x + 3, y);
          ctx.arc(x, y, 3, 0, Math.PI * 2);
        }
        ctx.fill();
      }
    }
    const pageH = WIDTH * ratio;
    const s = Math.min(W / Math.max(WIDTH, this.extent.x), c.height / Math.max(pageH, this.extent.y));
    ctx.setTransform(s, 0, 0, s, 0, 0);
    for (const st of this.strokes) this.drawStroke(ctx, st);
    c.toBlob(cb, "image/png");
  }
}

function norm(s) {
  return { id: s.id, kind: s.kind, color: s.color, size: s.size, pts: Array.isArray(s.pts) ? s.pts.slice() : [] };
}

/** Glatte Linie durch die Mittelpunkte zwischen den Punkten. */
function smoothPath(ctx, pts, n) {
  for (let i = 1; i < n; i++) {
    const x = pts[i * 3];
    const y = pts[i * 3 + 1];
    if (i === n - 1) ctx.lineTo(x, y);
    else ctx.quadraticCurveTo(x, y, (x + pts[i * 3 + 3]) / 2, (y + pts[i * 3 + 4]) / 2);
  }
}

function segDist(px, py, x0, y0, x1, y1) {
  const dx = x1 - x0;
  const dy = y1 - y0;
  const len = dx * dx + dy * dy;
  let t = len ? ((px - x0) * dx + (py - y0) * dy) / len : 0;
  t = Math.max(0, Math.min(1, t));
  return Math.hypot(px - (x0 + t * dx), py - (y0 + t * dy));
}

// ---------- Gemeinsam für alle Rollen ----------

/** Fläche mit Papier und Live-Anbindung; holt beim Start den Stand. */
function viewer(el, ctx, extraClass = "") {
  const box = h("div", { class: `wb-flaeche ${extraClass}` });
  el.append(box);
  const surface = new Surface(box);
  const sync = () => ctx.action("sync");
  window.addEventListener("dlb-verbunden", sync);
  sync();
  return {
    box,
    surface,
    update(v) {
      if (!v) return;
      box.dataset.papier = v.paper || "";
      el.style.setProperty("--wb-aspect", String(v.aspect || 1.6));
      surface.refreshColors();
    },
    live: (m) => surface.apply(m),
    destroy() {
      window.removeEventListener("dlb-verbunden", sync);
      surface.destroy();
    },
  };
}

/** Lädt die Zeichnung mit Papier und Kachelfarbe als PNG herunter. */
function saveImage(box, surface) {
  const bg = getComputedStyle(box).getPropertyValue("--b-tile").trim() || "#ffffff";
  surface.toBlob(bg, (blob) => {
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    const a = h("a", { href: url, download: "whiteboard.png" });
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  });
}

// ---------- Schüler: Vollbild ----------

/**
 * Schüleransicht mit Knopf „Groß“: Die Fläche füllt dann den ganzen
 * Bildschirm des Geräts (wo möglich im echten Vollbild des Browsers) und
 * bleibt live. Schaltet die Lehrkraft „Bei allen Schülern groß zeigen“ ein,
 * öffnet sie sich von selbst; schließen kann jeder für sich.
 */
function studentView(el, ctx) {
  const v0 = viewer(el, ctx);
  const { box, surface } = v0;
  const holder = h("div", { class: "wb-halter" });
  box.replaceWith(holder);
  holder.append(box);
  const openBtn = h("button", { type: "button", class: "wb-knopf wb-gross-schueler", title: "Groß zeigen", "aria-label": "Whiteboard groß zeigen", onclick: () => setBig(true, true) }, icon(ICONS.gross));
  // „Als Bild speichern“ nur, wenn die Lehrkraft es erlaubt (Schalter bei ihr).
  const saveBtn = h("button", { type: "button", class: "wb-knopf", title: "Als Bild speichern", "aria-label": "Whiteboard als Bild speichern", onclick: () => saveImage(box, surface) }, icon(ICONS.speichern));
  const bigSave = h("button", { type: "button", class: "wb-knopf", title: "Als Bild speichern", "aria-label": "Whiteboard als Bild speichern", onclick: () => saveImage(box, surface) }, icon(ICONS.speichern));
  holder.append(h("div", { class: "wb-schueler-knoepfe" }, saveBtn, openBtn));
  // Schwebende Knöpfe statt einer Leiste, damit die Fläche den ganzen Bildschirm hat.
  const fsBtn = h("button", { type: "button", class: "wb-knopf", title: "Vollbild", "aria-label": "Vollbild", onclick: () => enterFullscreen() }, icon(ICONS.gross));
  const closeBtn = h("button", { type: "button", class: "wb-knopf", title: "Schließen", "aria-label": "Schließen", onclick: () => setBig(false) }, icon(ICONS.zu));
  const overlay = h("div", { class: "wb-vollbild wb-vollbild-schueler", role: "dialog", "aria-label": "Whiteboard groß" },
    h("div", { class: "wb-schwebend" }, bigSave, fsBtn, closeBtn));
  let big = false;
  let aspect = 1.6;
  let lastTeacherBig = false;

  const fsElement = () => document.fullscreenElement || document.webkitFullscreenElement;
  const canFullscreen = !!(overlay.requestFullscreen || overlay.webkitRequestFullscreen);
  function enterFullscreen() {
    // Nur nach einem Antippen erlaubt; iPhones können es für Seiten nicht.
    try {
      const p = overlay.requestFullscreen ? overlay.requestFullscreen() : overlay.webkitRequestFullscreen?.();
      p?.catch?.(() => {});
    } catch {
      // dann eben nur bildschirmfüllend in der Seite
    }
  }
  function exitFullscreen() {
    if (fsElement() !== overlay) return;
    try {
      const p = document.exitFullscreen ? document.exitFullscreen() : document.webkitExitFullscreen?.();
      p?.catch?.(() => {});
    } catch {
      // nichts zu tun
    }
  }
  function onFullscreen() {
    fsBtn.hidden = !canFullscreen || fsElement() === overlay;
  }
  document.addEventListener("fullscreenchange", onFullscreen);
  document.addEventListener("webkitfullscreenchange", onFullscreen);

  function setBig(on, tapped = false) {
    if (on === big) return;
    big = on;
    if (on) {
      // Farben wie die Kachel: Farbschema der Bühne, sonst des Geräts.
      const buehne = el.closest("[data-tafel]");
      overlay.dataset.tafel = buehne?.dataset.tafel || farbschema();
      overlay.dataset.kachel = buehne?.dataset.kachel || "";
      surface.fixedAspect = aspect;
      overlay.prepend(box);
      document.body.append(overlay);
      document.documentElement.classList.add("wb-offen");
      onFullscreen();
      if (tapped && canFullscreen) enterFullscreen();
      closeBtn.focus();
    } else {
      exitFullscreen();
      surface.fixedAspect = 0;
      holder.prepend(box);
      overlay.remove();
      document.documentElement.classList.remove("wb-offen");
    }
  }
  function onKey(e) {
    if (big && e.key === "Escape" && fsElement() !== overlay) {
      e.preventDefault();
      setBig(false);
    }
  }
  document.addEventListener("keydown", onKey);

  return {
    update(v) {
      if (!v) return;
      v0.update(v);
      aspect = v.aspect || 1.6;
      saveBtn.hidden = bigSave.hidden = v.save === false;
      if (big && surface.fixedAspect !== aspect) {
        surface.fixedAspect = aspect;
        surface.updateScale();
        surface.invalidate();
      }
      // Nur beim Umschalten der Lehrkraft folgen, damit Schließen hält.
      const teacherBig = !!v.big;
      if (teacherBig !== lastTeacherBig) setBig(teacherBig);
      lastTeacherBig = teacherBig;
    },
    live: v0.live,
    destroy() {
      setBig(false);
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("fullscreenchange", onFullscreen);
      document.removeEventListener("webkitfullscreenchange", onFullscreen);
      v0.destroy();
    },
  };
}

// ---------- Lehrkraft: Zeichnen ----------

function loadPrefs() {
  try {
    return { tool: "stift", color: "fg", size: 1, penOnly: false, penSeen: false, ...JSON.parse(localStorage.getItem(PREFS_KEY) || "{}") };
  } catch {
    return { tool: "stift", color: "fg", size: 1, penOnly: false, penSeen: false };
  }
}

const SVG = "http://www.w3.org/2000/svg";
/** Kleines, selbst gezeichnetes Symbol (24×24, Linien in Textfarbe). */
function icon(paths) {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "wb-symbol");
  svg.setAttribute("aria-hidden", "true");
  for (const d of paths) {
    const p = document.createElementNS(SVG, "path");
    p.setAttribute("d", d);
    svg.append(p);
  }
  return svg;
}
const ICONS = {
  stift: ["M4 20l1.2-4.6L16.5 4.1a2 2 0 0 1 2.8 0l.6.6a2 2 0 0 1 0 2.8L8.6 18.8z", "M14.5 6l3.5 3.5"],
  marker: ["M7 14l7.5-9.5 5 4L12 18z", "M7 14l-1.5 4.5L12 18", "M4 21h8"],
  radierer: ["M8.5 20l-4.6-4.6a1.8 1.8 0 0 1 0-2.6l8.6-8.6a1.8 1.8 0 0 1 2.6 0l5 5a1.8 1.8 0 0 1 0 2.6L12.5 20z", "M8 9l7 7", "M8.5 20H20"],
  undo: ["M9 7L4.5 11.5 9 16", "M4.5 11.5H14a5.5 5.5 0 0 1 0 11h-2"],
  redo: ["M15 7l4.5 4.5L15 16", "M19.5 11.5H10a5.5 5.5 0 0 0 0 11h2"],
  gross: ["M4 9V4h5", "M20 9V4h-5", "M4 15v5h5", "M20 15v5h-5"],
  fertig: ["M5 12.5l4.5 4.5L19 7.5"],
  zu: ["M6 6l12 12", "M18 6L6 18"],
  speichern: ["M12 4v11", "M7.5 10.5L12 15l4.5-4.5", "M4.5 16.5v2.5a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-2.5"],
  tafel: ["M3 5h18v12H3z", "M7 9l-2 2 2 2", "M17 9l2 2-2 2", "M9 21h6M12 17v4"],
  // Zahnrad: acht Zacken und ein Loch in der Mitte.
  einstellungen: [
    "M10.1 5.1L10.4 2.6L13.6 2.6L13.9 5.1L15.5 5.7L17.5 4.2L19.8 6.5L18.3 8.5L18.9 10.1L21.4 10.4L21.4 13.6L18.9 13.9L18.3 15.5L19.8 17.5L17.5 19.8L15.5 18.3L13.9 18.9L13.6 21.4L10.4 21.4L10.1 18.9L8.5 18.3L6.5 19.8L4.2 17.5L5.7 15.5L5.1 13.9L2.6 13.6L2.6 10.4L5.1 10.1L5.7 8.5L4.2 6.5L6.5 4.2L8.5 5.7z",
    "M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6z",
  ],
};

function teacherView(el, ctx) {
  const prefs = loadPrefs();
  const save = () => localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
  const v0 = viewer(el, ctx, "wb-lk-flaeche wb-tafelfarben");
  const { box, surface } = v0;
  box.setAttribute("aria-label", "Zeichenfläche");
  let view = null;

  // --- Werkzeugleiste ---
  const toolBtn = (id, label) =>
    h("button", { type: "button", class: "wb-knopf", "data-wb-tool": id, title: label, "aria-label": label, onclick: () => setPref("tool", id) }, icon(ICONS[id]));
  const tools = [toolBtn("stift", "Stift"), toolBtn("marker", "Textmarker"), toolBtn("radierer", "Radierer (löscht ganze Striche)")];
  const colorBtns = COLORS.map(([c, label]) =>
    h("button", { type: "button", class: `wb-farbe wb-farbe-${c}`, "data-wb-color": c, title: label, "aria-label": label, onclick: () => setPref("color", c) }));
  const sizeBtns = SIZES.map(([label], i) =>
    h("button", { type: "button", class: `wb-knopf wb-dicke wb-dicke-${i}`, "data-wb-size": String(i), title: `Strich ${label}`, "aria-label": `Strich ${label}`, onclick: () => setPref("size", i) }, h("span", {})));
  // Farbtupfer in den Farben der Tafel-Kacheln (Weiß statt Schwarz auf dunkler Tafel).
  const colorGroup = h("div", { class: "wb-gruppe wb-farben wb-tafelfarben" }, ...colorBtns);
  const undo = h("button", { type: "button", class: "wb-knopf", title: "Rückgängig (Strg+Z)", "aria-label": "Rückgängig", onclick: () => ctx.action("undo") }, icon(ICONS.undo));
  const redo = h("button", { type: "button", class: "wb-knopf", title: "Wiederholen (Strg+Y)", "aria-label": "Wiederholen", onclick: () => ctx.action("redo") }, icon(ICONS.redo));
  const bigBtn = h("button", { type: "button", class: "wb-knopf wb-gross", title: "Groß zeichnen", "aria-label": "Groß zeichnen", onclick: () => setBig(!big) }, icon(ICONS.gross), h("span", { class: "wb-gross-text" }, "Groß zeichnen"));
  // Kachel über die ganze Tafel und zurück (wie Doppelklick auf der Bühne).
  const fillBtn = h("button", { type: "button", class: "small wb-fuellen", "aria-pressed": "false", onclick: () => ctx.toggleFull?.() }, "Tafel füllen");
  fillBtn.hidden = true;
  const menuBtn = h("button", { type: "button", class: "wb-knopf wb-menue-knopf", title: "Einstellungen", "aria-label": "Einstellungen",
    "aria-haspopup": "true", "aria-expanded": "false", onclick: (e) => (e.stopPropagation(), setMenu(menu.hidden)) }, icon(ICONS.einstellungen));
  const bar = h("div", { class: "wb-leiste", role: "toolbar", "aria-label": "Zeichenwerkzeuge" },
    h("div", { class: "wb-gruppe" }, ...tools),
    colorGroup,
    h("div", { class: "wb-gruppe" }, ...sizeBtns),
    h("div", { class: "wb-gruppe" }, undo, redo),
    h("div", { class: "wb-gruppe wb-rechts" }, menuBtn, bigBtn),
  );

  // --- Einstellungen im Menü (⚙) ---
  // Beim Whiteboard liegt die Hand beim Schreiben auf der unteren Hälfte.
  // Deshalb steht unter der Fläche nichts: Alles Weitere öffnet das
  // Zahnrad oben in einem Menü über der Fläche, auch beim großen Zeichnen.
  const paper = h("select", { "aria-label": "Papier", onchange: () => ctx.action("paper", { paper: paper.value }) },
    ...PAPERS.map(([v, label]) => h("option", { value: v }, label)));
  const penOnly = h("input", { type: "checkbox", onchange: () => setPref("penOnly", penOnly.checked) });
  const studentsBig = h("input", { type: "checkbox", onchange: () => ctx.action("big", { on: studentsBig.checked }) });
  const studentsSave = h("input", { type: "checkbox", onchange: () => ctx.action("save", { on: studentsSave.checked }) });
  const savePng = h("button", { type: "button", class: "small", onclick: download }, "Als Bild speichern");
  const clear = h("button", { type: "button", class: "small danger", onclick: () => ctx.action("clear") }, "Alles löschen");
  const hint = h("p", { class: "small-text muted wb-hinweis" });
  const teil = (art, titel, ...kinder) =>
    h("div", { class: "wb-menue-teil", "data-ab": art }, h("p", { class: "wb-menue-titel" }, titel), h("div", { class: "ab-body" }, ...kinder));
  const menu = h("div", { class: "wb-menue", role: "dialog", "aria-label": "Einstellungen des Whiteboards", hidden: true },
    teil("darstellung", "Darstellung",
      h("div", { class: "row" }, h("label", { class: "inline" }, "Papier ", paper), fillBtn),
    ),
    teil("zeichnen", "Zeichnen",
      h("label", { class: "inline" }, penOnly, " Nur der Stift zeichnet (Hand darf aufliegen)"),
      hint,
    ),
    teil("schueler", "Schülergeräte",
      h("label", { class: "inline", title: "Das Whiteboard füllt bei allen Schülern den Bildschirm. Schließen kann jeder selbst, mit „Groß“ geht es wieder auf." }, studentsBig, " Bei allen Schülern groß zeigen"),
      h("label", { class: "inline", title: "Schüler bekommen einen Knopf, mit dem sie das Whiteboard als Bild speichern können." }, studentsSave, " Schüler dürfen als Bild speichern"),
    ),
    h("div", { class: "ab-fuss" }, savePng, h("span", { class: "spacer" }), clear),
  );
  function setMenu(on) {
    menu.hidden = !on;
    menuBtn.classList.toggle("aktiv", on);
    menuBtn.setAttribute("aria-expanded", String(on));
  }
  // Ein Tipp neben das Menü schließt es.
  function outside(e) {
    if (!menu.hidden && !menu.contains(e.target) && !menuBtn.contains(e.target)) setMenu(false);
  }
  document.addEventListener("pointerdown", outside, true);

  // Das Menü hängt am Zahnrad und liegt über der Fläche.
  menuBtn.parentNode.append(menu);
  const drawing = h("div", { class: "wb-zeichnen" }, bar, box);
  el.append(drawing);

  function setPref(k, v) {
    prefs[k] = v;
    save();
    paint();
  }
  function paint() {
    for (const b of tools) b.classList.toggle("aktiv", b.dataset.wbTool === prefs.tool);
    for (const b of colorBtns) b.classList.toggle("aktiv", b.dataset.wbColor === prefs.color);
    for (const b of sizeBtns) b.classList.toggle("aktiv", Number(b.dataset.wbSize) === prefs.size);
    for (const b of [...tools, ...colorBtns, ...sizeBtns]) b.setAttribute("aria-pressed", String(b.classList.contains("aktiv")));
    penOnly.checked = prefs.penOnly;
    box.dataset.werkzeug = prefs.tool;
    hint.textContent = prefs.penSeen
      ? "Stift erkannt. Mit „Nur der Stift zeichnet“ kann die Hand auf dem Bildschirm liegen. Die Radiertaste des Stifts radiert."
      : "Zeichnen mit Stift, Finger oder Maus. Mit Apple Pencil oder Surface-Stift zählt die Druckstärke.";
  }
  paint();

  // --- Form der Kachel: gleich wie auf der Tafel ---
  let aspect = 1.6;
  function fitShape() {
    const t = ctx.tile?.();
    const a = t?.aspect || view?.aspect || 1.6;
    if (t?.scheme) box.dataset.tafel = colorGroup.dataset.tafel = t.scheme;
    fillBtn.hidden = !t?.aspect || !ctx.toggleFull;
    fillBtn.classList.toggle("active", !!t?.full);
    fillBtn.setAttribute("aria-pressed", String(!!t?.full));
    fillBtn.textContent = t?.full ? "Vorherige Größe" : "Tafel füllen";
    fillBtn.title = t?.full ? "Wieder die vorherige Größe auf der Tafel" : "Auf der Tafel bildfüllend";
    if (t) box.dataset.kachel = colorGroup.dataset.kachel = t.kachel || "";
    surface.refreshColors();
    if (Math.abs(a - aspect) > 0.005) {
      aspect = a;
      el.style.setProperty("--wb-aspect", String(a));
      if (big) layoutBig();
    }
    // Schmale Schülergeräte kennen so die Form der Kachel.
    if (t?.aspect && view && Math.abs(t.aspect - view.aspect) > 0.02) ctx.action("aspect", { value: t.aspect });
  }

  // --- Groß zeichnen: Fläche füllt den Bildschirm ---
  let big = false;
  const overlay = h("div", { class: "wb-vollbild", role: "dialog", "aria-label": "Whiteboard groß" });
  const doneBtn = h("button", { type: "button", class: "wb-knopf primary", title: "Fertig", "aria-label": "Fertig", onclick: () => setBig(false) }, icon(ICONS.fertig), h("span", {}, "Fertig"));
  function layoutBig() {
    const barH = bar.getBoundingClientRect().height + 16;
    const aw = window.innerWidth - 16;
    const ah = window.innerHeight - barH - 16;
    const w = Math.min(aw, ah * aspect);
    box.style.width = `${Math.floor(w)}px`;
    box.style.height = `${Math.floor(w / aspect)}px`;
  }
  function setBig(on) {
    big = on;
    if (on) {
      overlay.dataset.tafel = box.dataset.tafel || "dunkel";
      overlay.dataset.kachel = box.dataset.kachel || "";
      overlay.append(drawing);
      bar.querySelector(".wb-rechts").append(doneBtn);
      bigBtn.hidden = true;
      document.body.append(overlay);
      document.documentElement.classList.add("wb-offen");
      layoutBig();
      window.addEventListener("resize", layoutBig);
    } else {
      window.removeEventListener("resize", layoutBig);
      box.style.width = box.style.height = "";
      doneBtn.remove();
      bigBtn.hidden = false;
      el.prepend(drawing);
      overlay.remove();
      document.documentElement.classList.remove("wb-offen");
    }
  }
  function onKey(e) {
    if (!big && !el.contains(document.activeElement)) return;
    const mod = e.ctrlKey || e.metaKey;
    if (e.key === "Escape" && !menu.hidden) setMenu(false);
    else if (big && e.key === "Escape") setBig(false);
    else if (mod && e.key.toLowerCase() === "z" && !e.shiftKey) ctx.action("undo");
    else if (mod && (e.key.toLowerCase() === "y" || (e.key.toLowerCase() === "z" && e.shiftKey))) ctx.action("redo");
    else return;
    e.preventDefault();
    e.stopPropagation(); // Escape schließt sonst auch das Einstellungsfenster
  }
  document.addEventListener("keydown", onKey, true);

  // --- Zeichnen ---
  let current = null; // {pointerId, type, stroke, sent, timer, erase}
  let lastPen = 0; // Ende des letzten Stiftstrichs (Handballen kurz danach ignorieren)
  const rand = () => Math.random().toString(36).slice(2, 8);
  let counter = 0;

  function point(e) {
    const r = box.getBoundingClientRect();
    const [x, y] = surface.toUnits(e.clientX - r.left, e.clientY - r.top);
    const p = e.pointerType === "pen" && e.pressure > 0 ? Math.round(e.pressure * 100) : 50;
    return [x, y, p];
  }

  function flush() {
    if (!current || current.erase) return;
    clearTimeout(current.timer);
    current.timer = 0;
    const s = current.stroke;
    const n = s.pts.length / 3;
    if (n > current.sent) {
      ctx.action("points", { id: s.id, from: current.sent, pts: s.pts.slice(current.sent * 3) });
      current.sent = n;
    }
  }

  function eraseAt(e) {
    const [x, y] = point(e);
    const hit = surface.hits(x, y, 150);
    if (hit.length) {
      surface.apply({ op: "remove", ids: hit });
      ctx.action("erase", { ids: hit });
    }
  }

  box.addEventListener("pointerdown", (e) => {
    if (e.pointerType === "pen" && !prefs.penSeen) {
      prefs.penSeen = true;
      prefs.penOnly = true; // ab jetzt Handballen ignorieren (abschaltbar)
      save();
      paint();
    }
    // Der Stift hat immer Vorrang: Malt gerade ein Finger oder der
    // Handballen, wird dieser Strich verworfen und der Stift übernimmt.
    if (current && e.pointerType === "pen" && current.type !== "pen") abort();
    if (current) return; // nur ein Finger bzw. Stift gleichzeitig
    // Handballen und Finger: nichts zeichnen, aber auch keine Geste
    // (Scrollen, Zoomen) starten, die dem Stift die Eingabe wegnimmt.
    if (e.pointerType === "touch" && (prefs.penOnly || Date.now() - lastPen < 1000)) {
      e.preventDefault();
      return;
    }
    if (e.pointerType === "mouse" && e.button !== 0) return;
    e.preventDefault();
    try {
      box.setPointerCapture(e.pointerId);
    } catch {
      // ohne Capture geht es auch, solange der Zeiger auf der Fläche bleibt
    }
    // Radiertaste des Stifts (Surface) oder gewählter Radierer.
    const erase = prefs.tool === "radierer" || (e.buttons & 32) !== 0 || e.button === 5;
    if (erase) {
      current = { pointerId: e.pointerId, type: e.pointerType, erase: true };
      eraseAt(e);
      return;
    }
    const marker = prefs.tool === "marker";
    const base = SIZES[prefs.size]?.[1] || 50;
    const stroke = {
      id: `${rand()}${(counter++).toString(36)}`,
      kind: marker ? "marker" : "stift",
      color: prefs.color,
      size: Math.round(marker ? base * MARKER_FACTOR : base),
      pts: point(e),
    };
    surface.apply({ op: "begin", stroke });
    current = { pointerId: e.pointerId, type: e.pointerType, stroke: surface.byId.get(stroke.id), sent: 1, timer: 0 };
    ctx.action("begin", stroke);
  });

  box.addEventListener("pointermove", (e) => {
    if (!current || e.pointerId !== current.pointerId) return;
    e.preventDefault();
    const events = e.getCoalescedEvents?.() || [e];
    if (current.erase) {
      for (const ev of events.length ? events : [e]) eraseAt(ev);
      return;
    }
    const s = current.stroke;
    const from = s.pts.length / 3;
    const add = [];
    let lx = s.pts[s.pts.length - 3];
    let ly = s.pts[s.pts.length - 2];
    for (const ev of events.length ? events : [e]) {
      const [x, y, p] = point(ev);
      // Sehr nahe Punkte weglassen (spart Daten, sieht gleich aus).
      if (Math.hypot(x - lx, y - ly) < 6) continue;
      add.push(x, y, p);
      lx = x;
      ly = y;
    }
    if (!add.length) return;
    surface.apply({ op: "points", id: s.id, from, pts: add });
    // Gesammelt verschicken: höchstens etwa 25 Nachrichten pro Sekunde.
    if (s.pts.length / 3 - current.sent > 150) flush();
    else if (!current.timer) current.timer = setTimeout(flush, 40);
  });

  // Strich eines Fingers abbrechen, weil der Stift kommt (Handballen).
  function abort() {
    if (!current) return;
    clearTimeout(current.timer);
    if (!current.erase) {
      const id = current.stroke.id;
      flush();
      ctx.action("end", { id });
      surface.apply({ op: "end", id });
      surface.apply({ op: "remove", ids: [id] });
      ctx.action("erase", { ids: [id] });
    }
    current = null;
  }

  function end(e) {
    if (!current || e.pointerId !== current.pointerId) return;
    if (current.type === "pen") lastPen = Date.now();
    if (!current.erase) {
      flush();
      ctx.action("end", { id: current.stroke.id });
      surface.apply({ op: "end", id: current.stroke.id });
    }
    current = null;
  }
  box.addEventListener("pointerup", end);
  box.addEventListener("pointercancel", end);
  // Kein Kontextmenü und keine Lupe beim langen Drücken (iPad).
  box.addEventListener("contextmenu", (e) => e.preventDefault());
  // Safari: Berührungen auf der Fläche starten keine Gesten (Zoomen,
  // Doppeltipp, Lupe). Liegt die Hand beim Schreiben neben der Fläche auf,
  // darf auch dort kein Scrollen beginnen, sonst bricht Safari den Strich
  // des Stifts ab.
  const noGesture = (e) => {
    if (e.cancelable) e.preventDefault();
  };
  box.addEventListener("touchstart", noGesture, { passive: false });
  box.addEventListener("touchmove", noGesture, { passive: false });
  const whileWriting = (e) => {
    if (current?.type === "pen" && e.cancelable) e.preventDefault();
  };
  document.addEventListener("touchmove", whileWriting, { passive: false });

  function download() {
    saveImage(box, surface);
  }

  const ro = new ResizeObserver(() => requestAnimationFrame(fitShape));
  ro.observe(el);

  return {
    update(v) {
      if (!v) return;
      view = v;
      v0.update(v);
      el.style.setProperty("--wb-aspect", String(aspect));
      if (document.activeElement !== paper) paper.value = v.paper || "";
      studentsBig.checked = !!v.big;
      studentsSave.checked = v.save !== false;
      // Nach dem Zustand hat die Vorschau ihre neue Größe.
      requestAnimationFrame(fitShape);
    },
    live: v0.live,
    destroy() {
      if (big) setBig(false);
      ro.disconnect();
      document.removeEventListener("keydown", onKey, true);
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("touchmove", whileWriting);
      v0.destroy();
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("whiteboard", `whiteboard-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  if (role === "schueler") return studentView(el, ctx);
  return viewer(el, ctx);
}
