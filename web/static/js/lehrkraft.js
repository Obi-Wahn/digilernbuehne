// Lehrkraft-Ansicht: Anmeldung, Raumwahl und Steuerung der Werkzeuge.
import { connect, h, ToolHost } from "/js/client.js";
import { StageEditor } from "/js/buehne-editor.js";
import { stumm } from "/js/klang.js";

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
    mode: $("layoutMode"),
  },
  () => conn,
);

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
              h("strong", {}, r.code),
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
    const { code } = await api("/api/rooms", { method: "POST" });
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
  const code = $("codeInput").value.trim().toUpperCase();
  if (code) openRoom(code);
});
$("switchRoom").addEventListener("click", () => {
  conn?.close();
  conn = null;
  sessionStorage.removeItem(ROOM_KEY);
  show("rooms");
  loadRooms().catch(() => {});
  loadDisplays().catch(() => {});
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
  $("toolCards").replaceChildren();
  stage.reset();
  $("boardHint").hidden = true;
  lastState = null;
  show("control");
  conn = connect(
    () => ({ role: "lehrkraft", room: sessionStorage.getItem(ROOM_KEY), token: sessionStorage.getItem(TOKEN_KEY) || "" }),
    {
      onWelcome(msg) {
        $("roomCode").textContent = msg.room;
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
  host = new ToolHost($("toolCards"), "lehrkraft", conn, { wrap: toolCard });
}

function toolCard(id, body, info) {
  const toggle = h("input", {
    type: "checkbox",
    onchange: (e) => conn.action("", e.target.checked ? "show" : "hide", { tool: id }),
  });
  const card = h("section", { class: "card tool-card", "data-tool": id },
    h("header", {},
      h("div", {}, h("h2", {}, info?.name ?? id), h("p", { class: "muted small-text" }, info?.description ?? "")),
      h("label", { class: "switch" }, toggle, h("span", {}, "Auf Tafel zeigen")),
    ),
    body,
  );
  card._toggle = toggle;
  return card;
}

function render(st) {
  lastState = st;
  $("roomCode").textContent = st.room.code;
  $("boardState").textContent = st.room.boardOnline ? "Tafel verbunden" : "Tafel nicht verbunden";
  $("boardState").classList.toggle("warn", !st.room.boardOnline);
  const hintWasHidden = $("boardHint").hidden;
  $("boardHint").hidden = st.room.boardOnline;
  if (hintWasHidden && !st.room.boardOnline) loadDisplays().catch(() => {});
  $("studentCount").textContent = st.room.studentCount;
  const students = st.room.students ?? [];
  $("studentList").replaceChildren(
    ...(students.length ? students.map((s) => h("li", {}, s.name)) : [h("li", { class: "muted" }, "Noch niemand beigetreten.")]),
  );

  stage.update(st);

  const infos = Object.fromEntries((st.available ?? []).map((i) => [i.id, i]));
  const ids = (st.available ?? []).map((i) => i.id);
  host.sync(ids, st.tools, infos).then(() => {
    for (const card of $("toolCards").children) {
      const on = st.room.shown.includes(card.dataset.tool);
      card._toggle.checked = on;
      card.classList.toggle("shown", on);
    }
  });
}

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
}
start();
