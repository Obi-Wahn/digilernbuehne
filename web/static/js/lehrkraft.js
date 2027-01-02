// Lehrkraft-Ansicht: Anmeldung, Raumwahl und Steuerung der Werkzeuge.
import { abschnitt, connect, formatCode, h, normalizeCode, ToolHost } from "/js/client.js";
import { StageEditor } from "/js/buehne-editor.js";
import { stumm } from "/js/klang.js";
import { klasse } from "/js/klasse.js";
import { kontenBereich } from "/js/konten.js";
import { serverstatus } from "/js/serverstatus.js";
import { teamBereich } from "/js/team.js";
import { symbol } from "/js/symbole.js";
import { vorlagenBereich } from "/js/vorlagen.js";
import { BG_COLORS, BG_MOTIF_GROUPS, BG_PATTERNS, BOARD_SCHEMES, BOARD_THEMES, TILE_COLORS, snapRect } from "/js/buehne.js";
import { klasseUnten } from "/js/klasse-unten.js";
import { meldungenListe } from "/js/meldungen-liste.js";
import "/js/farbschema.js";

// Die Vorschau der Bühne zeigt die Tafel-Ansicht der Werkzeuge; Töne gehören
// aber nur auf die Tafel.
stumm();

const TOKEN_KEY = "dlb-token";
const ROOM_KEY = "dlb-lehrkraft-raum";
const $ = (id) => document.getElementById(id);

// Aufklappmenüs und ihre Knöpfe
const MENUES = {
  boardMenu: "boardMenuBtn", startMenu: "startMenuBtn",
  vorlagenMenu: "vorlagenMenuBtn", gestaltenMenu: "gestaltenMenuBtn", phaseMenu: "phaseNow",
};

let conn = null;
let host = null;
let lastState = null;
let geraet = ""; // Kennung dieser Verbindung, damit eigene Aktionen keinen Hinweis auslösen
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
    onPick: (id) => pickTile(id),
    onSettings: (id) => openPanel(id),
    onMenu: (id, knopf) => openTileMenu(id, knopf),
    istFest: (id) => istFest(id),
    onFest: (id) => setFest(id, !istFest(id)),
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
  team.close();
  for (const id of ["login", "startPin", "rooms", "control"]) $(id).hidden = id !== section;
  closeTileMenu();
  closeAllTools();
  if (section !== "control") for (const id in MENUES) setMenue(id, false);
  if (section === "login") {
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
    headers: { "Content-Type": "application/json", Authorization: `Bearer ${sessionStorage.getItem(TOKEN_KEY) || ""}`, "X-Geraet": geraet },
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
                r.klasse ? h("span", { class: "pill" }, r.klasse) : null,
                r.von ? h("span", { class: "pill" }, `von ${r.von}`) : null),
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
    btn.textContent = team.eigene() ? "Wirklich beenden?" : "Wirklich aufhören?";
    btn.classList.add("armed");
    endArmed = setTimeout(disarmEnd, 4000);
    return;
  }
  disarmEnd();
  try {
    if (team.eigene()) await api(`/api/rooms/${encodeURIComponent(sessionStorage.getItem(ROOM_KEY) || "")}`, { method: "DELETE" });
    else await team.aufhoeren();
  } catch (err) {
    alertToast(err.message);
  }
});
function disarmEnd() {
  clearTimeout(endArmed);
  endArmed = null;
  $("endBoard").textContent = team.eigene() ? "Tafel beenden" : "Nicht mehr mitsteuern";
  $("endBoard").classList.remove("armed");
}

