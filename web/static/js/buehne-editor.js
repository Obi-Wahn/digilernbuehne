// Bühne in der Lehrkraft-Ansicht: ein verkleinertes Abbild der Tafel, auf
// dem die Lehrkraft Werkzeuge verschiebt und in der Größe ändert. Die Tafel
// übernimmt jede Änderung sofort.
import { h, ToolHost } from "/js/client.js";
import { symbol } from "/js/symbole.js";
import { applyBackground, applyLayout, placeSlot, snapRect, stageSlot } from "/js/buehne.js";

const SEND_EVERY_MS = 80; // beim Ziehen höchstens so oft an den Server schicken
const DEFAULT_SCREEN = 1600; // angenommene Breite der Tafel, bis sie ihre meldet
const FULL = { x: 0, y: 0, w: 1, h: 1 };

function sameRect(a, b) {
  return !!a && !!b && ["x", "y", "w", "h"].every((k) => Math.abs(a[k] - b[k]) < 1e-4);
}

export class StageEditor {
  /**
   * @param {object} els  stage, content, grid, items, empty, gridOn, gridSize, arrange, clear
   * @param {() => object|null} getConn  aktuelle Verbindung
   * @param {object} hooks  onPick(id) beim Antippen (nur auswählen), onSettings(id) beim Knopf „Einstellungen“ bzw. mit der Leertaste, onClear() nach dem Leeren,
   *   onMenu(id, knopf) bei ⋮, istFest(id) ob die Kachel festgehalten ist, onFest(id) hält fest oder löst
   */
  constructor(els, getConn, hooks = {}) {
    this.els = els;
    this.getConn = getConn;
    this.hooks = hooks;
    this.selected = null;
    this.layout = null;
    this.shown = [];
    this.infos = {};
    this.drag = null; // {id, rect, ...} während gezogen wird
    this.pending = null; // {id, rect, until}: zuletzt gezogen, Server hat es noch nicht bestätigt
    this.vorschau = null; // {name, …}: ruhende Phase statt der Tafel zeigen (nur ansehen)
    this.before = new Map(); // id -> Rechteck vor „ganze Bühne“
    this.preview = new ToolHost(els.content, "tafel", { action: (...a) => getConn()?.action(...a) }, { wrap: stageSlot });
    // Live-Striche gehören zur Tafel, nicht in die Vorschau einer anderen Phase.
    const live = this.preview.live.bind(this.preview);
    this.preview.live = (...a) => this.vorschau || live(...a);

    new ResizeObserver(() => {
      this.scale();
      }).observe(els.stage);
    window.addEventListener("resize", () => this.fit());
    // Hinweise über der Bühne kommen und gehen: Dann ist mehr oder weniger Platz.
    new ResizeObserver(() => this.fit()).observe(document.body);
    els.gridOn.addEventListener("change", () => this.sendGrid());
    els.gridSize.addEventListener("change", () => this.sendGrid());
    els.arrange.addEventListener("click", () => this.send("arrange"));
    els.clear.addEventListener("click", () => {
      this.send("clear");
      this.hooks.onClear?.();
    });
  }

  send(action, data) {
    this.getConn()?.action("", action, data);
  }

  sendGrid() {
    const [cols, rows] = this.els.gridSize.value.split("x").map(Number);
    this.send("grid", { on: this.els.gridOn.checked, cols, rows });
  }

  /** Neuer Raum: Vorschau leeren. */
  reset() {
    this.layout = null;
    this.state = null;
    this.setVorschau(null);
    this.shown = [];
    this.selected = null;
    this.drag = null;
    this.pending = null;
    this.before.clear();
    this.preview.sync([], {});
    this.els.items.replaceChildren();
  }

  /**
   * Zeigt eine Phase auf der Bühne, ohne die Tafel umzuschalten; null zeigt
   * wieder die Tafel. p kommt von /api/rooms/{code}/phasen/{id}, dazu titel.
   */
  setVorschau(p) {
    if (!p && !this.vorschau) return;
    this.vorschau = p;
    const { els } = this;
    els.items.hidden = !!p;
    els.stage.classList.toggle("vorschau", !!p);
    els.previewNote.hidden = !p;
    els.previewNote.textContent = p ? `Vorschau: ${p.titel}` : "";
    if (this.state) this.update(this.state);
  }

