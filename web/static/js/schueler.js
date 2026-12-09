// Schüler-Ansicht: Beitritt mit Raumcode und frei gewähltem Namen, ohne Konto.
import { connect, h, tabClientId, ToolHost } from "/js/client.js";

const JOIN_KEY = "dlb-schueler";
const $ = (id) => document.getElementById(id);

let conn = null;
let host = null;

function show(section) {
  $("join").hidden = section !== "join";
  $("room").hidden = section !== "room";
}

const params = new URLSearchParams(location.search);
if (params.get("raum")) $("code").value = params.get("raum").toUpperCase();

$("joinForm").addEventListener("submit", (e) => {
  e.preventDefault();
  const join = { room: $("code").value.trim().toUpperCase(), name: $("name").value.trim() };
  if (!join.room || !join.name) return;
  sessionStorage.setItem(JOIN_KEY, JSON.stringify(join));
  enter(join);
});

$("leave").addEventListener("click", () => {
  sessionStorage.removeItem(JOIN_KEY);
  conn?.close();
  conn = null;
  show("join");
});

function enter(join) {
  $("joinError").textContent = "";
  $("tools").replaceChildren();
  show("room");
  $("you").textContent = join.name;
  $("roomCode").textContent = join.room;
  conn = connect(
    () => ({ role: "schueler", room: join.room, name: join.name, clientId: tabClientId("dlb-schueler-id") }),
    {
      onState(st) {
        if (st.room.you?.name) $("you").textContent = st.room.you.name;
        const shown = st.room.shown.filter((id) => id in st.tools);
        $("waiting").hidden = shown.length > 0;
        host.sync(shown, st.tools);
      },
      onStatus(s) {
        $("status").textContent = s === "verbunden" ? "" : s === "verbinde" ? "Verbinde …" : "Verbindung getrennt";
      },
      onError(msg, fatal) {
        if (fatal) {
          sessionStorage.removeItem(JOIN_KEY);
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
    wrap: (id, body) => h("section", { class: `card student-tool tool-${id}` }, body),
  });
}

const saved = sessionStorage.getItem(JOIN_KEY);
if (saved) enter(JSON.parse(saved));
else show("join");
