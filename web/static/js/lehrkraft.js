// Lehrkraft-Ansicht: Anmeldung, Raumwahl und Steuerung der Werkzeuge.
import { abschnitt, connect, formatCode, h, normalizeCode, ToolHost } from "/js/client.js";
import { StageEditor } from "/js/buehne-editor.js";
import { stumm } from "/js/klang.js";
import { klasse } from "/js/klasse.js";
import { kontenBereich } from "/js/konten.js";
import { serverstatus } from "/js/serverstatus.js";
import { symbol } from "/js/symbole.js";
import { vorlagenBereich } from "/js/vorlagen.js";
import { BG_COLORS, BG_MOTIF_GROUPS, BG_PATTERNS, BOARD_SCHEMES, BOARD_THEMES, TILE_COLORS, snapRect } from "/js/buehne.js";
import "/js/farbschema.js";

// Die Vorschau der Bühne zeigt die Tafel-Ansicht der Werkzeuge; Töne gehören
// aber nur auf die Tafel.
stumm();

const TOKEN_KEY = "dlb-token";
const ROOM_KEY = "dlb-lehrkraft-raum";
const $ = (id) => document.getElementById(id);

let conn = null;
let host = null;
let lastState = null;
const stage = new StageEditor(
  {
    stage: $("stage"),
    content: $("stageContent"),
    grid: $("stageGrid"),
    items: $("stageItems"),
    empty: $("stageEmpty"),
    previewNote: $("stagePreview"),
    gridOn: $("gridOn"),
    gridSize: $("gridSize"),
    arrange: $("arrange"),
    clear: $("clearBoard"),
  },
  () => conn,
  {
    onSelect: (id) => openPanel(id),
    onPlace: () => placePanel(),
    onClear: () => {
      closePanel();
      alertToast("Tafel geleert. Die Inhalte der Werkzeuge bleiben erhalten.", { text: "Rückgängig", onclick: () => stage.send("unclear") });
    },
  },
);

// Werkzeuge, die auch ohne Tafel etwas tun (Gruppen bilden, Sitzplan bearbeiten, Meldungen lesen,
// einen Namen nur für sich ziehen, Nachrichten schicken): Ein Klick in der Werkzeugleiste öffnet nur
// die Einstellungen, damit Namen nicht ungewollt auf der Tafel landen. Ein
// Doppelklick legt sie wie jedes Werkzeug auf die Tafel. Im Fenster lassen sie sich auch ohne Tafel für die
// Schülergeräte freigeben.
const SETTINGS_ONLY = new Set(["gruppen", "meldungen", "nachricht", "sitzplan", "zufall"]);

function show(section) {
  status.close();
  konten.close();
  for (const id of ["login", "startPin", "rooms", "control"]) $(id).hidden = id !== section;
  if (section === "login") {
    setBoardMenu(false);
    setStartMenu(false);
    closeSchulePanel();
    vorlagen.close();
    konten.vergiss();
    frageNachNamen().catch(() => {});
  }
}