  /** Übernimmt einen neuen Zustand vom Server. */
  update(st) {
    if (!st.room.layout) return;
    this.state = st;
    const v = this.vorschau;
    if (v) st = { ...st, room: { ...st.room, shown: v.shown, layout: v.layout, background: v.background }, boardTools: v.boardTools, stands: v.stands };
    const layout = st.room.layout;
    this.layout = layout;
    this.shown = st.room.shown.filter((id) => id in (st.boardTools ?? {}) || id in layout.rects);
    this.infos = Object.fromEntries((st.available ?? []).map((i) => [i.id, i]));

    const { els } = this;
    const echt = this.state.room;
    els.gridOn.checked = echt.layout.grid.on;
    els.gridSize.value = `${echt.layout.grid.cols}x${echt.layout.grid.rows}`;
    els.grid.hidden = !layout.grid.on;
    els.grid.style.setProperty("--cols", layout.grid.cols);
    els.grid.style.setProperty("--rows", layout.grid.rows);
    // Ruhend liegt das Raster unter den Werkzeugen (sonst überlagert es
    // z. B. die Linien des Whiteboards), beim Ziehen zusätzlich darüber.
    els.content.classList.toggle("mit-raster", layout.grid.on);
    els.content.style.setProperty("--cols", layout.grid.cols);
    els.content.style.setProperty("--rows", layout.grid.rows);
    els.arrange.disabled = echt.shown.length === 0;
    // In der Vorschau einer Phase nicht: Sonst wäre die Tafel leer, obwohl
    // die Lehrkraft gerade eine andere Phase sieht.
    els.clear.disabled = echt.shown.length === 0 || !!v;
    applyBackground(els.content, st.room.background);
    els.empty.hidden = this.shown.length > 0 || !!v;

    els.stage.style.aspectRatio = String(layout.aspect);
    this.fit();
    this.scale();

    const p = this.pending;
    if (p && (performance.now() > p.until || sameRect(layout.rects[p.id], p.rect))) this.pending = null;
    const skip = () => this.drag?.id ?? this.pending?.id;
    applyLayout(this.preview, this.shown, layout, skip());
    this.preview.sync(this.shown, st.boardTools ?? {}, {}, st.stands).then(() => {
      applyLayout(this.preview, this.shown, this.layout, skip());
    });
    this.renderItems();
  }

  /**
   * Bühne so groß wie möglich: ganz im Fenster sichtbar (nur der Rand der
   * Karte darunter), aber mindestens 60 % der Fensterhöhe; dann scrollt
   * die Seite lieber, als dass die Bühne schrumpft.
   */
  fit() {
    const { stage } = this.els;
    if (!this.layout || !stage.offsetParent) return;
    const top = stage.getBoundingClientRect().top + window.scrollY;
    const free = Math.max(window.innerHeight * 0.6, window.innerHeight - top - 20);
    stage.style.maxWidth = `${Math.floor(free * this.layout.aspect)}px`;
  }

  /** Markiert das ausgewählte Werkzeug; seine kleine Leiste bleibt zu sehen. */
  select(id) {
    this.selected = id;
    for (const el of this.els.items.children) el.classList.toggle("selected", el.dataset.tool === id);
  }

  /** Overlay eines Werkzeugs auf der Bühne. */
  itemEl(id) {
    return this.els.items.querySelector(`[data-tool="${CSS.escape(id)}"]`);
  }

  /** Inhalt in Originalgröße der Tafel zeichnen und verkleinern. */
  scale() {
    const aspect = this.layout?.aspect || 16 / 9;
    const screen = this.layout?.screen || DEFAULT_SCREEN;
    const { content, stage } = this.els;
    content.style.width = `${screen}px`;
    content.style.height = `${screen / aspect}px`;
    content.style.transform = `scale(${stage.clientWidth / screen})`;
    // Rasterlinien nach dem Verkleinern 1 Pixel breit.
    content.style.setProperty("--raster-linie", `${(screen / Math.max(1, stage.clientWidth)).toFixed(2)}px`);
  }

