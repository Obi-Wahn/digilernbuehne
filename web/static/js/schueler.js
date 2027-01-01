// Schüler-Ansicht: Beitritt mit Raumcode und frei gewähltem Namen, ohne Konto.
// Über die Schulapp-Zentrale angemeldete Kinder kommen mit ihrem Namen aus der
// Zentrale direkt in die Tafel ihrer Klasse (siehe unten, „Zentrale“).
import { connect, formatCode, h, normalizeCode, serverNow, tabClientId, ToolHost } from "/js/client.js";
import { applyBackground, applyTileColor, applyTileScheme, placeSlot } from "/js/buehne.js";
import "/js/farbschema.js";

const JOIN_KEY = "dlb-schueler";
const KIND_KEY = "dlb-kind"; // Anmeldung über die Zentrale: { token, name, klasse }
const $ = (id) => document.getElementById(id);
const stage = $("stage"); // Bühne wie auf der Tafel, bleibt beim Leeren erhalten

let conn = null;
let host = null;
let last = null; // letzter Zustand, für den Wechsel zwischen breit und schmal
let staged = new Set(); // Werkzeuge, die gerade auf der Bühne liegen

// Ab dieser Breite zeigen Schülergeräte die Bühne wie die Tafel, darunter
// eine Spalte in der Lesereihenfolge der Tafel.
const wide = matchMedia("(min-width: 700px)");
wide.addEventListener("change", () => last && arrange(last));

function show(section) {
  $("join").hidden = section !== "join";
  $("klasse").hidden = section !== "klasse";
  $("room").hidden = section !== "room";
  if (section !== "klasse") clearTimeout(warteTimer);
}

const params = new URLSearchParams(location.search);
if (params.get("raum")) $("code").value = formatCode(params.get("raum"));

$("joinForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const join = { room: normalizeCode($("code").value), name: $("name").value.trim() };
  if (!join.room || !join.name) return;
  sessionStorage.setItem(JOIN_KEY, JSON.stringify(join));
  enter(join);
});

$("leave").addEventListener("click", () => {
  sessionStorage.removeItem(JOIN_KEY);
  sessionStorage.removeItem(KIND_KEY);
  // Ohne diese Nachricht gälte das Gerät nur als „offline“.
  conn?.action("", "leave");
  conn?.close();
  conn = null;
  show("join");
});

// Werkzeuge, die die Schüler direkt ansprechen (Mitteilung, „Du bist dran“,
// eigene Gruppe, eigener Platz). Sie stehen über allem, nicht unter der Tafel, wo man sie
// auf breiten Geräten erst nach dem Scrollen sieht. Liegt eins davon auf der
// Bühne, bleibt es dort.
const OBEN = new Set(["nachricht", "zufall", "gruppen", "sitzplan"]);

// Höhe der Kacheln oben an die Bühne weitergeben, damit sie samt Bühne ohne
// Scrollen auf den Bildschirm passt (--oben-h im CSS). Kleine Schwankungen
// ignorieren, damit Breite und Höhe sich nicht gegenseitig hochschaukeln.
let obenHoehe = -1;
new ResizeObserver(() => {
  const hoehe = $("oben").offsetHeight;
  if (Math.abs(hoehe - obenHoehe) < 8) return;
  obenHoehe = hoehe;
  $("room").style.setProperty("--oben-h", `${hoehe}px`);
}).observe($("oben"));

function enter(join) {
  $("joinError").textContent = "";
  $("waiting").hidden = false;
  showWelcome(false);
  stage.replaceChildren();
  $("tools").replaceChildren(stage);
  $("oben").replaceChildren();
  show("room");
  $("you").textContent = join.name;
  $("roomCode").textContent = formatCode(join.room);
  conn = connect(
    () => ({ role: "schueler", room: join.room, name: join.name, kind: join.kind || "", clientId: tabClientId("dlb-schueler-id") }),
    {
      onState(st) {
        if (st.room.you?.name) $("you").textContent = st.room.you.name;
        last = st;
        $("demoPill").hidden = !st.room.demo;
        arrange(st);
      },
      onStatus(s) {
        $("status").textContent = s === "verbunden" ? "" : s === "verbinde" ? "Verbinde …" : "Verbindung getrennt";
      },
      onError(msg, fatal) {
        if (fatal) {
          sessionStorage.removeItem(JOIN_KEY);
          conn?.close();
          conn = null;
          if (kind()) return warten(msg); // z. B. Tafel beendet: auf die nächste warten
          show("join");
          $("joinError").textContent = msg;
          return;
        }
        const el = $("error");
        el.textContent = msg;
        el.hidden = false;
        setTimeout(() => (el.hidden = true), 4000);
      },
    },
  );
  host = new ToolHost($("tools"), "schueler", conn, {
    wrap: (id, body) => h("div", { class: "student-slot", "data-tool": id }, h("section", { class: `card student-tool tool-${id}` }, body)),
    target: (id) => (staged.has(id) ? stage : OBEN.has(id) ? $("oben") : $("tools")),
  });
}

