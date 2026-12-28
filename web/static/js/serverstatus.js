// Fenster „Serverstatus“ der Lehrkraft-Ansicht: Version, laufende Tafeln,
// Geräte, Speicher und Zentrale. Es zeigt nur Zahlen, keine Namen. Gefragt
// wird der Server nur, solange das Fenster offen ist.
import { h } from "/js/client.js";
import { symbol } from "/js/symbole.js";

const ABSTAND = 5000; // ms zwischen zwei Abfragen
const WARNUNG = 0.8; // ab diesem Anteil einer Grenze wird gewarnt
const MB = 1024 * 1024;

const knapp = (wert, max) => max > 0 && wert / max >= WARNUNG;
const anzahl = (n, eins, viele) => `${n} ${n === 1 ? eins : viele}`;

function laeuftSeit(sekunden) {
  const start = new Date(Date.now() - sekunden * 1000);
  const uhrzeit = start.toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" });
  const gestern = new Date();
  gestern.setDate(gestern.getDate() - 1);
  const tag = start.toDateString() === new Date().toDateString()
    ? "heute"
    : start.toDateString() === gestern.toDateString()
      ? "gestern"
      : start.toLocaleDateString("de-DE", { day: "numeric", month: "long", year: "numeric" });
  return `Läuft seit ${tag}, ${uhrzeit} Uhr`;
}

// Macht aus der Antwort des Servers die Zeilen des Fensters. warnungen
// nennen, was zu tun ist.
function zeilen({ version, uptime, boards, devices, storage, hub }) {
  const mb = (n) => Math.ceil(n / MB);
  const tafeln = [];
  if (knapp(boards.count, boards.max)) tafeln.push("Fast alle Plätze belegt. Nicht mehr benötigte Tafeln beenden.");
  if (knapp(boards.fullestStudents, boards.maxStudents)) {
    tafeln.push(`An einer Tafel sind ${boards.fullestStudents} von höchstens ${boards.maxStudents} Schülern.`);
  }
  const geraete = [];
  if (knapp(devices.count, devices.max)) geraete.push("Fast alle Plätze belegt. Weitere Geräte werden bald abgewiesen.");
  else if (knapp(devices.fullestAddress, devices.maxAddress)) {
    geraete.push(`Von einer einzelnen IP-Adresse kommen ${devices.fullestAddress} von höchstens ${devices.maxAddress} Verbindungen.`);
  }
  const speicher = [];
  if (knapp(storage.used, storage.max)) speicher.push("Fast voll. Nicht mehr benötigte Tafeln beenden oder Dateien löschen.");
  if (knapp(storage.fullestBoard, storage.maxBoard)) {
    speicher.push(`Eine Tafel belegt ${mb(storage.fullestBoard)} von höchstens ${mb(storage.maxBoard)} MB.`);
  }
  const zentrale = { name: "Zentrale", wert: "erreichbar", text: `${anzahl(hub.apps, "App", "Apps")} freigegeben` };
  if (!hub.configured) Object.assign(zentrale, { wert: "nicht eingetragen", text: "Nur für das Werkzeug Schul-Apps nötig." });
  else if (hub.loading) Object.assign(zentrale, { wert: "wird geprüft …", text: "" });
  else if (!hub.ok) Object.assign(zentrale, { wert: "nicht erreichbar", text: "", warnungen: [hub.error] });

  return [
    { name: "Version", wert: version.replace(/^v(?=\d)/, "") || "unbekannt", text: laeuftSeit(uptime) },
    { name: "Laufende Tafeln", wert: boards.count, max: boards.max, anteil: boards.count / boards.max, warnungen: tafeln },
    {
      name: "Verbundene Geräte", wert: devices.count, max: devices.max, anteil: devices.count / devices.max, warnungen: geraete,
      text: `${devices.students} Schüler · ${anzahl(devices.displays, "Anzeige", "Anzeigen")} · ${anzahl(devices.teachers, "Lehrkraft", "Lehrkräfte")}`,
    },
    { name: "Bilder und Dateien", wert: `${mb(storage.used)} MB`, max: `${mb(storage.max)} MB`, anteil: storage.used / storage.max, warnungen: speicher },
    zentrale,
  ];
}