// Der Name ist nur nötig, wenn Lehrer-Konten eingerichtet sind.
async function frageNachNamen() {
  const { konten: an } = await (await fetch("/api/anmeldung")).json();
  $("loginNameRow").hidden = !an;
  $("loginName").required = an;
  // Die gemeinsame PIN sind meist Ziffern, eigene PINs dürfen Buchstaben haben.
  $("pin").inputMode = an ? "" : "numeric";
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    ...opts,
    headers: { "Content-Type": "application/json", Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}` },
  });
  if (res.status === 401 && path !== "/api/login") {
    sessionStorage.removeItem(TOKEN_KEY);
    show("login");
    throw new Error("nicht angemeldet");
  }
  const body = res.status === 204 ? {} : await res.json();
  if (!res.ok) throw new Error(body.error || "Fehler");
  return body;
}

// ---- Anmeldung ----
$("loginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  $("loginError").textContent = "";
  try {
    const { token } = await api("/api/login", { method: "POST", body: JSON.stringify({ name: $("loginName").value, pin: $("pin").value }) });
    sessionStorage.setItem(TOKEN_KEY, token);
    $("pin").value = "";
    await start();
  } catch (err) {
    $("loginError").textContent = err.message;
    frageNachNamen().catch(() => {}); // Konten können gerade erst entstanden sein
  }
});

async function logout() {
  try {
    await api("/api/logout", { method: "POST" });
  } catch {}
  sessionStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(ROOM_KEY);
  conn?.close();
  conn = null;
  show("login");
}
$("logout1").addEventListener("click", logout);
$("logout2").addEventListener("click", logout);
$("logout3").addEventListener("click", logout);

// ---- Raumwahl ----
// Beide Listen fragen alle paar Sekunden nach. Neu gezeichnet wird nur bei
// Änderungen, sonst gingen dabei Tastaturfokus und Klicks verloren.
const gezeigt = {};
function unveraendert(liste, ...daten) {
  const neu = JSON.stringify(daten);
  if (gezeigt[liste] === neu) return true;
  gezeigt[liste] = neu;
  return false;
}

async function loadRooms() {
  const { rooms } = await api("/api/rooms");
  if (unveraendert("rooms", rooms)) return;
  $("roomList").replaceChildren(
    ...(rooms.length
      ? rooms.map((r) =>
          h("li", {},
            h("button", { class: "card link", onclick: () => openRoom(r.code) },
              h("strong", {}, formatCode(r.code), r.demo ? h("span", { class: "pill demo" }, "Demo") : null,
                r.klasse ? h("span", { class: "pill" }, r.klasse) : null),
              h("span", {}, `${r.boardOnline ? "Tafel verbunden" : "Tafel nicht verbunden"} · ${r.studentCount} Schüler`),
            ),
          ),
        )
      : [h("li", { class: "muted" }, "Noch keine Tafel geöffnet.")]),
  );
}
// ---- Wartende Anzeigen ----
// Tafelrechner ohne Tafel zeigen Datum und Uhrzeit und warten, bis die
// Lehrkraft ihnen eine Tafel schickt.
async function loadDisplays() {
  const { displays } = await api("/api/displays");
  const roomsOpen = !$("rooms").hidden;
  const room = sessionStorage.getItem(ROOM_KEY);
  if (unveraendert("displays", displays, roomsOpen, room)) return;
  $("displayNone").hidden = displays.length > 0;
  $("displayHelp").hidden = !displays.length;
  $("displayList").replaceChildren(
    ...displays.map((d) => {
      const seit = `seit ${new Date(d.since).toLocaleTimeString("de-DE", { hour: "numeric", minute: "2-digit" })} Uhr`;
      return h("li", {},
        h("button", {
          class: "anzeige", type: "button", "aria-label": `Neue Tafel auf Anzeige ${d.code}, wartet ${seit}`,
          onclick: () => newBoard(d.code),
        },
          h("span", {}, "Anzeige"),
          h("strong", {}, d.code),
          h("span", {}, seit),
        ),
      );
    }),
  );
  if (!roomsOpen) {
    $("hintDisplays").replaceChildren(
      ...(displays.length
        ? displays.map((d) => h("li", {}, h("button", { class: "primary", onclick: () => sendToDisplay(d.code, room) }, `Auf Anzeige ${d.code} zeigen`)))
        : [h("li", { class: "muted" }, "Gerade wartet keine Anzeige.")]),
    );
  }
}

function sendToDisplay(display, room) {
  return api(`/api/displays/${encodeURIComponent(display)}`, { method: "POST", body: JSON.stringify({ room }) });
}

// Legt eine neue Tafel an und schickt sie auf die Anzeige display (optional).
// start sagt, womit sie beginnt.
async function newBoard(display, start = vorlagen.startWahl()) {
  $("roomsError").textContent = "";
  if (!start.demo && !$("startKlasseRow").hidden && $("startKlasse").value) start = { ...start, klasse: $("startKlasse").value };
  try {
    const { code, hinweise } = await api("/api/rooms", { method: "POST", body: JSON.stringify(start) });
    if (hinweise?.length) alertToast(`Tafel angelegt, aber: ${hinweise.join("; ")}`);
    if (display) {
      try {
        await sendToDisplay(display, code);
      } catch (err) {
        alertToast(`Anzeige ${display}: ${err.message}`);
      }
    }
    openRoom(code);
  } catch (err) {
    if ($("control").hidden) $("roomsError").textContent = err.message;
    else alertToast(err.message); // Demo aus dem Menü einer laufenden Tafel
  }
}
$("newBoard").addEventListener("click", () => newBoard(""));
async function startDemo() {
  if ($("newDemo").disabled) return; // Doppelklick: keine zwei Demo-Tafeln
  $("newDemo").disabled = true;
  await newBoard("", { demo: true });
  $("newDemo").disabled = false;
}
$("newDemo").addEventListener("click", startDemo);
$("demoBtn").addEventListener("click", () => {
  setBoardMenu(false);
  closeSchulePanel();
  vorlagen.close();
  startDemo();
});

// Solange die Liste sichtbar ist, regelmäßig aktualisieren.
setInterval(() => {
  if (!sessionStorage.getItem(TOKEN_KEY)) return;
  if (!$("rooms").hidden) {
    loadDisplays().catch(() => {});
    loadRooms().catch(() => {});
  } else if (!$("boardHint").hidden) {
    loadDisplays().catch(() => {});
  }
}, 3000);
$("codeForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const code = normalizeCode($("codeInput").value);
  if (code) openRoom(code);
});
$("switchRoom").addEventListener("click", () => {
  setBoardMenu(false);
  closeSchulePanel();
  conn?.close();
  conn = null;
  sessionStorage.removeItem(ROOM_KEY);
  vorlagen.close();
  showRooms();
});

// Tafel beenden: zweimal klicken, damit nichts aus Versehen verloren geht.
let endArmed = null;
$("endBoard").addEventListener("click", async () => {
  const btn = $("endBoard");
  if (!endArmed) {
    btn.textContent = "Wirklich beenden?";
    btn.classList.add("armed");
    endArmed = setTimeout(disarmEnd, 4000);
    return;
  }
  disarmEnd();
  try {
    await api(`/api/rooms/${encodeURIComponent(sessionStorage.getItem(ROOM_KEY) || "")}`, { method: "DELETE" });
  } catch (err) {
    alertToast(err.message);
  }
});
function disarmEnd() {
  clearTimeout(endArmed);
  endArmed = null;
  $("endBoard").textContent = "Tafel beenden";
  $("endBoard").classList.remove("armed");
}

// ---- Steuerung ----
let demoHintClosed = false;
$("demoHintClose").addEventListener("click", () => {
  demoHintClosed = true;
  $("demoHint").hidden = true;
  placePanel();
});

function openRoom(code) {
  disarmEnd();
  // „?demo“ ist erledigt: Neu laden soll keine weitere Demo-Tafel anlegen.
  if (location.search) history.replaceState(null, "", location.pathname);
  sessionStorage.setItem(ROOM_KEY, code);
  conn?.close();
  closePanel();
  parkPanelRows();
  $("toolPanelBody").replaceChildren();
  $("toolbar").replaceChildren();
  stage.reset();
  $("boardHint").hidden = $("demoHint").hidden = $("demoPill").hidden = true;
  demoHintClosed = false;
  lastState = null;
  stand = null;
  vorlagen.update(null);
  show("control");
  conn = connect(
    () => ({ role: "lehrkraft", room: sessionStorage.getItem(ROOM_KEY), token: sessionStorage.getItem(TOKEN_KEY) || "" }),
    {
      onWelcome(msg) {
        $("roomCode").textContent = formatCode(msg.room);
        $("hintCode").textContent = msg.room;
        $("boardUrl").textContent = msg.boardUrl;
        // Auf demselben Gerät reicht die relative Adresse.
        $("openHere").href = `/tafel?raum=${encodeURIComponent(msg.room)}`;
        $("demoJoin").href = `/schueler?raum=${encodeURIComponent(msg.room)}`;
      },
      onState: render,
      onStatus(s) {
        $("status").textContent = s === "verbunden" ? "" : s === "verbinde" ? "Verbinde …" : "Verbindung getrennt";
      },
      onError(msg, fatal) {
        if (fatal) {
          sessionStorage.removeItem(ROOM_KEY);
          if (/Anmeldung/.test(msg)) {
            sessionStorage.removeItem(TOKEN_KEY);
            show("login");
            $("loginError").textContent = msg;
          } else {
            show("rooms");
            loadRooms().catch(() => {});
            loadDisplays().catch(() => {});
            alertToast(msg);
          }
          return;
        }
        alertToast(msg);
      },
    },
  );
  // Alle Lehrkraft-Teile bleiben eingebunden; das Einstellungsfenster zeigt
  // nur das gewählte. Die Reihenfolge ist fest, damit der ToolHost nie
  // umsortiert (das nähme Eingabefeldern den Fokus).
  host = new ToolHost($("toolPanelBody"), "lehrkraft", conn, {
    wrap: panelItem,
    ctx: toolExtras,
    onRemove: (el) => el.contains($("toolPanelColorsRow")) || el.contains($("toolPanelStudentsRow")) ? parkPanelRows() : null,
  });
}

// Die Zeilen „Kachelfarbe“ und „Auf Schülergeräten“ wandern in das Fenster des
// offenen Werkzeugs. Bevor es verschwindet, kommen sie zurück an ihren Platz.
function parkPanelRows() {
  $("toolPanelBody").before($("toolPanelColorsRow"), $("toolPanelStudentsRow"));
}

// Zusätzliche Fähigkeiten für die Lehrkraft-Teile der Werkzeuge.
// stand ist die Phase, zu der das Werkzeug gehört (siehe ToolHost).
function toolExtras(id, stand) {
  return {
    upload: (file, opts) => uploadToolFile(id, file, { ...opts, stand }),
    fitTile: (ratio) => fitTileTo(id, ratio),
    tile: () => tileShape(id),
    toggleFull: () => stage.toggleFull(id),
    openSchool: () => {
      const ich = konten.konto();
      if (ich && !ich.verwaltung) alertToast("Die Adresse der Zentrale ändert nur die Verwaltung.");
      else openSchulePanel();
    },
    // Für Schülergeräte freigeben, falls es weder auf der Tafel liegt noch
    // freigegeben ist (z. B. nach dem Senden einer Nachricht).
    releaseForStudents: () => {
      if (!isShown(id) && !isForStudents(id)) conn.action("", "students", { tool: id, on: true });
    },
  };
}

// Form und Farbschema der Kachel eines Werkzeugs auf der Tafel, gemessen an
// der Vorschau (die Vorschau ist ein verkleinertes Abbild der Tafel).
function tileShape(id) {
  const content = $("stageContent");
  const scheme = content.dataset.tafel || "dunkel";
  const kachel = content.dataset.kachel || "";
  const body = isShown(id) ? content.querySelector(`.stage-slot[data-tool="${CSS.escape(id)}"] .tool-body`) : null;
  const w = body?.offsetWidth || 0;
  const hh = body?.offsetHeight || 0;
  const r = isShown(id) ? stage.layout?.rects[id] : null;
  const full = !!r && r.x === 0 && r.y === 0 && r.w === 1 && r.h === 1;
  return { aspect: w > 20 && hh > 20 ? Math.round((w / hh) * 1000) / 1000 : 0, scheme, kachel, full };
}

// Lädt eine Datei (z. B. ein Bild) für ein Werkzeug hoch. art "download"
// heißt: Datei zum Herunterladen für die Schüler; name ist ihr Dateiname.
async function uploadToolFile(id, file, { art = "", name = "", stand } = {}) {
  const room = encodeURIComponent(sessionStorage.getItem(ROOM_KEY) || "");
  const q = new URLSearchParams();
  if (art) q.set("art", art);
  if (name) q.set("name", name);
  if (stand) q.set("stand", stand);
  const query = q.toString() ? `?${q}` : "";
  const res = await fetch(`/api/rooms/${room}/werkzeuge/${encodeURIComponent(id)}${query}`, {
    method: "POST",
    headers: { "Content-Type": file.type || "application/octet-stream", Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}` },
    body: file,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || "Hochladen fehlgeschlagen");
  }
}

