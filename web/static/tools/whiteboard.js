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
//
// Das Whiteboard hat Seiten mit eigenen Strichen. Eine Seite kann ein Bild
// als Hintergrund haben, z. B. eine PDF-Seite (aus GoodNotes o. ä.
// exportiert), die die Lehrkraft-Ansicht mit PDF.js in ein Bild umwandelt.
// Jede Live-Nachricht nennt ihre Seite; Geräte zeigen nur die aktuelle.
//
// Hält die Lehrkraft den Stift am Ende eines Strichs kurz still, wird aus
// dem Strich eine gerade Linie, ein Pfeil oder eine Form (js/formen.js). Der
// Strich bekommt dann mit „shape“ neue Punkte und wird mit geraden Stücken
// gezeichnet.
//
// Fertige Formen (Koordinatensystem, Tabelle …) kommen aus dem Formen-Menü
// (js/formen-vorlagen.js): auf die Fläche ziehen, oder antippen und auf der
// Fläche aufziehen. Bis zum Loslassen sieht sie nur dieses Gerät.
//
// Kritzelt die Lehrkraft mit dem Stift schnell über Geschriebenes, werden die
// überkritzelten Striche und die Kritzelei gelöscht (js/kritzeln.js).
//
// Mit „Markieren“ wählt die Lehrkraft Striche aus (umkreisen oder antippen,
// js/auswahl.js) und zieht sie an eine andere Stelle. „move“ nennt dabei immer
// die neue Lage der Striche; während des Ziehens (live) liegen sie obenauf.
//
// Bilder und PDF-Seiten können statt als fester Hintergrund auch frei auf der
// Seite liegen. Sie sind dann Striche der Art „bild“ mit zwei Punkten (Ecke
// links oben und rechts unten), liegen immer unter dem Geschriebenen und
// lassen sich markieren, verschieben und an der Ecke größer ziehen.
//
// Mit „Text“ tippt die Lehrkraft direkt auf die Fläche (js/tippen.js). Ein Text
// ist ein Strich der Art „text“ mit zwei Punkten (Ecken). „text“ nennt immer
// den ganzen Text; Tafel und Schülergeräte sehen schon das Tippen live.
//
// Der Laserpointer (js/laser.js) zeigt einen roten Punkt oder zieht einen
// Leuchtstrich, der von selbst verschwindet. Er gehört nicht zur Zeichnung.
import { h, toolFileUrl } from "/js/client.js";
import { isBox, rahmen, umkreist } from "/js/auswahl.js";
import { farbschema } from "/js/farbschema.js";
import { joined, lineEnds, recognize, straightLine } from "/js/formen.js";
import { cells, MAX_CELLS, vorlage, VORLAGEN } from "/js/formen-vorlagen.js";
import { kritzelei, ueberkritzelt } from "/js/kritzeln.js";
import { KEEPALIVE_MS, Laser, LINGER_MS } from "/js/laser.js";
import { isPdf, openPdf, parsePages } from "/js/pdf.js";
import { drawText, isText, scaleText, TEXT_STEP, textEditor, textLines, textSizeAt, textStepOf } from "/js/tippen.js";

const WIDTH = 10000; // Breite der Fläche in Einheiten (wie im Go-Teil)
const PREFS_KEY = "dlb-whiteboard";

