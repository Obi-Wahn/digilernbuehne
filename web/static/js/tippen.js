// Text im Whiteboard tippen: Schreibfeld auf der Fläche, Umbruch und Zeichnen.
//
// Jedes Gerät hat andere Systemschriften. Damit der Text überall gleich
// aussieht, legt das Gerät der Lehrkraft die Zeilen und ihre Breiten fest. Die
// anderen brechen nicht selbst um, sondern passen jede Zeile auf ihre Breite an.
import { h } from "/js/client.js";

export const MAX_TEXT = 1000; // Zeichen je Text (wie im Go-Teil)
const FONT = 'system-ui, -apple-system, "Segoe UI", Roboto, Ubuntu, Cantarell, "Noto Sans", sans-serif';
const LINE = 1.25; // Zeilenhöhe, Vielfaches der Schriftgröße
const SEND_MS = 80; // so oft geht beim Tippen höchstens eine Nachricht hinaus
const PAD = 8; // Abstand des Rahmens vom Text in Bildschirmpunkten

const STEPS = 24; // Stufen des Schiebereglers, wie bei der Stiftgröße
/** Schriftgröße in Einheiten zu einer Stufe (0 bis 24): 150 bis 1200. */
export const textSizeAt = (step) => Math.round(150 * 2 ** (step / 8));
export const textStepOf = (size) => Math.min(STEPS, Math.max(0, Math.round(8 * Math.log2(size / 150))));
export const TEXT_STEP = 10; // Vorgabe

export const isText = (s) => s.kind === "text";

/** Zeichnet einen Text (Transformation in Einheiten und Farbe sind gesetzt). */
export function drawText(ctx, s) {
  ctx.font = `${s.size}px ${FONT}`;
  ctx.textBaseline = "alphabetic";
  ctx.textAlign = "left";
  const m = ctx.measureText("x");
  const up = m.fontBoundingBoxAscent ?? 0.93 * s.size;
  const down = m.fontBoundingBoxDescent ?? 0.24 * s.size;
  // Grundlinie wie im Schreibfeld: Die Schrift sitzt mittig in der Zeile.
  const base = (LINE * s.size - up - down) / 2 + up;
  s.lines.forEach((line, i) => {
    if (!line) return;
    const real = ctx.measureText(line).width;
    ctx.save();
    ctx.translate(s.pts[0], s.pts[1] + i * LINE * s.size + base);
    if (real > 0 && s.widths[i] > 0) ctx.scale(s.widths[i] / real, 1);
    ctx.fillText(line, 0, 0);
    ctx.restore();
  });
}

/** Zeilen eines Textes als Rechtecke [x0, y0, x1, y1]. */
export function textLines(s) {
  const [x, y] = s.pts;
  return s.lines.map((_, i) => [x, y + i * LINE * s.size, x + s.widths[i], y + (i + 1) * LINE * s.size]);
}

/** Derselbe Text k-mal so groß; die Ecke links oben bleibt. */
export function scaleText(s, k) {
  const [x, y, p, x1, y1] = s.pts;
  const r = (v) => Math.round(v * k);
  return { ...s, size: r(s.size), wrap: r(s.wrap), widths: s.widths.map(r), pts: [x, y, p, x + r(x1 - x), y + r(y1 - y), p] };
}

/**
 * Schreibfeld auf der Fläche box. o.area() ist die Fläche in Einheiten,
 * o.send(stroke, { group, live, page }) verschickt eine Fassung (stroke ohne
 * Text: wegnehmen) und meldet, ob eine Verbindung da war, o.newId() liefert Kennungen, o.icon das
 * Symbol für „Text fertig“, o.onChange() meldet Öffnen
 * und Schließen, o.onPlace() eine neue Lage.
 */