// Passt die Kachel eines Werkzeugs an ein Seitenverhältnis (Breite / Höhe)
// an, damit sein Inhalt sie ohne Rand füllt. Die Breite bleibt, wenn
// möglich; ist unten kein Platz, wird die Kachel schmaler. Mit Raster
// rastet sie ein, passt also nur ungefähr.
function fitTileTo(id, ratio) {
  const layout = stage.layout;
  const r = layout?.rects[id];
  if (!r || !(ratio > 0)) return false;
  const sw = layout.screen || 1600; // Breite der Tafel in Pixeln
  const sh = sw / layout.aspect;
  const pad = 24; // Abstand um jede Kachel auf der Tafel (2 × .75rem)
  let w = r.w * sw;
  let hh = (w - pad) / ratio + pad;
  const maxH = sh - r.y * sh;
  if (hh > maxH) {
    hh = maxH;
    w = (hh - pad) * ratio + pad;
  }
  w = Math.min(w, sw - r.x * sw);
  hh = (w - pad) / ratio + pad;
  conn.action("", "move", { tool: id, ...snapRect({ x: r.x, y: r.y, w: w / sw, h: hh / sh }, layout.grid) });
  return true;
}

function panelItem(id, body) {
  return h("div", { class: "tool-panel-item", "data-tool": id, hidden: true }, body);
}

// ---- Abschnitte der Werkzeugfenster: offen oder zu, je Werkzeug gemerkt ----
const AB_KEY = "dlb-abschnitte";
function abState() {
  try {
    return JSON.parse(localStorage.getItem(AB_KEY) || "{}") || {};
  } catch {
    return {};
  }
}
// Stellt den gemerkten Zustand der Abschnitte eines Werkzeugs her und merkt
// sich jede Änderung (nur auf diesem Gerät).
function restoreSections(item) {
  const id = item.dataset.tool;
  const saved = abState()[id] || {};
  for (const ab of item.querySelectorAll("details.ab[data-ab]")) {
    if (ab.dataset.gemerkt) continue;
    ab.dataset.gemerkt = "1";
    if (ab.dataset.ab in saved) ab.open = saved[ab.dataset.ab];
    ab.addEventListener("toggle", () => {
      const all = abState();
      all[id] = { ...(all[id] || {}), [ab.dataset.ab]: ab.open };
      localStorage.setItem(AB_KEY, JSON.stringify(all));
    });
  }
}

// Holt den Abschnitt art eines Werkzeugs; fehlt er, wird er an der richtigen
// Stelle (Reihenfolge Inhalt, Bedienen, Darstellung, Schülergeräte, Fuß)
// angelegt. Das Whiteboard hat seine Teile im Menü über der Fläche.
const AB_ORDER = ["inhalt", "bedienen", "sichern", "darstellung", "schueler"];
function sectionBody(item, art) {
  const found = item.querySelector(`[data-ab="${art}"] > .ab-body`);
  if (found) return found;
  const body = item.querySelector(".tool-body") || item;
  const ab = abschnitt(art);
  ab.dataset.angelegt = "1";
  const later = AB_ORDER.slice(AB_ORDER.indexOf(art) + 1);
  const before = Array.from(body.children).find((el) => later.includes(el.dataset.ab) || el.classList.contains("ab-fuss"));
  body.insertBefore(ab, before || null);
  restoreSections(item);
  return ab.lastElementChild;
}

