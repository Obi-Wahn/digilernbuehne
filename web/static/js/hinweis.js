// Hinweisfenster für Schülergeräte: erscheint über allem, damit niemand eine
// Mitteilung, „Du bist dran!“ oder die neue Gruppe übersieht, auch wenn die
// Kachel gerade nicht zu sehen ist.
//
// Mehrere Werkzeuge teilen sich ein Fenster. Jedes meldet seinen Hinweis
// unter einem eigenen Schlüssel an; gezeigt wird immer der älteste, nach
// „OK“ der nächste.
import { h } from "/js/client.js";

const queue = new Map(); // Schlüssel -> Hinweis, in Reihenfolge der Anmeldung
let el = null;
let parts = null;

function build() {
  const title = h("strong", {});
  const text = h("p", { class: "hinweis-text" });
  const extra = h("div", { class: "hinweis-extra" });
  const ok = h("button", { class: "primary", type: "button" });
  el = h("div", { class: "hinweis-pop", role: "alertdialog", "aria-live": "assertive", hidden: true },
    h("div", { class: "hinweis-karte card" }, title, text, extra, h("div", { class: "row" }, ok)),
  );
  ok.addEventListener("click", () => {
    const [key, n] = queue.entries().next().value ?? [];
    if (key === undefined) return;
    queue.delete(key);
    n.onOk?.();
    render();
  });
  document.body.append(el);
  parts = { title, text, extra, ok };
}

function render() {
  if (!el) build();
  const n = queue.values().next().value;
  el.hidden = !n;
  if (!n) return;
  if (n.color) el.style.setProperty("--hinweis-farbe", n.color);
  else el.style.removeProperty("--hinweis-farbe");
  parts.title.textContent = n.title;
  parts.text.textContent = "";
  parts.text.append(n.text ?? "");
  parts.text.hidden = !n.text;
  parts.extra.replaceChildren(...(n.extra ? [n.extra] : []));
  parts.ok.textContent = n.button || "OK";
}

/**
 * Zeigt einen Hinweis oder ersetzt den Hinweis mit demselben Schlüssel.
 * text darf ein String oder ein DOM-Knoten sein; extra ein weiterer Knoten
 * (z. B. Knöpfe zum Herunterladen). onOk läuft beim Klick auf den Knopf.
 */
export function zeigeHinweis(key, { title, text = "", extra = null, button = "OK", color = "", onOk = null }) {
  // Ein ersetzter Hinweis behält seinen Platz in der Reihe.
  queue.set(key, { title, text, extra, button, color, onOk });
  render();
}

/** Nimmt den Hinweis mit dem Schlüssel key weg (ohne onOk). */
export function entferneHinweis(key) {
  if (!queue.delete(key)) return;
  render();
}
