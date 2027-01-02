// Gemeinsame Hilfsfunktionen für alle drei Ansichten.

let clockOffset = 0;

// Der aktuelle Raum dieses Geräts (Code und Beitrittslink), z. B. für den
// QR-Code. Wird bei jeder Begrüßung durch den Server aktualisiert.
let currentRoom = { code: "", joinUrl: "" };
const roomListeners = new Set();

/** Code und Beitrittslink des Raums, mit dem dieses Gerät verbunden ist. */
export function roomInfo() {
  return currentRoom;
}

/** Ruft fn bei jeder Änderung von roomInfo() auf; liefert eine Abmeldefunktion. */
export function onRoomInfo(fn) {
  roomListeners.add(fn);
  return () => roomListeners.delete(fn);
}

/**
 * Adresse einer Datei, die ein Werkzeug im Raum dieses Geräts bereithält
 * (z. B. ein Bild). name kommt vom Server.
 */
export function toolFileUrl(tool, name) {
  if (!currentRoom.code || !/^[a-z0-9-]+$/.test(tool) || !/^[A-Za-z0-9_-]+$/.test(name || "")) return "";
  return `/api/rooms/${encodeURIComponent(currentRoom.code)}/werkzeuge/${tool}/${name}`;
}

/**
 * Raumcode zum Anzeigen, in zwei Vierergruppen („KX7P-M3QA“), damit er sich
 * leichter abtippen lässt. Der Server nimmt ihn mit und ohne Bindestrich.
 */
export function formatCode(code) {
  const c = normalizeCode(code);
  return c.length === 8 ? `${c.slice(0, 4)}-${c.slice(4)}` : c;
}

/** Eingegebener Raumcode ohne Bindestriche und Leerzeichen, in Großbuchstaben. */
export function normalizeCode(s) {
  return String(s || "").replace(/[\s-]+/g, "").toUpperCase();
}

/** Aktuelle Serverzeit in Millisekunden (gleicht Uhrabweichungen aus). */
export function serverNow() {
  return Date.now() + clockOffset;
}

/**
 * Baut eine WebSocket-Verbindung zum Server auf und verbindet sich bei
 * Abbruch automatisch neu.
 *
 * @param {() => object} makeHello  liefert die Hello-Nachricht (wird bei jedem Verbindungsaufbau neu erzeugt)
 * @param {object} handlers  onWelcome, onStandby, onEnded, onState, onNotice, onError, onStatus
 */