let stand = null; // Kennung der gezeigten Phase
function render(st) {
  // Andere Phase oder andere Vorlage: Das offene Werkzeugfenster gehört noch
  // zur vorigen.
  const neu = Object.values(st.stands ?? {})[0] ?? null;
  if (stand !== null && neu !== stand) closePanel();
  stand = neu;
  lastState = st;
  vorlagen.update(st);
  $("roomCode").textContent = formatCode(st.room.code);
  $("boardState").textContent = st.room.boardOnline ? "Tafel verbunden" : "Tafel nicht verbunden";
  $("boardState").classList.toggle("warn", !st.room.boardOnline);
  $("demoPill").hidden = !st.room.demo;
  $("demoBtn").hidden = !!st.room.demo;
  $("demoHint").hidden = !st.room.demo || demoHintClosed;
  const hintWasHidden = $("boardHint").hidden;
  $("boardHint").hidden = st.room.boardOnline;
  if (hintWasHidden && !st.room.boardOnline) loadDisplays().catch(() => {});
  $("studentCount").textContent = st.room.studentCount;
  // Hilfe-Meldungen auch am Knopf zeigen, wenn die Liste zu ist.
  const hilfe = (st.tools?.meldungen?.entries ?? []).filter((e) => e.status === "hilfe").length;
  $("studentsHelp").textContent = hilfe ? `✋ ${hilfe}` : "";
  $("studentsHelp").hidden = !hilfe;
  klassenBereich.update(st);

  renderToolbar(st);
  stage.update(st);
  if (!$("bgPanel").hidden) renderBgPanel();
  renderSchulePanel();

  const infos = Object.fromEntries((st.available ?? []).map((i) => [i.id, i]));
  const ids = (st.available ?? []).map((i) => i.id);
  host.sync(ids, st.tools, infos, st.stands).then(() => {
    if (panel.id) showPanelItem(panel.id);
  });

  // Gerade per Werkzeugleiste auf die Tafel gelegt: Einstellungen öffnen,
  // sobald es auf der Bühne liegt.
  if (pendingOpen && stage.shown.includes(pendingOpen)) {
    const id = pendingOpen;
    pendingOpen = null;
    openPanel(id);
  } else if (panel.id && !isShown(panel.id) && panel.anchor === "item") {
    // Von der Tafel genommen: Werkzeuge mit Lehrkraft-Aufgaben bleiben offen.
    if (SETTINGS_ONLY.has(panel.id)) openPanel(panel.id, "button");
    else closePanel();
  } else {
    updatePanelHead();
    placePanel();
  }
}

const isShown = (id) => !!lastState?.room.shown.includes(id);
const isForStudents = (id) => !!lastState?.room.forStudents?.includes(id);

// ---- Werkzeugleiste ----
let pendingOpen = null;

function renderToolbar(st) {
  const bar = $("toolbar");
  const available = st.available ?? [];
  const existing = new Map(Array.from(bar.children, (el) => [el.dataset.tool, el]));
  if (existing.size !== available.length || available.some((i) => !existing.has(i.id))) {
    bar.replaceChildren(
      ...available.map((info) =>
        toolButton(info),
      ),
    );
  }
  for (const btn of bar.children) {
    const id = btn.dataset.tool;
    const on = st.room.shown.includes(id);
    btn.classList.toggle("students", !on && isForStudents(id));
    const name = available.find((i) => i.id === id)?.name ?? id;
    btn.classList.toggle("on", on);
    btn.classList.toggle("open", panel.id === id);
    btn.setAttribute("aria-pressed", String(on));
    btn.title = SETTINGS_ONLY.has(id)
      ? on ? `${name}: liegt auf der Tafel, Einstellungen öffnen` : `${name}: Klick öffnet die Einstellungen, Doppelklick legt es auf die Tafel`
      : on ? `${name}: liegt auf der Tafel, Einstellungen öffnen` : `${name} auf die Tafel legen`;
  }
}

function toolButton(info) {
  const btn = h("button", {
    type: "button", class: "tool-btn", "data-tool": info.id,
    onclick: () => {
      // Nach dem Draufziehen kommt noch ein click: den ignorieren.
      if (btn._dragged) btn._dragged = false;
      else toolbarClick(info.id);
    },
  }, symbol(info.id), h("span", {}, info.name));
  btn.addEventListener("pointerdown", (e) => startToolDrag(e, info, btn));
  return btn;
}

// ---- Werkzeug aus der Leiste auf die Bühne ziehen ----
// Ein Umriss in Standardgröße folgt dem Zeiger und rastet am Raster ein.
// Beim Loslassen über der Bühne liegt das Werkzeug genau dort.
function startToolDrag(e, info, btn) {
  if (e.button !== 0) return;
  const id = info.id;
  const sx = e.clientX;
  const sy = e.clientY;
  const ghost = $("dropGhost");
  let dragging = false;
  let target = null; // Rechteck auf der Bühne (Anteile) oder null

  const sizeOf = () => {
    const r = isShown(id) ? stage.layout?.rects[id] : null;
    if (r) return [r.w, r.h];
    const s = info.size;
    return s && s[0] > 0 && s[1] > 0 ? s : [0.25, 1 / 3];
  };
  const move = (ev) => {
    if (!dragging) {
      if (Math.hypot(ev.clientX - sx, ev.clientY - sy) < 6) return;
      dragging = true;
      btn.classList.add("dragging");
      document.body.classList.add("tool-dragging");
      try { btn.setPointerCapture(ev.pointerId); } catch {}
      closePanel();
    }
    const box = $("stage").getBoundingClientRect();
    const inside = ev.clientX >= box.left && ev.clientX <= box.right && ev.clientY >= box.top && ev.clientY <= box.bottom;
    if (!inside || !stage.layout) {
      target = null;
      ghost.hidden = true;
      return;
    }
    const [w, hh] = sizeOf();
    // Zeiger in der Mitte des Umrisses.
    const x = (ev.clientX - box.left) / box.width - w / 2;
    const y = (ev.clientY - box.top) / box.height - hh / 2;
    target = snapRect({ x, y, w, h: hh }, stage.layout.grid);
    ghost.hidden = false;
    ghost.textContent = info.name;
    ghost.style.left = `${target.x * 100}%`;
    ghost.style.top = `${target.y * 100}%`;
    ghost.style.width = `${target.w * 100}%`;
    ghost.style.height = `${target.h * 100}%`;
  };
  const end = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", end);
    window.removeEventListener("pointercancel", cancel);
    ghost.hidden = true;
    btn.classList.remove("dragging");
    document.body.classList.remove("tool-dragging");
    if (!dragging) return;
    btn._dragged = true;
    setTimeout(() => (btn._dragged = false), 0);
    if (!target) return;
    if (isShown(id)) {
      conn.action("", "move", { tool: id, ...target });
      openPanel(id);
    } else {
      pendingOpen = id;
      conn.action("", "show", { tool: id, at: [target.x, target.y] });
    }
  };
  const cancel = () => {
    target = null;
    end();
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", end);
  window.addEventListener("pointercancel", cancel);
}

// Zwei Klicks kurz nacheinander legen jedes Werkzeug auf die Tafel. Selbst
// gemessen, weil Tablets beim doppelten Antippen nicht immer dblclick melden.
const DOUBLE_CLICK_MS = 500;
let lastToolClick = { id: null, at: 0 };

