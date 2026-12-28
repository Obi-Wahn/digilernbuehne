// Lehrkraft-Ansicht: Anmeldung, Raumwahl und Steuerung der Werkzeuge.
import { abschnitt, connect, formatCode, h, normalizeCode, ToolHost } from "/js/client.js";
import { StageEditor } from "/js/buehne-editor.js";
import { stumm } from "/js/klang.js";
import { klasse } from "/js/klasse.js";
import { symbol } from "/js/symbole.js";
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
    gridOn: $("gridOn"),
    gridSize: $("gridSize"),
    arrange: $("arrange"),
  },
  () => conn,
  { onSelect: (id) => openPanel(id), onPlace: () => placePanel() },
);

// Werkzeuge, die auch ohne Tafel etwas tun (Gruppen bilden, Meldungen lesen,
// einen Namen nur für sich ziehen, Nachrichten schicken): Ein Klick in der Werkzeugleiste öffnet nur
// die Einstellungen. Im Fenster lassen sie sich auch ohne Tafel für die
// Schülergeräte freigeben.
const SETTINGS_ONLY = new Set(["gruppen", "meldungen", "nachricht", "zufall"]);

function show(section) {
  for (const id of ["login", "rooms", "control"]) $(id).hidden = id !== section;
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
    const { token } = await api("/api/login", { method: "POST", body: JSON.stringify({ pin: $("pin").value }) });
    sessionStorage.setItem(TOKEN_KEY, token);
    $("pin").value = "";
    start();
  } catch (err) {
    $("loginError").textContent = err.message;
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

// ---- Raumwahl ----
async function loadRooms() {
  const { rooms } = await api("/api/rooms");
  $("roomList").replaceChildren(
    ...(rooms.length
      ? rooms.map((r) =>
          h("li", {},
            h("button", { class: "card link", onclick: () => openRoom(r.code) },
              h("strong", {}, formatCode(r.code)),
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
  $("displayList").replaceChildren(
    ...(displays.length
      ? displays.map((d) =>
          h("li", {},
            h("button", { class: "card link primary-card", onclick: () => newBoard(d.code) },
              h("strong", {}, `Neue Tafel auf Anzeige ${d.code}`),
              h("span", {}, `wartet seit ${new Date(d.since).toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" })} Uhr`),
            ),
          ),
        )
      : [h("li", { class: "muted" }, "Gerade wartet keine Anzeige. Öffne auf dem Tafelrechner /tafel.")]),
  );
  if (!roomsOpen) {
    const room = sessionStorage.getItem(ROOM_KEY);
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
async function newBoard(display) {
  $("roomsError").textContent = "";
  try {
    const vorlage = Number($("startTemplate").value) || 0;
    const { code, hinweise } = await api("/api/rooms", { method: "POST", body: JSON.stringify(vorlage ? { vorlage } : {}) });
    if (hinweise?.length) alertToast(`Vorlage geladen, aber: ${hinweise.join("; ")}`);
    if (display) {
      try {
        await sendToDisplay(display, code);
      } catch (err) {
        alertToast(`Anzeige ${display}: ${err.message}`);
      }
    }
    openRoom(code);
  } catch (err) {
    $("roomsError").textContent = err.message;
  }
}
$("newBoard").addEventListener("click", () => newBoard(""));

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
$("refreshRooms").addEventListener("click", () => loadRooms().catch(() => {}));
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
  closeTplPanel();
  show("rooms");
  loadRooms().catch(() => {});
  loadDisplays().catch(() => {});
  loadStartTemplates().catch(() => {});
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
function openRoom(code) {
  disarmEnd();
  sessionStorage.setItem(ROOM_KEY, code);
  conn?.close();
  closePanel();
  $("toolPanelBody").replaceChildren();
  $("toolbar").replaceChildren();
  stage.reset();
  $("boardHint").hidden = true;
  lastState = null;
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
  host = new ToolHost($("toolPanelBody"), "lehrkraft", conn, { wrap: panelItem, ctx: toolExtras });
}

// Zusätzliche Fähigkeiten für die Lehrkraft-Teile der Werkzeuge.
function toolExtras(id) {
  return {
    upload: (file, opts) => uploadToolFile(id, file, opts),
    fitTile: (ratio) => fitTileTo(id, ratio),
    tile: () => tileShape(id),
    toggleFull: () => stage.toggleFull(id),
    openSchool: () => openSchulePanel(),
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
async function uploadToolFile(id, file, { art = "", name = "" } = {}) {
  const room = encodeURIComponent(sessionStorage.getItem(ROOM_KEY) || "");
  const q = new URLSearchParams();
  if (art) q.set("art", art);
  if (name) q.set("name", name);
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
const AB_ORDER = ["inhalt", "bedienen", "darstellung", "schueler"];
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

function render(st) {
  lastState = st;
  $("roomCode").textContent = formatCode(st.room.code);
  $("boardState").textContent = st.room.boardOnline ? "Tafel verbunden" : "Tafel nicht verbunden";
  $("boardState").classList.toggle("warn", !st.room.boardOnline);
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
  host.sync(ids, st.tools, infos).then(() => {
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
      ? `${name}: Einstellungen öffnen`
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

function toolbarClick(id) {
  if (isShown(id)) {
    if (stage.shown.at(-1) !== id) conn.action("", "front", { tool: id });
    openPanel(id);
  } else if (SETTINGS_ONLY.has(id)) {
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
  // .wb-vollbild: große Ansicht des Whiteboards gehört zum Fenster.
  if (e.target.closest("#toolPanel, .stage-item, #toolbar, .wb-vollbild")) return;
  closePanel();
}, true);
document.addEventListener("pointerdown", (e) => {
  if (!$("bgPanel").hidden && !e.target.closest("#bgPanel, #bgButton")) closeBgPanel();
  if (!$("boardMenu").hidden && !e.target.closest(".menu-pop")) setBoardMenu(false);
  if (!$("schulePanel").hidden && !e.target.closest("#schulePanel, #schoolBtn, #toolPanel")) closeSchulePanel();
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("boardMenu").hidden) {
    e.preventDefault();
    setBoardMenu(false);
    $("boardMenuBtn").focus();
  } else if (e.key === "Escape" && !$("schulePanel").hidden) {
    e.preventDefault();
    closeSchulePanel();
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
  closeTplPanel();
  closeSchulePanel();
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
$("schoolBtn").addEventListener("click", () => {
  setBoardMenu(false);
  openSchulePanel();
});

// ---- Einstellungen der Schule: gelten für alle Tafeln des Servers ----
// Die Adresse der Zentrale verwaltet das Werkzeug Schul-Apps auf dem Server;
// die Lehrkraft-Seite schickt sie ihm über die laufende Tafel.
function openSchulePanel() {
  closePanel();
  closeBgPanel();
  closeTplPanel();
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

// ---- Unterrichtsvorlagen ----
// Den Aufbau einer Tafel (Werkzeuge, Anordnung, Hintergrund, Einstellungen)
// unter einem Namen speichern und später laden. Nichts von Schülern.

function fmtDate(ms) {
  return new Date(ms).toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" });
}

function toolSummary(t) {
  return t.toolNames.length ? t.toolNames.join(", ") : "keine Werkzeuge auf der Tafel";
}

// Auswahl beim Anlegen einer neuen Tafel.
async function loadStartTemplates() {
  const { vorlagen } = await api("/api/vorlagen");
  const sel = $("startTemplate");
  const before = sel.value;
  sel.replaceChildren(
    h("option", { value: "" }, "ohne Vorlage (leere Tafel)"),
    ...vorlagen.map((t) => h("option", { value: String(t.id) }, t.name)),
  );
  if (vorlagen.some((t) => String(t.id) === before)) sel.value = before;
  $("startTemplateRow").hidden = vorlagen.length === 0;
}

let tplArmed = null; // { id, art, timer }: zweiter Klick bestätigt Laden/Löschen
function disarmTpl() {
  if (tplArmed) clearTimeout(tplArmed.timer);
  tplArmed = null;
}
function armed(id, art) {
  return tplArmed?.id === id && tplArmed.art === art;
}
function arm(id, art) {
  disarmTpl();
  tplArmed = { id, art, timer: setTimeout(() => { disarmTpl(); renderTplList(); }, 4000) };
  renderTplList();
}

let tplCache = [];
let tplRename = 0; // ID der Vorlage, die gerade umbenannt wird
async function loadTplList() {
  const { vorlagen } = await api("/api/vorlagen");
  tplCache = vorlagen;
  renderTplList();
}

function renderTplList() {
  const boardHasTools = (lastState?.room.shown || []).length > 0;
  $("tplList").replaceChildren(
    ...(tplCache.length
      ? tplCache.map((t) => {
          if (tplRename === t.id) {
            const input = h("input", { value: t.name, maxlength: "60", "aria-label": "Neuer Name" });
            const form = h("form", { class: "row tpl-rename", onsubmit: async (e) => {
              e.preventDefault();
              try {
                await api(`/api/vorlagen/${t.id}/name`, { method: "PUT", body: JSON.stringify({ name: input.value }) });
                tplRename = 0;
                await loadTplList();
              } catch (err) {
                $("tplError").textContent = err.message;
              }
            } },
              input,
              h("button", { class: "small primary", type: "submit" }, "OK"),
              h("button", { class: "small ghost", type: "button", onclick: () => { tplRename = 0; renderTplList(); } }, "Abbrechen"),
            );
            queueMicrotask(() => { input.focus(); input.select(); });
            return h("li", {}, form);
          }
          const loadArmed = armed(t.id, "laden");
          const delArmed = armed(t.id, "loeschen");
          return h("li", { class: "tpl-item" },
            h("div", { class: "tpl-info" },
              h("strong", {}, t.name),
              h("span", { class: "small-text muted" }, `${toolSummary(t)} · ${fmtDate(t.updated)}`),
            ),
            h("div", { class: "tpl-actions" },
              h("button", {
                class: `small primary${loadArmed ? " armed" : ""}`, type: "button",
                title: "Aufbau dieser Vorlage auf die Tafel bringen",
                onclick: () => (boardHasTools && !loadArmed ? arm(t.id, "laden") : applyTemplate(t)),
              }, loadArmed ? "Tafel ersetzen?" : "Laden"),
              h("button", { class: "small ghost", type: "button", title: "Umbenennen",
                onclick: () => { disarmTpl(); tplRename = t.id; renderTplList(); } }, "Umbenennen"),
              h("button", { class: "small ghost", type: "button", title: "Als Datei herunterladen, z. B. für einen anderen Server",
                onclick: () => downloadTemplate(t) }, "Datei"),
              h("button", { class: `small danger${delArmed ? " armed" : ""}`, type: "button",
                onclick: () => (delArmed ? deleteTemplate(t) : arm(t.id, "loeschen")) },
                delArmed ? "Wirklich löschen?" : "Löschen"),
            ),
          );
        })
      : [h("li", { class: "muted small-text" }, "Noch keine Vorlage gespeichert.")]),
  );
}

async function applyTemplate(t) {
  disarmTpl();
  $("tplError").textContent = "";
  try {
    const { hinweise } = await api(`/api/vorlagen/${t.id}/laden`, {
      method: "POST", body: JSON.stringify({ room: sessionStorage.getItem(ROOM_KEY) || "" }),
    });
    closeTplPanel();
    alertToast(hinweise.length ? `„${t.name}“ geladen, aber: ${hinweise.join("; ")}` : `Vorlage „${t.name}“ geladen.`);
  } catch (err) {
    $("tplError").textContent = err.message;
    renderTplList();
  }
}

async function deleteTemplate(t) {
  disarmTpl();
  try {
    await api(`/api/vorlagen/${t.id}`, { method: "DELETE" });
  } catch (err) {
    $("tplError").textContent = err.message;
  }
  loadTplList().catch(() => {});
}

async function downloadTemplate(t) {
  $("tplError").textContent = "";
  try {
    const res = await fetch(`/api/vorlagen/${t.id}/datei`, {
      headers: { Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}` },
    });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || "Herunterladen fehlgeschlagen");
    const url = URL.createObjectURL(await res.blob());
    const a = h("a", { href: url, download: `${t.name.replace(/[\\/:*?"<>|]/g, "-")}.dlb-vorlage.json` });
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  } catch (err) {
    $("tplError").textContent = err.message;
  }
}

async function saveTemplate(replace) {
  $("tplError").textContent = "";
  try {
    const t = await api("/api/vorlagen", {
      method: "POST",
      body: JSON.stringify({ room: sessionStorage.getItem(ROOM_KEY) || "", name: $("tplName").value, replace }),
    });
    $("tplReplaceRow").hidden = true;
    $("tplName").value = "";
    alertToast(`Vorlage „${t.name}“ gespeichert.`);
    await loadTplList();
  } catch (err) {
    if (/schon eine Vorlage/.test(err.message)) {
      $("tplReplaceRow").hidden = false;
      $("tplReplace").focus();
    } else {
      $("tplError").textContent = err.message;
    }
  }
}
$("tplSave").addEventListener("submit", (e) => {
  e.preventDefault();
  saveTemplate(false);
});
$("tplReplace").addEventListener("click", () => saveTemplate(true));
$("tplName").addEventListener("input", () => ($("tplReplaceRow").hidden = true));

$("tplFile").addEventListener("change", async (e) => {
  const file = e.target.files?.[0];
  e.target.value = "";
  if (!file) return;
  $("tplError").textContent = "";
  try {
    const res = await fetch("/api/vorlagen/import", {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}` },
      body: file,
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body.error || "Einlesen fehlgeschlagen");
    alertToast(`Vorlage „${body.name}“ übernommen.`);
    await loadTplList();
  } catch (err) {
    $("tplError").textContent = err.message;
  }
});

function openTplPanel() {
  closePanel();
  closeBgPanel();
  closeSchulePanel();
  const el = $("tplPanel");
  el.hidden = false;
  $("tplButton").setAttribute("aria-expanded", "true");
  $("tplError").textContent = "";
  $("tplReplaceRow").hidden = true;
  tplRename = 0;
  renderTplList();
  loadTplList().catch((err) => ($("tplError").textContent = err.message));
  const a = $("tplButton").getBoundingClientRect();
  const vw = document.documentElement.clientWidth;
  if (window.matchMedia("(max-width: 700px)").matches) {
    el.style.left = "";
    el.style.top = "";
    return;
  }
  el.style.left = `${Math.round(Math.min(Math.max(8, a.left), vw - el.offsetWidth - 8))}px`;
  el.style.top = `${Math.round(Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8))}px`;
}

function closeTplPanel() {
  $("tplPanel").hidden = true;
  $("tplButton").setAttribute("aria-expanded", "false");
  disarmTpl();
}
$("tplButton").addEventListener("click", () => ($("tplPanel").hidden ? openTplPanel() : closeTplPanel()));
document.addEventListener("pointerdown", (e) => {
  if (!$("tplPanel").hidden && !e.target.closest("#tplPanel, #tplButton")) closeTplPanel();
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("tplPanel").hidden) {
    closeTplPanel();
    $("tplButton").focus();
  }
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
function alertToast(msg) {
  const el = $("error");
  el.textContent = msg;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (el.hidden = true), 4000);
}

// ---- Start ----
function start() {
  if (!sessionStorage.getItem(TOKEN_KEY)) return show("login");
  const room = sessionStorage.getItem(ROOM_KEY);
  if (room) return openRoom(room);
  show("rooms");
  loadRooms().catch(() => {});
  loadDisplays().catch(() => {});
  loadStartTemplates().catch(() => {});
}
start();
