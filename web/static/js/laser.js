// Laserpointer des Whiteboards: ein roter Punkt, der dem Stift folgt, und ein
// leuchtender Strich zum Zeigen und Umkreisen, der von selbst verschwindet.
//
// Der Laser gehört nicht zur Zeichnung: Er liegt auf einem eigenen Canvas
// über den Strichen, kommt nicht in den Verlauf, nicht in „Als Bild
// speichern“ und nicht in Vorlagen. Der Server reicht ihn nur weiter.
//
// Nachrichten („laser“): id, kind ("punkt" oder "strich"), pts als x, y, x,
// y, …, beim Strich dazu from (Nummer des ersten Punkts), end (Strich fertig)
// und off (sofort weg). Solange der Laser leuchtet, meldet sich der Absender
// mindestens jede Sekunde (KEEPALIVE_MS). Bleibt das aus, z. B. weil die
// Verbindung der Lehrkraft abgebrochen ist, verschwindet der Laser trotzdem.

export const KEEPALIVE_MS = 1000;
/** So lange (ms) bleibt der Leuchtstrich stehen, nachdem der Stift abgesetzt hat. */
export const LINGER_MS = 3000;
const FADE_MS = 700;
const STALE_MS = 3500;
const EASE_MS = 35; // Punkt gleitet zwischen zwei Nachrichten, statt zu springen

const DOT_R = 75; // Radius des Punkts in Einheiten …
const DOT_MIN = 5; // … und mindestens in Bildschirmpunkten
const LINE = 55; // Breite des Leuchtstrichs in Einheiten …
const LINE_MIN = 3; // … und mindestens in Bildschirmpunkten
const RED = "#ff1a1a";
const CORE = "#ffd9d2";
// Leuchten: von außen nach innen immer schmaler und kräftiger (Faktor der
// Breite, Deckkraft). Günstiger als ein Weichzeichner auf dem Raspberry Pi.
const GLOW = [[4.6, 0.09], [3.4, 0.13], [2.3, 0.2], [1.5, 0.4]];

export class Laser {
  /** surface liefert box, Größe und Maßstab der Fläche (tools/whiteboard.js). */
  constructor(surface) {
    this.surface = surface;
    this.canvas = null; // entsteht erst, wenn der Laser benutzt wird
    this.dots = new Map(); // id -> {x, y, tx, ty, seen}
    this.lines = new Map(); // id -> {first, pts, seen, done, fade}
    this.lastEnd = 0;
    this.frame = 0;
    this.timer = 0;
    this.last = 0;
  }

  get busy() {
    return this.dots.size + this.lines.size > 0;
  }

  apply(m) {
    if (typeof m.id !== "string") return;
    const now = performance.now();
    if (m.off) {
      this.dots.delete(m.id);
      this.lines.delete(m.id);
    } else if (m.kind === "punkt") this.point(m, now);
    else this.line(m, now);
    this.schedule();
  }

  point(m, now) {
    const [x, y] = m.pts || [];
    if (y === undefined) return;
    const d = this.dots.get(m.id);
    if (!d) this.dots.set(m.id, { x, y, tx: x, ty: y, seen: now });
    else {
      Object.assign(d, { tx: x, ty: y, seen: now });
      // Auf dem eigenen Gerät ohne Verzögerung direkt an der Stiftspitze.
      if (m.local) Object.assign(d, { x, y });
    }
  }

  line(m, now) {
    const pts = m.pts || [];
    let l = this.lines.get(m.id);
    if (!l) {
      if (!pts.length) return;
      // Wer mitten im Strich dazukommt, sieht ihn ab hier.
      l = { first: m.from || 0, pts: [], seen: now, done: false, fade: 0 };
      this.lines.set(m.id, l);
    }
    l.seen = now;
    // Schon bekannte Punkte überspringen.
    const skip = l.first + l.pts.length / 2 - (m.from || 0);
    if (skip >= 0) l.pts.push(...pts.slice(skip * 2));
    if (m.end && !l.done) {
      l.done = true;
      this.lastEnd = now;
    }
  }

  /** Alles sofort weg, z. B. beim Umblättern. */
  clear() {
    if (!this.busy) return;
    this.dots.clear();
    this.lines.clear();
    this.schedule();
  }

  destroy() {
    cancelAnimationFrame(this.frame);
    clearTimeout(this.timer);
    this.dots.clear();
    this.lines.clear();
  }

  schedule() {
    if (!this.frame && (this.busy || this.canvas)) this.frame = requestAnimationFrame((t) => this.render(t));
  }