// ---- Steuerung ----
let demoHintClosed = false;
$("demoHintClose").addEventListener("click", () => {
  demoHintClosed = true;
  $("demoHint").hidden = true;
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
  team.update(null);
  show("control");
  conn = connect(
    () => ({ role: "lehrkraft", room: sessionStorage.getItem(ROOM_KEY), token: sessionStorage.getItem(TOKEN_KEY) || "" }),
    {
      onWelcome(msg) {
        geraet = msg.clientId;
        $("roomCode").textContent = formatCode(msg.room);
        $("hintCode").textContent = msg.room;
        $("boardUrl").textContent = msg.boardUrl;
        // Auf demselben Gerät reicht die relative Adresse.
        $("openHere").href = `/tafel?raum=${encodeURIComponent(msg.room)}`;
        $("demoJoin").href = `/schueler?raum=${encodeURIComponent(msg.room)}`;
      },
      onState: render,
      onNotice: (text) => alertToast(text),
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
    toast: (...a) => alertToast(...a),
    openSchool: () => {
      const ich = konten.konto();
      if (ich && !ich.verwaltung) alertToast("Die Adresse der Zentrale ändert nur die Verwaltung.");
      else openSchulePanel();
    },
    // Alle Schüler mit Meldung und Ort, für das Fenster „Meldungen“.
    meldungenListe: () => meldungenListe({
      ...klassenZugriff,
      action: (tool, action, data) => conn.action(tool, action, data, stand),
      state: () => lastState,
    }),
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
  team.update(st.room.team);
  if (!endArmed) disarmEnd();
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

  raeumeFest(st);
  renderToolbar(st);
  if (tileMenuFor && !st.room.shown.includes(tileMenuFor)) closeTileMenu();
  stage.update(st);
  klassenBereich.update(st);
  untenBereich.update(st); // nach der Bühne, denn er richtet sich nach ihrer Höhe
  if (!$("bgPanel").hidden) renderBgPanel();
  renderSchulePanel();

  const infos = Object.fromEntries((st.available ?? []).map((i) => [i.id, i]));
  const ids = (st.available ?? []).map((i) => i.id);
  host.sync(ids, st.tools, infos, st.stands).then(() => {
    if (panel.id) showPanelItem(panel.id);
  });

  // Gerade auf die Tafel gelegt: auswählen, sobald es auf der Bühne liegt.
  // Kam das aus dem offenen Fenster („Auf der Tafel zeigen“), bleibt es offen.
  if (pendingPick && stage.shown.includes(pendingPick)) {
    const id = pendingPick;
    pendingPick = null;
    if (panel.id === id) openPanel(id);
    else pickTile(id);
  } else if (panel.id && !isShown(panel.id) && panel.anchor === "item") {
    // Von der Tafel genommen: Werkzeuge mit Lehrkraft-Aufgaben bleiben offen.
    if (SETTINGS_ONLY.has(panel.id)) openPanel(panel.id, "button");
    else closePanel();
  } else {
    updatePanelHead();
  }
}

const isShown = (id) => !!lastState?.room.shown.includes(id);
const isForStudents = (id) => !!lastState?.room.forStudents?.includes(id);

// ---- Werkzeugleiste ----
let pendingPick = null;

function renderToolbar(st) {
  const bar = $("toolbar");
  const available = st.available ?? [];
  // Favoriten zuerst, dahinter alle übrigen; zu sehen sind Favoriten und was
  // auf der Tafel liegt oder für Schülergeräte freigegeben ist.
  const order = geordnet(available);
  const key = order.map((i) => i.id).join();
  if (bar.dataset.order !== key || bar.children.length !== order.length) {
    bar.dataset.order = key;
    bar.replaceChildren(...order.map((info) => toolButton(info)));
    renderAllTools(available);
  }
  for (const btn of document.querySelectorAll("#toolbar [data-tool], #allToolsList .tool-btn")) {
    const id = btn.dataset.tool;
    const on = st.room.shown.includes(id);
    btn.classList.toggle("students", !on && isForStudents(id));
    const name = available.find((i) => i.id === id)?.name ?? id;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-pressed", String(on));
    btn.title = on ? `${name}: liegt auf der Tafel, Kachel auswählen`
      : SETTINGS_ONLY.has(id) ? `${name}: Klick öffnet die Einstellungen, Doppelklick legt es auf die Tafel`
      : `${name} auf die Tafel legen`;
  }
  markToolbar();
  zeigeLeiste();
}

// ---- Favoriten: welche Werkzeuge immer in der Leiste stehen (nur dieses Gerät) ----
const FAV_KEY = "dlb-favoriten";
const LEISTE_KEY = "dlb-leiste-zu";
const FAV_START = ["aufgabe", "timer", "abstimmung", "wortwolke", "arbeitsform", "whiteboard", "bild"];
const TOOL_GROUPS = [
  ["Zeigen und Erklären", ["aufgabe", "whiteboard", "bild", "links", "schulapps"]],
  ["Mitmachen", ["abstimmung", "wortwolke", "zufall", "wuerfel"]],
  ["Zeit und Arbeitsweise", ["timer", "uhr", "arbeitsform"]],
  ["Klasse", ["beitreten", "meldungen", "nachricht", "gruppen", "sitzplan"]],
];
let favoriten = FAV_START;
try {
  const f = JSON.parse(localStorage.getItem(FAV_KEY));
  if (Array.isArray(f)) favoriten = f;
} catch {}

function geordnet(available) {
  const rang = (i) => (favoriten.includes(i.id) ? favoriten.indexOf(i.id) : favoriten.length);
  return [...available].sort((a, b) => rang(a) - rang(b));
}

function setFavorit(id, on) {
  favoriten = favoriten.filter((f) => f !== id);
  if (on) favoriten.push(id);
  localStorage.setItem(FAV_KEY, JSON.stringify(favoriten));
  renderToolbar(lastState);
  $("allToolsList").querySelector(`[data-stern="${CSS.escape(id)}"]`)?.focus();
}

/** Hebt das Werkzeug hervor, das ausgewählt ist oder dessen Fenster offen ist. */
function markToolbar() {
  const id = panel.id ?? stage.selected;
  for (const btn of document.querySelectorAll("#toolbar [data-tool], #allToolsList .tool-btn")) btn.classList.toggle("open", btn.dataset.tool === id);
}

/** Blendet die Knöpfe ein, die gerade in die Leiste gehören. */
function zeigeLeiste() {
  const zu = localStorage.getItem(LEISTE_KEY) === "1";
  const bar = $("toolbar");
  let n = 0;
  for (const btn of bar.children) {
    const id = btn.dataset.tool;
    btn.hidden = !(favoriten.includes(id) || isShown(id) || isForStudents(id));
    if (!btn.hidden) n++;
  }
  $("leiste").classList.toggle("zu", zu);
  // Passen nicht alle untereinander, stehen sie in zwei Spalten.
  const platz = window.innerHeight - $("leiste").getBoundingClientRect().top - window.scrollY;
  bar.classList.toggle("zwei", (n + 1) * 62 + 40 > platz);
  $("leisteBtn").setAttribute("aria-expanded", String(!zu));
  $("leisteBtn").title = zu ? "Werkzeuge zeigen" : "Werkzeuge einklappen";
  $("leisteBtn").setAttribute("aria-label", $("leisteBtn").title);
  $("leisteBtn").textContent = zu ? "›" : "‹ einklappen";
}
$("leisteBtn").addEventListener("click", () => {
  localStorage.setItem(LEISTE_KEY, localStorage.getItem(LEISTE_KEY) === "1" ? "0" : "1");
  closeAllTools();
  zeigeLeiste();
});
window.addEventListener("resize", zeigeLeiste);

// ---- Fenster „Alle Werkzeuge“ ----
$("allToolsBtn").querySelector(".alle-punkte").append(symbol("mehr"));

function renderAllTools(available) {
  const info = new Map(available.map((i) => [i.id, i]));
  const bekannt = new Set(TOOL_GROUPS.flatMap(([, ids]) => ids));
  const gruppen = [...TOOL_GROUPS, ["Weitere", available.map((i) => i.id).filter((id) => !bekannt.has(id))]];
  $("allToolsList").replaceChildren(...gruppen.flatMap(([titel, ids]) => {
    const da = ids.filter((id) => info.has(id));
    if (!da.length) return [];
    return [
      h("h3", {}, titel),
      h("div", { class: "alle-gruppe" }, ...da.map((id) => {
        const fav = favoriten.includes(id);
        return h("div", { class: "alle-zelle" },
          toolButton(info.get(id)),
          h("button", {
            type: "button", class: "stern", "data-stern": id, "aria-pressed": String(fav),
            "aria-label": `${info.get(id).name} immer in der Leiste`, title: fav ? "Aus der Leiste nehmen" : "Immer in der Leiste zeigen",
            onclick: () => setFavorit(id, !fav),
          }, symbol("stern")),
          // Vorbereiten, bevor die Klasse es sieht: öffnet nur das Fenster.
          h("button", {
            type: "button", class: "small alle-einst", "aria-label": `${info.get(id).name} einstellen`,
            onclick: () => {
              closeAllTools();
              openPanel(id);
            },
          }, symbol("regler"), "Einstellen"),
        );
      })),
    ];
  }));
}

let allToolsTimer = 0;
function openAllTools() {
  clearTimeout(allToolsTimer);
  closePanel();
  const el = $("allTools");
  el.classList.remove("weg");
  el.hidden = false;
  $("allToolsBtn").setAttribute("aria-expanded", "true");
  if (NARROW.matches) {
    el.style.left = el.style.top = "";
    return;
  }
  const a = $("leiste").getBoundingClientRect();
  el.style.left = `${Math.round(a.right + 8)}px`;
  el.style.top = `${Math.round(Math.max(8, Math.min(a.top, window.innerHeight - el.offsetHeight - 8)))}px`;
}
function closeAllTools() {
  clearTimeout(allToolsTimer);
  $("allTools").hidden = true;
  $("allToolsBtn").setAttribute("aria-expanded", "false");
}
// Nach der Wahl ist das Fenster sofort unsichtbar, fängt aber noch kurz
// Klicks ab: Der zweite Klick eines Doppelklicks soll nicht auf der Bühne landen.
function hideAllToolsSoon() {
  if ($("allTools").hidden) return;
  $("allTools").classList.add("weg");
  clearTimeout(allToolsTimer);
  allToolsTimer = setTimeout(closeAllTools, DOUBLE_CLICK_MS);
}
$("allToolsBtn").addEventListener("click", () => ($("allTools").hidden ? openAllTools() : closeAllTools()));

// ---- Kachel-Menü (⋮) und Festhalten ----
// Festgehaltene Kacheln lassen sich auf der Bühne nicht verschieben. Das ist
// nur ein Schutz vor Versehen, deshalb merkt es sich der Browser je Tafel und Phase.
const FEST_KEY = "dlb-fest";
let fest = new Set();
try {
  fest = new Set(JSON.parse(sessionStorage.getItem(FEST_KEY) || "[]"));
} catch {}
const festVor = () => `${sessionStorage.getItem(ROOM_KEY)}:${lastState?.room.flow?.current ?? 0}:`;
const istFest = (id) => fest.has(festVor() + id);
function setFest(id, on) {
  if (on) fest.add(festVor() + id);
  else fest.delete(festVor() + id);
  sessionStorage.setItem(FEST_KEY, JSON.stringify([...fest]));
  stage.renderItems();
}
// Was nicht mehr auf der Tafel liegt, ist beim nächsten Mal wieder frei.
function raeumeFest(st) {
  const weg = [...fest].filter((k) => k.startsWith(festVor()) && !st.room.shown.includes(k.slice(festVor().length)));
  if (!weg.length) return;
  for (const k of weg) fest.delete(k);
  sessionStorage.setItem(FEST_KEY, JSON.stringify([...fest]));
}

let tileMenuFor = null;
function openTileMenu(id, knopf) {
  if (tileMenuFor === id) return closeTileMenu();
  closePanel();
  pickTile(id);
  tileMenuFor = id;
  const el = $("tileMenu");
  const zu = istFest(id);
  const eintrag = (art, text, taste, tun, disabled = false) =>
    h("button", { type: "button", role: "menuitem", disabled, onclick: () => (closeTileMenu({ focus: true }), tun()) },
      symbol(art), h("span", {}, text), h("kbd", {}, taste));
  el.replaceChildren(
    eintrag("regler", "Einstellungen", "Leertaste", () => openPanel(id)),
    eintrag("ganz", stage.istGanz(id) && stage.before.has(id) ? "Vorherige Größe" : "Ganze Bühne", "Enter", () => stage.toggleFull(id), zu),
    eintrag("schloss", zu ? "Lösen" : "Festhalten", "F", () => setFest(id, !zu)),
    h("hr"),
    eintrag("weg", "Von der Tafel nehmen", "Entf", () => stage.send("hide", { tool: id })),
  );
  el.hidden = false;
  const a = knopf.getBoundingClientRect();
  const vw = document.documentElement.clientWidth;
  el.style.left = `${Math.round(Math.max(8, Math.min(a.left, vw - el.offsetWidth - 8)))}px`;
  el.style.top = `${Math.round(Math.max(8, Math.min(a.bottom + 6, window.innerHeight - el.offsetHeight - 8)))}px`;
  el.querySelector("button").focus({ preventScroll: true });
}
function closeTileMenu({ focus = false } = {}) {
  const id = tileMenuFor;
  tileMenuFor = null;
  $("tileMenu").hidden = true;
  if (focus && id) stage.itemEl(id)?.focus({ preventScroll: true });
}
$("tileMenu").addEventListener("keydown", (e) => {
  const schritt = { ArrowDown: 1, ArrowUp: -1 }[e.key];
  if (!schritt) return;
  e.preventDefault();
  const alle = [...$("tileMenu").querySelectorAll("button:not(:disabled)")];
  alle[(alle.indexOf(document.activeElement) + schritt + alle.length) % alle.length].focus();
});
window.addEventListener("scroll", () => closeTileMenu(), { passive: true });
window.addEventListener("resize", () => closeTileMenu());

function toolButton(info) {
  const btn = h("button", {
    type: "button", class: "tool-btn", "data-tool": info.id,
    onclick: () => {
      // Nach dem Draufziehen kommt noch ein click: den ignorieren.
      if (btn._dragged) btn._dragged = false;
      else toolbarClick(info.id);
    },
  }, symbol(info.id), h("span", {}, info.name));
  // Zeigt an, dass ein Klick das Fenster öffnet, solange es nicht auf der Tafel liegt.
  if (SETTINGS_ONLY.has(info.id)) btn.append(h("span", { class: "tool-einst", "aria-hidden": "true" }, symbol("regler")));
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
      hideAllToolsSoon();
      clearTimeout(allToolsTimer); // erst nach dem Ziehen entfernen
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
    closeAllTools();
    btn._dragged = true;
    setTimeout(() => (btn._dragged = false), 0);
    if (!target) return;
    if (isShown(id)) {
      if (!istFest(id)) conn.action("", "move", { tool: id, ...target });
      pickTile(id);
    } else {
      pendingPick = id;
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
  hideAllToolsSoon();
  if (isShown(id)) {
    if (stage.shown.at(-1) !== id) conn.action("", "front", { tool: id });
    pickTile(id);
  } else if (SETTINGS_ONLY.has(id) && !double) {
    if (panel.id === id) closePanel();
    else openPanel(id, "button");
  } else {
    closePanel();
    pendingPick = id;
    conn.action("", "show", { tool: id });
  }
}

/**
 * Wählt eine Kachel nur aus: Rahmen und kleine Leiste erscheinen, die Bühne
 * bleibt frei. Das Fenster eines anderen Werkzeugs geht dabei zu.
 */
function pickTile(id) {
  if (panel.id !== id) closePanel();
  stage.select(id);
  markToolbar();
}

// ---- Einstellungsfenster am rechten Rand ----
// anchor: "item" = das Werkzeug liegt auf der Bühne, "button" = nur in der Leiste.
const panel = { id: null, anchor: "item" };

function openPanel(id, anchor = isShown(id) ? "item" : "button") {
  const wechsel = panel.id !== id;
  panel.id = id;
  panel.anchor = anchor;
  $("toolPanel").hidden = false;
  showPanelItem(id);
  updatePanelHead();
  stage.select(anchor === "item" ? id : null);
  markToolbar();
  placePanel();
  if (wechsel) $("toolPanel").scrollTop = 0;
}

function closePanel({ focus = false } = {}) {
  const id = panel.id;
  if (!id) return;
  panel.id = null;
  pendingPick = null;
  $("toolPanel").hidden = true;
  stage.select(null);
  markToolbar();
  if (focus) {
    const target = (isShown(id) && stage.itemEl(id)) || $("toolbar").querySelector(`[data-tool="${CSS.escape(id)}"]:not([hidden])`) || $("allToolsBtn");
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
  // „Auf Schülergeräten zeigen, auch ohne Tafel“ gehört zu „Schülergeräte“.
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
    // Das Fenster bleibt offen, damit sich der Schalter gleich zurücknehmen lässt.
    panel.anchor = "button";
    pendingPick = null;
    conn.action("", "hide", { tool: id });
  } else {
    pendingPick = id;
    conn.action("", "show", { tool: id });
  }
});
$("toolPanelInfo").addEventListener("click", () => {
  const desc = $("toolPanelDesc");
  desc.hidden = !desc.hidden;
  $("toolPanelInfo").setAttribute("aria-expanded", String(!desc.hidden));
  // Die Beschreibung steht ganz oben unter dem Kopf; wer weiter unten tippt, sähe sie sonst nicht.
  if (!desc.hidden) $("toolPanel").scrollTop = 0;
});
$("toolPanelClose").addEventListener("click", () => closePanel({ focus: true }));

// Klick ins Leere schließt; Klicks aufs Fenster, auf Werkzeuge der Bühne und
// auf die Werkzeugleiste nicht (die entscheiden selbst).
document.addEventListener("pointerdown", (e) => {
  if (!panel.id) return;
  // .wb-vollbild, .sp-gross: große Ansichten von Whiteboard und Sitzplan gehören zum Fenster.
  if (e.target.closest("#toolPanel, .stage-item, #toolbar, #allTools, .wb-vollbild, .sp-gross, .sp-dialog")) return;
  closePanel();
}, true);
// Klick neben die Kacheln hebt die Auswahl auf.
document.addEventListener("pointerdown", (e) => {
  if (panel.id || !stage.selected || e.target.closest(".stage-item, #toolbar, #allTools, #tileMenu")) return;
  stage.select(null);
  markToolbar();
}, true);
document.addEventListener("pointerdown", (e) => {
  if (!$("bgPanel").hidden && !e.target.closest("#bgPanel, #bgButton")) closeBgPanel();
  for (const [id, knopf] of Object.entries(MENUES)) {
    if (!$(id).hidden && !$(id).contains(e.target) && !$(knopf).contains(e.target)) setMenue(id, false);
  }
  if (!$("allTools").hidden && !e.target.closest("#allTools, #allToolsBtn")) closeAllTools();
  if (tileMenuFor && !e.target.closest("#tileMenu, .stage-mehr")) closeTileMenu();
  if (!$("schulePanel").hidden && !e.target.closest("#schulePanel, #schoolBtn, #toolPanel")) closeSchulePanel();
}, true);
document.addEventListener("keydown", (e) => {
  const menue = e.key === "Escape" && Object.keys(MENUES).find((id) => !$(id).hidden);
  if (menue) {
    e.preventDefault();
    setMenue(menue, false);
    $(MENUES[menue]).focus();
  } else if (e.key === "Escape" && tileMenuFor) {
    e.preventDefault();
    closeTileMenu({ focus: true });
  } else if (e.key === "Escape" && !$("allTools").hidden) {
    e.preventDefault();
    closeAllTools();
    $("allToolsBtn").focus();
  } else if (e.key === "Escape" && !$("schulePanel").hidden) {
    e.preventDefault();
    closeSchulePanel();
  } else if (e.key === "Escape" && status.isOpen()) {
    e.preventDefault();
    status.close({ focus: true });
  } else if (e.key === "Escape" && !$("bgPanel").hidden) {
    e.preventDefault();
    closeBgPanel();
    $("gestaltenMenuBtn").focus();
  } else if (e.key === "Escape" && panel.id) {
    e.preventDefault();
    closePanel({ focus: true });
  } else if (e.key === "Escape" && stage.selected && $("studentsPanel").hidden && $("stageHelp").hidden) {
    stage.select(null);
    markToolbar();
  }
});
window.addEventListener("resize", () => placePanel());
// Die Kopfzeile wird höher oder niedriger, wenn sie umbricht.
new ResizeObserver(() => placePanel()).observe(document.querySelector("#control > .topbar"));
window.addEventListener("scroll", () => placePanel(), { passive: true });

const NARROW = window.matchMedia("(max-width: 700px)");
NARROW.addEventListener("change", () => placePanel());

/**
 * Das Fenster steht immer am selben Platz: rechts, von der Kopfzeile bis
 * unten. Auf schmalen Bildschirmen ist es eine Leiste am unteren Rand (nur CSS).
 */
function placePanel() {
  const el = $("toolPanel");
  if (!panel.id || el.hidden) return;
  const unten = document.querySelector("#control > .topbar").getBoundingClientRect().bottom;
  el.style.top = NARROW.matches ? "" : `${Math.max(0, Math.round(unten))}px`;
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
  const a = $("gestaltenMenuBtn").getBoundingClientRect();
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

// ---- Menüs der Kopfzeile (und „Mehr“ auf der Seite „Neue Tafel“) ----
function setMenue(id, on) {
  const knopf = $(MENUES[id]);
  $(id).hidden = !on;
  knopf.setAttribute("aria-expanded", String(on));
  if (id === "boardMenu" && !on) disarmEnd();
  if (!on) return;
  // Auf schmalen Geräten steht der Knopf oft links: nicht aus dem Bildschirm ragen.
  $(id).style.right = "";
  const links = $(id).getBoundingClientRect().left;
  if (links < 8) $(id).style.right = `${Math.round(links - 8)}px`;
}
const setBoardMenu = (on) => setMenue("boardMenu", on);
const setStartMenu = (on) => setMenue("startMenu", on);
for (const [id, knopf] of Object.entries(MENUES)) $(knopf).addEventListener("click", () => setMenue(id, $(id).hidden));
// Eine Wahl schließt das Menü; Raster und Rastergröße lassen es offen.
for (const id of ["vorlagenMenu", "gestaltenMenu", "phaseMenu"]) {
  $(id).addEventListener("click", (e) => {
    if (!e.target.closest("button")) return;
    setMenue(id, false);
    if (id === "phaseMenu") $(MENUES[id]).focus();
  });
}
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

// ---- Team-Teaching (js/team.js): andere Lehrkräfte einladen ----
const team = teamBereich({
  api,
  konto: () => konten.konto(),
  room: () => sessionStorage.getItem(ROOM_KEY) || "",
  beforeOpen: () => {
    closePanel();
    closeBgPanel();
    closeSchulePanel();
    vorlagen.close();
    konten.close();
    status.close();
  },
});
$("inviteBtn").addEventListener("click", () => {
  setBoardMenu(false);
  team.open($("boardMenuBtn"));
});

// ---- Serverstatus (js/serverstatus.js): im Menü der Kopfzeile und auf „Neue Tafel“ ----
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
const klassenZugriff = {
  action: (tool, action, data) => conn.action(tool, action, data),
  released: (id) => isShown(id) || isForStudents(id),
  release: (id) => {
    if (!isShown(id) && !isForStudents(id)) conn.action("", "students", { tool: id, on: true });
  },
  openTool: (id) => {
    setStudentsOpen(false);
    openPanel(id);
  },
};
const klassenBereich = klasse($("studentsPanel"), klassenZugriff);
const untenBereich = klasseUnten($("klasseUnten"), $("stage"), klassenZugriff);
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
// ---- Bedienhinweise der Bühne: im Menü rechts oben ----
function setHelpOpen(on) {
  $("stageHelp").hidden = !on;
}
$("toggleStageHelp").addEventListener("click", () => {
  setBoardMenu(false);
  setHelpOpen(true);
});
document.addEventListener("pointerdown", (e) => {
  if (!$("stageHelp").hidden && !e.target.closest("#stageHelp")) setHelpOpen(false);
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !$("stageHelp").hidden) {
    setHelpOpen(false);
    $("boardMenuBtn").focus();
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