export function connect(makeHello, handlers) {
  let ws = null;
  let delay = 500;
  let stopped = false;

  function open() {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/ws`);
    handlers.onStatus?.("verbinde");
    ws.addEventListener("open", () => {
      ws.send(JSON.stringify({ type: "hello", ...makeHello() }));
    });
    ws.addEventListener("message", (ev) => {
      let msg;
      try {
        msg = JSON.parse(ev.data);
      } catch {
        return;
      }
      switch (msg.type) {
        case "welcome":
          // Erst jetzt ist die Verbindung angenommen. Weist der Server sie ab
          // (z. B. weil er ausgelastet ist), wächst der Abstand weiter.
          delay = 500;
          handlers.onStatus?.("verbunden");
          if (msg.room !== currentRoom.code || msg.joinUrl !== currentRoom.joinUrl) {
            currentRoom = { code: msg.room, joinUrl: msg.joinUrl || "" };
            for (const fn of roomListeners) fn(currentRoom);
          }
          handlers.onWelcome?.(msg);
          // Nach einem Neuverbinden können Live-Nachrichten fehlen; Werkzeuge
          // mit Live-Nachrichten holen sich dann den Stand neu.
          window.dispatchEvent(new Event("dlb-verbunden"));
          break;
        case "standby":
          delay = 500;
          handlers.onStatus?.("verbunden");
          if (msg.serverTime) clockOffset = msg.serverTime - Date.now();
          handlers.onStandby?.(msg);
          break;
        case "ended":
          handlers.onEnded?.(msg);
          break;
        case "state":
          clockOffset = msg.serverTime - Date.now();
          handlers.onState?.(msg);
          break;
        case "live":
          // Kleine Änderung eines Werkzeugs (z. B. Striche beim Zeichnen),
          // ohne vollständigen Zustand. Geht an alle eingebundenen Werkzeuge.
          for (const host of hosts) {
            if (host.container.isConnected) host.live(msg.tool, msg.data);
          }
          break;
        case "notice":
          // Eine andere Lehrkraft hat etwas an der ganzen Tafel geändert.
          handlers.onNotice?.(msg.message);
          break;
        case "error":
          if (msg.fatal) stopped = true;
          handlers.onError?.(msg.message, !!msg.fatal);
          break;
      }
    });
    ws.addEventListener("close", () => {
      if (stopped) {
        handlers.onStatus?.("getrennt");
        return;
      }
      handlers.onStatus?.("getrennt");
      setTimeout(open, delay);
      delay = Math.min(delay * 2, 10000);
    });
  }
  open();

  return {
    /**
     * Schickt eine Aktion an ein Werkzeug (tool) oder an den Raum (tool = "").
     * stand nennt die Phase, für die sie gilt (siehe ToolHost), sonst die gezeigte.
     */
    action(tool, action, data, stand) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: "action", tool, action, data, stand }));
        return true;
      }
    },
    close() {
      stopped = true;
      ws?.close();
    },
  };
}

/** Kleiner DOM-Helfer: h("button", {class: "x", onclick: fn}, "Text") */
export function h(tag, attrs = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

/** Zufällige, pro Tab stabile Kennung (kein personenbezogenes Merkmal). */
export function tabClientId(key) {
  let id = sessionStorage.getItem(key);
  if (!id) {
    const b = new Uint8Array(12);
    crypto.getRandomValues(b);
    id = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
    sessionStorage.setItem(key, id);
  }
  return id;
}

/**
 * Lädt das Frontend-Modul eines Werkzeugs aus /tools/<id>.js.
 * Jedes Modul exportiert mount(el, role, ctx) und liefert {update(view)}.
 */
const moduleCache = new Map();

// Alle ToolHosts der Seite, damit Live-Nachrichten ihre Werkzeuge erreichen.
const hosts = new Set();
export function loadTool(id) {
  if (!/^[a-z0-9-]+$/.test(id)) return Promise.reject(new Error("ungültige Werkzeug-ID"));
  if (!moduleCache.has(id)) moduleCache.set(id, import(`/tools/${id}.js`));
  return moduleCache.get(id);
}

/**
 * Hält die eingebundenen Werkzeuge in einem Container aktuell: legt fehlende
 * an, entfernt nicht mehr sichtbare und reicht neue Zustände weiter.
 */
export class ToolHost {
  /**
   * target(id) kann für einzelne Werkzeuge einen anderen Behälter liefern
   * (z. B. die Bühne auf Schülergeräten); sonst kommt alles in container.
   * ctx(id) kann den Werkzeugen weitere Funktionen mitgeben (z. B. Hochladen
   * bei der Lehrkraft). onRemove(el) läuft, bevor ein Werkzeug verschwindet.
   */
  constructor(container, role, conn, { wrap, target, ctx, onRemove } = {}) {
    this.ctxExtra = ctx || (() => ({}));
    this.onRemove = onRemove || (() => {});
    this.stands = {};
    this.container = container;
    this.target = target || (() => container);
    this.role = role;
    this.conn = conn;
    this.wrap = wrap || ((id, body) => body);
    this.mounted = new Map(); // id -> {el, api}
    this.pending = new Set();
    hosts.add(this);
  }

  /** Reicht eine Live-Nachricht an das Werkzeug id weiter (siehe tools.Streamer). */
  live(id, data) {
    this.mounted.get(id)?.api?.live?.(data);
  }

  /**
   * ids: Reihenfolge der anzuzeigenden Werkzeuge, views: Zustände je ID.
   * stands: Stand je Werkzeug. Wechselt er (andere Phase, andere Vorlage),
   * wird das Werkzeug neu eingebunden, damit nichts vom vorigen stehen
   * bleibt. Was es danach noch schickt, gilt weiter seinem alten Stand.
   */
  async sync(ids, views, infos = {}, stands = {}) {
    this.currentIds = ids;
    this.latest = views;
    this.stands = stands;
    this.removeHidden();
    for (const id of ids) {
      const view = views[id];
      const m = this.mounted.get(id);
      if (m) {
        m.api?.update?.(view);
        continue;
      }
      if (this.pending.has(id)) continue;
      this.pending.add(id);
      try {
        const mod = await loadTool(id);
        const body = h("div", { class: "tool-body" });
        const el = this.wrap(id, body, infos[id]);
        const stand = this.stands[id];
        const ctx = {
          action: (action, data) => this.conn.action(id, action, data, stand),
          ...this.ctxExtra(id, stand),
        };
        const api = mod.mount(body, this.role, ctx);
        this.mounted.set(id, { el, api, stand });
        api?.update?.(this.latest[id]);
      } catch (e) {
        console.error(`Werkzeug ${id} konnte nicht geladen werden`, e);
      } finally {
        this.pending.delete(id);
      }
    }
    // Während des Ladens kann sich die Auswahl geändert haben.
    this.removeHidden();
    // Nur umsortieren, wenn nötig: Verschieben im DOM nimmt Eingabefeldern den Fokus.
    const groups = new Map(); // Behälter -> Elemente in gewünschter Reihenfolge
    for (const id of this.currentIds) {
      const el = this.mounted.get(id)?.el;
      if (!el) continue;
      const box = this.target(id);
      if (!groups.has(box)) groups.set(box, []);
      groups.get(box).push(el);
    }
    for (const [box, wanted] of groups) {
      const actual = Array.from(box.children).filter((el) => wanted.includes(el));
      if (wanted.length !== actual.length || wanted.some((el, i) => el !== actual[i])) {
        for (const el of wanted) box.append(el);
      }
    }
  }

  removeHidden() {
    for (const [id, m] of this.mounted) {
      if (!this.currentIds.includes(id) || m.stand !== this.stands[id]) {
        this.onRemove(m.el);
        m.el.remove();
        m.api?.destroy?.();
        this.mounted.delete(id);
      }
    }
  }
}

/** Formatiert Millisekunden als m:ss bzw. h:mm:ss. */
export function formatDuration(ms) {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const hh = Math.floor(total / 3600);
  const mm = Math.floor((total % 3600) / 60);
  const ss = total % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return hh > 0 ? `${hh}:${pad(mm)}:${pad(ss)}` : `${mm}:${pad(ss)}`;
}

// ---- Abschnitte der Werkzeug-Einstellungen (Lehrkraft) ----
//
// Jedes Werkzeugfenster ist gleich aufgebaut: Inhalt, Bedienen, Darstellung,
// Schülergeräte und ein Fuß mit Datenschutz-Hinweis und Löschknöpfen. Fehlt
// einem Werkzeug ein Teil, entfällt er. Die Lehrkraft-Seite legt die
// Kachelfarbe ans Ende von „Darstellung“ und merkt sich, welche Abschnitte
// offen sind.

/** Titel und ob ein Abschnitt anfangs offen ist, je Art. */
export const ABSCHNITTE = {
  inhalt: ["Inhalt", true],
  bedienen: ["Bedienen", true],
  sichern: ["Sichern", false],
  darstellung: ["Darstellung", false],
  schueler: ["Schülergeräte", false],
};

/**
 * Ein aufklappbarer Abschnitt der Art art (siehe ABSCHNITTE). Kinder, die
 * null sind, fallen weg. Die Kurzfassung rechts im Kopf setzt kurz().
 */
export function abschnitt(art, ...kinder) {
  const [titel, offen] = ABSCHNITTE[art] || [art, true];
  return h("details", { class: "ab", "data-ab": art, open: offen },
    h("summary", {}, h("span", { class: "ab-titel" }, titel), h("span", { class: "ab-kurz" })),
    h("div", { class: "ab-body" }, ...kinder),
  );
}

/** Setzt die Kurzfassung eines Abschnitts (z. B. „Kreis · Gong an“). */
export function kurz(ab, text) {
  const el = ab?.querySelector(":scope > summary .ab-kurz");
  if (el) el.textContent = text || "";
}

/**
 * Seltenes innerhalb eines Abschnitts: steht zugeklappt unter titel.
 * inGebrauch(an) klappt es auf, sobald etwas darin benutzt wird.
 */
export function selten(titel, ...kinder) {
  const el = h("details", { class: "selten" }, h("summary", {}, titel), ...kinder);
  let vorher = false;
  el.inGebrauch = (an) => {
    if (an && !vorher) el.open = true;
    vorher = !!an;
  };
  return el;
}

/**
 * Fuß eines Werkzeugfensters: links ein aufklappbarer Datenschutz-Hinweis
 * (Text oder null), rechts Knöpfe (meist rote Löschknöpfe), davor weitere
 * Knöpfe links.
 */
export function fuss({ datenschutz = null, links = [], rechts = [] } = {}) {
  const teile = [];
  if (datenschutz) {
    teile.push(h("details", { class: "ab-datenschutz" },
      h("summary", { class: "small-text" }, "Datenschutz"),
      h("p", { class: "small-text muted" }, datenschutz)));
  }
  teile.push(...links, h("span", { class: "spacer" }), ...rechts);
  return h("div", { class: "ab-fuss" }, ...teile);
}