function toolbarClick(id) {
  const now = performance.now();
  const double = lastToolClick.id === id && now - lastToolClick.at < DOUBLE_CLICK_MS;
  lastToolClick = { id, at: now };
  if (isShown(id)) {
    if (stage.shown.at(-1) !== id) conn.action("", "front", { tool: id });
    openPanel(id);
  } else if (SETTINGS_ONLY.has(id) && !double) {
    if (panel.id === id) closePanel();
    else openPanel(id, "button");
  } else {
    pendingOpen = id;
    conn.action("", "show", { tool: id });
  }
}

// ---- Schwebendes Einstellungsfenster ----
// anchor: "item" = neben dem Werkzeug auf der Bühne, "button" = unter dem Symbol.
const panel = { id: null, anchor: "item" };

function openPanel(id, anchor = isShown(id) ? "item" : "button") {
  const wasClosed = !panel.id;
  panel.id = id;
  panel.anchor = anchor;
  $("toolPanel").hidden = false;
  showPanelItem(id);
  updatePanelHead();
  stage.select(anchor === "item" ? id : null);
  for (const btn of $("toolbar").children) btn.classList.toggle("open", btn.dataset.tool === id);
  placePanel();
  if (wasClosed) $("toolPanel").scrollTop = 0;
}

function closePanel({ focus = false } = {}) {
  const id = panel.id;
  if (!id) return;
  panel.id = null;
  pendingOpen = null;
  $("toolPanel").hidden = true;
  stage.select(null);
  for (const btn of $("toolbar").children) btn.classList.remove("open");
  if (focus) {
    const target = (isShown(id) && stage.itemEl(id)) || $("toolbar").querySelector(`[data-tool="${CSS.escape(id)}"]`);
    target?.focus();
  }
}

function showPanelItem(id) {
  let item = null;
  for (const el of $("toolPanelBody").children) {
    el.hidden = el.dataset.tool !== id;
    if (!el.hidden) item = el;
  }
  if (!item) return;
  restoreSections(item);
  // Kachelfarbe: immer die letzte Zeile von „Darstellung“.
  const colors = sectionBody(item, "darstellung");
  if ($("toolPanelColorsRow").parentNode !== colors || colors.lastElementChild !== $("toolPanelColorsRow")) colors.append($("toolPanelColorsRow"));
  // „Auf Schülergeräten, auch ohne Tafel“ gehört zu „Schülergeräte“.
  const info = (lastState?.available ?? []).find((i) => i.id === id);
  if (SETTINGS_ONLY.has(id) && info?.studentView) {
    const stud = sectionBody(item, "schueler");
    if ($("toolPanelStudentsRow").parentNode !== stud) stud.prepend($("toolPanelStudentsRow"));
  }
}

function updatePanelHead() {
  const id = panel.id;
  if (!id) return;
  const info = (lastState?.available ?? []).find((i) => i.id === id);
  $("toolPanelTitle").textContent = info?.name ?? id;
  $("toolPanelDesc").textContent = info?.description ?? "";
  if ($("toolPanelIco").dataset.tool !== id) {
    $("toolPanelIco").dataset.tool = id;
    $("toolPanelIco").replaceChildren(symbol(id));
  }
  $("toolPanelOn").checked = isShown(id);
  $("toolPanelStudentsRow").hidden = !(SETTINGS_ONLY.has(id) && info?.studentView);
  $("toolPanelStudents").checked = isForStudents(id);
  const stud = $("toolPanelStudentsRow").closest("details.ab");
  if (stud?.dataset.angelegt && !$("toolPanelStudentsRow").hidden) {
    stud.querySelector(".ab-kurz").textContent = isForStudents(id) ? "auch ohne Tafel" : "nur mit Tafel";
  }
  const color = lastState?.room.layout?.colors?.[id] ?? "";
  // Hat das Werkzeug sonst nichts zur Darstellung, steht die Kachelfarbe im Kopf.
  const dar = $("toolPanelColorsRow").closest("details.ab");
  if (dar?.dataset.angelegt) {
    const name = TILE_COLORS.find(([k]) => k === color)?.[1] || "";
    dar.querySelector(".ab-kurz").textContent = color ? `Kachel ${name}` : "Kachelfarbe";
  }
  for (const b of $("toolPanelColors").children) {
    const on = b.dataset.farbe === color;
    b.classList.toggle("chosen", on);
    b.setAttribute("aria-pressed", String(on));
  }
}

$("toolPanelStudents").addEventListener("change", (e) => {
  if (panel.id) conn.action("", "students", { tool: panel.id, on: e.target.checked });
});

$("toolPanelOn").addEventListener("change", (e) => {
  const id = panel.id;
  if (!id) return;
  if (!e.target.checked) {
    conn.action("", "hide", { tool: id });
  } else {
    pendingOpen = id;
    conn.action("", "show", { tool: id });
  }
});
$("toolPanelInfo").addEventListener("click", () => {
  const desc = $("toolPanelDesc");
  desc.hidden = !desc.hidden;
  $("toolPanelInfo").setAttribute("aria-expanded", String(!desc.hidden));
  placePanel();
});
$("toolPanelClose").addEventListener("click", () => closePanel({ focus: true }));

// Klick ins Leere schließt; Klicks aufs Fenster, auf Werkzeuge der Bühne und
// auf die Werkzeugleiste nicht (die entscheiden selbst).
document.addEventListener("pointerdown", (e) => {
  if (!panel.id) return;
  // .wb-vollbild, .sp-gross: große Ansichten von Whiteboard und Sitzplan gehören zum Fenster.
  if (e.target.closest("#toolPanel, .stage-item, #toolbar, .wb-vollbild, .sp-gross, .sp-dialog")) return;
  closePanel();
}, true);
document.addEventListener("pointerdown", (e) => {
  if (!$("bgPanel").hidden && !e.target.closest("#bgPanel, #bgButton")) closeBgPanel();
  if (!$("boardMenu").hidden && !e.target.closest(".menu-pop")) setBoardMenu(false);
  if (!$("startMenu").hidden && !e.target.closest(".menu-pop")) setStartMenu(false);
  if (!$("schulePanel").hidden && !e.target.closest("#schulePanel, #schoolBtn, #toolPanel")) closeSchulePanel();
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("boardMenu").hidden) {
    e.preventDefault();
    setBoardMenu(false);
    $("boardMenuBtn").focus();
  } else if (e.key === "Escape" && !$("startMenu").hidden) {
    e.preventDefault();
    setStartMenu(false);
    $("startMenuBtn").focus();
  } else if (e.key === "Escape" && !$("schulePanel").hidden) {
    e.preventDefault();
    closeSchulePanel();
  } else if (e.key === "Escape" && status.isOpen()) {
    e.preventDefault();
    status.close({ focus: true });
  } else if (e.key === "Escape" && !$("bgPanel").hidden) {
    e.preventDefault();
    closeBgPanel();
    $("bgButton").focus();
  } else if (e.key === "Escape" && panel.id) {
    e.preventDefault();
    closePanel({ focus: true });
  }
});
window.addEventListener("resize", () => placePanel());
// Wird das Fenster höher (aufgeklappt, mehr Namen), soll es ganz zu sehen bleiben.
new ResizeObserver(() => placePanel()).observe($("toolPanel"));
window.addEventListener("scroll", () => placePanel(), { passive: true });