/**
 * Ordnet die Werkzeuge wie auf der Tafel an. Werkzeuge auf der Tafel haben ein
 * Rechteck (Anteile der Bühne); Werkzeuge nur für Schülergeräte haben keins
 * und kommen darunter bzw. ans Ende.
 */
function arrange(st) {
  const shown = st.room.shown.filter((id) => id in st.tools);
  const rects = st.room.layout?.rects || {};
  const onBoard = shown.filter((id) => rects[id]);
  const extra = shown.filter((id) => !rects[id]);
  const isWide = wide.matches && onBoard.length > 0;
  $("waiting").hidden = true;
  // Liegt nichts auf der Tafel, zeigt das Gerät die leere Tafel mit
  // Hintergrund, auch wenn es Werkzeuge nur für Schülergeräte gibt (z. B.
  // Nachricht). Die stehen dann darunter.
  showWelcome(onBoard.length === 0, st.room.background, extra.length > 0);

  const tools = $("tools");
  staged = new Set(isWide ? onBoard : []);
  tools.classList.toggle("as-stage", isWide);
  stage.hidden = !isWide;
  stage.style.setProperty("--aspect", String(st.room.layout?.aspect || 16 / 9));
  tools.style.setProperty("--aspect", String(st.room.layout?.aspect || 16 / 9));
  const oben = $("oben");
  oben.classList.toggle("as-stage", isWide);
  oben.style.setProperty("--aspect", String(st.room.layout?.aspect || 16 / 9));
  applyTileScheme(oben, st.room.background);
  applyBackground(stage, isWide ? st.room.background : null);
  // Auch die Liste auf schmalen Geräten zeigt die Kacheln in den Farben der Tafel.
  applyTileScheme(tools, st.room.background);

  // Breit: Stapelreihenfolge wie auf der Tafel. Schmal: Lesereihenfolge.
  const ids = [...(isWide ? onBoard : readingOrder(onBoard, rects)), ...extra];
  const place = () => {
    ids.forEach((id, i) => {
      const el = host.mounted.get(id)?.el;
      if (!el) return;
      const onStage = staged.has(id);
      el.classList.toggle("on-stage", onStage);
      applyTileColor(el, st.room.layout, id);
      // Auf der Bühne sieht die Kachel aus wie auf der Tafel.
      const card = el.firstElementChild;
      card.classList.toggle("card", !onStage);
      card.classList.toggle("board-tool", onStage);
      // Auf der Bühne nutzen die Werkzeuge die Darstellung der Tafel, die mit
      // der Kachel mitwächst; der Inhalt bleibt die Schülerfassung.
      const body = el.querySelector(".tool-body");
      body?.classList.toggle(`${id}-tafel`, onStage);
      body?.classList.toggle(`${id}-schueler`, !onStage);
      if (onStage) {
        placeSlot(el, rects[id]);
        el.style.zIndex = String(i + 1);
      } else {
        for (const k of ["left", "top", "width", "height", "zIndex"]) el.style[k] = "";
      }
    });
  };
  place();
  host.sync(ids, st.tools, {}, st.stands).then(place);
}

/**
 * Sortiert Werkzeuge wie man liest: Zeile für Zeile von oben nach unten und
 * in jeder Zeile von links nach rechts. Ein Werkzeug gehört zur Zeile, wenn
 * es oben beginnt, bevor die Mitte des ersten Werkzeugs der Zeile erreicht ist.
 */
export function readingOrder(ids, rects) {
  const byTop = [...ids].sort((a, b) => rects[a].y - rects[b].y || rects[a].x - rects[b].x);
  const rows = [];
  for (const id of byTop) {
    const row = rows[rows.length - 1];
    const first = row && rects[row[0]];
    if (first && rects[id].y < first.y + first.h / 2) row.push(id);
    else rows.push([id]);
  }
  return rows.flatMap((row) => row.sort((a, b) => rects[a].x - rects[b].x));
}

// ---- Leere Tafel: Uhr und Datum wie auf der großen Tafel ----
const timeFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
const dateFmt = new Intl.DateTimeFormat("de-DE", { weekday: "long", day: "numeric", month: "long", year: "numeric" });