function zeile({ name, wert, max, anteil, text, warnungen = [] }) {
  let balken = null;
  if (anteil !== undefined) {
    const fuellung = h("i");
    fuellung.style.width = `${Math.min(100, anteil * 100)}%`;
    balken = h("div", { class: `status-balken${anteil >= WARNUNG ? " knapp" : ""}`, "aria-hidden": "true" }, fuellung);
  }
  return h("li", {},
    h("div", { class: "status-kopf" },
      h("span", {}, name),
      h("strong", {}, String(wert), max === undefined ? null : h("small", {}, ` von ${max}`)),
    ),
    balken,
    text ? h("p", { class: "muted small-text" }, text) : null,
    ...warnungen.map((w) => h("p", { class: "status-warnung small-text" }, w)),
  );
}

/**
 * Verdrahtet das Fenster #statusPanel. api ruft den Server mit Anmeldung auf,
 * beforeOpen schließt andere Fenster.
 */
export function serverstatus({ api, beforeOpen }) {
  const $ = (id) => document.getElementById(id);
  const el = $("statusPanel");
  let anker = null; // Knopf, der das Fenster geöffnet hat
  let uhr = null;
  let lauf = 0; // verwirft Antworten aus einem früheren Öffnen

  function lage(art, text) {
    const box = $("statusLage");
    if (box.dataset.art === art && box.textContent === text) return; // nicht erneut vorlesen
    box.dataset.art = art;
    box.replaceChildren(...(art === "laedt" ? [] : [symbol(art)]), h("span", {}, text));
  }

  function lege() {
    el.style.left = el.style.top = "";
    if (window.matchMedia("(max-width: 700px)").matches) return;
    const a = anker.getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    // Rechts im Kopf rechtsbündig zum Knopf, sonst linksbündig.
    const x = a.left > vw / 2 ? a.right - el.offsetWidth : a.left;
    el.style.left = `${Math.round(Math.max(8, Math.min(x, vw - el.offsetWidth - 8)))}px`;
    el.style.top = `${Math.round(Math.max(8, Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8)))}px`;
  }

  async function lade() {
    const meiner = lauf;
    let liste = [];
    let art = "warnung";
    let text = "Der Server antwortet nicht";
    try {
      liste = zeilen(await api("/api/status", { signal: AbortSignal.timeout(ABSTAND * 2) }));
      const n = liste.filter((z) => z.warnungen?.length).length;
      if (!n) [art, text] = ["ok", "Alles in Ordnung"];
      else text = n === 1 ? "1 Punkt braucht Aufmerksamkeit" : `${n} Punkte brauchen Aufmerksamkeit`;
    } catch {}
    if (meiner !== lauf) return;
    lage(art, text);
    $("statusListe").replaceChildren(...liste.map(zeile));
    lege();
    uhr = setTimeout(lade, ABSTAND);
  }

  function close({ focus = false } = {}) {
    if (el.hidden) return;
    lauf++;
    clearTimeout(uhr);
    el.hidden = true;
    if (focus) anker.focus();
  }

  function open(knopf) {
    beforeOpen();
    close();
    anker = knopf;
    el.hidden = false;
    lage("laedt", "Wird geladen …");
    $("statusListe").replaceChildren();
    lege();
    $("statusClose").focus();
    lade();
  }

  $("statusClose").addEventListener("click", () => close({ focus: true }));
  document.addEventListener("pointerdown", (e) => {
    if (!e.target.closest("#statusPanel, #statusStart")) close();
  }, true);
  window.addEventListener("resize", () => el.hidden || lege());

  return { open, close, isOpen: () => !el.hidden };
}