const NARROW = window.matchMedia("(max-width: 700px)");
NARROW.addEventListener("change", () => placePanel());

/**
 * Legt das Fenster neben seinen Anker, ohne dass es aus dem Bildschirm ragt:
 * neben dem Werkzeug zuerst rechts, dann links, darunter, darüber; unter dem
 * Symbol zuerst darunter. Passt es nirgends, liegt es innen am Rand.
 * Auf schmalen Bildschirmen ist es eine Leiste am unteren Rand (nur CSS).
 */
function placePanel() {
  const el = $("toolPanel");
  if (!panel.id || el.hidden) return;
  if (NARROW.matches) {
    el.style.left = "";
    el.style.top = "";
    return;
  }
  const anchorEl = panel.anchor === "item"
    ? stage.itemEl(panel.id)
    : $("toolbar").querySelector(`[data-tool="${CSS.escape(panel.id)}"]`);
  if (!anchorEl) return;
  const m = 8;
  const vw = document.documentElement.clientWidth;
  const vh = window.innerHeight;
  const a = anchorEl.getBoundingClientRect();
  const w = el.offsetWidth;
  const ph = el.offsetHeight;
  const clampX = (x) => Math.min(Math.max(m, x), vw - w - m);
  const clampY = (y) => Math.min(Math.max(m, y), vh - ph - m);
  const tries = {
    right: () => (a.right + m + w <= vw - m ? [a.right + m, clampY(a.top)] : null),
    left: () => (a.left - m - w >= m ? [a.left - m - w, clampY(a.top)] : null),
    below: () => (a.bottom + m + ph <= vh - m ? [clampX(a.left), a.bottom + m] : null),
    above: () => (a.top - m - ph >= m ? [clampX(a.left), a.top - m - ph] : null),
  };
  const order = panel.anchor === "item" ? ["right", "left", "below", "above"] : ["below", "above", "right", "left"];
  let pos = null;
  for (const k of order) if ((pos = tries[k]())) break;
  // Kein Platz daneben (z. B. Werkzeug über die ganze Bühne): oben rechts im Werkzeug.
  if (!pos) pos = [clampX(Math.min(a.right, vw) - w - m), clampY(Math.max(a.top, 0) + m)];
  el.style.left = `${Math.round(pos[0])}px`;
  el.style.top = `${Math.round(pos[1])}px`;
}

// ---- Hintergrund der Bühne ----
$("bgColors").replaceChildren(
  ...BG_COLORS.map(([key, name]) =>
    h("button", { type: "button", class: "swatch", "data-bg": key, title: name, "aria-label": name, onclick: () => sendBackground({ color: key, motif: "" }) }),
  ),
);
$("bgSchemes").replaceChildren(
  ...BOARD_SCHEMES.map(([key, name]) =>
    h("button", { type: "button", class: "small seg", "data-scheme": key, onclick: () => conn.action("", "scheme", { scheme: key }) }, name),
  ),
);
$("bgThemes").replaceChildren(
  ...BOARD_THEMES.map(([key, name]) =>
    h("button", { type: "button", class: "swatch thema-vorschau", "data-kachel": key, "data-scheme": key, title: `Kacheln ${name}`, onclick: () => conn.action("", "scheme", { scheme: key }) },
      h("span", {}, name)),
  ),
);
$("toolPanelColors").replaceChildren(
  ...TILE_COLORS.map(([key, name]) =>
    h("button", { type: "button", class: "swatch kachelfarbe", "data-farbe": key, title: name, "aria-label": name, onclick: () => panel.id && conn.action("", "tileColor", { tool: panel.id, color: key }) }),
  ),
);
$("bgPatterns").replaceChildren(
  ...BG_PATTERNS.map(([key, name]) =>
    h("button", { type: "button", class: "swatch pattern", "data-bg": "hellgrau", "data-pattern": key, title: name, onclick: () => sendBackground({ pattern: key, motif: "" }) },
      h("span", {}, name)),
  ),
);
$("bgMotifs").replaceChildren(
  ...BG_MOTIF_GROUPS.flatMap(([group, list]) => [
    h("p", { class: "bg-sublabel" }, group),
    h("div", { class: "swatches" },
      ...list.map(([key, name]) =>
        h("button", { type: "button", class: "swatch motif", "data-motiv": key, title: name, onclick: () => sendBackground({ motif: key }) },
          h("span", {}, name)),
      ),
    ),
  ]),
);

function currentBackground() {
  return lastState?.room.background ?? { color: "standard", pattern: "", scheme: "dunkel" };
}

function sendBackground(change) {
  const bg = { ...currentBackground(), ...change };
  conn.action("", "background", { color: bg.color, pattern: bg.pattern || "", motif: bg.motif || "" });
  // Farbe oder Muster gewählt: ein eigenes Bild würde sie verdecken.
  if (currentBackground().image) conn.action("", "noImage");
}

function renderBgPanel() {
  const bg = currentBackground();
  for (const b of $("bgColors").children) {
    const on = !bg.image && !bg.motif && b.dataset.bg === bg.color;
    b.classList.toggle("chosen", on);
    b.setAttribute("aria-pressed", String(on));
  }
  for (const b of $("bgPatterns").children) {
    const on = !bg.image && !bg.motif && b.dataset.pattern === (bg.pattern || "");
    b.classList.toggle("chosen", on);
    b.setAttribute("aria-pressed", String(on));
  }
  for (const b of $("bgMotifs").querySelectorAll(".swatch")) {
    const on = !bg.image && b.dataset.motiv === bg.motif;
    b.classList.toggle("chosen", on);
    b.setAttribute("aria-pressed", String(on));
  }
  for (const b of $("bgThemes").children) {
    const on = b.dataset.scheme === bg.scheme;
    b.classList.toggle("chosen", on);
    b.setAttribute("aria-pressed", String(on));
  }
  for (const b of $("bgSchemes").children) {
    const on = b.dataset.scheme === (bg.scheme || "dunkel");
    b.classList.toggle("active", on);
    b.setAttribute("aria-pressed", String(on));
  }
  $("bgNoImage").hidden = !bg.image;
}