/** Farben: Namen der CSS-Variablen, damit sie zum Farbschema der Tafel passen. */
export const COLORS = [
  ["fg", "Schwarz oder Weiß (je nach Farbschema)"], ["rot", "Rot"], ["blau", "Blau"], ["gruen", "Grün"],
  ["gelb", "Gelb"], ["orange", "Orange"], ["lila", "Lila"], ["pink", "Pink"],
];
// Stiftgröße: Stufen des Schiebereglers. Sechs Stufen verdoppeln die Breite,
// so lässt sie sich im feinen Bereich genauso gut einstellen wie im dicken.
const SIZE_STEPS = 24;
const SIZE_DEFAULT = 12; // 50 Einheiten
/** Strichbreite in Einheiten zu einer Stufe (0 bis SIZE_STEPS): 13 bis 200. */
const sizeAt = (step) => Math.round(12.5 * 2 ** (step / 6));
const MARKER_FACTOR = 3.5;
const MARKER_ALPHA = 0.42; // Deckkraft des Textmarkers
// Form erkennen: so lange (ms) muss der Stift am Ende stillstehen und darf
// sich dabei höchstens so weit (Bildschirmpunkte) bewegen.
const HOLD_MS = 500;
const HOLD_MOVE = 6;
const SELECTION_PAD = 8; // Abstand des Rahmens beim Markieren in Bildschirmpunkten
// Markieren: höchstens so viele Striche je Nachricht (der Server nimmt 16 KB).
const MOVE_CHUNK = 250;
const ERASE_CHUNK = 1000;
const HANDLE_R = 9; // Griff zum Ändern der Größe: Radius in Bildschirmpunkten
const MIN_PICTURE = 300; // kleinste Breite und Höhe eines Bildes in Einheiten
const PAPERS = [["", "Leer"], ["karo", "Karo"], ["linien", "Linien"], ["punkte", "Punkte"]];
// Grundfarbe der Fläche: wie die Kachel (folgt dem Farbschema) oder immer weiß.
const SURFACES = [["", "Wie die Kachel"], ["weiss", "Weiß"]];
const IMAGE_TYPES = ["image/png", "image/jpeg", "image/webp"];
const MAX_IMAGE_MB = 10;
// Schrift auf hellen Seiten (z. B. PDF): „Schwarz oder Weiß“ ist dort immer
// dunkel, sonst wäre weiße Schrift auf weißem Papier unsichtbar.
const INK_ON_PAGE = "#1f2328";
const INK_ON_DARK = "#ffffff"; // … und auf dunklen Bildern hell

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
    this.under = document.createElement("canvas"); // darunter: Hintergrund und Bilder
    this.images = new Map(); // Dateien der verschiebbaren Bilder: ID -> { img, dark }
    this.strokes = [];
    this.byId = new Map();
    this.active = new Set(); // Striche, die gerade entstehen
    this.preview = null; // Form aus dem Formen-Menü, die noch nicht abgelegt ist
    this.selected = new Set(); // markierte Striche (nur bei der Lehrkraft)
    this.lasso = null; // Schlinge, die gerade gezogen wird: [[x, y], …]
    this.onSelection = null; // meldet, wenn sich Auswahl oder ihre Lage geändert hat
    this.editing = null; // ID des Textes, der hier gerade im Schreibfeld steht
    this.mine = new Set(); // Formen, Texte und Verschiebungen, die dieses Gerät selbst setzt (Echo vom Server überspringen)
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
    this.page = null; // ID der gezeigten Seite
    this.bg = null; // Hintergrund: { src, img, ratio }
    this.laser = new Laser(this);
    this.ro = new ResizeObserver(() => this.resize());
    this.ro.observe(box);
  }

  destroy() {
    this.ro.disconnect();
    this.laser.destroy();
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
    for (const c of [this.canvas, this.base, this.under]) {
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
      this.onSelection?.();
    }
  }

  /** Einheiten pro CSS-Pixel bei der aktuellen Größe (für die Eingabe). */
  toUnits(px, py) {
    return [Math.round((px - this.offX) / this.scale), Math.round((py - this.offY) / this.scale)];
  }

  grow(s, from = 0) {
    const pad = isBox(s) ? 0 : s.size;
    for (let i = from * 3; i < s.pts.length; i += 3) {
      if (s.pts[i] + pad > this.extent.x) this.extent.x = s.pts[i] + pad;
      if (s.pts[i + 1] + pad > this.extent.y) this.extent.y = s.pts[i + 1] + pad;
    }
  }

  recomputeExtent() {
    // Ein Hintergrund liegt oben links und ist WIDTH breit.
    this.extent = { x: WIDTH, y: this.bg?.ratio ? WIDTH / this.bg.ratio : 0 };
    for (const s of this.strokes) this.grow(s);
  }

  /** Andere Seite zeigen: Striche verwerfen, der Stand kommt per sync. */
  setPage(id) {
    if (id === this.page) return false;
    this.page = id;
    this.strokes = [];
    this.byId.clear();
    this.active.clear();
    this.images.clear();
    this.laser.clear();
    this.select([]);
    this.recomputeExtent();
    this.updateScale();
    this.invalidate();
    return true;
  }

  /** Hintergrundbild der Seite setzen (src "" = keins). */
  setBackground(src) {
    if ((this.bg?.src || "") === src) return;
    this.bg = src ? { src, img: null, ratio: 0 } : null;
    this.readPalette();
    this.recomputeExtent();
    this.updateScale();
    this.invalidate();
    if (!src) return;
    const bg = this.bg;
    const img = new Image();
    img.decoding = "async";
    img.onload = () => {
      if (this.bg !== bg || !img.naturalWidth) return;
      bg.img = img;
      bg.ratio = img.naturalWidth / img.naturalHeight;
      this.recomputeExtent();
      this.updateScale();
      this.invalidate();
    };
    img.src = src;
  }

  /** Zeichnet den Hintergrund (Transformation in Einheiten ist gesetzt). */
  drawBackground(ctx) {
    const bg = this.bg;
    if (!bg?.img) return;
    ctx.drawImage(bg.img, 0, 0, WIDTH, WIDTH / bg.ratio);
  }

  /** Bilddatei zu einem Bild, lädt sie beim ersten Mal. */
  image(id) {
    let it = this.images.get(id);
    if (it) return it;
    it = { img: null, dark: null };
    this.images.set(id, it);
    const img = new Image();
    img.decoding = "async";
    img.onload = () => {
      if (this.images.get(id) !== it || !img.naturalWidth) return;
      it.img = img;
      it.dark = isDark(img);
      this.invalidate();
    };
    img.src = toolFileUrl("whiteboard", id);
    return it;
  }

  drawPicture(ctx, s) {
    const [x, y, , x1, y1] = s.pts;
    const { img } = this.image(s.image);
    if (img) return ctx.drawImage(img, x, y, x1 - x, y1 - y);
    // Noch nicht geladen: heller Platzhalter.
    ctx.save();
    ctx.fillStyle = "rgba(128, 128, 128, .25)";
    ctx.fillRect(x, y, x1 - x, y1 - y);
    ctx.restore();
  }

  /**
   * „Schwarz oder Weiß“ richtet sich auf Bildern nach deren Helligkeit, sonst
   * wäre weiße Schrift auf einer PDF-Seite unsichtbar. Es zählt, wo der Strich
   * beginnt, damit er beim Schreiben nicht umspringt.
   */
  inkAt(x, y) {
    for (let i = this.strokes.length - 1; i >= 0; i--) {
      const s = this.strokes[i];
      if (!isPicture(s) || !contains(s, x, y)) continue;
      const { dark } = this.image(s.image);
      if (dark !== null) return dark ? INK_ON_DARK : INK_ON_PAGE;
    }
    return this.palette.fg;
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
    if (this.bg) p.fg = INK_ON_PAGE;
    const changed = Object.keys(p).some((n) => p[n] !== this.palette[n]);
    this.palette = p;
    return changed;
  }

  /** Farbschema kann sich geändert haben (wird bei jedem Zustand geprüft). */
  refreshColors() {
    if (this.readPalette()) this.invalidate();
  }

  /** Vorschau einer Form zeigen (null = keine). */
  setPreview(stroke) {
    if (!stroke && !this.preview) return;
    this.preview = stroke;
    this.schedule();
  }

  /** Striche markieren (leer = nichts markiert). */
  select(ids) {
    if (!ids.length && !this.selected.size) return;
    this.selected = new Set(ids);
    this.onSelection?.();
    this.schedule();
  }

  /** Rahmen um die markierten Striche oder null. */
  selectionBox() {
    return this.selected.size ? rahmen(this.strokes.filter((s) => this.selected.has(s.id))) : null;
  }

  /** Das markierte Bild oder der markierte Text, wenn sonst nichts markiert ist. */
  selectedBox() {
    if (this.selected.size !== 1) return null;
    const s = this.byId.get([...this.selected][0]);
    return s && isBox(s) ? s : null;
  }

  /** Mitte des Griffs an der Ecke rechts unten, ganz auf der Fläche. */
  handle() {
    const s = this.selectedBox();
    if (!s) return null;
    const edge = HANDLE_R + 2;
    const at = (v, off, size) => (Math.min(v * this.scale + off, size - edge) - off) / this.scale;
    return [at(s.pts[3], this.offX, this.W), at(s.pts[4], this.offY, this.H)];
  }

  /** Text, der gerade im Schreibfeld steht, hier nicht zeichnen (null = keiner). */
  setEditing(id) {
    this.editing = id;
    this.invalidate();
  }

  /** Farbe eines Strichs, der an (x, y) beginnt. */
  ink(color, x, y) {
    return (color === "fg" ? this.inkAt(x, y) : this.palette[color]) || this.palette.fg;
  }

  /** Gelöschte Striche aus der Auswahl nehmen. */
  pruneSelection() {
    if (!this.selected.size) return;
    this.selected = new Set([...this.selected].filter((id) => this.byId.has(id)));
    this.onSelection?.();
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
    // Nachrichten für eine andere Seite gehören nicht hierher.
    if (m?.page && this.page && m.page !== this.page) return;
    if (m?.op === "all" && m.page && !this.page) this.page = m.page;
    switch (m?.op) {
      case "all":
        this.strokes = (m.strokes || []).map(norm);
        this.byId = new Map(this.strokes.map((s) => [s.id, s]));
        this.active.clear();
        this.recomputeExtent();
        this.baseDirty = true;
        this.pruneSelection();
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
        // Schon zur Form geworden: späte Punkte des Freihand-Strichs gehören nicht mehr dazu.
        if (!s || !Array.isArray(m.pts) || s.straight) return;
        const have = s.pts.length / 3;
        const skip = have - m.from;
        if (skip < 0 || skip * 3 >= m.pts.length) return;
        s.pts.push(...m.pts.slice(skip * 3));
        this.grow(s, have);
        if (!this.active.has(s.id)) this.baseDirty = true;
        break;
      }
      case "shape": {
        const s = this.byId.get(m.id);
        if (!s || !Array.isArray(m.pts) || (this.mine.has(m.id) && !m.local)) return;
        s.pts = m.pts.slice();
        s.straight = true;
        this.recomputeExtent();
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
        this.pruneSelection();
        break;
      }
      case "move":
        // Eigenes Echo: Hier ist das Ziehen schon weiter.
        if (this.mine.has(m.group) && !m.local) return;
        this.move(m.items || [], !!m.live);
        break;
      case "text": {
        // Eigenes Echo: Hier ist das Tippen schon weiter.
        if (this.mine.has(m.group) && !m.local) return;
        this.setText(m);
        break;
      }
      case "laser":
        // Eigenes Echo: Hier leuchtet der Laser schon.
        if (!this.mine.has(m.id) || m.local) this.laser.apply(m);
        return;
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
        this.pruneSelection();
        break;
      default:
        return;
    }
    this.updateScale();
    this.schedule();
  }

  /**
   * Striche an eine neue Lage (die ihres ersten Punkts) schieben. Während des
   * Ziehens (live) liegen sie auf der Ebene der entstehenden Striche, damit
   * nicht bei jedem Schritt alles neu gezeichnet wird.
   */
  move(items, live) {
    for (const it of items) {
      const s = this.byId.get(it.id);
      if (!s?.pts.length) continue;
      const dx = it.x - s.pts[0];
      const dy = it.y - s.pts[1];
      if (it.w && isPicture(s)) {
        s.pts[3] = s.pts[0] + it.w;
        s.pts[4] = s.pts[1] + it.h;
      }
      for (let i = 0; i < s.pts.length; i += 3) {
        s.pts[i] += dx;
        s.pts[i + 1] += dy;
      }
      if (live && !this.active.has(s.id)) {
        this.active.add(s.id);
        this.baseDirty = true;
      } else if (!live) {
        this.active.delete(s.id);
        this.baseDirty = true;
      }
    }
    // Den Maßstab erst am Ende anpassen, sonst springt das Bild beim Ziehen.
    if (!live) this.recomputeExtent();
    if (items.some((it) => this.selected.has(it.id))) this.onSelection?.();
  }

  /** Text in einer neuen Fassung (stroke), oder weg (ohne stroke). */
  setText({ id, index, stroke, live }) {
    const old = this.byId.get(id);
    if (!stroke) {
      if (!old) return;
      this.strokes = this.strokes.filter((s) => s !== old);
      this.byId.delete(id);
      this.active.delete(id);
      this.pruneSelection();
    } else {
      const s = norm(stroke);
      if (old) Object.assign(old, s);
      else {
        this.strokes.splice(Math.min(index ?? Infinity, this.strokes.length), 0, s);
        this.byId.set(id, s);
      }
    }
    // Beim Tippen und Ziehen (live) liegt er auf der Ebene der entstehenden Striche.
    if (!live || !stroke || !this.active.has(id)) this.baseDirty = true;
    if (live && stroke) this.active.add(id);
    else this.active.delete(id);
    if (!live) this.recomputeExtent();
    else if (stroke) this.grow(this.byId.get(id));
    if (this.selected.has(id)) this.onSelection?.();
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

  /** Leert eine Ebene und stellt sie auf Einheiten ein. */
  cleared(canvas) {
    const c = canvas.getContext("2d");
    c.setTransform(1, 0, 0, 1, 0, 0);
    c.clearRect(0, 0, canvas.width, canvas.height);
    return this.inUnits(c);
  }

  baseCtx() {
    return this.inUnits(this.base.getContext("2d"));
  }

  inUnits(c) {
    c.setTransform(this.dpr * this.scale, 0, 0, this.dpr * this.scale, this.dpr * this.offX, this.dpr * this.offY);
    return c;
  }

  render() {
    this.frame = 0;
    if (!this.W) return;
    this.laser.schedule(); // Größe oder Maßstab können sich geändert haben
    if (this.baseDirty) {
      this.baseDirty = false;
      // Die Fläche kann umgezogen sein (z. B. auf die Schülerbühne) oder das
      // Farbschema hat gewechselt.
      this.readPalette();
      const u = this.cleared(this.under);
      this.drawBackground(u);
      const c = this.cleared(this.base);
      for (const s of this.strokes) if (!this.active.has(s.id) && s.id !== this.editing) this.drawStroke(isPicture(s) ? u : c, s);
    }
    const ctx = this.ctx;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.drawImage(this.under, 0, 0);
    // Bilder, die gerade gezogen werden, bleiben unter dem Geschriebenen.
    this.inUnits(ctx);
    for (const s of this.strokes) if (isPicture(s) && this.active.has(s.id)) this.drawPicture(ctx, s);
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.drawImage(this.base, 0, 0);
    if (this.active.size || this.preview || this.selected.size || this.lasso) {
      this.inUnits(ctx);
      for (const s of this.strokes) if (!isPicture(s) && this.active.has(s.id) && s.id !== this.editing) this.drawStroke(ctx, s);
      if (this.preview) this.drawStroke(ctx, this.preview);
      this.drawSelection(ctx);
    }
  }

  /** Markierte Striche hinterlegen, dazu gestrichelt Rahmen und Schlinge. */
  drawSelection(ctx) {
    const px = 1 / this.scale; // ein Bildschirmpunkt in Einheiten
    // Bilder und Texte bekommen nur den Rahmen, sonst verschwände das Geschriebene darauf.
    const selected = this.strokes.filter((s) => this.selected.has(s.id) && !isBox(s));
    for (const s of selected) this.drawStroke(ctx, { ...s, kind: "marker", color: "blau", size: s.size + 10 * px });
    // Darüber noch einmal der Strich selbst, damit er seine Farbe behält
    // (Textmarker nicht, er würde doppelt so dunkel).
    for (const s of selected) if (s.kind !== "marker") this.drawStroke(ctx, s);
    ctx.save();
    ctx.strokeStyle = this.palette.fg;
    ctx.lineWidth = 1.5 * px;
    ctx.lineJoin = "round";
    ctx.setLineDash([6 * px, 5 * px]);
    ctx.beginPath();
    const b = this.selectionBox();
    if (b) {
      const pad = SELECTION_PAD * px;
      ctx.rect(b.x0 - pad, b.y0 - pad, b.x1 - b.x0 + 2 * pad, b.y1 - b.y0 + 2 * pad);
    }
    this.lasso?.forEach(([x, y], i) => (i ? ctx.lineTo(x, y) : ctx.moveTo(x, y)));
    ctx.stroke();
    const grip = this.handle();
    if (grip) {
      ctx.setLineDash([]);
      ctx.beginPath();
      ctx.arc(grip[0], grip[1], HANDLE_R * px, 0, Math.PI * 2);
      ctx.fillStyle = this.palette.blau;
      ctx.strokeStyle = "#fff";
      ctx.lineWidth = 2 * px;
      ctx.fill();
      ctx.stroke();
    }
    ctx.restore();
  }

  drawStroke(ctx, s, palette = this.palette) {
    const pts = s.pts;
    const n = pts.length / 3;
    if (!n) return;
    if (isPicture(s)) return this.drawPicture(ctx, s);
    const color = (s.kind === "marker" && palette[`marker-${s.color}`]) || (s.color === "fg" ? this.inkAt(pts[0], pts[1]) : palette[s.color]) || palette.fg;
    ctx.save();
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = color;
    ctx.fillStyle = color;
    if (isText(s)) drawText(ctx, s);
    else if (s.straight && n > 1) {
      // Linie oder Form: gerade Stücke, gleich breit, Ecken spitz genug.
      ctx.globalAlpha = s.kind === "marker" ? MARKER_ALPHA : 1;
      ctx.lineWidth = s.kind === "marker" ? s.size : widthAt(s.size, pts[2]);
      ctx.beginPath();
      // Teilstücke: from ist der erste, to der letzte Punkt eines Stücks.
      for (let from = 0, to; from < n; from = to + 1) {
        to = from;
        while (to + 1 < n && joined(pts, to + 1)) to++;
        const closed = to - from > 1 && pts[from * 3] === pts[to * 3] && pts[from * 3 + 1] === pts[to * 3 + 1];
        ctx.moveTo(pts[from * 3], pts[from * 3 + 1]);
        for (let i = from + 1; i < (closed ? to : to + 1); i++) ctx.lineTo(pts[i * 3], pts[i * 3 + 1]);
        if (closed) ctx.closePath();
      }
      ctx.stroke();
    } else if (s.kind === "marker") {
      // Textmarker: gleich breit, durchscheinend, ein einziger Pfad, damit
      // sich der Strich nicht selbst abdunkelt.
      ctx.globalAlpha = MARKER_ALPHA;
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

  /** Das oberste Bild an Punkt (x, y). */
  pictureAt(x, y) {
    return this.strokes.findLast((s) => isPicture(s) && contains(s, x, y))?.id;
  }

  /** Der oberste Text an Punkt (x, y), auch zwischen den Zeilen. */
  textAt(x, y) {
    return this.strokes.findLast((s) => isText(s) && contains(s, x, y));
  }

  /**
   * Striche, die der Radierer an Punkt (x, y) mit Radius r berührt. Bilder
   * nicht: Wer darauf radiert, meint das Geschriebene.
   */
  hits(x, y, r) {
    const out = [];
    for (const s of this.strokes) {
      if (isPicture(s)) continue;
      if (isText(s)) {
        // Die Zeilen selbst, nicht der leere Platz neben einer kurzen Zeile.
        const near = r / 3;
        if (textLines(s).some(([x0, y0, x1, y1]) => x1 > x0 && x >= x0 - near && x <= x1 + near && y >= y0 && y <= y1)) out.push(s.id);
        continue;
      }
      const pad = r + (s.kind === "marker" ? s.size : widthAt(s.size, 100)) / 2;
      const pts = s.pts;
      for (let i = 0; i < pts.length; i += 3) {
        const x0 = pts[i];
        const y0 = pts[i + 1];
        // Bei Formen aus Teilstücken gibt es nicht überall eine Linie zum nächsten Punkt.
        const next = i + 3 < pts.length && (!s.straight || joined(pts, i / 3 + 1));
        const x1 = next ? pts[i + 3] : x0;
        const y1 = next ? pts[i + 4] : y0;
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
    const ex = Math.max(WIDTH, this.extent.x);
    const s = Math.min(W / ex, c.height / Math.max(pageH, this.extent.y));
    ctx.setTransform(s, 0, 0, s, Math.max(0, (W - ex * s) / 2), 0);
    this.drawBackground(ctx);
    for (const st of this.strokes) if (isPicture(st)) this.drawPicture(ctx, st);
    for (const st of this.strokes) if (!isPicture(st)) this.drawStroke(ctx, st);
    c.toBlob(cb, "image/png");
  }
}

const isPicture = (s) => s.kind === "bild";

/** Liegt (x, y) im Kasten von s (Bild oder Text)? */
function contains(s, x, y) {
  return x >= s.pts[0] && x <= s.pts[3] && y >= s.pts[1] && y <= s.pts[4];
}

/** Ist das Bild überwiegend dunkel? null, wenn es größtenteils durchsichtig ist. */
function isDark(img) {
  const n = 16;
  const c = document.createElement("canvas");
  c.width = c.height = n;
  const ctx = c.getContext("2d", { willReadFrequently: true });
  ctx.drawImage(img, 0, 0, n, n);
  const d = ctx.getImageData(0, 0, n, n).data;
  let light = 0;
  let alpha = 0;
  for (let i = 0; i < d.length; i += 4) {
    light += (0.299 * d[i] + 0.587 * d[i + 1] + 0.114 * d[i + 2]) * d[i + 3];
    alpha += d[i + 3];
  }
  return alpha < 0.5 * 255 * n * n ? null : light / alpha < 110;
}

/** Höhe/Breite einer Bilddatei, so wie der Browser sie zeigt (Fotos gedreht). */
async function pictureRatio(file) {
  // Als Daten-Adresse, weil die Seite keine blob:-Bilder erlaubt (CSP).
  const url = await new Promise((done) => {
    const r = new FileReader();
    r.onload = () => done(r.result);
    r.onerror = () => done("");
    r.readAsDataURL(file);
  });
  const img = new Image();
  img.src = url;
  try {
    await img.decode();
  } catch {
    throw new Error("Das Bild lässt sich nicht öffnen.");
  }
  return img.naturalHeight / img.naturalWidth;
}

function norm(s) {
  return { id: s.id, image: s.image, kind: s.kind, color: s.color, size: s.size || 0, straight: !!s.straight, pts: Array.isArray(s.pts) ? s.pts.slice() : [],
    text: s.text || "", lines: s.lines || [], widths: s.widths || [], wrap: s.wrap || 0 };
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
      // Weiße Fläche: eigene helle Farben (CSS), auch für die Stiftfarben.
      box.dataset.flaeche = v.surface || "";
      el.style.setProperty("--wb-aspect", String(v.aspect || 1.6));
      surface.setBackground(v.bg ? toolFileUrl("whiteboard", v.bg) : "");
      // Umgeblättert: Striche der neuen Seite holen.
      if (v.page && surface.setPage(v.page)) sync();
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
  const prefs = { tool: "stift", color: "fg", penOnly: false, penSeen: false, laser: "punkt", shapes: true, scribble: true, rows: 4, cols: 3 };
  try {
    Object.assign(prefs, JSON.parse(localStorage.getItem(PREFS_KEY) || "{}"));
  } catch {
    // Unlesbar: Es bleibt bei den Vorgaben.
  }
  if (!(Number.isInteger(prefs.step) && prefs.step >= 0 && prefs.step <= SIZE_STEPS)) {
    // Früher gab es drei Strichstärken (size 0 bis 2): 25, 50 und 100 Einheiten.
    prefs.step = [0, 1, 2].includes(prefs.size) ? 6 * (prefs.size + 1) : SIZE_DEFAULT;
  }
  delete prefs.size;
  if (!(Number.isInteger(prefs.textStep) && prefs.textStep >= 0 && prefs.textStep <= SIZE_STEPS)) prefs.textStep = TEXT_STEP;
  return prefs;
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
  // Markieren: gestrichelte Schlinge mit Pfeil. Papierkorb für die Auswahl.
  auswahl: ["M10 17.5c-4-.6-7-3.2-7-6.5C3 7 7 4 12 4s9 3 9 7", "M12 11l9 3.5-4 1.7-1.7 4z"],
  loeschen: ["M4 7h16", "M9 7V4h6v3", "M6.5 7l1 13h9l1-13", "M10 11v5M14 11v5"],
  // Laserpointer: leuchtender Punkt mit Strahlen, und eine offene Schlinge mit Funkeln.
  laserPunkt: ["M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6z", "M12 10.8a1.2 1.2 0 1 0 0 2.4a1.2 1.2 0 1 0 0-2.4z", "M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1"],
  laserStrich: ["M17.5 8.5C15.5 6.8 12.8 6.5 10 7.2C6 8.2 3 10.8 3 14s3.5 5.5 8 5.5s8-2.3 8-5.5", "M19 3v4M17 5h4", "M21.5 9.5v2M20.5 10.5h2"],
  // Formen: Kreis, Dreieck und Quadrat.
  formen: ["M7.5 3.5a4 4 0 1 0 0 8a4 4 0 1 0 0-8z", "M17 3.5l4 7.5h-8z", "M8 14.5h8v6.5H8z"],
  koordinaten: ["M3 12h18", "M12 21V3", "M18 9.5l3 2.5-3 2.5", "M9.5 6L12 3l2.5 3", "M7 10.8v2.4M10.8 17h2.4"],
  "koordinaten-positiv": ["M3 18h18", "M6 21V3", "M18 15.5l3 2.5-3 2.5", "M3.5 6L6 3l2.5 3", "M10 16.8v2.4M14 16.8v2.4M4.8 14h2.4M4.8 10h2.4"],
  zahlenstrahl: ["M2 12h20", "M19 9.5l3 2.5-3 2.5", "M5 9v6M8.5 10.5v3M12 9v6M15.5 10.5v3"],
  tabelle: ["M3 4.5h18v15H3z", "M9 4.5v15M15 4.5v15", "M3 9.5h18M3 14.5h18"],
  sprechblase: ["M6 4h12a3 3 0 0 1 3 3v6a3 3 0 0 1-3 3h-7l-5.5 4.5L7 16H6a3 3 0 0 1-3-3V7a3 3 0 0 1 3-3z"],
  text: ["M5 7.5V4.5h14v3", "M12 4.5v15", "M9 19.5h6"],
  undo: ["M9 7L4.5 11.5 9 16", "M4.5 11.5H14a5.5 5.5 0 0 1 0 11h-2"],
  redo: ["M15 7l4.5 4.5L15 16", "M19.5 11.5H10a5.5 5.5 0 0 0 0 11h2"],
  gross: ["M4 9V4h5", "M20 9V4h-5", "M4 15v5h5", "M20 15v5h-5"],
  fertig: ["M5 12.5l4.5 4.5L19 7.5"],
  zu: ["M6 6l12 12", "M18 6L6 18"],
  speichern: ["M12 4v11", "M7.5 10.5L12 15l4.5-4.5", "M4.5 16.5v2.5a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-2.5"],
  tafel: ["M3 5h18v12H3z", "M7 9l-2 2 2 2", "M17 9l2 2-2 2", "M9 21h6M12 17v4"],
  // Blatt mit Plus, Rahmen mit Bild, Blatt mit Kreuz, Bildschirm mit Person.
  leereSeite: ["M19 11V8l-5-5H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h6", "M14 3v5h5", "M18 14.5v7M14.5 18h7"],
  einfuegen: ["M3 5h18v14H3z", "M3 16.5l5-5 4.5 4.5 3-3 5.5 5", "M15 9.2a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0"],
  seiteLoeschen: ["M19 11V8l-5-5H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h6", "M14 3v5h5", "M15.5 15.5l5 5M20.5 15.5l-5 5"],
  schueler: ["M3 4h18v13H3z", "M12 7a2 2 0 1 0 0 4a2 2 0 1 0 0-4z", "M8 17a4 4 0 0 1 8 0", "M8 21h8"],
  // Zahnrad: acht Zacken und ein Loch in der Mitte.
  zurueck: ["M14.5 6l-6 6 6 6"],
  weiter: ["M9.5 6l6 6-6 6"],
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
  // Aktionen zu Strichen nennen ihre Seite, damit nichts auf eine andere
  // Seite gerät, wenn gerade umgeblättert wird.
  const act = (action, data = {}, page = surface.page) => ctx.action(action, page ? { ...data, page } : data);
  /** Rückgängig, Wiederholen, Alles löschen: erst den offenen Text übernehmen. */
  const step = (action) => (editor.finish(), act(action));
  // Laserpunkt dieses Geräts; pts ist null, solange er aus ist.
  const dot = { id: `laser-${Math.random().toString(36).slice(2, 10)}`, pts: null, page: null, pointerId: null, timer: 0, hiding: 0 };
  surface.mine.add(dot.id);

  // --- Werkzeugleiste ---
  // Kurzer Name unter dem Symbol, zu sehen in der hohen Leiste der großen Ansicht.
  const nameText = (text) => h("span", { class: "wb-name" }, text);
  const toolBtn = (id, label, name = label) =>
    h("button", { type: "button", class: "wb-knopf", "data-wb-tool": id, title: label, "aria-label": label, onclick: () => (arm(null), setPref("tool", id)) }, icon(ICONS[id]), nameText(name));
  const tools = [toolBtn("stift", "Stift"), toolBtn("marker", "Textmarker", "Marker"), toolBtn("radierer", "Radierer (löscht ganze Striche)", "Radierer"),
    toolBtn("auswahl", "Markieren und verschieben: umkreisen oder antippen, dann ziehen", "Markieren")];
  // Laserpointer: Ein Tipp nimmt ihn mit der letzten Art zur Hand und zeigt
  // darunter die Auswahl Punkt oder Leuchtstrich. Losgelegt werden kann sofort.
  const laserIcons = { punkt: icon(ICONS.laserPunkt), strich: icon(ICONS.laserStrich) };
  const laserBtn = h("button", { type: "button", class: "wb-knopf wb-beschriftet wb-laser-knopf", "data-wb-tool": "laser", "aria-haspopup": "true", "aria-expanded": "false",
    onclick: () => {
      const on = armed || prefs.tool !== "laser" || laserMenu.hidden;
      arm(null);
      setPref("tool", "laser");
      setLaserMenu(on);
    } }, laserIcons.punkt, laserIcons.strich, h("span", { class: "wb-schnell-text" }, "Laser"));
  tools.push(laserBtn);
  const laserItem = (kind, name, text) =>
    h("button", { type: "button", class: "wb-form", "data-wb-laser": kind, onclick: () => (setPref("laser", kind), setLaserMenu(false)) },
      icon(kind === "strich" ? ICONS.laserStrich : ICONS.laserPunkt), h("span", {}, name, h("span", { class: "small-text muted wb-form-text" }, text)));
  const laserItems = [laserItem("punkt", "Punkt", "Roter Punkt, folgt dem Stift"),
    laserItem("strich", "Leuchtstrich", `Zum Umkreisen, verschwindet nach ${LINGER_MS / 1000} Sekunden`)];
  const laserMenu = h("div", { class: "wb-menue wb-formen", role: "dialog", "aria-label": "Laserpointer", hidden: true }, ...laserItems);
  function setLaserMenu(on) {
    laserMenu.hidden = !on;
    laserBtn.setAttribute("aria-expanded", String(on));
  }
  const colorBtns = COLORS.map(([c, label]) =>
    h("button", { type: "button", class: `wb-farbe wb-farbe-${c}`, "data-wb-color": c, title: label, "aria-label": label, onclick: () => setPref("color", c) }));
  // Stiftgröße: Schieberegler. Beim Schieben zeigt ein Beispielstrich darunter
  // Farbe und Breite so, wie sie auf der Fläche ankommen.
  const sizeInput = h("input", { type: "range", min: "0", max: String(SIZE_STEPS), step: "1", title: "Stiftgröße", "aria-label": "Stiftgröße",
    oninput: () => {
      const step = Number(sizeInput.value);
      if (sizesText()) {
        prefs.textStep = step;
        editor.set({ size: textSizeAt(step) });
        setPref("textStep", step);
      } else setPref("step", step);
      showSample();
    },
    onpointerdown: () => showSample(),
    onchange: () => editor.focus(),
    onblur: () => (sizeSample.hidden = true) });
  const sizeLine = h("span");
  const sizeSample = h("div", { class: "wb-groesse-probe wb-tafelfarben", "aria-hidden": "true", hidden: true }, sizeLine);
  const sizeGroup = h("div", { class: "wb-gruppe wb-groesse" }, sizeInput, sizeSample);
  let sampleTimer = 0;
  /** Stellt der Regler gerade die Schriftgröße ein? */
  const sizesText = () => editor.active || (!armed && prefs.tool === "text");
  function showSample() {
    if (editor.active) return; // der Text selbst zeigt die Größe
    for (const k of ["tafel", "kachel"]) sizeSample.dataset[k] = box.dataset[k] || "";
    // Weißer Grund bei Grundfarbe „Weiß“ und auf eingefügten Seiten.
    sizeSample.classList.toggle("wb-probe-weiss", !!surface.bg || box.dataset.flaeche === "weiss");
    const marker = prefs.tool === "marker";
    const text = sizesText();
    sizeLine.textContent = text ? "Abc" : "";
    sizeSample.classList.toggle("wb-probe-text", text);
    sizeLine.style.fontSize = text ? `${textSizeAt(prefs.textStep) * surface.scale}px` : "";
    sizeLine.style.color = surface.palette[prefs.color];
    sizeLine.style.height = `${Math.max(1, strokeSize(marker) * surface.scale)}px`;
    sizeLine.style.background = surface.palette[marker ? `marker-${prefs.color}` : prefs.color];
    sizeLine.style.opacity = marker ? String(MARKER_ALPHA) : "";
    sizeSample.hidden = false;
    clearTimeout(sampleTimer);
    sampleTimer = setTimeout(() => (sizeSample.hidden = true), 1200);
  }
  /** Breite des nächsten Strichs in Einheiten; der Textmarker ist breiter. */
  const strokeSize = (marker) => Math.round(sizeAt(prefs.step) * (marker ? MARKER_FACTOR : 1));
  // Formen-Menü: hängt am Knopf „Formen“ und liegt über der Fläche.
  const shapeBtn = h("button", { type: "button", class: "wb-knopf wb-formen-knopf", title: "Formen einfügen", "aria-label": "Formen einfügen",
    "aria-haspopup": "true", "aria-expanded": "false", onclick: () => setShapeMenu(shapeMenu.hidden) }, icon(ICONS.formen), nameText("Formen"));
  const shapeItems = VORLAGEN.map((t) => shapeItem(t));
  const cellInput = (key, label) =>
    h("input", { type: "number", min: "1", max: String(MAX_CELLS), inputmode: "numeric", value: String(prefs[key]), "aria-label": label,
      onchange: (e) => {
        setPref(key, cells(e.target.value, prefs[key]));
        e.target.value = String(prefs[key]);
      } });
  const shapeMenu = h("div", { class: "wb-menue wb-formen", role: "dialog", "aria-label": "Formen", hidden: true },
    h("p", { class: "small-text muted wb-hinweis" }, "Auf die Fläche ziehen. Oder antippen und dann auf der Fläche in der gewünschten Größe aufziehen."),
    ...shapeItems.slice(0, 4),
    h("div", { class: "row wb-tabelle-groesse" },
      h("label", { class: "inline" }, "Spalten ", cellInput("cols", "Spalten der Tabelle")),
      h("label", { class: "inline" }, "Zeilen ", cellInput("rows", "Zeilen der Tabelle"))),
    ...shapeItems.slice(4),
  );
  const textBtn = toolBtn("text", "Text tippen: Stelle antippen und schreiben", "Text");
  tools.push(textBtn);
  // Farbtupfer in den Farben der Tafel-Kacheln (Weiß statt Schwarz auf dunkler Tafel).
  const colorGroup = h("div", { class: "wb-gruppe wb-farben wb-tafelfarben" }, ...colorBtns);
  const undo = h("button", { type: "button", class: "wb-knopf", title: "Rückgängig (Strg+Z)", "aria-label": "Rückgängig", onclick: () => step("undo") }, icon(ICONS.undo), nameText("Rückgängig"));
  const redo = h("button", { type: "button", class: "wb-knopf", title: "Wiederholen (Strg+Y)", "aria-label": "Wiederholen", onclick: () => step("redo") }, icon(ICONS.redo), nameText("Wiederholen"));
  const bigBtn = h("button", { type: "button", class: "wb-knopf wb-gross", title: "Große Ansicht: Whiteboard nur auf diesem Gerät groß", "aria-label": "Große Ansicht", onclick: () => setBig(!big) }, icon(ICONS.gross), h("span", { class: "wb-gross-text" }, "Große Ansicht"));
  // Kachel über die ganze Tafel und zurück (wie Doppelklick auf der Bühne).
  const fillBtn = h("button", { type: "button", class: "small wb-fuellen", "aria-pressed": "false", onclick: () => ctx.toggleFull?.() }, "Tafel füllen");
  fillBtn.hidden = true;
  const menuBtn = h("button", { type: "button", class: "wb-knopf wb-menue-knopf", title: "Einstellungen", "aria-label": "Einstellungen",
    "aria-haspopup": "true", "aria-expanded": "false", onclick: (e) => (e.stopPropagation(), setMenu(menu.hidden)) }, icon(ICONS.einstellungen), nameText("Einstellungen"));
  // Blättern, nur sichtbar bei mehreren Seiten.
  const prevBtn = h("button", { type: "button", class: "wb-knopf", title: "Vorige Seite", "aria-label": "Vorige Seite", onclick: () => turn(-1) }, icon(ICONS.zurueck), nameText("Zurück"));
  const nextBtn = h("button", { type: "button", class: "wb-knopf", title: "Nächste Seite", "aria-label": "Nächste Seite", onclick: () => turn(1) }, icon(ICONS.weiter), nameText("Weiter"));
  const pageNr = h("span", { class: "wb-seitenzahl", "aria-live": "polite" });
  const pageNav = h("div", { class: "wb-gruppe wb-seiten", hidden: true }, prevBtn, pageNr, nextBtn);
  // Schnellknöpfe, nur in der großen Ansicht: was man mitten im Schreiben
  // braucht, ohne das Menü zu öffnen. Dort stehen sie zusätzlich. Jeder
  // trägt eine kurze Beschriftung unter dem Symbol: Auf Tablets gibt es
  // keine Tooltips, und die Symbole allein werden leicht verwechselt.
  const quickBtn = (sym, label, short, title, onclick) =>
    h("button", { type: "button", class: "wb-knopf wb-beschriftet", title, "aria-label": label, onclick }, icon(ICONS[sym]), h("span", { class: "wb-schnell-text" }, short));
  const quickFill = quickBtn("tafel", "Tafel füllen", "Tafel füllen", "", () => ctx.toggleFull?.());
  const quickPage = quickBtn("leereSeite", "Neue Seite", "Neue Seite", "Leere Seite hinter dieser einfügen", () => ctx.action("addPage"));
  const quickRemove = quickBtn("seiteLoeschen", "Seite löschen", "Seite löschen", "Diese Seite löschen", removePage);
  quickRemove.classList.add("danger");
  // Alles zu Seiten steht beim Blättern, getrennt vom Einfügen.
  const quickPages = h("div", { class: "wb-gruppe wb-schnell" }, quickPage, quickRemove);
  const quickImport = quickBtn("einfuegen", "PDF oder Bild", "PDF/Bild", "PDF oder Bild einfügen", () => {
    closeAfterImport = true;
    fileInput.click();
  });
  const quickStudents = quickBtn("schueler", "Bei Schülern groß", "Schüler groß", "Bei allen Schülern groß zeigen", () => ctx.action("big", { on: !view?.big }));
  const quick = h("div", { class: "wb-gruppe wb-schnell wb-schnell-rechts" }, quickImport, quickFill, quickStudents);
  // Steht neben „Rückgängig“, weil ein Tipp darauf alles zurückholt.
  const quickClear = quickBtn("loeschen", "Alles löschen", "Alles löschen", "Alle Striche und verschiebbaren Bilder dieser Seite löschen (mit „Rückgängig“ kommen sie zurück)", () => step("clear"));
  quickClear.classList.add("danger", "wb-schnell-loeschen");
  // Die Reihenfolge ist in der hohen Leiste dieselbe, damit nichts umherwandert.
  const bar = h("div", { class: "wb-leiste", role: "toolbar", "aria-label": "Zeichenwerkzeuge" },
    h("div", { class: "wb-gruppe wb-links" }, ...tools.filter((b) => b !== textBtn), shapeBtn, textBtn, shapeMenu, laserMenu),
    h("div", { class: "wb-gruppe" }, undo, redo, quickClear),
    h("div", { class: "wb-gruppe" }, pageNav, quickPages),
    colorGroup,
    sizeGroup,
    h("div", { class: "wb-gruppe wb-aussen" }, quick, h("div", { class: "wb-gruppe wb-rechts" }, menuBtn, bigBtn)),
  );

  // --- Einstellungen im Menü (⚙) ---
  // Beim Whiteboard liegt die Hand beim Schreiben auf der unteren Hälfte.
  // Deshalb steht unter der Fläche nichts: Alles Weitere öffnet das
  // Zahnrad oben in einem Menü über der Fläche, auch in der großen Ansicht.
  const paper = h("select", { "aria-label": "Papier", onchange: () => ctx.action("paper", { paper: paper.value }) },
    ...PAPERS.map(([v, label]) => h("option", { value: v }, label)));
  const surfaceSel = h("select", { "aria-label": "Grundfarbe", class: "wb-grundfarbe", onchange: () => ctx.action("surface", { surface: surfaceSel.value }) },
    ...SURFACES.map(([v, label]) => h("option", { value: v }, label)));
  const penOnly = h("input", { type: "checkbox", onchange: () => setPref("penOnly", penOnly.checked) });
  const shapes = h("input", { type: "checkbox", onchange: () => setPref("shapes", shapes.checked) });
  const scribble = h("input", { type: "checkbox", onchange: () => setPref("scribble", scribble.checked) });
  const studentsBig = h("input", { type: "checkbox", onchange: () => ctx.action("big", { on: studentsBig.checked }) });
  const studentsSave = h("input", { type: "checkbox", onchange: () => ctx.action("save", { on: studentsSave.checked }) });
  const savePng = h("button", { type: "button", class: "small", onclick: download }, "Als Bild speichern");
  const clear = h("button", { type: "button", class: "small danger", title: "Alle Striche und verschiebbaren Bilder dieser Seite löschen", onclick: () => step("clear") }, "Alles löschen");
  const hint = h("p", { class: "small-text muted wb-hinweis" });

  // Seiten: PDF oder Bilder als Hintergrund einfügen, leere Seite, entfernen.
  const fileInput = h("input", { type: "file", accept: [...IMAGE_TYPES, "application/pdf", ".pdf"].join(","), multiple: true, hidden: true });
  const importBtn = h("button", { type: "button", class: "small primary", title: "Seiten eines PDFs (z. B. aus GoodNotes exportiert) oder Bilder einfügen: frei verschiebbar oder als feste Seite zum Beschriften", onclick: () => ((closeAfterImport = false), fileInput.click()) }, "PDF oder Bild einfügen");
  const addPageBtn = h("button", { type: "button", class: "small", title: "Leere Seite hinter dieser einfügen", onclick: () => ctx.action("addPage") }, "Leere Seite");
  const removePageBtn = h("button", { type: "button", class: "small danger", onclick: removePage }, "Seite löschen");
  const pdfName = h("p", { class: "small-text wb-pdf-name" });
  const pdfPages = h("input", { class: "wb-pdf-seiten", placeholder: "alle", "aria-label": "Seiten, z. B. 1-3, 5" });
  const asPicture = h("button", { type: "button", class: "small primary", title: "Liegt auf dieser Seite. Mit „Markieren“ lässt es sich verschieben, in der Größe ändern und löschen.", onclick: () => insertPicked(true) }, "Frei verschiebbar");
  const asPage = h("button", { type: "button", class: "small", title: "Als eigene Seite, die beim Schreiben nicht verrutscht, z. B. ein Arbeitsblatt", onclick: () => insertPicked(false) }, "Als feste Seite");
  const pdfCancel = h("button", { type: "button", class: "small ghost", onclick: () => (closePicked(), say("")) }, "Abbrechen");
  const pdfPagesRow = h("div", { class: "row" }, h("label", { class: "inline" }, "Seiten ", pdfPages));
  const pdfBox = h("div", { class: "wb-pdf", hidden: true },
    pdfName,
    pdfPagesRow,
    h("div", { class: "row" }, asPicture, asPage, pdfCancel));
  const pageStatus = h("p", { class: "small-text muted wb-seiten-status", "aria-live": "polite" });
  const teil = (art, titel, ...kinder) =>
    h("div", { class: "wb-menue-teil", "data-ab": art }, h("p", { class: "wb-menue-titel" }, titel), h("div", { class: "ab-body" }, ...kinder));
  const menu = h("div", { class: "wb-menue", role: "dialog", "aria-label": "Einstellungen des Whiteboards", hidden: true },
    teil("seiten", "Seiten",
      h("div", { class: "row" }, importBtn, addPageBtn, removePageBtn, fileInput),
      pdfBox,
      pageStatus,
    ),
    teil("darstellung", "Darstellung",
      h("div", { class: "row" },
        h("label", { class: "inline", title: "„Weiß“ zeigt die Fläche immer weiß wie ein echtes Whiteboard, auch auf einer dunklen Tafel. Die Stiftfarben passen sich an." }, "Grundfarbe ", surfaceSel),
        h("label", { class: "inline" }, "Papier ", paper), fillBtn),
    ),
    teil("zeichnen", "Zeichnen",
      h("label", { class: "inline" }, penOnly, " Nur der Stift zeichnet (Hand darf aufliegen)"),
      h("label", { class: "inline", title: "Am Ende eines Strichs den Stift kurz stillhalten: Aus dem Strich wird eine gerade Linie, ein Pfeil, Dreieck, Rechteck, Kreis oder eine Ellipse. Linien rasten in 15°-Schritten ein und lassen sich weiterziehen, solange der Stift aufliegt. Pfeil: in einem Zug zeichnen oder an das Ende einer geraden Linie eine Spitze setzen, auch an beide Enden." }, shapes, " Gerade Linien, Pfeile und Formen (am Ende kurz stillhalten)"),
      h("label", { class: "inline", title: "Mit dem Stift schnell mehrmals über Geschriebenes hin und her kritzeln: Die überkritzelten Striche verschwinden mit der Kritzelei. Einmal „Rückgängig“ holt alles zurück, noch einmal nimmt nur die Kritzelei weg." }, scribble, " Durch Drüberkritzeln löschen"),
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
    if (!shapeMenu.hidden && !shapeMenu.contains(e.target) && !shapeBtn.contains(e.target)) setShapeMenu(false);
    if (!laserMenu.hidden && !laserMenu.contains(e.target) && !laserBtn.contains(e.target)) setLaserMenu(false);
  }
  document.addEventListener("pointerdown", outside, true);

  // Das Menü hängt am Zahnrad und liegt über der Fläche.
  menuBtn.parentNode.append(menu);
  // Knopf an der Auswahl. Berührungen gehören ihm, nicht der Fläche darunter.
  const deleteBtn = h("button", { type: "button", class: "wb-knopf wb-auswahl-loeschen", title: "Markiertes löschen (Entf)", "aria-label": "Markiertes löschen", hidden: true, onclick: eraseSelected }, icon(ICONS.loeschen), h("span", { class: "wb-auswahl-text" }, "Löschen"));
  const editBtn = h("button", { type: "button", class: "wb-knopf wb-auswahl-loeschen wb-text-aendern", title: "Text ändern", hidden: true,
    onclick: () => {
      const s = surface.selectedBox();
      if (s && isText(s)) openText(s);
    } }, icon(ICONS.stift), h("span", { class: "wb-auswahl-text" }, "Text ändern"));
  for (const b of [deleteBtn, editBtn]) {
    for (const type of ["pointerdown", "touchstart", "touchmove"]) b.addEventListener(type, (e) => e.stopPropagation(), { passive: true });
  }
  box.append(editBtn, deleteBtn);
  const drawing = h("div", { class: "wb-zeichnen" }, bar, box);
  el.append(drawing);

  // --- Fertige Formen aus dem Formen-Menü ---
  let armed = null; // angetippte Form, die als Nächstes auf der Fläche aufgezogen wird
  function setShapeMenu(on) {
    shapeMenu.hidden = !on;
    shapeBtn.setAttribute("aria-expanded", String(on));
    if (on) arm(null);
  }
  function arm(t) {
    if (t) editor.finish();
    armed = t;
    paint();
  }

  /** Eintrag im Menü: antippen wählt aus, ziehen legt direkt ab. */
  function shapeItem(t) {
    let drag = null; // {id, x, y, moved, at}
    const btn = h("button", { type: "button", class: "wb-form", "data-wb-form": t.id }, icon(ICONS[t.id]), h("span", {}, t.name));
    const stop = () => {
      drag = null;
      surface.setPreview(null);
      shapeMenu.classList.remove("wb-zieht");
    };
    btn.addEventListener("pointerdown", (e) => {
      if (drag || (e.pointerType === "mouse" && e.button !== 0)) return;
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY, moved: false, at: null };
      btn.setPointerCapture(e.pointerId);
    });
    btn.addEventListener("pointermove", (e) => {
      if (drag?.id !== e.pointerId) return;
      if (!drag.moved && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 10) return;
      drag.moved = true;
      // Unsichtbar statt entfernt, sonst verlöre der Knopf den Zeiger.
      shapeMenu.classList.add("wb-zieht");
      const r = box.getBoundingClientRect();
      const inside = e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom;
      drag.at = inside ? point(e) : null;
      surface.setPreview(drag.at && shapeStroke(t, drag.at, null));
    });
    btn.addEventListener("pointerup", (e) => {
      if (drag?.id !== e.pointerId || !drag.moved) return void (drag = null);
      const at = drag.at;
      stop();
      if (at) place(shapeStroke(t, at, null));
      setShapeMenu(false);
      // Der Klick, der auf das Ziehen folgt, soll nichts auswählen.
      btn.dataset.gezogen = "1";
      setTimeout(() => delete btn.dataset.gezogen, 0);
    });
    btn.addEventListener("pointercancel", stop);
    btn.addEventListener("click", (e) => {
      if (btn.dataset.gezogen) return;
      setShapeMenu(false);
      // Mit der Tastatur ausgelöst: in die Mitte legen.
      if (e.detail === 0) place(shapeStroke(t, center(), null));
      else arm(t);
    });
    return btn;
  }

  /** Sichtbare Fläche in Einheiten: linke obere und rechte untere Ecke. */
  function area() {
    const [x0, y0] = surface.toUnits(0, 0);
    const [x1, y1] = surface.toUnits(surface.W, surface.H);
    return [Math.max(0, x0), Math.max(0, y0), x1, y1];
  }
  function center() {
    const [x0, y0, x1, y1] = area();
    return [(x0 + x1) / 2, (y0 + y1) / 2];
  }

  /**
   * Strich für eine Form: von a bis b aufgezogen, oder in üblicher Größe um a
   * (ohne b). Ragt nie über die Fläche hinaus, sonst würde sie verkleinert.
   */
  function shapeStroke(t, a, b) {
    const size = strokeSize(false);
    const pad = size;
    const [ax0, ay0, ax1, ay1] = area();
    const maxW = ax1 - ax0 - 2 * pad;
    const maxH = ay1 - ay0 - 2 * pad;
    let w = t.w;
    let hgt = t.h;
    if (b) {
      w = Math.max(400, Math.abs(b[0] - a[0]));
      hgt = Math.max(400, Math.abs(b[1] - a[1]));
    }
    // Kleine Kachel: übliche Größe verkleinern, Seitenverhältnis behalten.
    const f = b ? 1 : Math.min(1, (0.9 * maxW) / w, (0.9 * maxH) / hgt);
    w = Math.min(w * f, maxW);
    hgt = Math.min(hgt * f, maxH);
    let x = b ? (b[0] < a[0] ? a[0] - w : a[0]) : a[0] - w / 2;
    let y = b ? (b[1] < a[1] ? a[1] - hgt : a[1]) : a[1] - hgt / 2;
    x = Math.min(Math.max(x, ax0 + pad), ax1 - pad - w);
    y = Math.min(Math.max(y, ay0 + pad), ay1 - pad - hgt);
    const pts = vorlage(t.id, { x, y, w, h: hgt }, {
      size, paper: view?.paper || "", rows: prefs.rows, cols: prefs.cols, mirror: !!b && b[0] < a[0],
    });
    return { id: newStrokeId(), kind: "stift", color: prefs.color, size, straight: true, pts };
  }

  /** Form ablegen: als fertiger Strich an alle schicken. */
  function place(stroke, page = surface.page) {
    surface.setPreview(null);
    surface.apply({ op: "begin", page, stroke });
    act("begin", stroke, page);
    surface.apply({ op: "end", page, id: stroke.id });
    act("end", { id: stroke.id }, page);
  }

  // --- Text tippen ---
  /** Kennung für eine Folge von Textänderungen; ihr Echo vom Server gilt hier nicht. */
  function newGroup() {
    const g = newStrokeId();
    surface.mine.add(g);
    return g;
  }
  /** Fassung eines Textes hier zeigen und verschicken; ohne Text wird er weggenommen. */
  function sendText(s, { group, live = false, page = surface.page }) {
    surface.apply({ op: "text", page, id: s.id, stroke: s.text ? s : null, group, live, local: true });
    const { id, text, lines, widths, wrap, color, size, pts } = s;
    return act("text", { id, group, live, ...(text ? { text, lines, widths, wrap, color, size, pts } : {}) }, page);
  }
  const editor = textEditor(box, surface, {
    area,
    newId: () => newGroup(),
    icon: icon(ICONS.fertig),
    send: sendText,
    onPlace: showCaret,
    onChange(id) {
      // Über „Text fertig“ beendet: beim Markieren bleibt der Text ausgewählt.
      if (!editor.active) {
        showCaret();
        if (big) requestAnimationFrame(() => big && layoutBig());
        if (id && prefs.tool === "auswahl" && surface.byId.has(id)) surface.select([id]);
      }
      paint();
    },
  });
  function openText(s) {
    surface.select([]);
    editor.open(s);
  }
  /** Mit dem Werkzeug „Text“ angetippt: vorhandenen Text ändern oder hier einen neuen beginnen. */
  function tapText([x, y]) {
    const s = surface.textAt(x, y);
    if (s) return openText(s);
    const size = textSizeAt(prefs.textStep);
    const [x0, y0, x1, y1] = area();
    openText({
      size, color: prefs.color,
      x: Math.round(Math.max(x0, Math.min(x, x1 - Math.min(4 * size, (x1 - x0) / 2)))),
      y: Math.round(Math.max(y0, Math.min(y - 0.6 * size, y1 - 1.25 * size))),
    });
  }
  /**
   * Große Ansicht: Verdeckt die Bildschirmtastatur die Schreibmarke, rutscht
   * nur die Fläche hoch. Die Leiste bleibt, wo sie ist.
   */
  function showCaret() {
    const vv = window.visualViewport;
    const at = big && editor.active ? editor.caret : null;
    overlay.style.top = at && vv?.offsetTop ? `${vv.offsetTop}px` : "";
    let up = 0;
    if (at && vv) {
      const top = box.offsetTop; // im Overlay, ohne die Verschiebung
      const space = vv.height - top;
      up = Math.max(0, Math.min(Math.max(at.bottom + 16, at.button + 8) - space, at.top - 12));
    }
    box.style.transform = up ? `translateY(${-Math.round(up)}px)` : "";
    box.style.clipPath = up ? `inset(${Math.round(up)}px 0 0 0)` : "";
  }
  const onViewport = () => editor.active && showCaret();
  window.visualViewport?.addEventListener("resize", onViewport);
  window.visualViewport?.addEventListener("scroll", onViewport);
  const resendText = () => editor.resend();
  window.addEventListener("dlb-verbunden", resendText);

  function pressed(btn, on) {
    btn.classList.toggle("aktiv", on);
    btn.setAttribute("aria-pressed", String(on));
  }
  function setPref(k, v) {
    if (k === "tool") editor.finish();
    prefs[k] = v;
    save();
    if (k === "color") {
      if (editor.active) {
        editor.set({ color: v });
        editor.focus();
      } else if (prefs.tool === "auswahl" && !armed && !current) {
        // Markierten Text umfärben.
        for (const s of surface.strokes) {
          if (isText(s) && surface.selected.has(s.id) && s.color !== v) sendText({ ...s, color: v }, { group: newGroup() });
        }
      }
    }
    paint();
  }
  function paint() {
    for (const b of tools) b.classList.toggle("aktiv", !armed && b.dataset.wbTool === prefs.tool);
    for (const b of colorBtns) b.classList.toggle("aktiv", b.dataset.wbColor === (editor.color || prefs.color));
    for (const b of [...tools, ...colorBtns]) b.setAttribute("aria-pressed", String(b.classList.contains("aktiv")));
    const text = sizesText();
    const level = editor.active ? textStepOf(editor.size) : text ? prefs.textStep : prefs.step;
    sizeInput.value = String(level);
    sizeInput.title = text ? "Schriftgröße" : "Stiftgröße";
    sizeInput.setAttribute("aria-label", sizeInput.title);
    sizeInput.setAttribute("aria-valuetext", `${level + 1} von ${SIZE_STEPS + 1}`);
    shapeBtn.classList.toggle("aktiv", !!armed);
    penOnly.checked = prefs.penOnly;
    shapes.checked = prefs.shapes !== false;
    scribble.checked = prefs.scribble !== false;
    box.dataset.werkzeug = armed ? "form" : prefs.tool;
    const beam = prefs.laser === "strich";
    box.dataset.laser = beam ? "strich" : "punkt";
    laserIcons.punkt.toggleAttribute("hidden", beam);
    laserIcons.strich.toggleAttribute("hidden", !beam);
    laserBtn.title = beam ? "Laserpointer: Leuchtstrich, der von selbst verschwindet" : "Laserpointer: roter Punkt, der dem Stift folgt";
    laserBtn.setAttribute("aria-label", laserBtn.title);
    for (const b of laserItems) pressed(b, b.dataset.wbLaser === box.dataset.laser);
    if (!pointing()) hideDot();
    if (armed || prefs.tool !== "auswahl") surface.select([]);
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
    quickFill.hidden = fillBtn.hidden;
    quickFill.title = fillBtn.title;
    pressed(quickFill, !!t?.full);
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

  // --- Große Ansicht: Fläche füllt den Bildschirm ---
  let big = false;
  const overlay = h("div", { class: "wb-vollbild", role: "dialog", "aria-label": "Whiteboard, große Ansicht" });
  const doneBtn = h("button", { type: "button", class: "wb-knopf primary wb-fertig", title: "Fertig", "aria-label": "Fertig", onclick: () => setBig(false) }, icon(ICONS.fertig), h("span", { class: "wb-fertig-text" }, "Fertig"));
  const widthBig = () =>
    Math.min(window.innerWidth - 16, (window.innerHeight - bar.getBoundingClientRect().height - 32) * aspect);
  /**
   * Hohe Leiste: zwei Zeilen, große Knöpfe, alle beschriftet. Nur, wenn die
   * Fläche dadurch nicht kleiner wird, also sonst unten Platz leer bliebe.
   * Nie mitten im Strich, sonst rutscht die Fläche unter dem Stift weg.
   */
  let barWaits = false;
  function chooseBar() {
    barWaits = !!current || editor.active;
    if (barWaits) return;
    overlay.classList.remove("wb-hoch");
    const w = widthBig();
    overlay.classList.add("wb-hoch");
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
    const rows2 = bar.getBoundingClientRect().height < 10.5 * rem;
    overlay.classList.toggle("wb-hoch", rows2 && widthBig() >= w - 1);
  }
  for (const type of ["pointerup", "pointercancel"]) {
    box.addEventListener(type, () => barWaits && requestAnimationFrame(() => big && layoutBig()));
  }
  let laidWidth = 0;
  function layoutBig() {
    // Beim Tippen macht die Bildschirmtastatur das Fenster niedriger. Davon
    // soll sich nichts umordnen; nach dem Tippen wird neu gerechnet.
    if (editor.active && laidWidth === window.innerWidth) return showCaret();
    laidWidth = window.innerWidth;
    chooseBar();
    const w = widthBig();
    box.style.width = `${Math.floor(w)}px`;
    box.style.height = `${Math.floor(w / aspect)}px`;
  }
  function setBig(on) {
    editor.finish();
    big = on;
    hideDot(); // die Fläche rutscht unter dem Zeiger weg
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
    const typing = e.target instanceof Element && e.target.matches("input, select, textarea");
    if (editor.owns(e.target)) {
      // Im Schreibfeld gehören die Tasten dem Text, auch Strg+Z.
      if (e.key === "Escape") editor.cancel();
      else if (e.key === "Enter" && mod) editor.finish(true);
      else return void e.stopPropagation();
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    if (e.key === "Escape" && !menu.hidden) setMenu(false);
    else if (e.key === "Escape" && !shapeMenu.hidden) setShapeMenu(false);
    else if (e.key === "Escape" && !laserMenu.hidden) setLaserMenu(false);
    else if (e.key === "Escape" && armed) arm(null);
    else if (e.key === "Escape" && surface.selected.size) {
      if (current) abort();
      surface.select([]);
    } else if ((e.key === "Delete" || e.key === "Backspace") && surface.selected.size && !typing) eraseSelected();
    else if (big && e.key === "Escape") setBig(false);
    else if (mod && e.key.toLowerCase() === "z" && !e.shiftKey) step("undo");
    else if (mod && (e.key.toLowerCase() === "y" || (e.key.toLowerCase() === "z" && e.shiftKey))) step("redo");
    else return;
    e.preventDefault();
    e.stopPropagation(); // Escape schließt sonst auch das Einstellungsfenster
  }
  document.addEventListener("keydown", onKey, true);

  // --- Zeichnen ---
  let current = null; // {pointerId, type, stroke, sent, timer, erase, anchor, hold, shape, shapePts} oder {…, form, from, to}, {…, lasso} oder {…, move}, {…, dot}, {…, beam} oder {…, tap}
  let lastPen = 0; // Ende des letzten Stiftstrichs (Handballen kurz danach ignorieren)
  const rand = () => Math.random().toString(36).slice(2, 8);
  let counter = 0;
  const newStrokeId = () => `${rand()}${(counter++).toString(36)}`;

  function point(e) {
    const r = box.getBoundingClientRect();
    const [x, y] = surface.toUnits(e.clientX - r.left, e.clientY - r.top);
    const p = e.pointerType === "pen" && e.pressure > 0 ? Math.round(e.pressure * 100) : 50;
    return [x, y, p];
  }

  function flush() {
    if (!current?.stroke) return;
    if (current.shape) return sendShape(current);
    clearTimeout(current.timer);
    current.timer = 0;
    const s = current.stroke;
    const n = s.pts.length / 3;
    if (n > current.sent) {
      act("points", { id: s.id, from: current.sent, pts: s.pts.slice(current.sent * 3) }, current.page);
      current.sent = n;
    }
  }

  // --- Gerade Linien und Formen: Stift am Ende kurz stillhalten ---
  function armHold() {
    clearTimeout(current.hold);
    if (prefs.shapes === false) return;
    const c = current;
    c.hold = setTimeout(() => snapShape(c), HOLD_MS);
  }
  function snapShape(c) {
    if (current !== c || c.shape) return;
    const ends = surface.strokes.flatMap((s) => (s.straight && s !== c.stroke ? lineEnds(s.pts) : []));
    const r = recognize(c.stroke.pts, { ends, size: c.stroke.size });
    if (!r) return;
    clearTimeout(c.timer);
    c.timer = 0;
    // Eine Linie folgt danach weiter dem Stift (Ende verschieben, Winkel rastet ein).
    c.shape = { form: r.form, line: r.form === "linie" ? r.pts.slice(0, 3) : null };
    setShape(c, r.pts, true);
  }
  function setShape(c, pts, now) {
    surface.mine.add(c.stroke.id);
    surface.apply({ op: "shape", id: c.stroke.id, pts, local: true });
    c.shapePts = pts;
    if (now) sendShape(c);
    else if (!c.timer) c.timer = setTimeout(() => sendShape(c), 40);
  }
  function sendShape(c) {
    clearTimeout(c.timer);
    c.timer = 0;
    if (!c.shapePts) return;
    act("shape", { id: c.stroke.id, pts: c.shapePts }, c.page);
    c.shapePts = null;
  }

  function eraseAt(e) {
    const [x, y] = point(e);
    const hit = surface.hits(x, y, 150);
    if (hit.length) {
      surface.apply({ op: "remove", ids: hit });
      act("erase", { ids: hit });
    }
  }

  // --- Markieren und verschieben ---
  /** Liegt der Punkt (Einheiten) auf dem Griff des markierten Bildes? */
  function onHandle([x, y], touch) {
    const g = surface.handle();
    return !!g && Math.hypot(x - g[0], y - g[1]) * surface.scale <= (touch ? 24 : 16);
  }
  /** Liegt der Punkt (Einheiten) im Rahmen der Auswahl? */
  function inSelection([x, y]) {
    const b = surface.selectionBox();
    const pad = (SELECTION_PAD + 6) / surface.scale; // etwas Rand für Finger
    return !!b && x >= b.x0 - pad && x <= b.x1 + pad && y >= b.y0 - pad && y <= b.y1 + pad;
  }
  /** Lage eines Strichs für „move“, bei Bildern mit Breite und Höhe. */
  function place0(s) {
    const at = { id: s.id, x: s.pts[0], y: s.pts[1] };
    return isPicture(s) ? { ...at, w: s.pts[3] - s.pts[0], h: s.pts[4] - s.pts[1] } : at;
  }
  function startSelect(e) {
    const at = point(e);
    const c = { pointerId: e.pointerId, type: e.pointerType, page: surface.page, anchor: [e.clientX, e.clientY], from: at };
    const pic = onHandle(at, e.pointerType !== "mouse") ? surface.selectedBox() : null;
    if (pic) {
      // Größe ändern: Die Ecke links oben bleibt, das Seitenverhältnis auch.
      const [x, y] = pic.pts;
      const w = pic.pts[3] - x;
      const hgt = pic.pts[4] - y;
      const [, , x1, y1] = area();
      c.move = {
        group: newStrokeId(), start: [place0(pic)], begun: false,
        text: isText(pic) ? structuredClone(pic) : null, // Text: Die Schrift wächst mit.
        resize: { x, y, w, h: hgt, max: Math.max(1, Math.min((x1 - x) / w, (y1 - y) / hgt)), min: isText(pic) ? Math.min(1, textSizeAt(0) / pic.size) : Math.min(1, MIN_PICTURE / Math.min(w, hgt)) },
      };
    } else if (inSelection(at)) {
      const strokes = surface.strokes.filter((s) => surface.selected.has(s.id));
      const b = rahmen(strokes);
      // Nichts über den Rand schieben (dort würde alles verkleinert). Was
      // schon übersteht, darf nur nach innen. grow() rechnet die volle Breite.
      const pad = Math.max(...strokes.map((s) => (isBox(s) ? 0 : s.size))) / 2;
      const [x0, y0, x1, y1] = area();
      c.move = {
        group: newStrokeId(),
        start: strokes.map(place0),
        dx: [Math.min(0, Math.ceil(x0 + pad - b.x0)), Math.max(0, Math.floor(x1 - pad - b.x1))],
        dy: [Math.min(0, Math.ceil(y0 + pad - b.y0)), Math.max(0, Math.floor(y1 - pad - b.y1))],
        begun: false,
      };
    } else {
      c.lasso = [at.slice(0, 2)];
    }
    current = c;
  }
  function moveSelect(events) {
    const c = current;
    const last = events[events.length - 1];
    if (c.lasso) {
      for (const ev of events) {
        const [x, y] = point(ev);
        const [lx, ly] = c.lasso[c.lasso.length - 1];
        if (Math.hypot(x - lx, y - ly) >= 40) c.lasso.push([x, y]);
      }
      // Erst ab einem kleinen Weg ist es ein Umkreisen, sonst ein Antippen.
      if (!surface.lasso && Math.hypot(last.clientX - c.anchor[0], last.clientY - c.anchor[1]) < 8) return;
      if (!surface.lasso) surface.select([]);
      surface.lasso = c.lasso;
      surface.schedule();
      return;
    }
    const m = c.move;
    if (!m.begun && Math.hypot(last.clientX - c.anchor[0], last.clientY - c.anchor[1]) < 6) return;
    if (!m.begun) {
      m.begun = true;
      surface.mine.add(m.group);
      deleteBtn.hidden = editBtn.hidden = true;
    }
    const [x, y] = point(last);
    if (m.text) {
      const now = scaleText(m.text, growth(m.resize, x - c.from[0], y - c.from[1]));
      m.now = now;
      surface.apply({ op: "text", page: c.page, id: now.id, stroke: now, group: m.group, live: true, local: true });
      c.timer ||= setTimeout(() => {
        c.timer = 0;
        sendText(m.now, { group: m.group, live: true, page: c.page });
      }, 40);
      return;
    }
    m.items = m.resize ? resized(m, x - c.from[0], y - c.from[1]) : shifted(m, x - c.from[0], y - c.from[1]);
    surface.apply({ op: "move", page: c.page, items: m.items, group: m.group, live: true, local: true });
    // Je mehr Striche, desto seltener; sehr viele erst beim Loslassen.
    const n = m.items.length;
    if (!c.timer && n <= MOVE_CHUNK) {
      c.timer = setTimeout(() => {
        c.timer = 0;
        act("move", { items: m.items, group: m.group, live: true }, c.page);
      }, 40 + n);
    }
  }
  function shifted(m, dx, dy) {
    const x = Math.min(Math.max(dx, m.dx[0]), m.dx[1]);
    const y = Math.min(Math.max(dy, m.dy[0]), m.dy[1]);
    return m.start.map((s) => ({ ...s, x: s.x + x, y: s.y + y }));
  }
  /** Vergrößerung aus dem Weg des Griffs, gemessen entlang der Diagonale. */
  function growth(r, dx, dy) {
    const f = 1 + (dx * r.w + dy * r.h) / (r.w * r.w + r.h * r.h);
    return Math.min(Math.max(f, r.min), r.max);
  }
  function resized(m, dx, dy) {
    const r = m.resize;
    const k = growth(r, dx, dy);
    return [{ id: m.start[0].id, x: r.x, y: r.y, w: Math.floor(r.w * k), h: Math.floor(r.h * k) }];
  }
  /** Umkreisen, Antippen oder Ziehen ist zu Ende; cancelled stellt alles zurück. */
  function endSelect(c, cancelled) {
    clearTimeout(c.timer);
    const lasso = surface.lasso;
    surface.lasso = null;
    surface.schedule();
    if (c.move?.begun && c.move.text) {
      sendText(cancelled ? c.move.text : c.move.now, { group: c.move.group, page: c.page });
      placeDelete();
      return;
    }
    if (c.move?.begun) {
      const { group, start } = c.move;
      const items = cancelled ? start : c.move.items;
      surface.apply({ op: "move", page: c.page, items, group, local: true });
      for (let i = 0; i < items.length; i += MOVE_CHUNK) act("move", { items: items.slice(i, i + MOVE_CHUNK), group }, c.page);
      placeDelete();
      return;
    }
    if (cancelled || c.page !== surface.page) return;
    if (lasso) return surface.select(umkreist(lasso, surface.strokes));
    // Angetippt: der oberste Strich dort. Ein Tipp in die Auswahl neben alle
    // Striche lässt sie bestehen.
    // Geschriebenes geht vor, sonst zählt das Bild darunter.
    const hit = surface.hits(c.from[0], c.from[1], Math.max(150, 14 / surface.scale)).pop() || surface.textAt(c.from[0], c.from[1])?.id || surface.pictureAt(c.from[0], c.from[1]);
    const marked = surface.selectedBox();
    // Noch ein Tipp auf den markierten Text: ändern.
    if (hit && marked?.id === hit && isText(marked)) {
      if (!c.move?.resize) openText(marked);
    } else if (hit) {
      if (!surface.selected.has(hit)) surface.select([hit]);
      // Noch ein Tipp auf das markierte Bild hebt die Markierung auf. Füllt es
      // die Fläche, gäbe es sonst keine Stelle daneben.
      else if (!c.move?.resize && marked) surface.select([]);
    } else if (!c.move) surface.select([]);
  }
  function eraseSelected() {
    if (current) return;
    const ids = [...surface.selected];
    surface.apply({ op: "remove", ids });
    for (let i = 0; i < ids.length; i += ERASE_CHUNK) act("erase", { ids: ids.slice(i, i + ERASE_CHUNK) });
  }
  /** Knöpfe rechts über den Rahmen setzen, oder darunter, wenn oben kein Platz ist. */
  function placeDelete() {
    const b = surface.selectionBox();
    const marked = surface.selectedBox();
    deleteBtn.hidden = !b || !!current?.move?.begun;
    editBtn.hidden = deleteBtn.hidden || !marked || !isText(marked);
    if (deleteBtn.hidden) return;
    deleteBtn.classList.toggle("wb-mit-text", !editBtn.hidden);
    const size = deleteBtn.offsetHeight || 40;
    const wide = deleteBtn.offsetWidth || 40;
    const more = editBtn.hidden ? 0 : editBtn.offsetWidth + 6;
    const top = b.y0 * surface.scale + surface.offY - SELECTION_PAD - 6 - size;
    const grip = marked ? HANDLE_R : 0;
    const below = b.y1 * surface.scale + surface.offY + SELECTION_PAD + 6 + grip;
    // Großes Bild ohne Platz darüber: in die Ecke des Bildes, nicht auf den Griff.
    const inside = grip && !more && (b.y1 - b.y0) * surface.scale > 2 * size + 20 ? Math.max(4, b.y0 * surface.scale + surface.offY + 6) : 0;
    const right = Math.min(Math.max(b.x1 * surface.scale + surface.offX + SELECTION_PAD, wide + more + 4), surface.W - 4);
    const y = `${top >= 4 ? top : inside || Math.min(below, surface.H - size - 4)}px`;
    deleteBtn.style.left = `${right - wide}px`;
    editBtn.style.left = `${right - wide - more}px`;
    deleteBtn.style.top = editBtn.style.top = y;
  }
  surface.onSelection = () => {
    placeDelete();
    editor.place();
  };

  // --- Laserpointer ---
  function sendLaser(m, page) {
    if (page === surface.page) surface.apply({ op: "laser", ...m, local: true });
    act("laser", m, page);
  }
  /** Ist der Laserpointer mit dem Punkt gewählt? */
  function pointing() {
    return !armed && prefs.tool === "laser" && prefs.laser !== "strich";
  }
  // Der Punkt folgt Maus und Stift auch ohne Berührung (wenn das Gerät den
  // schwebenden Stift meldet), dem Finger nur bei Berührung.
  function showDot(e) {
    const r = box.getBoundingClientRect();
    if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) return hideDot();
    clearTimeout(dot.hiding);
    dot.hiding = 0;
    dot.pointerId = e.pointerId;
    dot.page = surface.page;
    dot.pts = point(e).slice(0, 2);
    surface.apply({ op: "laser", id: dot.id, kind: "punkt", pts: dot.pts, local: true });
    if (!dot.timer) sendDot();
  }
  /** Verschickt den Punkt: bei Bewegung etwa 25-mal pro Sekunde, sonst als Lebenszeichen. */
  function sendDot() {
    sendLaser({ id: dot.id, kind: "punkt", pts: dot.pts }, dot.page);
    const sent = dot.pts;
    const at = Date.now();
    const next = () => {
      if (dot.pts !== sent || Date.now() - at >= KEEPALIVE_MS) sendDot();
      else dot.timer = setTimeout(next, 40);
    };
    dot.timer = setTimeout(next, 40);
  }
  /** Punkt aus; mit delay nur, wenn bis dahin keine Bewegung mehr kommt. */
  function hideDot(delay = 0) {
    if (!dot.pts) return;
    clearTimeout(dot.hiding);
    if (delay) return void (dot.hiding = setTimeout(hideDot, delay));
    clearTimeout(dot.timer);
    dot.timer = dot.hiding = 0;
    dot.pts = null;
    sendLaser({ id: dot.id, kind: "punkt", off: true }, dot.page);
  }

  /** Leuchtstrich: neue Punkte (oder nur ein Lebenszeichen) verschicken. */
  function sendBeam(c, more = {}) {
    clearTimeout(c.timer);
    const { id, pts } = c.beam;
    // Auch hier anwenden: Beim Stillhalten ist das zugleich das eigene Lebenszeichen.
    sendLaser({ id, kind: "strich", from: c.sent, pts: pts.slice(c.sent * 2, c.sent * 2 + 1000), ...more }, c.page);
    c.sent = Math.min(pts.length / 2, c.sent + 500);
    c.pending = false;
    c.timer = more.end || more.off ? 0 : setTimeout(() => sendBeam(c), KEEPALIVE_MS);
  }
  function startBeam(e) {
    const id = newStrokeId();
    surface.mine.add(id);
    const pts = point(e).slice(0, 2);
    current = { pointerId: e.pointerId, type: e.pointerType, page: surface.page, beam: { id, pts }, sent: 0, timer: 0, pending: false };
    sendBeam(current);
  }
  function moveBeam(events) {
    const c = current;
    const { id, pts } = c.beam;
    const from = pts.length / 2;
    for (const ev of events) {
      const [x, y] = point(ev);
      if (Math.hypot(x - pts[pts.length - 2], y - pts[pts.length - 1]) >= 12) pts.push(x, y);
    }
    if (pts.length / 2 === from) return;
    if (c.page === surface.page) surface.apply({ op: "laser", id, kind: "strich", from, pts: pts.slice(from * 2), local: true });
    if (c.pending) return;
    c.pending = true;
    clearTimeout(c.timer);
    c.timer = setTimeout(() => sendBeam(c), 40);
  }
  /** Strich ist fertig; off nimmt ihn sofort weg (Handballen). */
  function endBeam(c, off = false) {
    const { pts } = c.beam;
    while (!off && pts.length / 2 - c.sent > 500) sendBeam(c);
    sendBeam(c, off ? { off } : { end: true });
  }
  box.addEventListener("pointermove", (e) => {
    if (!current && e.pointerType !== "touch" && pointing()) showDot(e);
  });
  box.addEventListener("pointerleave", (e) => {
    if (e.pointerId === dot.pointerId) hideDot();
  });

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
    // Zum Tippen darf auch der Finger die Stelle wählen.
    const fingerOk = editor.active || (!armed && prefs.tool === "text");
    if (e.pointerType === "touch" && ((prefs.penOnly && !fingerOk) || Date.now() - lastPen < 1000)) {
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
    // Ein Tipp neben das Schreibfeld beendet den Text, mehr nicht. Nur auf
    // einem anderen Text geht es mit „Text“ gleich dort weiter.
    if (editor.active) {
      const at = point(e);
      const next = prefs.tool === "text" ? surface.textAt(at[0], at[1]) : null;
      const to = next && next.id !== editor.id ? at : null;
      editor.finish();
      current = { pointerId: e.pointerId, type: e.pointerType, tap: to, anchor: [e.clientX, e.clientY], page: surface.page };
      return;
    }
    // Radiertaste des Stifts (Surface) oder gewählter Radierer.
    const erase = prefs.tool === "radierer" || (e.buttons & 32) !== 0 || e.button === 5;
    if (erase) {
      current = { pointerId: e.pointerId, type: e.pointerType, erase: true, page: surface.page };
      eraseAt(e);
      return;
    }
    if (!armed && prefs.tool === "text") {
      current = { pointerId: e.pointerId, type: e.pointerType, tap: point(e), anchor: [e.clientX, e.clientY], page: surface.page };
      return;
    }
    if (!armed && prefs.tool === "auswahl") return startSelect(e);
    if (pointing()) {
      current = { pointerId: e.pointerId, type: e.pointerType, dot: true, page: surface.page };
      return showDot(e);
    }
    if (!armed && prefs.tool === "laser") return startBeam(e);
    // Form aus dem Menü: hier beginnt das Aufziehen.
    if (armed) {
      const from = point(e);
      current = { pointerId: e.pointerId, type: e.pointerType, form: armed, from, to: null, page: surface.page, anchor: [e.clientX, e.clientY] };
      surface.setPreview(shapeStroke(armed, from, null));
      return;
    }
    const marker = prefs.tool === "marker";
    const stroke = {
      id: newStrokeId(),
      kind: marker ? "marker" : "stift",
      color: prefs.color,
      size: strokeSize(marker),
      pts: point(e),
    };
    surface.apply({ op: "begin", stroke });
    current = { pointerId: e.pointerId, type: e.pointerType, stroke: surface.byId.get(stroke.id), sent: 1, timer: 0, page: surface.page, anchor: [e.clientX, e.clientY], start: e.timeStamp, last: e.timeStamp };
    act("begin", stroke);
    armHold();
  });

  box.addEventListener("pointermove", (e) => {
    if (!current || e.pointerId !== current.pointerId) return;
    e.preventDefault();
    const events = e.getCoalescedEvents?.() || [e];
    if (current.erase) {
      for (const ev of events.length ? events : [e]) eraseAt(ev);
      return;
    }
    if ("tap" in current) return;
    if (current.lasso || current.move) return moveSelect(events.length ? events : [e]);
    if (current.dot) return showDot(e);
    if (current.beam) return moveBeam(events.length ? events : [e]);
    if (current.form) {
      // Erst ab einem kleinen Weg gilt es als Aufziehen, sonst als Antippen.
      if (!current.to && Math.hypot(e.clientX - current.anchor[0], e.clientY - current.anchor[1]) < 12) return;
      current.to = point(e);
      surface.setPreview(shapeStroke(current.form, current.from, current.to));
      return;
    }
    if (current.shape) {
      if (current.shape.line) {
        const [x0, y0, p] = current.shape.line;
        const [x, y] = point(e);
        setShape(current, straightLine(x0, y0, x, y, p), false);
      }
      return; // andere Formen bleiben, wie sie erkannt wurden
    }
    // Bewegt sich der Stift, beginnt das Stillhalten von vorn.
    if (Math.hypot(e.clientX - current.anchor[0], e.clientY - current.anchor[1]) > HOLD_MOVE) {
      current.anchor = [e.clientX, e.clientY];
      armHold();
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
    current.last = e.timeStamp;
    surface.apply({ op: "points", id: s.id, from, pts: add });
    // Gesammelt verschicken: höchstens etwa 25 Nachrichten pro Sekunde.
    if (s.pts.length / 3 - current.sent > 150) flush();
    else if (!current.timer) current.timer = setTimeout(flush, 40);
  });

  // Strich eines Fingers abbrechen, weil der Stift kommt (Handballen).
  function abort() {
    if (!current) return;
    if ("tap" in current) {
      current = null;
      return;
    }
    if (current.dot || current.beam) {
      if (current.beam) endBeam(current, true);
      else hideDot();
      current = null;
      return;
    }
    if (current.lasso || current.move) {
      const c = current;
      current = null;
      endSelect(c, true);
      return;
    }
    if (current.form) {
      surface.setPreview(null);
      current = null;
      return;
    }
    clearTimeout(current.hold);
    clearTimeout(current.timer);
    if (!current.erase) {
      const id = current.stroke.id;
      flush();
      act("end", { id }, current.page);
      surface.apply({ op: "end", id });
      surface.apply({ op: "remove", ids: [id] });
      act("erase", { ids: [id] }, current.page);
    }
    current = null;
  }

  // --- Durch Drüberkritzeln löschen ---
  // Schnelle Kritzeleien, die stehen geblieben sind: Schraffur. Wer sie mit
  // weiteren Strichen verdichtet, will sie nicht löschen.
  const hatching = new Set();
  /** Text für das Drüberkritzeln: eine Linie durch die Mitte jeder Zeile. */
  function asLines(s) {
    if (!isText(s)) return s;
    const pts = textLines(s).filter(([x0, , x1]) => x1 > x0).flatMap(([x0, y0, x1, y1], i) => [x0, (y0 + y1) / 2, i ? 0 : 50, x1, (y0 + y1) / 2, 50]);
    return { id: s.id, kind: "stift", straight: true, size: s.size, pts };
  }
  function eraseScribbled(c) {
    const s = c.stroke;
    if (prefs.scribble === false || c.shape || s.kind !== "stift" || c.page !== surface.page) return;
    const k = kritzelei(s.pts, c.last - c.start, surface.scale);
    if (!k) return;
    const ids = ueberkritzelt(k, surface.strokes.filter((o) => o.id !== s.id && !isPicture(o)).map(asLines));
    if (ids.every((id) => hatching.has(id))) {
      hatching.add(s.id);
      return;
    }
    // Ein gemeinsamer Schritt: Rückgängig holt auch die Kritzelei zurück,
    // falls sie doch als Zeichnung gemeint war.
    ids.push(s.id);
    surface.apply({ op: "remove", ids });
    act("erase", { ids }, c.page);
  }

  function end(e) {
    if (!current || e.pointerId !== current.pointerId) return;
    if (current.type === "pen") lastPen = Date.now();
    if ("tap" in current) {
      const c = current;
      current = null;
      // Wer wischt, meint keine Stelle.
      const still = Math.hypot(e.clientX - c.anchor[0], e.clientY - c.anchor[1]) < 24;
      if (c.tap && still && e.type === "pointerup" && c.page === surface.page) tapText(c.tap);
      return;
    }
    if (current.dot || current.beam) {
      if (current.beam) endBeam(current);
      // Schwebt der Stift weiter über der Fläche, bleibt der Punkt an.
      else if (current.type !== "mouse") hideDot(150);
      current = null;
      return;
    }
    if (current.lasso || current.move) {
      const c = current;
      current = null;
      endSelect(c, e.type === "pointercancel");
      return;
    }
    if (current.form) {
      const c = current;
      current = null;
      surface.setPreview(null);
      // Abgebrochen (z. B. vom System): nichts ablegen, die Form bleibt gewählt.
      if (e.type === "pointercancel") return;
      if (c.page === surface.page) place(shapeStroke(c.form, c.from, c.to), c.page);
      arm(null);
      return;
    }
    clearTimeout(current.hold);
    if (!current.erase) {
      flush();
      act("end", { id: current.stroke.id }, current.page);
      surface.apply({ op: "end", id: current.stroke.id });
      if (e.type === "pointerup") eraseScribbled(current);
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
  // Safari öffnet die Bildschirmtastatur erst beim Loslassen des Fingers.
  box.addEventListener("touchend", () => editor.focus());
  box.addEventListener("touchmove", noGesture, { passive: false });
  const whileWriting = (e) => {
    if (current?.type === "pen" && e.cancelable) e.preventDefault();
  };
  document.addEventListener("touchmove", whileWriting, { passive: false });

  function download() {
    saveImage(box, surface);
  }

  // --- Seiten ---
  function turn(dir) {
    const i = (view?.index || 0) + dir;
    if (i >= 0 && i < (view?.count || 1)) ctx.action("page", { index: i });
  }

  // Entfernen braucht einen zweiten Tipp (lässt sich nicht rückgängig machen).
  // Eine ganz leere Seite geht sofort weg, da ist nichts zu verlieren.
  let removeArmed = 0;
  let armedPage = "";
  function removePage() {
    const empty = view?.count > 1 && !view.bg && !surface.byId.size;
    if (!removeArmed && !empty) {
      armedPage = surface.page;
      quickRemove.classList.add("armed");
      quickRemove.querySelector(".wb-schnell-text").textContent = "Wirklich?";
      quickRemove.setAttribute("aria-label", "Seite wirklich löschen?");
      removePageBtn.textContent = "Wirklich löschen?";
      removeArmed = setTimeout(disarmRemove, 3000);
      return;
    }
    disarmRemove();
    ctx.action("removePage", { id: surface.page || "" });
  }
  function disarmRemove() {
    clearTimeout(removeArmed);
    removeArmed = 0;
    quickRemove.classList.remove("armed");
    quickRemove.querySelector(".wb-schnell-text").textContent = "Seite löschen";
    quickRemove.setAttribute("aria-label", "Seite löschen");
    removePageBtn.textContent = view?.count > 1 || view?.bg ? "Seite löschen" : "Seite leeren";
  }

  function say(msg, error = false) {
    pageStatus.textContent = msg;
    pageStatus.classList.toggle("wb-fehler", error);
  }

  // Ist das Whiteboard noch ganz leer, ersetzt die erste neue Seite die leere.
  function onlyEmpty() {
    const pages = view?.pages || [];
    return pages.length === 1 && !pages[0].bg && !pages[0].strokes && !surface.strokes.length;
  }
  function freePages() {
    return (view?.maxPages || 30) - (view?.count || 1) + (onlyEmpty() ? 1 : 0);
  }

  // Mit dem Schnellknopf eingefügt: Das Menü zeigt nur Fortschritt und
  // Seitenauswahl und geht danach von selbst wieder zu.
  let closeAfterImport = false;
  function importBusy(on) {
    importBtn.disabled = quickImport.disabled = on;
  }

  // Ausgewählte Dateien, bis feststeht, wie sie auf das Whiteboard kommen:
  // { doc } für ein PDF oder { files } für Bilder, dazu die Stelle beim Ablegen.
  let picked = null;
  function closePicked() {
    picked?.doc?.close();
    picked = null;
    pdfBox.hidden = true;
    importBusy(false);
  }
  function showPicked(p, name) {
    picked = p;
    pdfName.textContent = name;
    pdfPagesRow.hidden = !p.doc;
    pdfBox.hidden = false;
    importBusy(false);
    pdfBox.scrollIntoView({ block: "nearest" });
  }

  async function preparePdf(f, at) {
    say("Öffne das PDF …");
    importBusy(true);
    let doc;
    try {
      doc = await openPdf(f);
    } catch (err) {
      closePicked();
      return say(err.message, true);
    }
    showPicked({ doc, at }, `${f.name || "PDF"}: ${doc.pages === 1 ? "1 Seite" : `${doc.pages} Seiten`}`);
    pdfPages.value = "";
    pdfPagesRow.hidden = doc.pages === 1;
    say(doc.pages > 1 ? "Welche Seiten? Leer lassen für alle." : "");
    if (doc.pages > 1) pdfPages.focus();
  }

  /** So viele verschiebbare Bilder passen noch auf die gezeigte Seite. */
  function freePictures() {
    return (view?.maxPictures || 30) - surface.strokes.filter(isPicture).length;
  }

  /** Fügt die ausgewählten Dateien ein: frei verschiebbar oder als feste Seiten. */
  async function insertPicked(movable) {
    if (!picked) return;
    const { doc, files, at } = picked;
    let pages;
    try {
      pages = doc ? parsePages(pdfPages.value, doc.pages) : files.map((_, i) => i + 1);
    } catch (err) {
      return say(err.message, true);
    }
    const n = pages.length;
    const free = movable ? freePictures() : freePages();
    if (n > free) {
      const what = movable ? (free === 1 ? "1 Bild" : `${free} Bilder`) : free === 1 ? "1 Seite" : `${free} Seiten`;
      return say(`Es ${free === 1 ? "passt" : "passen"} nur noch ${what} dazu${doc ? "; bitte weniger wählen" : ""}.`, true);
    }
    picked = null; // nicht doppelt starten
    pdfBox.hidden = true;
    const get = async (i) => {
      if (!doc) {
        say(n > 1 ? `Lade ${i + 1} von ${n} hoch …` : "Lade hoch …");
        return files[i];
      }
      say(`Wandle Seite ${pages[i]} um (${i + 1} von ${n}) …`);
      const blob = await doc.render(pages[i]);
      return new File([blob], `seite-${pages[i]}.jpg`, { type: "image/jpeg" });
    };
    if (movable) await insertPictures(n, get, at);
    else await insertPages(n, get);
    doc?.close();
  }

  // Gerade eingefügte Bilder: Sobald sie auf der Fläche liegen, sind sie
  // markiert und lassen sich gleich verschieben.
  let awaited = new Set();
  function markInserted() {
    if (!awaited.size || current || ![...awaited].every((id) => surface.byId.has(id))) return;
    arm(null);
    setPref("tool", "auswahl");
    surface.select([...awaited]);
    awaited = new Set();
  }

  /** Legt n Bilder auf die gezeigte Seite, eines groß, mehrere nebeneinander. */
  async function insertPictures(n, get, at) {
    if (!ctx.upload) return say("Hochladen ist hier nicht möglich.", true);
    const page = surface.page;
    const ids = [];
    importBusy(true);
    try {
      for (let i = 0; i < n; i++) {
        const f = await get(i);
        const ratio = await pictureRatio(f);
        const id = newStrokeId();
        await ctx.upload(f, { art: "element", name: id });
        act("image", { id, ref: id, pts: pictureBox(ratio, i, n, at) }, page);
        ids.push(id);
      }
      say("Mit „Markieren“ kannst du es verschieben und an der Ecke größer oder kleiner ziehen.");
      setMenu(false);
    } catch (err) {
      say(err.message, true);
    } finally {
      importBusy(false);
      if (page === surface.page) {
        awaited = new Set(ids);
        markInserted();
      }
    }
  }

  /** Ecken für Bild i von n mit Höhe/Breite ratio; at = Mitte beim Ablegen. */
  function pictureBox(ratio, i, n, at) {
    const [x0, y0, x1, y1] = area();
    // So viele Spalten, dass die Bilder möglichst groß werden.
    let cols = 1;
    let best = 0;
    for (let c = 1; c <= n; c++) {
      const w = Math.min((x1 - x0) / c, (y1 - y0) / Math.ceil(n / c) / ratio);
      if (w > best) [cols, best] = [c, w];
    }
    const cw = (x1 - x0) / cols;
    const ch = (y1 - y0) / Math.ceil(n / cols);
    const fill = n > 1 ? 0.92 : 0.7;
    // Sehr schmale oder flache Bilder bleiben mindestens 100 Einheiten dick.
    const w = Math.max(100, Math.min(fill * cw, (fill * ch) / ratio));
    const hgt = Math.max(100, w * ratio);
    const cx = n === 1 && at ? at[0] : x0 + ((i % cols) + 0.5) * cw;
    const cy = n === 1 && at ? at[1] : y0 + (Math.floor(i / cols) + 0.5) * ch;
    const x = Math.round(Math.max(x0, Math.min(cx - w / 2, x1 - w)));
    const y = Math.round(Math.max(y0, Math.min(cy - hgt / 2, y1 - hgt)));
    return [x, y, 0, x + Math.round(w), y + Math.round(hgt), 0];
  }

  /** Lädt n Seitenbilder hoch (get(i) liefert das i-te) und zeigt die erste. */
  async function insertPages(n, get) {
    if (!ctx.upload) return say("Hochladen ist hier nicht möglich.", true);
    const first = onlyEmpty() ? 0 : view?.count || 1;
    importBusy(true);
    let done = 0;
    try {
      for (let i = 0; i < n; i++) {
        const f = await get(i);
        if (!f) continue;
        await ctx.upload(f);
        done++;
      }
      say(done === 1 ? "Seite eingefügt. Du kannst darauf schreiben." : `${done} Seiten eingefügt. Mit ‹ › blätterst du.`);
      if (closeAfterImport) setMenu(false);
    } catch (err) {
      say(err.message, true);
    } finally {
      importBusy(false);
      // Mit der ersten neuen Seite beginnen, nicht mit der letzten.
      if (done > 1) ctx.action("page", { index: first });
    }
  }

  async function importFiles(list, at) {
    const files = Array.from(list || []);
    if (!files.length || importBtn.disabled) return;
    closePicked();
    const pdf = files.find(isPdf);
    if (pdf) {
      if (files.length > 1) return say("Bitte ein PDF einzeln einfügen.", true);
      return preparePdf(pdf, at);
    }
    for (const f of files) {
      if (f.type && !IMAGE_TYPES.includes(f.type)) return say(`${f.name || "Datei"}: bitte ein PDF oder ein PNG-, JPEG- oder WebP-Bild wählen.`, true);
      if (f.size > MAX_IMAGE_MB * 1024 * 1024) return say(`${f.name || "Bild"} ist zu groß (höchstens ${MAX_IMAGE_MB} MB).`, true);
    }
    showPicked({ files, at }, files.length > 1 ? `${files.length} Bilder` : files[0].name || "Bild");
    say("");
  }
  fileInput.addEventListener("change", () => {
    if (closeAfterImport) setMenu(true);
    importFiles(fileInput.files).finally(() => (fileInput.value = ""));
  });
  // Dateien direkt auf die Fläche ziehen geht auch.
  box.addEventListener("dragover", (e) => {
    if (!e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
  });
  box.addEventListener("drop", (e) => {
    if (!e.dataTransfer?.files?.length) return;
    e.preventDefault();
    closeAfterImport = false;
    setMenu(true);
    importFiles(e.dataTransfer.files, point(e).slice(0, 2));
  });

  const ro = new ResizeObserver(() => requestAnimationFrame(fitShape));
  ro.observe(el);
  // Bricht die Leiste um (z. B. wenn das Blättern dazukommt), bleibt
  // weniger Platz für die große Fläche.
  const barRo = new ResizeObserver(() => requestAnimationFrame(() => big && layoutBig()));
  barRo.observe(bar);

  return {
    update(v) {
      if (!v) return;
      view = v;
      if (editor.active && v.page && v.page !== editor.page) editor.finish(); // umgeblättert
      v0.update(v);
      el.style.setProperty("--wb-aspect", String(aspect));
      if (document.activeElement !== paper) paper.value = v.paper || "";
      if (document.activeElement !== surfaceSel) surfaceSel.value = v.surface || "";
      // Farbtupfer der Leiste wie auf der Fläche.
      colorGroup.dataset.flaeche = v.surface || "";
      studentsBig.checked = !!v.big;
      pressed(quickStudents, !!v.big);
      studentsSave.checked = v.save !== false;
      const count = v.count || 1;
      pageNav.hidden = count < 2;
      pageNr.textContent = `${(v.index || 0) + 1} / ${count}`;
      prevBtn.disabled = !v.index;
      nextBtn.disabled = (v.index || 0) >= count - 1;
      addPageBtn.disabled = quickPage.disabled = count >= (v.maxPages || 30);
      colorGroup.classList.toggle("wb-auf-seite", !!v.bg);
      quickRemove.hidden = count < 2 && !v.bg;
      // Nach dem Umblättern gilt die Rückfrage nicht mehr.
      if (!removeArmed || v.page !== armedPage) disarmRemove();
      // Nach dem Zustand hat die Vorschau ihre neue Größe.
      requestAnimationFrame(fitShape);
    },
    live(m) {
      v0.live(m);
      markInserted();
    },
    destroy() {
      editor.finish();
      window.visualViewport?.removeEventListener("resize", onViewport);
      window.visualViewport?.removeEventListener("scroll", onViewport);
      window.removeEventListener("dlb-verbunden", resendText);
      if (big) setBig(false);
      if (current?.beam) endBeam(current);
      hideDot();
      closePicked();
      clearTimeout(removeArmed);
      ro.disconnect();
      barRo.disconnect();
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