/** Zeigt die leere Tafel mit Hintergrund und Farbschema der Tafel. */
function showWelcome(on, bg, withTools = false) {
  const el = $("welcome");
  el.hidden = !on;
  $("room").classList.toggle("is-empty", on && !withTools);
  $("room").classList.toggle("is-empty-tools", on && withTools);
  if (on) {
    applyBackground(el, bg);
    tick();
  }
}
function setText(id, text) {
  const el = $(id);
  if (el.textContent !== text) el.textContent = text;
}
function tick() {
  if ($("welcome").hidden) return;
  const now = new Date(serverNow());
  setText("welcomeClock", timeFmt.format(now));
  setText("welcomeDate", dateFmt.format(now));
}
setInterval(tick, 1000);

// ---- Zentrale ----
let warteTimer = 0;

function kind() {
  try {
    return JSON.parse(sessionStorage.getItem(KIND_KEY) || "null");
  } catch {
    return null;
  }
}

function zumRaumcode(meldung = "") {
  sessionStorage.removeItem(KIND_KEY);
  show("join");
  $("joinError").textContent = meldung;
}
$("mitCode").addEventListener("click", () => zumRaumcode());

/** Betritt eine Tafel der eigenen Klasse. */
function betreten(code) {
  const k = kind();
  const name = k.name || $("klasseName").value.trim();
  if (!name) {
    $("klasseFehler").textContent = "Bitte gib zuerst deinen Namen oder ein Kürzel ein.";
    $("klasseName").focus();
    return;
  }
  const join = { room: code, name, kind: k.token };
  sessionStorage.setItem(JOIN_KEY, JSON.stringify(join));
  enter(join);
}

/** Zeigt die laufenden Tafeln der Klasse oder wartet, bis eine startet. */
async function warten(meldung = "") {
  const k = kind();
  show("klasse");
  $("klasseHallo").textContent = k.name ? `Hallo ${k.name}!` : `Klasse ${k.klasse.name}`;
  $("klasseNameRow").hidden = !!k.name;
  $("klasseFehler").textContent = meldung;
  let tafeln;
  try {
    const res = await fetch("/api/zentrale/tafeln", { headers: { Authorization: `Bearer ${k.token}` } });
    if (res.status === 401) return zumRaumcode("Du bist abgemeldet. Öffne die DigiLernbühne noch einmal in der Schulapp-Zentrale.");
    ({ tafeln } = await res.json());
  } catch {
    tafeln = null; // Netz weg: gleich noch einmal
  }
  if (tafeln?.length === 1 && !meldung && (k.name || $("klasseName").value.trim())) return betreten(tafeln[0].code);
  const zeit = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
  $("klasseText").textContent = !tafeln?.length
    ? `Warte auf die Tafel der Klasse ${k.klasse.name} …`
    : tafeln.length === 1 ? "Die Tafel deiner Klasse läuft." : "Welche Tafel?";
  $("klasseTafeln").replaceChildren(...(tafeln || []).map((t) =>
    h("li", {}, h("button", { class: "card link", type: "button", onclick: () => betreten(t.code) },
      h("strong", {}, t.lehrkraft || "Tafel"), h("span", {}, `seit ${zeit.format(new Date(t.created))} Uhr`)))));
  clearTimeout(warteTimer);
  warteTimer = setTimeout(() => warten(), tafeln?.length ? 10000 : 3000);
}

/** /schueler#zentrale=<Einmal-Schlüssel>: aus der Kachel der Zentrale. */
async function zentraleAnmelden() {
  const m = location.hash.match(/zentrale=([^&]+)/);
  if (!m) return false;
  history.replaceState(null, "", location.pathname + location.search);
  try {
    const res = await fetch("/api/zentrale/schueler", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ key: decodeURIComponent(m[1]) }),
    });
    const body = await res.json();
    if (!res.ok) throw new Error(body.error || "Fehler");
    sessionStorage.removeItem(JOIN_KEY);
    sessionStorage.setItem(KIND_KEY, JSON.stringify({ token: body.token, name: body.name, klasse: body.klasse }));
    return true;
  } catch (err) {
    zumRaumcode(err.message);
    return null;
  }
}

const saved = sessionStorage.getItem(JOIN_KEY);
const ausZentrale = await zentraleAnmelden();
if (ausZentrale) warten();
else if (ausZentrale === null) {
  // Schlüssel ungültig: Beitritt mit Raumcode ist schon zu sehen.
} else if (saved) enter(JSON.parse(saved));
else if (kind()) warten();
else show("join");
