// Bereich „Klasse“ unter der Bühne der Lehrkraft. Die Bühne hat die Form der
// Tafel; ist die sehr breit, bleibt darunter Platz. Dort steht dann das
// Wichtigste aus dem Bereich „Klasse“: wer Hilfe braucht, wer fertig ist,
// Mitteilung an alle und Namen ziehen. Ohne genug Platz fehlt er einfach.
//
// Der Bildschirm der Lehrkraft ist oft gespiegelt. Deshalb stehen hier erst
// nur Zahlen; Namen kommen nach „Namen zeigen“ und sind beim nächsten Öffnen
// oder bei einer anderen Tafel wieder weg.
import { h, serverNow } from "/js/client.js";
import { MAX, schreibe, wartezeit, zieheNamen } from "/js/klasse.js";

// Ab dieser freien Höhe erscheint der Bereich. Er verschwindet erst, wenn
// SPANNE weniger da ist, damit er an der Grenze nicht flackert.
const HOCH = 116;
const HOCH_ZWEISPALTIG = 250;
const SPANNE = 15;
const TIPP_HOCH = 190;
const SCHMAL = 760;
// So breit ist die Tafel nur mit sichtbaren Browserleisten (Vollbild: meist unter 2).
const FENSTER_FORM = 2.05;
const TIPP_KEY = "dlb-tipp-vollbild";

const laengste = (zeit, n) =>
  zeit === "jetzt" ? "gerade gemeldet" : n === 1 ? `seit ${zeit}` : `am längsten ${zeit}`;

/**
 * el: Container unter der Bühne, buehne: die Bühne. tools wie bei klasse().
 */