function openBgPanel() {
  closePanel();
  vorlagen.close();
  closeSchulePanel();
  status.close();
  const el = $("bgPanel");
  el.hidden = false;
  $("bgButton").setAttribute("aria-expanded", "true");
  $("bgError").textContent = "";
  renderBgPanel();
  showBgTab(bgTabFor(currentBackground()));
  const a = $("bgButton").getBoundingClientRect();
  const vw = document.documentElement.clientWidth;
  if (window.matchMedia("(max-width: 700px)").matches) {
    el.style.left = "";
    el.style.top = "";
    return;
  }
  el.style.left = `${Math.round(Math.min(Math.max(8, a.left), vw - el.offsetWidth - 8))}px`;
  el.style.top = `${Math.round(Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8))}px`;
}

function closeBgPanel() {
  $("bgPanel").hidden = true;
  $("bgButton").setAttribute("aria-expanded", "false");
}

$("bgButton").addEventListener("click", () => ($("bgPanel").hidden ? openBgPanel() : closeBgPanel()));
$("bgNoImage").addEventListener("click", () => conn.action("", "noImage"));
$("bgFile").addEventListener("change", async (e) => {
  const file = e.target.files?.[0];
  e.target.value = "";
  if (!file) return;
  $("bgError").textContent = "";
  if (file.size > 3 * 1024 * 1024) {
    $("bgError").textContent = "Das Bild ist zu groß (höchstens 3 MB).";
    return;
  }
  try {
    const res = await fetch(`/api/rooms/${encodeURIComponent(sessionStorage.getItem(ROOM_KEY) || "")}/hintergrund`, {
      method: "POST",
      headers: { "Content-Type": file.type || "application/octet-stream", Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}` },
      body: file,
    });
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      throw new Error(body.error || "Hochladen fehlgeschlagen");
    }
  } catch (err) {
    $("bgError").textContent = err.message;
  }
});

// ---- Reiter im Fenster „Farben & Hintergrund“ ----
const BG_TABS = ["kacheln", "hintergrund", "motiv", "bild"];
function showBgTab(name, focus = false) {
  for (const t of BG_TABS) {
    const on = t === name;
    const tab = $(`bgTab-${t}`);
    tab.setAttribute("aria-selected", String(on));
    tab.tabIndex = on ? 0 : -1;
    $(`bgSeite-${t}`).hidden = !on;
    if (on && focus) tab.focus();
  }
  // Gleiche Lage behalten, aber nicht aus dem Bildschirm ragen.
  const el = $("bgPanel");
  const top = parseFloat(el.style.top) || 0;
  if (el.style.top) el.style.top = `${Math.round(Math.max(8, Math.min(top, window.innerHeight - el.offsetHeight - 8)))}px`;
}
// Zeigt den Reiter, zu dem die aktuelle Wahl gehört.
function bgTabFor(bg) {
  if (bg.image) return "bild";
  if (bg.motif) return "motiv";
  return "kacheln";
}
for (const t of BG_TABS) {
  $(`bgTab-${t}`).addEventListener("click", () => showBgTab(t));
  $(`bgTab-${t}`).addEventListener("keydown", (e) => {
    const i = BG_TABS.indexOf(t);
    const next = e.key === "ArrowRight" ? i + 1 : e.key === "ArrowLeft" ? i - 1 : e.key === "Home" ? 0 : e.key === "End" ? BG_TABS.length - 1 : null;
    if (next === null) return;
    e.preventDefault();
    showBgTab(BG_TABS[(next + BG_TABS.length) % BG_TABS.length], true);
  });
}

// ---- Menü „Tafel“: andere Tafel öffnen, Schul-Einstellungen, beenden, abmelden ----
function setBoardMenu(on) {
  $("boardMenu").hidden = !on;
  $("boardMenuBtn").setAttribute("aria-expanded", String(on));
  if (!on) disarmEnd();
}
$("boardMenuBtn").addEventListener("click", () => setBoardMenu($("boardMenu").hidden));
// ---- Menü „Mehr“ auf der Seite „Neue Tafel“ ----
function setStartMenu(on) {
  $("startMenu").hidden = !on;
  $("startMenuBtn").setAttribute("aria-expanded", String(on));
}
$("startMenuBtn").addEventListener("click", () => setStartMenu($("startMenu").hidden));
$("schoolBtn").addEventListener("click", () => {
  setBoardMenu(false);
  openSchulePanel();
});

// ---- Einstellungen der Schule: gelten für alle Tafeln des Servers ----
// Die Adresse der Zentrale verwaltet das Werkzeug Schul-Apps auf dem Server;
// die Lehrkraft-Seite schickt sie ihm über die laufende Tafel.
function openSchulePanel() {
  konten.close();
  closePanel();
  closeBgPanel();
  vorlagen.close();
  status.close();
  const el = $("schulePanel");
  el.hidden = false;
  $("schuleAdresse").value = lastState?.tools?.schulapps?.status?.address || "";
  renderSchulePanel();
  if (window.matchMedia("(max-width: 700px)").matches) {
    el.style.left = "";
    el.style.top = "";
  } else {
    const a = $("boardMenuBtn").getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    el.style.left = `${Math.round(Math.min(Math.max(8, a.right - el.offsetWidth), vw - el.offsetWidth - 8))}px`;
    el.style.top = `${Math.round(Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8))}px`;
  }
  $("schuleAdresse").focus();
}
function closeSchulePanel() {
  $("schulePanel").hidden = true;
}
function renderSchulePanel() {
  if ($("schulePanel").hidden) return;
  const v = lastState?.tools?.schulapps;
  const st = v?.status || {};
  const el = $("schuleStatus");
  el.classList.toggle("fehler", !!st.error);
  if (!v) el.textContent = "";
  else if (!st.address) el.textContent = "Noch keine Zentrale eingetragen.";
  else if (st.loading) el.textContent = "Verbinde …";
  else if (st.error) el.textContent = st.error;
  else el.textContent = `Verbunden${st.name ? ` mit „${st.name}“` : ""}: ${v.apps.length} ${v.apps.length === 1 ? "App" : "Apps"} freigegeben.`;
}
$("schuleClose").addEventListener("click", closeSchulePanel);
$("schuleForm").addEventListener("submit", (e) => {
  e.preventDefault();
  conn?.action("schulapps", "address", { address: $("schuleAdresse").value });
});

// ---- Unterrichtsvorlagen und Unterrichtsverlauf (js/vorlagen.js) ----
const vorlagen = vorlagenBereich({
  api,
  token: () => sessionStorage.getItem(TOKEN_KEY) || "",
  room: () => sessionStorage.getItem(ROOM_KEY) || "",
  action: (name, data) => conn?.action("", name, data),
  toast: (...a) => alertToast(...a),
  zeigeVorschau: (p) => stage.setVorschau(p),
  beforeOpen: () => {
    closePanel();
    closeBgPanel();
    closeSchulePanel();
    konten.close();
    status.close();
  },
});

// ---- Lehrer-Konten (js/konten.js) ----
const konten = kontenBereich({
  api,
  toast: (...a) => alertToast(...a),
  beforeOpen: () => {
    closePanel();
    closeBgPanel();
    closeSchulePanel();
    vorlagen.close();
    status.close();
  },
  geaendert: (konto, ausZentrale) => {
    vorlagen.setKonto(konto);
    $("startMenuName").textContent = konto && !ausZentrale ? konto.name : "Mehr";
    $("laufendeTitel").textContent = konto ? "Meine Tafeln" : "Laufende Tafeln";
  },
});
for (const [menue, knopf, setze] of [["boardMenu", "boardMenuBtn", setBoardMenu], ["startMenu", "startMenuBtn", setStartMenu]]) {
  for (const [was, oeffne] of [["verwalten", konten.verwalten], ["pin", konten.pinAendern]]) {
    $(menue).querySelector(`[data-konto="${was}"]`).addEventListener("click", () => {
      setze(false);
      oeffne($(knopf));
    });
  }
}
konten.ersetzeStartPin($("startPinForm"), $("startPinFehler"), () => start());

// ---- Serverstatus (js/serverstatus.js): im Menü „Tafel“ und auf „Neue Tafel“ ----
const status = serverstatus({
  api,
  beforeOpen: () => {
    closePanel();
    closeBgPanel();
    closeSchulePanel();
    vorlagen.close();
    konten.close();
  },
});
$("statusStart").addEventListener("click", () => {
  setStartMenu(false);
  status.open($("startMenuBtn"));
});
$("statusBtn").addEventListener("click", () => {
  setBoardMenu(false);
  status.open($("boardMenuBtn"));
});

// ---- Bereich „Klasse“ (Schülerliste): nur auf Klick, schwebt über der Bühne ----
$("studentsIcon").append(symbol("gruppen"));
const klassenBereich = klasse($("studentsPanel"), {
  action: (tool, action, data) => conn.action(tool, action, data),
  released: (id) => isShown(id) || isForStudents(id),
  release: (id) => {
    if (!isShown(id) && !isForStudents(id)) conn.action("", "students", { tool: id, on: true });
  },
  openTool: (id) => {
    setStudentsOpen(false);
    if (isShown(id)) openPanel(id);
    else openPanel(id, "button");
  },
});
function setStudentsOpen(on) {
  $("studentsPanel").hidden = !on;
  $("toggleStudents").setAttribute("aria-expanded", String(on));
  $("toggleStudents").title = on ? "Klasse schließen" : "Klasse: Schüler, Meldungen, Mitteilungen";
}
$("toggleStudents").addEventListener("click", () => setStudentsOpen($("studentsPanel").hidden));
document.addEventListener("pointerdown", (e) => {
  if (!$("studentsPanel").hidden && !e.target.closest(".students-pop")) setStudentsOpen(false);
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("studentsPanel").hidden) {
    setStudentsOpen(false);
    $("toggleStudents").focus();
  }
});
// ---- Bedienhinweise der Bühne: auf Klick auf „?“ ----
function setHelpOpen(on) {
  $("stageHelp").hidden = !on;
  $("toggleStageHelp").setAttribute("aria-expanded", String(on));
}
$("toggleStageHelp").addEventListener("click", () => setHelpOpen($("stageHelp").hidden));
document.addEventListener("pointerdown", (e) => {
  if (!$("stageHelp").hidden && !e.target.closest(".help-pop")) setHelpOpen(false);
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("stageHelp").hidden) {
    setHelpOpen(false);
    $("toggleStageHelp").focus();
  }
});
// Früherer Einklapp-Zustand wird nicht mehr gebraucht.
localStorage.removeItem("dlb-schuelerliste-eingeklappt");

let toastTimer;
// knopf: { text, onclick } bietet dazu eine Aktion an, z. B. „Rückgängig“.
function alertToast(msg, knopf) {
  const el = $("error");
  el.replaceChildren(msg);
  if (knopf) {
    el.append(h("button", { type: "button", class: "small", onclick: () => ((el.hidden = true), knopf.onclick()) }, knopf.text));
  }
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (el.hidden = true), knopf ? 10000 : 4000);
}

// ---- Start ----
// Klassen aus der Schulapp-Zentrale: Kinder dieser Klasse kommen ohne Raumcode
// in die Tafel. Bei einer Klasse ist sie vorausgewählt.
function zeigeKlassen() {
  const klassen = konten.klassen();
  const sel = $("startKlasse");
  const vorher = sel.value;
  sel.replaceChildren(h("option", { value: "" }, "ohne Klasse"), ...klassen.map((k) => h("option", { value: k.id }, k.name)));
  sel.value = klassen.some((k) => k.id === vorher) ? vorher : klassen.length === 1 ? klassen[0].id : "";
  $("startKlasseRow").hidden = !klassen.length;
}

function showRooms() {
  setStartMenu(false);
  zeigeKlassen();
  show("rooms");
  loadRooms().catch(() => {});
  loadDisplays().catch(() => {});
  vorlagen.loadStart().catch(() => {});
}

// Aus der Schulapp-Zentrale: /lehrkraft#zentrale=<Einmal-Schlüssel>. Der
// Schlüssel verschwindet sofort aus der Adresse und gilt nur einmal.
async function zentraleAnmelden() {
  const m = location.hash.match(/zentrale=([^&]+)/);
  if (!m) return;
  history.replaceState(null, "", location.pathname + location.search);
  try {
    const { token } = await api("/api/zentrale/anmelden", { method: "POST", body: JSON.stringify({ key: decodeURIComponent(m[1]) }) });
    sessionStorage.setItem(TOKEN_KEY, token);
    sessionStorage.removeItem(ROOM_KEY);
  } catch (err) {
    $("loginError").textContent = `${err.message} Oder hier mit der PIN anmelden.`;
  }
}

async function start() {
  await zentraleAnmelden();
  if (!sessionStorage.getItem(TOKEN_KEY)) return show("login");
  try {
    if ((await konten.lade())?.startPin) return show("startPin");
  } catch {
    // Abgemeldet: api() zeigt schon die Anmeldung. Bei einem Netzausfall geht
    // es weiter, die Tafel verbindet sich dann von selbst.
    if (!sessionStorage.getItem(TOKEN_KEY)) return;
  }
  // Link „Demo-Tafel starten“ der Startseite: /lehrkraft?demo
  const demo = new URLSearchParams(location.search).has("demo");
  const room = sessionStorage.getItem(ROOM_KEY);
  if (room && !demo) return openRoom(room);
  showRooms();
  if (demo) startDemo();
}
// „localhost“ hilft auf einem anderen Rechner nicht weiter, dann bleibt es bei „/tafel“.
if (!/^(localhost|127\.|\[::1\])/.test(location.host)) $("displayUrl").textContent = `${location.host}/tafel`;
start();
