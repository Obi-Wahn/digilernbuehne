// Schülerliste im Fenster „Meldungen“ (Abschnitt „Bedienen“): alle Schüler mit
// ihrem Ort, auch wer nichts gemeldet hat. Oben steht, wer Hilfe braucht, dann
// wer fertig ist, dann alle anderen als „Arbeitet“ und zuletzt, wer ohne
// Verbindung ist. Mitteilungen und Rückruf bleiben im Bereich „Klasse“.
import { h, serverNow } from "/js/client.js";
import { inDerListe, ordne, wartezeit, zuletzt } from "/js/klasse.js";
import { symbol } from "/js/symbole.js";
import { groupColor } from "/tools/gruppen.js";

// Zugeklappte Blöcke bleiben auch nach einem Phasenwechsel zu, z. B. weil der
// Bildschirm gespiegelt ist.
const zu = new Set();

function block(art, titel) {
  const name = h("span", {}, titel);
  const zahl = h("span", { class: "muted" });
  const liste = h("ul", { class: "entries" });
  const el = h("details", { class: `meld-block ${art}`, open: !zu.has(art), hidden: true }, h("summary", {}, name, " ", zahl), liste);
  el.addEventListener("toggle", () => (el.open ? zu.delete(art) : zu.add(art)));
  return { el, name, zahl, liste };
}

/**
 * tools: Zugriff auf die Tafel wie bei klasse(), dazu state() für den
 * neuesten Zustand des Raums.
 */
export function meldungenListe(tools) {
  const aus = h("p", { class: "klasse-hinweis small-text", hidden: true }, "Meldungen sind auf den Schülergeräten aus. ",
    h("button", { type: "button", class: "small", onclick: () => tools.release("meldungen") }, "Einschalten"));
  const ruf = h("p", { class: "klasse-hinweis small-text", hidden: true }, "Der Rückruf läuft. Wer fehlt, steht im Bereich „Klasse“ oben rechts.");
  const leer = h("p", { class: "muted" }, "Noch niemand beigetreten.");
  const zahlen = h("div", { class: "klasse-chips", tabindex: "-1" });
  const bloecke = {
    hilfe: block("hilfe", "Braucht Hilfe"),
    fertig: block("fertig", "Fertig"),
    arbeitet: block("arbeitet", "Arbeitet"),
    offline: block("offline", "Offline"),
  };
  const el = h("div", { class: "meld-liste" }, aus, ruf, leer, zahlen, ...Object.values(bloecke).map((b) => b.el));

  const zeilen = new Map(); // clientId -> {li, stand}
  /** Baut eine Zeile nur neu, wenn sich etwas ändert, sonst ginge der Fokus verloren. */
  function zeile(s, { status = "", ort, seit, offline, gruppe }) {
    const stand = JSON.stringify([s.name, status, ort, seit, offline, gruppe]);
    const alt = zeilen.get(s.clientId);
    if (alt?.stand === stand) return alt.li;
    const li = alt?.li ?? h("li");
    const fokus = li.contains(document.activeElement);
    const g = gruppe ? h("span", { class: "klasse-gruppe", title: `Gruppe ${gruppe}` }, `G${gruppe}`) : null;
    g?.style.setProperty("--g", groupColor(gruppe));
    const knopf = status ? h("button", {
      type: "button", class: "small", "aria-label": `Meldung von ${s.name} erledigt`,
      onclick: () => tools.action("meldungen", "clear", { clientId: s.clientId }),
    }, "Erledigt") : null;
    li.replaceChildren(...[
      h("span", { class: "name" }, s.name),
      g,
      ort ? h("span", { class: "ort-klein" }, symbol("ort"), ort) : null,
      ort === "" ? h("span", { class: "small-text muted" }, "noch kein Ort") : null,
      offline ? h("span", { class: "small-text muted" }, offline) : null,
      seit ? h("span", { class: "small-text muted" }, seit) : null,
      knopf,
    ].filter(Boolean));
    if (fokus) knopf?.focus();
    zeilen.set(s.clientId, { li, stand });
    return li;
  }

  function update() {
    const st = tools.state();
    if (!st) return;
    const v = st.tools?.meldungen ?? {};
    const groupOf = st.tools?.gruppen?.groupOf ?? {};
    const meld = new Map((v.entries ?? []).map((e) => [e.clientId, e]));
    const { verbunden, weg, students } = inDerListe(st);
    const jetzt = serverNow();
    const hatteFokus = el.contains(document.activeElement);
    const an = tools.released("meldungen");

    const teile = { hilfe: [], fertig: [], arbeitet: [], offline: [] };
    for (const s of ordne(students, v.entries ?? [])) {
      const e = meld.get(s.clientId);
      const off = weg.get(s.clientId);
      teile[e?.status ?? (off ? "offline" : "arbeitet")].push(zeile(s, {
        status: e?.status,
        ort: v.ask ? v.at?.[s.clientId] ?? "" : undefined,
        seit: e ? wartezeit(e.since, jetzt) : "",
        offline: off ? (e ? "offline" : zuletzt(off.since, jetzt)) : "",
        gruppe: groupOf[s.clientId],
      }));
    }
    const ids = new Set(students.map((s) => s.clientId));
    for (const id of zeilen.keys()) if (!ids.has(id)) zeilen.delete(id);

    aus.hidden = an || verbunden.length === 0;
    ruf.hidden = !v.recall;
    leer.hidden = students.length > 0;
    zahlen.hidden = students.length === 0;
    // Können die Schüler gar nichts melden, wäre „Arbeitet“ geraten.
    bloecke.arbeitet.name.textContent = an ? "Arbeitet" : "Verbunden";
    for (const [art, b] of Object.entries(bloecke)) {
      const lis = teile[art];
      b.el.hidden = lis.length === 0;
      b.zahl.textContent = lis.length;
      if (lis.length !== b.liste.children.length || lis.some((li, i) => b.liste.children[i] !== li)) {
        const fokus = document.activeElement;
        b.liste.replaceChildren(...lis);
        if (fokus && b.liste.contains(fokus)) fokus.focus();
      }
    }
    const n = (art) => teile[art].length;
    const ohneOrt = v.ask ? students.filter((s) => !v.at?.[s.clientId]).length : 0;
    zahlen.replaceChildren(...[
      h("span", { class: `klasse-chip hilfe${n("hilfe") ? "" : " leer"}` }, `✋ ${n("hilfe")} Hilfe`),
      h("span", { class: `klasse-chip fertig${n("fertig") ? "" : " leer"}` }, `✓ ${n("fertig")} fertig`),
      an ? h("span", { class: `klasse-chip arbeitet${n("arbeitet") ? "" : " leer"}` }, `${n("arbeitet")} ${n("arbeitet") === 1 ? "arbeitet" : "arbeiten"}`) : null,
      ohneOrt ? h("span", { class: "small-text muted" }, `${ohneOrt} ohne Ort`) : null,
    ].filter(Boolean));
    // Nach „Erledigt“ gibt es den Knopf nicht mehr. Der Fokus geht zu den
    // Zahlen, nicht zum nächsten Knopf, damit Enter nicht noch eine Meldung löscht.
    if (hatteFokus && !el.contains(document.activeElement)) zahlen.focus({ preventScroll: true });
  }

  // Wartezeiten weiterzählen.
  const uhr = setInterval(() => {
    if (el.getClientRects().length) update();
  }, 30000);

  return { el, update, destroy: () => clearInterval(uhr) };
}
