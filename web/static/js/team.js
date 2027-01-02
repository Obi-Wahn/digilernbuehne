// Team-Teaching in der Lehrkraft-Ansicht: andere Lehrkräfte zur Tafel
// einladen und in der Kopfzeile zeigen, wer gerade mitsteuert. Was erlaubt ist,
// entscheidet der Server (internal/room/team.go).
import { h } from "/js/client.js";
import { symbol } from "/js/symbole.js";

const $ = (id) => document.getElementById(id);

/**
 * api(pfad, optionen) fragt den Server, konto() ist das eigene Konto (null bei
 * gemeinsamer PIN), room() der Raumcode, beforeOpen() schließt andere Fenster.
 */
export function teamBereich({ api, konto, room, beforeOpen }) {
  const fenster = $("teamPanel");
  const pille = $("teamPill");
  const kopf = pille.closest(".topbar");
  let team = null;
  let anker = null;
  let gezeigt = "";

  pille.querySelector(".team-symbol").append(symbol("gruppen"));
  const pfad = () => `/api/rooms/${encodeURIComponent(room())}/lehrkraefte`;

  /**
   * Zeigt den Namen nur, wenn die Kopfzeile dadurch nicht höher wird, sonst
   * das Zeichen. Passt auf dem Handy auch das nicht, steht es oben im „Menü“.
   */
  function passe() {
    $("teamMenu").hidden = true;
    if (pille.hidden) return;
    pille.classList.remove("eng", "weg");
    const mit = kopf.offsetHeight;
    pille.classList.add("weg");
    const ohne = kopf.offsetHeight;
    pille.classList.remove("weg");
    pille.classList.toggle("eng", mit > ohne);
    const weg = kopf.offsetHeight > ohne;
    pille.classList.toggle("weg", weg);
    $("teamMenu").hidden = !weg;
  }
  new ResizeObserver(() => requestAnimationFrame(passe)).observe(document.documentElement);

  function zeigePille() {
    const namen = team?.with ?? [];
    const text = namen.length ? `mit ${namen.join(" und ")}` : team?.devices > 1 ? `${team.devices} Lehrkraft-Geräte` : "";
    // Auch der Zustand der Tafel daneben braucht mal mehr, mal weniger Platz.
    const neu = `${text}|${$("boardState").textContent}|${$("phaseNowText").textContent}`;
    if (neu === gezeigt) return;
    gezeigt = neu;
    pille.hidden = !text;
    pille.title = text && `${text}: Diese Tafel wird gemeinsam gesteuert`;
    pille.querySelector(".team-text").textContent = text;
    $("teamMenu").textContent = text && `Gesteuert ${namen.length ? text : `von ${text.replace("Geräte", "Geräten")}`}`;
    passe();
  }

  async function versuche(fn) {
    $("teamFehler").textContent = "";
    try {
      await fn();
    } catch (err) {
      $("teamFehler").textContent = err.message;
    }
  }

  let liste = "";
  function zeigeListe() {
    const gaeste = team?.guests ?? [];
    if (liste === JSON.stringify(gaeste)) return; // sonst gingen Fokus und Klicks verloren
    liste = JSON.stringify(gaeste);
    $("teamListe").replaceChildren(...gaeste.map((g) => h("li", { class: "tpl-item" },
      h("div", { class: "tpl-info" },
        h("strong", {}, g.name),
        h("span", { class: "small-text muted" }, g.online ? "steuert gerade mit" : "eingeladen, gerade nicht da")),
      h("div", { class: "tpl-actions" },
        h("button", { class: "small", type: "button", "aria-label": `${g.name} entfernen`, onclick: () => versuche(() => api(`${pfad()}/${g.id}`, { method: "DELETE" })) }, "Entfernen")))));
  }

  function close({ focus = false } = {}) {
    if (fenster.hidden) return;
    fenster.hidden = true;
    if (focus) anker?.focus();
  }

  $("teamForm").addEventListener("submit", (e) => {
    e.preventDefault();
    versuche(async () => {
      await api(pfad(), { method: "POST", body: JSON.stringify({ name: $("teamName").value }) });
      $("teamName").value = "";
    });
  });
  $("teamClose").addEventListener("click", () => close({ focus: true }));
  document.addEventListener("pointerdown", (e) => {
    if (!e.target.closest("#teamPanel")) close();
  }, true);
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !fenster.hidden) {
      e.preventDefault();
      close({ focus: true });
    }
  });

  return {
    /** Gehört die Tafel dieser Lehrkraft? Solange das offen ist, ja. */
    eigene: () => team?.own ?? true,
    /** Eingeladene steuern nicht mehr mit; der Server trennt dann die Verbindung. */
    aufhoeren: () => api(`${pfad()}/${konto()?.id}`, { method: "DELETE" }),
    update(neu) {
      team = neu;
      $("inviteBtn").hidden = !konto() || !team?.own;
      if (!team?.own) close();
      zeigePille();
      zeigeListe();
    },
    open(knopf) {
      beforeOpen();
      anker = knopf;
      $("teamForm").reset();
      $("teamFehler").textContent = "";
      fenster.hidden = false;
      if (!window.matchMedia("(max-width: 700px)").matches) {
        const a = knopf.getBoundingClientRect();
        fenster.style.left = `${Math.round(Math.max(8, a.right - fenster.offsetWidth))}px`;
        fenster.style.top = `${Math.round(a.bottom + 8)}px`;
      }
      $("teamName").focus();
    },
    close,
  };
}
