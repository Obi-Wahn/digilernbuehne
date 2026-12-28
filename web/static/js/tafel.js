// Tafel-Ansicht: Großanzeige ohne Bedienelemente. Solange keine Tafel
// zugewiesen ist, zeigt sie Datum und Uhrzeit (wartende Anzeige). Danach
// zeigt sie nur, was die Lehrkraft freigibt.
import { connect, formatCode, normalizeCode, serverNow, tabClientId, ToolHost } from "/js/client.js";
import { applyBackground, applyLayout, stageSlot } from "/js/buehne.js";
import { farbschemaKnopf } from "/js/farbschema.js";

const ROOM_KEY = "dlb-tafel-raum";
const DISPLAY_KEY = "dlb-tafel-anzeige";
const $ = (id) => document.getElementById(id);

// Eine Tafel kann auch per Link (/tafel?raum=CODE) oder durch Eingabe des
// Raumcodes übernommen werden.
const params = new URLSearchParams(location.search);
const requested = normalizeCode(params.get("raum"));
if (requested) {
  localStorage.setItem(ROOM_KEY, requested);
  history.replaceState(null, "", "/tafel");
}

let standby = false;

function setStandby(on) {
  standby = on;
  $("standby").hidden = !on;
  $("roomInfo").hidden = on;
  if (on) $("demoInfo").hidden = true;
  if (on) {
    $("welcome").hidden = true;
    // Wartende Anzeige: Farbschema nach Knopf unten rechts (Standard dunkel).
    applyBackground(document.body, { color: "standard", scheme: "auto" });
    host.sync([], {});
    tick();
  }
}

const conn = connect(
  () => ({
    role: "tafel",
    room: localStorage.getItem(ROOM_KEY) || "",
    display: localStorage.getItem(DISPLAY_KEY) || "",
    clientId: tabClientId("dlb-tafel-id"),
  }),
  {
    onStandby(msg) {
      if (requested && localStorage.getItem(ROOM_KEY) === requested) {
        $("notice").textContent = `Die Tafel ${formatCode(requested)} gibt es nicht (mehr).`;
        $("notice").hidden = false;
      }
      localStorage.removeItem(ROOM_KEY);
      localStorage.setItem(DISPLAY_KEY, msg.display);
      $("displayCode").textContent = msg.display;
      setStandby(true);
    },
    onEnded() {
      // Die Lehrkraft hat die Tafel beendet. Beim automatischen
      // Neuverbinden meldet sich die Anzeige wieder als wartend.
      localStorage.removeItem(ROOM_KEY);
    },
    onWelcome(msg) {
      setStandby(false);
      lastScreen = "";
      $("notice").hidden = true;
      localStorage.setItem(ROOM_KEY, msg.room);
      $("code").textContent = formatCode(msg.room);
      $("footerCode").textContent = formatCode(msg.room);
      $("joinUrl").textContent = msg.joinUrl;
      $("qr").src = `/qr.png?raum=${encodeURIComponent(msg.room)}`;
      reportScreen();
    },
    onState(st) {
      if (standby) return;
      const shown = st.room.shown.filter((id) => id in st.tools);
      $("welcome").hidden = shown.length > 0;
      tick();
      $("students").textContent = st.room.studentCount;
      $("demoInfo").hidden = !st.room.demo;
      document.body.dataset.count = shown.length;
      applyBackground(document.body, st.room.background);
      schemeButton.hidden = st.room.background?.scheme !== "auto";
      const layout = st.room.layout;
      applyLayout(host, shown, layout);
      host.sync(shown, st.tools, {}, st.stands).then(() => applyLayout(host, shown, layout));
    },
    onStatus(s) {
      $("status").textContent = s === "verbunden" ? "" : s === "verbinde" ? "Verbinde …" : "Verbindung getrennt";
    },
    onError(msg) {
      console.warn(msg);
    },
  },
);

const host = new ToolHost($("tools"), "tafel", conn, { wrap: stageSlot });

// Die Tafel meldet die Größe ihrer Bühne, damit die Vorschau der Lehrkraft
// dasselbe Seitenverhältnis und dieselben Schriftgrößen zeigt.
let lastScreen = "";
function reportScreen() {
  if (standby) return;
  const r = $("tools").getBoundingClientRect();
  const key = `${Math.round(r.width)}x${Math.round(r.height)}`;
  if (r.width < 100 || r.height < 100 || key === lastScreen) return;
  lastScreen = key;
  conn.action("", "screen", { w: Math.round(r.width), h: Math.round(r.height) });
}
let resizeTimer;
window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(reportScreen, 300);
});

// ---- Datum und Uhrzeit: auf der wartenden Anzeige und auf der leeren Tafel ----
const timeFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
const dateFmt = new Intl.DateTimeFormat("de-DE", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
function setText(id, text) {
  const el = $(id);
  if (el.textContent !== text) el.textContent = text;
}
function tick() {
  const [clock, date] = standby ? ["clock", "date"] : !$("welcome").hidden ? ["welcomeClock", "welcomeDate"] : [];
  if (!clock) return;
  const now = new Date(serverNow());
  setText(clock, timeFmt.format(now));
  setText(date, dateFmt.format(now));
}
setInterval(tick, 1000);

$("takeOver").addEventListener("submit", (e) => {
  e.preventDefault();
  const code = normalizeCode($("takeOverCode").value);
  if (code) location.assign(`/tafel?raum=${encodeURIComponent(code)}`);
});

// Der Knopf zählt nur auf der wartenden Anzeige und wenn die Lehrkraft das
// Farbschema der Tafel auf „Automatisch“ stellt.
const schemeButton = farbschemaKnopf();
$("fullscreen").before(schemeButton);
$("fullscreen").addEventListener("click", () => {
  if (document.fullscreenElement) document.exitFullscreen();
  else document.documentElement.requestFullscreen?.();
});