export function textEditor(box, surface, o) {
  let edit = null; // {id, group, page, x, y, size, color, wrap, before, changed, sent, timer}
  let lost = []; // fertige Texte, die die unterbrochene Verbindung nicht mitgenommen hat
  const field = h("textarea", { class: "wb-text-feld", "aria-label": "Text auf dem Whiteboard", maxlength: String(MAX_TEXT), spellcheck: "false", autocomplete: "off" });
  const frame = h("div", { class: "wb-text-rahmen" }, field);
  const grip = h("div", { class: "wb-text-griff", title: "Breite ändern" });
  const done = h("button", { type: "button", class: "wb-knopf wb-text-fertig", title: "Text fertig (Strg+Enter)", onclick: () => finish(true) }, o.icon, "Text fertig");
  const ruler = h("div", { class: "wb-text-mass", "aria-hidden": "true" });
  for (const e of [field, ruler]) {
    e.style.fontFamily = FONT;
    e.style.lineHeight = String(LINE);
  }
  // Berührungen gehören dem Schreibfeld, nicht der Fläche darunter.
  for (const el of [frame, grip, done]) {
    for (const type of ["pointerdown", "pointermove", "pointerup", "touchstart", "touchmove", "contextmenu"]) {
      el.addEventListener(type, (e) => e.stopPropagation(), { passive: true });
    }
  }

  /** Bricht den Text um, wie es das Schreibfeld tut: Der Browser misst jedes Zeichen. */
  function measure() {
    const text = field.value.replace(/[^\S\n ]|[\u0000-\u0009\u000b-\u001f\u007f-\u009f]/g, " ");
    const [, , right] = o.area();
    const max = Math.max(edit.size, edit.wrap || right - edit.x - 100);
    const k = surface.scale;
    for (const e of [field, ruler]) {
      e.style.fontSize = `${edit.size * k}px`;
      e.style.width = `${max * k}px`;
    }
    ruler.textContent = text;
    const node = ruler.firstChild;
    const left = ruler.getBoundingClientRect().left;
    const half = (LINE * edit.size * k) / 2;
    const lines = [{ from: 0, text: "", width: 0, full: 0, top: null }];
    const range = document.createRange();
    let at = 0;
    for (const ch of text) {
      let line = lines[lines.length - 1];
      const to = at + ch.length;
      if (ch === "\n") {
        lines.push({ from: to, text: "", width: 0, full: 0, top: null });
      } else {
        range.setStart(node, at);
        range.setEnd(node, to);
        const rects = range.getClientRects();
        const r = rects[rects.length - 1];
        if (r) {
          if (line.top !== null && r.top > line.top + half) {
            line.text = line.text.replace(/ +$/, "");
            line = { from: at, text: "", width: 0, full: 0, top: null };
            lines.push(line);
          }
          line.top ??= r.top;
          line.full = Math.max(line.full, Math.min(max, (r.right - left) / k));
          if (ch !== " ") line.width = line.full;
        }
        line.text += ch;
      }
      at = to;
    }
    return { text, lines, max };
  }

  /** Richtet Feld, Rahmen und Knöpfe aus; liefert die aktuelle Fassung. */
  function layout() {
    const m = measure();
    const [, , right, bottom] = o.area();
    const high = m.lines.length * LINE * edit.size;
    // Unten ist Schluss: Der Text wächst dann nach oben.
    edit.y = Math.round(Math.max(0, Math.min(edit.y, bottom - high)));
    const wide = Math.max(...m.lines.map((l) => l.width), 0.3 * edit.size);
    const k = surface.scale;
    const left = edit.x * k + surface.offX;
    const top = edit.y * k + surface.offY;
    const w = (edit.wrap || Math.min(m.max, Math.max(...m.lines.map((l) => l.full), 0.6 * edit.size))) * k;
    const hgt = high * k;
    field.style.height = `${hgt + 2}px`;
    field.style.color = surface.ink(edit.color, edit.x, edit.y);
    Object.assign(frame.style, { left: `${left - PAD}px`, top: `${top - PAD}px`, width: `${w + 2 * PAD + 3}px`, height: `${hgt + 2 * PAD}px` });
    const edge = left + w + PAD + 3;
    grip.style.left = `${Math.min(edge, surface.W - 6)}px`;
    grip.style.top = `${top + hgt / 2}px`;
    // „Text fertig“: unter dem Text, sonst daneben, sonst darüber.
    const [bw, bh] = [done.offsetWidth, done.offsetHeight];
    const gap = PAD + 10;
    const mid = top + hgt / 2 - bh / 2;
    const places = [[edge - bw, top + hgt + gap], [edge + 20, mid], [left - gap - bw, mid], [edge - bw, top - gap - bh]];
    const clampX = (x) => Math.min(Math.max(x, 4), surface.W - bw - 4);
    const fits = ([x, y], i) => y >= 4 && y + bh <= surface.H - 4 && (i % 3 === 0 || (x >= 4 && x + bw <= surface.W - 4));
    const [bx, by] = places.find(fits) || [edge - bw, surface.H - bh - 4];
    done.style.left = `${clampX(bx)}px`;
    done.style.top = `${by}px`;
    // Schreibmarke: Zeile, in der sie steht (für die Bildschirmtastatur).
    const row = Math.max(0, m.lines.findLastIndex((l) => l.from <= field.selectionEnd));
    edit.caret = { top: top + row * LINE * edit.size * k, bottom: top + (row + 1) * LINE * edit.size * k, button: by + bh };
    o.onPlace();
    return {
      id: edit.id, kind: "text", color: edit.color, size: edit.size, wrap: edit.wrap, text: m.text.trim() ? m.text : "",
      lines: m.lines.map((l) => l.text), widths: m.lines.map((l) => Math.round(l.width)),
      pts: [edit.x, edit.y, 50, Math.round(Math.min(edit.x + wide, Math.max(right, edit.x + 1))), Math.round(edit.y + high), 50],
    };
  }

  function send(stroke, live) {
    clearTimeout(edit.timer);
    edit.timer = 0;
    if (!stroke.text && !edit.sent && !edit.before) return;
    edit.sent = true;
    const meta = { group: edit.group, live, page: edit.page };
    if (!o.send(stroke, meta) && !live) lost.push([stroke, meta]);
  }
  /** Etwas hat sich geändert: ausrichten und gleich (gesammelt) verschicken. */
  function changed() {
    if (!edit) return;
    edit.changed = true;
    layout();
    const e = edit;
    e.timer ||= setTimeout(() => edit === e && send(layout(), true), SEND_MS);
  }

  /** Öffnet das Feld: s ist ein vorhandener Text oder { x, y, size, color } für einen neuen. */
  function open(s) {
    finish();
    const old = isText(s) ? structuredClone(s) : null;
    edit = {
      id: old ? s.id : o.newId(), group: o.newId(), page: surface.page, before: old,
      x: old ? s.pts[0] : s.x, y: old ? s.pts[1] : s.y, size: s.size, color: s.color, wrap: s.wrap || 0,
      changed: false, sent: false, timer: 0, caret: null,
    };
    field.value = old ? s.text : "";
    surface.setEditing(edit.id);
    box.append(ruler, frame, grip, done);
    layout();
    field.focus({ preventScroll: true });
    field.setSelectionRange(field.value.length, field.value.length);
    o.onChange(null);
  }

  /** Schließt das Feld und übernimmt den Text. byButton: nicht durch einen Tipp daneben. */
  function finish(byButton = false) {
    if (!edit) return;
    if (edit.changed) send(layout(), false);
    close(byButton);
  }
  /** Schließt das Feld und stellt den alten Stand wieder her. */
  function cancel() {
    if (!edit) return;
    if (edit.sent) send(edit.before || { id: edit.id, text: "" }, false);
    close(false);
  }
  function close(byButton) {
    clearTimeout(edit.timer);
    const { id } = edit;
    edit = null;
    for (const el of [ruler, frame, grip, done]) el.remove();
    surface.setEditing(null);
    o.onChange(byButton ? id : null);
  }

  field.addEventListener("input", changed);
  // Nur die Schreibmarke hat sich bewegt: vielleicht steht sie unter der Tastatur.
  field.addEventListener("keyup", () => edit && !edit.timer && layout());
  field.addEventListener("click", () => edit && !edit.timer && layout());
  // Der Rahmen ist so groß wie der Text, darin soll nichts rollen.
  for (const el of [frame, field]) el.addEventListener("scroll", () => (el.scrollTop = el.scrollLeft = 0));

  let drag = null;
  grip.addEventListener("pointerdown", (e) => {
    if (drag !== null || (e.pointerType === "mouse" && e.button !== 0)) return;
    drag = e.pointerId;
    grip.setPointerCapture(e.pointerId);
  });
  grip.addEventListener("mousedown", (e) => e.preventDefault()); // Schreibmarke behalten
  done.addEventListener("mousedown", (e) => e.preventDefault());
  grip.addEventListener("pointermove", (e) => {
    if (e.pointerId !== drag || !edit) return;
    const [x] = surface.toUnits(e.clientX - box.getBoundingClientRect().left - PAD, 0);
    const [, , right] = o.area();
    edit.wrap = Math.round(Math.max(4 * edit.size, Math.min(x - edit.x, right - edit.x)));
    changed();
  });
  const drop = (e) => {
    if (e.pointerId !== drag) return;
    drag = null;
    field.focus({ preventScroll: true });
  };
  grip.addEventListener("pointerup", drop);
  grip.addEventListener("pointercancel", drop);

  return {
    open, finish, cancel,
    get active() { return !!edit; },
    get id() { return edit?.id; },
    get page() { return edit?.page; },
    get size() { return edit?.size; },
    get color() { return edit?.color; },
    get caret() { return edit?.caret; },
    /** Gehört das Ereignis dem Schreibfeld? */
    owns: (target) => target === field,
    /** Farbe oder Schriftgröße ändern. */
    set(props) {
      if (!edit) return;
      Object.assign(edit, props);
      changed();
    },
    focus: () => edit && field.focus({ preventScroll: true }),
    /** Maßstab hat sich geändert. */
    place: () => edit && layout(),
    /** Nach einem Verbindungsabbruch: Stand noch einmal verschicken. */
    resend() {
      const again = lost;
      lost = [];
      for (const a of again) o.send(...a);
      if (edit?.changed) send(layout(), true);
    },
  };
}
