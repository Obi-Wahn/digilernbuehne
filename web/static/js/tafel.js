// Tafel-Ansicht: Großanzeige ohne Bedienelemente. Zeigt nur, was die
// Lehrkraft freigibt.
import { connect, h, tabClientId, ToolHost } from "/js/client.js";

const ROOM_KEY = "dlb-tafel-raum";
const $ = (id) => document.getElementById(id);

// Eine Tafel, die die Lehrkraft angelegt hat, wird per Link
// (/tafel?raum=CODE) oder durch Eingabe des Raumcodes übernommen.
const params = new URLSearchParams(location.search);
const requested = (params.get("raum") || "").trim().toUpperCase();
if (requested) {
  localStorage.setItem(ROOM_KEY, requested);
  history.replaceState(null, "", "/tafel");
}

const conn = connect(
  () => ({ role: "tafel", room: localStorage.getItem(ROOM_KEY) || "", clientId: tabClientId("dlb-tafel-id") }),
  {
    onWelcome(msg) {
      if (requested && msg.room !== requested) {
        $("notice").textContent = `Den Raum ${requested} gibt es nicht (mehr). Es wurde eine neue Tafel eröffnet.`;
        $("notice").hidden = false;
      }
      localStorage.setItem(ROOM_KEY, msg.room);
      $("code").textContent = msg.room;
      $("footerCode").textContent = msg.room;
      $("joinUrl").textContent = msg.joinUrl;
      $("qr").src = `/qr.png?raum=${encodeURIComponent(msg.room)}`;
    },
    onState(st) {
      const shown = st.room.shown.filter((id) => id in st.tools);
      $("welcome").hidden = shown.length > 0;
      $("students").textContent = st.room.studentCount;
      document.body.dataset.count = shown.length;
      host.sync(shown, st.tools);
    },
    onStatus(s) {
      $("status").textContent = s === "verbunden" ? "" : s === "verbinde" ? "Verbinde …" : "Verbindung getrennt";
    },
    onError(msg) {
      console.warn(msg);
    },
  },
);

const host = new ToolHost($("tools"), "tafel", conn, {
  wrap: (id, body) => h("section", { class: `board-tool tool-${id}` }, body),
});

$("fullscreen").addEventListener("click", () => {
  if (document.fullscreenElement) document.exitFullscreen();
  else document.documentElement.requestFullscreen?.();
});

$("takeOver").addEventListener("submit", (e) => {
  e.preventDefault();
  const code = $("takeOverCode").value.trim().toUpperCase();
  if (code) location.assign(`/tafel?raum=${encodeURIComponent(code)}`);
});