  rectOf(id) {
    if (this.drag?.id === id) return this.drag.rect;
    if (this.pending?.id === id) return this.pending.rect;
    return this.layout?.rects[id];
  }

  renderItems() {
    if (!this.shown.includes(this.selected)) this.selected = null;
    const { items } = this.els;
    const existing = new Map(Array.from(items.children, (el) => [el.dataset.tool, el]));
    for (const [id, el] of existing) {
      if (!this.shown.includes(id)) {
        el.remove();
        existing.delete(id);
      }
    }
    this.shown.forEach((id, i) => {
      let el = existing.get(id);
      if (!el) {
        el = this.makeItem(id);
        items.append(el);
      }
      const name = this.infos[id]?.name ?? id;
      const fest = !!this.hooks.istFest?.(id);
      el.classList.toggle("fest", fest);
      el.querySelector(".stage-label").replaceChildren(...(fest ? [symbol("schloss")] : []), name);
      el.setAttribute("aria-label", `${name}: auswählen und verschieben, Leertaste öffnet die Einstellungen`);
      el.querySelector(".stage-remove").setAttribute("aria-label", `${name} von der Tafel nehmen`);
      el.querySelector(".stage-einst").setAttribute("aria-label", `${name}: Einstellungen`);
      el.querySelector(".stage-mehr").setAttribute("aria-label", `${name}: mehr`);
      el.classList.toggle("selected", id === this.selected);
      el.style.zIndex = String(i + 1);
      placeSlot(el, this.rectOf(id));
    });
  }

  makeItem(id) {
    const handle = h("div", { class: "stage-resize", title: "Größe ändern" });
    // Die kleine Leiste erscheint erst beim Antippen der Kachel; dieses erste
    // Antippen darf keinen ihrer Knöpfe auslösen (detail 0 = Tastatur).
    let pressed = null; // Knopf, auf dem der Druck begonnen hat
    const knopf = (klasse, art, title, tun) => {
      const b = h("button", {
        type: "button",
        class: klasse,
        title,
        onclick: (e) => {
          e.stopPropagation();
          if (e.detail > 0 && pressed !== b) return;
          pressed = null;
          tun(b);
        },
      }, symbol(art));
      return b;
    };
    const leiste = h("div", { class: "stage-leiste" },
      knopf("stage-remove", "weg", "Von der Tafel nehmen", () => this.send("hide", { tool: id })),
      knopf("stage-einst", "regler", "Einstellungen", () => this.hooks.onSettings?.(id)),
      knopf("stage-mehr", "mehr", "Mehr", (b) => this.hooks.onMenu?.(id, b)),
    );
    const el = h("div", { class: "stage-item", "data-tool": id, tabindex: "0", role: "button" }, h("span", { class: "stage-label" }), leiste, handle);
    el.addEventListener("pointerdown", (e) => {
      pressed = e.target.closest(".stage-leiste button");
      if (pressed) return;
      this.startDrag(e, id, e.target === handle ? "resize" : "move", el);
    });
    leiste.addEventListener("dblclick", (e) => e.stopPropagation());
    el.addEventListener("dblclick", () => this.toggleFull(id));
    el.addEventListener("keydown", (e) => this.onKey(e, id));
    return el;
  }