  /** Was abgelaufen ist, entfernen oder ausblenden lassen. */
  expire(now) {
    for (const [id, d] of this.dots) if (now - d.seen > STALE_MS) this.dots.delete(id);
    let drawing = false;
    for (const l of this.lines.values()) {
      if (!l.done && now - l.seen > STALE_MS) {
        l.done = true;
        this.lastEnd = now;
      }
      drawing ||= !l.done;
    }
    // Mehrere Striche hintereinander gehören zusammen und verschwinden
    // gemeinsam, gerechnet vom letzten Absetzen.
    const fade = !drawing && now - this.lastEnd >= LINGER_MS;
    for (const [id, l] of this.lines) {
      if (fade && !l.fade) l.fade = now;
      if (l.fade && now - l.fade >= FADE_MS) this.lines.delete(id);
    }
  }

  render() {
    this.frame = 0;
    clearTimeout(this.timer);
    const { surface } = this;
    if (!surface.W) return;
    const now = performance.now();
    const dt = Math.min(100, now - this.last);
    this.last = now;
    this.expire(now);
    if (!this.canvas) {
      if (!this.busy) return;
      this.canvas = surface.canvas.cloneNode();
      this.canvas.classList.add("wb-laser");
      surface.canvas.after(this.canvas);
    }
    const c = this.canvas;
    if (c.width !== surface.canvas.width || c.height !== surface.canvas.height) {
      c.width = surface.canvas.width;
      c.height = surface.canvas.height;
    }
    c.style.width = surface.canvas.style.width;
    c.style.height = surface.canvas.style.height;
    const ctx = c.getContext("2d");
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, c.width, c.height);
    if (!this.busy) return;
    surface.inUnits(ctx);
    let moving = false;
    for (const l of this.lines.values()) {
      moving ||= l.fade > 0;
      this.drawLine(ctx, l, l.fade ? Math.max(0, 1 - (now - l.fade) / FADE_MS) : 1);
    }
    for (const d of this.dots.values()) {
      const k = 1 - Math.exp(-dt / EASE_MS);
      d.x += (d.tx - d.x) * k;
      d.y += (d.ty - d.y) * k;
      if (Math.hypot(d.tx - d.x, d.ty - d.y) * surface.scale > 0.3) moving = true;
      else Object.assign(d, { x: d.tx, y: d.ty });
      this.drawDot(ctx, d);
    }
    // Steht alles still, genügt es, ab und zu nach Abgelaufenem zu sehen.
    if (moving) this.schedule();
    else this.timer = setTimeout(() => this.schedule(), 100);
  }

  drawDot(ctx, { x, y }) {
    const r = Math.max(DOT_R, DOT_MIN / this.surface.scale);
    const disc = (radius, fill) => {
      ctx.fillStyle = fill;
      ctx.beginPath();
      ctx.arc(x, y, radius, 0, Math.PI * 2);
      ctx.fill();
    };
    const halo = ctx.createRadialGradient(x, y, r * 0.8, x, y, r * 3);
    halo.addColorStop(0, "rgba(255, 26, 26, .6)");
    halo.addColorStop(0.4, "rgba(255, 26, 26, .22)");
    halo.addColorStop(1, "rgba(255, 26, 26, 0)");
    disc(r * 3, halo);
    const core = ctx.createRadialGradient(x, y, 0, x, y, r);
    core.addColorStop(0, CORE);
    core.addColorStop(0.55, RED);
    core.addColorStop(1, RED);
    disc(r, core);
  }

  drawLine(ctx, { pts }, alpha) {
    const n = pts.length / 2;
    if (!n) return;
    const w = Math.max(LINE, LINE_MIN / this.surface.scale);
    ctx.save();
    ctx.lineCap = ctx.lineJoin = "round";
    // Ein einziger Pfad, damit sich der Strich nicht selbst abdunkelt.
    ctx.beginPath();
    ctx.moveTo(pts[0], pts[1]);
    if (n === 1) ctx.lineTo(pts[0] + 0.1, pts[1]);
    for (let i = 1; i < n; i++) {
      const x = pts[i * 2];
      const y = pts[i * 2 + 1];
      if (i === n - 1) ctx.lineTo(x, y);
      else ctx.quadraticCurveTo(x, y, (x + pts[i * 2 + 2]) / 2, (y + pts[i * 2 + 3]) / 2);
    }
    ctx.strokeStyle = RED;
    for (const [f, a] of [...GLOW, [1, 1]]) {
      ctx.globalAlpha = a * alpha;
      ctx.lineWidth = w * f;
      ctx.stroke();
    }
    ctx.strokeStyle = CORE;
    ctx.globalAlpha = 0.85 * alpha;
    ctx.lineWidth = w * 0.32;
    ctx.stroke();
    ctx.restore();
  }
}
