// Frontend des Sitzplans. Die Tafel zeigt den Plan mit kurzen Namen, ein
// Schülergerät nur den eigenen Platz. Die Lehrkraft bearbeitet ihn in einer
// großen Ansicht (js/sitzplan-editor.js); Zeichnung, Vorlagen und PDF stehen
// in js/sitzplaene.js.
import { abschnitt, fuss, h, kurz } from "/js/client.js";
import { zeichne } from "/js/sitzplaene.js";
import { dateiWaehlen, alsDateiSpeichern, pdfDialog, sitzplanEditor } from "/js/sitzplan-editor.js";

export function mount(el, role, ctx) {
  el.classList.add("sitzplan", `sitzplan-${role}`);

  if (role === "tafel") {
    return {
      update(v) {
        el.replaceChildren(v?.tables?.length ? zeichne(v) : h("p", { class: "muted center" }, "Noch kein Sitzplan."));
      },
    };
  }

  if (role === "schueler") {
    return {
      update(v) {
        if (!v?.tables?.length) {
          el.replaceChildren(h("p", { class: "muted center" }, "Noch kein Sitzplan."));
          return;
        }
        const sitzt = v.tables.some((t) => t.seats.some((s) => s.me));
        el.replaceChildren(
          h("p", { class: "sp-dein" }, sitzt ? "Dein Platz" : "Du hast noch keinen Platz."),
          zeichne(v, { eigen: true, platz: (t, i, s) => (s.me ? { klasse: "ich", name: "Du" } : null) }),
        );
      },
    };
  }

  let view = null;
  const editor = sitzplanEditor(ctx, maleVorschau);
  const mini = h("div", { class: "sp-vorschau page-board" });
  const info = h("p", { class: "muted small-text" });
  const fehler = h("p", { class: "error small-text", role: "alert" });
  const knopf = (text, onclick, klasse = "") => h("button", { type: "button", class: klasse, onclick }, text);
  const bearbeiten = knopf("Plan bearbeiten", () => editor.oeffnen(), "primary");
  const zufall = knopf("Zufällig neu setzen", () => ctx.action("random", { all: true }));
  const vorlage = knopf("Vorlage …", () => editor.oeffnen("vorlagen"));
  const datei = knopf("Als Datei speichern", () => alsDateiSpeichern(view));
  const pdf = knopf("Als PDF …", () => pdfDialog(view));
  const laden = knopf("Plan aus Datei laden …", async () => {
    fehler.textContent = "";
    try {
      const plan = await dateiWaehlen();
      if (!plan) return;
      editor.geladen();
      ctx.action("load", plan);
      editor.oeffnen();
    } catch (e) {
      fehler.textContent = e.message;
    }
  });
  let sicher;
  const loeschen = knopf("Alles löschen", () => {
    // Erst beim zweiten Klick, denn das lässt sich nicht zurücknehmen.
    if (!loeschen.classList.contains("armed")) {
      loeschen.classList.add("armed");
      loeschen.textContent = "Wirklich löschen?";
      sicher = setTimeout(entschaerfen, 4000);
      return;
    }
    entschaerfen();
    ctx.action("clear");
  }, "danger");
  function entschaerfen() {
    clearTimeout(sicher);
    loeschen.classList.remove("armed");
    loeschen.textContent = "Alles löschen";
  }
  const sichern = abschnitt("sichern",
    h("p", { class: "small-text" }, "Der Plan gilt nur, solange diese Tafel läuft. Zum Aufheben sicherst du ihn auf deinem Gerät. ",
      h("strong", {}, "Datei und PDF enthalten Namen.")),
    h("div", { class: "row" }, datei, pdf),
    h("div", { class: "row" }, laden),
    fehler);
  kurz(sichern, "als Datei oder PDF");
  el.append(
    abschnitt("bedienen", mini, info, h("div", { class: "row" }, bearbeiten, zufall, vorlage)),
    sichern,
    fuss({
      datenschutz: "Der Plan liegt nur im Arbeitsspeicher und ist mit „Tafel beenden“ gelöscht. Wer einen Platz hat, bleibt auch nach einem Verbindungsabbruch mit Namen auf dem Plan. Die Tafel zeigt Vornamen, jedes Schülergerät nur den eigenen Platz. Datei und PDF entstehen auf deinem Gerät.",
      rechts: [loeschen],
    }),
  );
  /** Kleiner Plan im Fenster, in derselben Blickrichtung wie die große Ansicht. */
  function maleVorschau() {
    if (!view) return;
    const plaetze = view.tables.reduce((n, t) => n + t.seats.length, 0);
    const ohne = view.people.filter((p) => !p.seated && !p.absent).length;
    const pult = editor.vomPult();
    mini.hidden = !view.tables.length;
    mini.replaceChildren(zeichne(view, { pult }));
    info.textContent = plaetze ? `${pult ? "Sicht vom Pult" : "Sicht der Klasse"} · ${plaetze} Plätze · ${ohne ? `${ohne} ohne Platz` : "alle haben einen Platz"}` : "Noch kein Plan. Beginne mit einer Vorlage.";
    for (const b of [zufall, datei, pdf]) b.disabled = !plaetze;
  }
  return {
    update(v) {
      if (!v) return;
      view = v;
      maleVorschau();
      editor.update(v);
    },
    destroy() {
      clearTimeout(sicher);
      editor.schliessen();
    },
  };
}