  startDrag(e, id, mode, el) {
    if (e.button !== 0 || !this.layout?.rects[id]) return;
    e.preventDefault();
    el.focus({ preventScroll: true });
    el.setPointerCapture(e.pointerId);
    const box = this.els.stage.getBoundingClientRect();
    const start = { ...this.layout.rects[id] };
    this.drag = { id, mode, el, rect: start, start, px: e.clientX, py: e.clientY, box, moved: false, lastSend: 0, timer: null };
    el.classList.add("dragging");
    this.toTop(id);

    const move = (ev) => {
      const d = this.drag;
      if (!d || d.id !== id) return;
      const dx = (ev.clientX - d.px) / d.box.width;
      const dy = (ev.clientY - d.py) / d.box.height;
      if (!d.moved && Math.hypot(ev.clientX - d.px, ev.clientY - d.py) < 3) return;
      if (this.hooks.istFest?.(id)) return;
      d.moved = true;
      const r = d.mode === "move"
        ? { x: d.start.x + dx, y: d.start.y + dy, w: d.start.w, h: d.start.h }
        : { x: d.start.x, y: d.start.y, w: d.start.w + dx, h: d.start.h + dy };
      d.rect = snapRect(r, this.layout.grid);
      this.showLocal(id, d.rect);
      this.sendThrottled();
    };
    const end = () => {
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", end);
      el.removeEventListener("pointercancel", end);
      el.classList.remove("dragging");
      const d = this.drag;
      this.drag = null;
      if (!d) return;
      clearTimeout(d.timer);
      if (d.moved) {
        this.pending = { id, rect: d.rect, until: performance.now() + 1500 };
        this.sendMove(id, d.rect);
      }
      else {
        if (this.shown.at(-1) !== id) this.send("front", { tool: id });
        this.hooks.onPick?.(id);
      }
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", end);
    el.addEventListener("pointercancel", end);
  }

  sendThrottled() {
    const d = this.drag;
    const wait = d.lastSend + SEND_EVERY_MS - performance.now();
    clearTimeout(d.timer);
    if (wait <= 0) {
      d.lastSend = performance.now();
      this.sendMove(d.id, d.rect);
    } else {
      d.timer = setTimeout(() => this.sendThrottled(), wait);
    }
  }

  sendMove(id, r) {
    this.send("move", { tool: id, ...r });
  }

  /** Zeigt ein Rechteck sofort an, ohne auf den Server zu warten. */
  showLocal(id, r) {
    placeSlot(this.preview.mounted.get(id)?.el, r);
    placeSlot(this.itemEl(id), r);
  }

  toTop(id) {
    const top = this.shown.length + 1;
    const item = this.els.items.querySelector(`[data-tool="${CSS.escape(id)}"]`);
    if (item) item.style.zIndex = String(top);
    const slot = this.preview.mounted.get(id)?.el;
    if (slot) slot.style.zIndex = String(top);
  }

  /** Doppelklick: ganze Bühne bzw. zurück zur vorherigen Größe. */
  toggleFull(id) {
    const r = this.layout?.rects[id];
    if (!r || this.hooks.istFest?.(id)) return;
    const isFull = r.x === 0 && r.y === 0 && r.w === 1 && r.h === 1;
    if (isFull && this.before.has(id)) {
      this.sendMove(id, this.before.get(id));
      this.before.delete(id);
    } else if (!isFull) {
      this.before.set(id, { ...r });
      this.sendMove(id, FULL);
    }
  }

  /** Liegt das Werkzeug über die ganze Bühne? */
  istGanz(id) {
    const r = this.layout?.rects[id];
    return !!r && sameRect(r, FULL);
  }

  /** Pfeiltasten verschieben, mit Umschalt ändern sie die Größe. */
  onKey(e, id) {
    const dirs = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    if (e.target !== e.currentTarget) return;
    if (e.key === " ") {
      e.preventDefault();
      this.hooks.onSettings?.(id);
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      this.toggleFull(id);
      return;
    }
    if (e.key === "Delete") {
      e.preventDefault();
      this.send("hide", { tool: id });
      return;
    }
    if (e.key.toLowerCase() === "f" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      this.hooks.onFest?.(id);
      return;
    }
    const d = dirs[e.key];
    const r = this.layout?.rects[id];
    if (!d || !r) return;
    e.preventDefault();
    if (this.hooks.istFest?.(id)) return;
    const g = this.layout.grid;
    const sx = g.on ? 1 / g.cols : 0.01;
    const sy = g.on ? 1 / g.rows : 0.01;
    const next = e.shiftKey
      ? { ...r, w: r.w + d[0] * sx, h: r.h + d[1] * sy }
      : { ...r, x: r.x + d[0] * sx, y: r.y + d[1] * sy };
    this.sendMove(id, snapRect(next, g));
  }
}