export function klasseUnten(el, buehne, tools) {
  const sicht = { namen: false, gezogen: false };
  let last = null;
  const neu = () => last && update(last);

  // Meldungen: ein Knopf zeigt die Namen auf beiden Seiten, Hilfe und fertig.
  const hilfeZahl = h("span", { class: "klasse-chip hilfe" });
  const hilfeText = h("strong", { class: "small-text" });
  const wartet = h("span", { class: "small-text muted" });
  const hilfeListe = h("ul", { class: "ku-liste" });
  const namenBtn = h("button", { type: "button", class: "small ghost", "aria-pressed": "false",
    onclick: () => {
      sicht.namen = !sicht.namen;
      if (!sicht.namen) sicht.gezogen = false;
      neu();
    } });
  const aus = h("p", { class: "klasse-hinweis small-text", hidden: true }, "Meldungen sind auf den Schülergeräten aus. ",
    h("button", { type: "button", class: "small", onclick: () => tools.release("meldungen") }, "Einschalten"));
  const fertigZahl = h("span", { class: "klasse-chip fertig" });
  const fertigText = h("strong", { class: "small-text" });
  const fertigNamen = h("p", { class: "ku-namen" });
  const seiten = h("div", { class: "ku-seiten" },
    h("div", {}, h("div", { class: "ku-zeile" }, hilfeZahl, hilfeText, wartet), hilfeListe),
    h("div", {}, h("div", { class: "ku-zeile" }, fertigZahl, fertigText), fertigNamen));

  // Mitteilung an alle
  const text = h("textarea", { rows: "2", maxlength: String(MAX), placeholder: "z. B. Noch fünf Minuten", "aria-label": "Mitteilung an alle" });
  const senden = h("button", { type: "submit", class: "primary small" }, "Senden");
  const gelesen = h("span", { class: "small-text muted" });
  const form = h("form", { class: "ku-schreiben" }, text, senden);
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (schreibe(tools, text.value)) text.value = "";
  });

  // Zufall: Den hier gezogenen Namen zeigt der Bereich gleich, das ist gewollt.
  const ziehen = h("button", { type: "button", class: "small", onclick: () => {
    sicht.gezogen = true;
    zieheNamen(tools);
  } }, "Namen ziehen");
  const dran = h("strong", { role: "status" });
  const verbunden = h("span", { class: "small-text muted" });

  const tipp = h("p", { class: "ku-tipp small-text", hidden: true },
    h("span", {}, "Tipp: Stelle die Tafel mit dem Knopf „Vollbild“ unten auf der Tafel groß, dann wird auch die Bühne hier höher."),
    h("button", { type: "button", class: "small ghost", onclick: () => {
      localStorage.setItem(TIPP_KEY, "1");
      passeAn();
    } }, "Verstanden"));

  const spalte = (titel, kopf, ...rest) =>
    h("div", { class: "ku-spalte" }, h("div", { class: "ku-kopf" }, h("h3", {}, titel), kopf), ...rest);
  el.replaceChildren(
    spalte("Meldungen", namenBtn, aus, seiten),
    spalte("Mitteilung an alle", gelesen, form),
    spalte("Zufallsauswahl", null, h("div", { class: "ku-zeile" }, ziehen, dran), verbunden),
    tipp,
  );

  let code = null;
  function update(st) {
    last = st;
    if (st.room.code !== code) {
      code = st.room.code;
      sicht.namen = sicht.gezogen = false;
      text.value = "";
    }
    const t = st.tools ?? {};
    const da = st.room.students ?? [];
    const name = new Map([...(st.room.away ?? []), ...da].map((s) => [s.clientId, s.name]));
    const meld = (t.meldungen?.entries ?? []).filter((e) => name.has(e.clientId)).sort((a, b) => a.since - b.since);
    const hilfe = meld.filter((e) => e.status === "hilfe");
    const fertig = meld.filter((e) => e.status === "fertig");
    const jetzt = serverNow();

    hilfeZahl.textContent = hilfe.length;
    hilfeZahl.classList.toggle("leer", !hilfe.length);
    wartet.textContent = hilfe.length ? laengste(wartezeit(hilfe[0].since, jetzt), hilfe.length) : "";
    hilfeText.textContent = hilfe.length === 1 ? "braucht Hilfe" : "brauchen Hilfe";
    namenBtn.textContent = sicht.namen ? "Namen ausblenden" : "Namen zeigen";
    namenBtn.setAttribute("aria-pressed", String(sicht.namen));
    aus.hidden = tools.released("meldungen") || da.length === 0;
    seiten.hidden = namenBtn.hidden = !aus.hidden && !meld.length;
    hilfeListe.hidden = !sicht.namen || !hilfe.length;
    // Nur neu aufbauen, wenn sich etwas ändert, sonst ginge der Fokus verloren.
    const stand = sicht.namen ? hilfe.map((e) => `${e.clientId} ${name.get(e.clientId)} ${wartezeit(e.since, jetzt)}`).join("\n") : "";
    if (hilfeListe.dataset.stand !== stand) {
      hilfeListe.dataset.stand = stand;
      hilfeListe.replaceChildren(...(sicht.namen ? hilfe : []).map((e) => h("li", {},
        h("span", { class: "ku-name" }, name.get(e.clientId)),
        h("span", { class: "small-text muted" }, wartezeit(e.since, jetzt)),
        h("button", { type: "button", class: "small ghost", "aria-label": `${name.get(e.clientId)}: erledigt`,
          onclick: () => tools.action("meldungen", "clear", { clientId: e.clientId }) }, "Erledigt"))));
    }
    fertigZahl.textContent = fertig.length;
    fertigZahl.classList.toggle("leer", !fertig.length);
    fertigText.textContent = `von ${da.length} fertig`;
    fertigNamen.hidden = !sicht.namen || !fertig.length;
    fertigNamen.textContent = sicht.namen ? fertig.map((e) => name.get(e.clientId)).join(", ") : "";

    const anAlle = (t.nachricht?.messages ?? []).find((m) => !m.to);
    gelesen.textContent = anAlle ? `gelesen: ${anAlle.readBy.length} von ${Math.max(name.size, anAlle.readBy.length)}` : "";
    senden.disabled = da.length === 0;
    ziehen.disabled = da.length === 0;
    dran.textContent = sicht.namen || sicht.gezogen ? name.get(t.zufall?.currentId) ?? "" : "";
    verbunden.textContent = `${da.length} verbunden`;
    breit = st.room.boardOnline && (st.room.layout?.aspect ?? 0) > FENSTER_FORM;
    passeAn();
  }

  let breit = false;
  /** Zeigt den Bereich, wenn unter der Bühne genug Platz ist. */
  function passeAn() {
    // Beim Tippen nicht: Die Bildschirmtastatur macht das Fenster niedriger.
    if (!el.hidden && el.contains(document.activeElement) && document.activeElement === text) return;
    const r = buehne.getBoundingClientRect();
    const frei = window.innerHeight - (r.bottom + window.scrollY) - 30;
    const schmal = r.width < SCHMAL;
    const noetig = (schmal ? HOCH_ZWEISPALTIG : HOCH) - (el.hidden ? 0 : SPANNE);
    el.hidden = !r.width || window.innerWidth <= 700 || frei < noetig;
    if (el.hidden) return;
    const mitTipp = breit && frei >= TIPP_HOCH && !schmal && !localStorage.getItem(TIPP_KEY);
    tipp.hidden = !mitTipp;
    el.classList.toggle("schmal", schmal);
    el.style.maxWidth = `${Math.round(r.width)}px`;
    const hoehe = schmal ? frei / 2 : frei - (mitTipp ? 42 : 0);
    el.style.setProperty("--ku-hoch", `${Math.floor(hoehe - 22)}px`);
  }
  new ResizeObserver(passeAn).observe(buehne);
  window.addEventListener("resize", passeAn);
  text.addEventListener("blur", passeAn);

  // Wartezeiten weiterzählen.
  setInterval(() => {
    if (last && !el.hidden) update(last);
  }, 30000);

  return { update };
}
