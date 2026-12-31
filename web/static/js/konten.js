// Lehrer-Konten der Lehrkraft-Ansicht: wer angemeldet ist, eigene PIN ändern,
// Konten einrichten und verwalten. Solange es keine Konten gibt, melden sich
// alle mit der gemeinsamen PIN an; konto() liefert dann null.
import { h } from "/js/client.js";

const $ = (id) => document.getElementById(id);
const alle = (sel) => document.querySelectorAll(sel);

/** Zwei gleiche Eingaben prüfen; liefert die PIN oder wirft einen Fehler. */
function neuePin(form) {
  const [a, b] = form.querySelectorAll("[data-neue-pin]");
  if (a.value.length < 6) throw new Error("Die PIN muss mindestens 6 Zeichen lang sein.");
  if (a.value !== b.value) throw new Error("Die beiden Eingaben sind verschieden.");
  return a.value;
}

function pinFeld(text, attrs = {}) {
  return h("label", {}, text, h("input", { type: "password", autocomplete: "new-password", maxlength: "64", required: true, "data-neue-pin": "", ...attrs }));
}

/**
 * api(pfad, optionen) fragt den Server, toast(text) zeigt eine Meldung,
 * beforeOpen() schließt andere Fenster, geaendert() wird gerufen, wenn sich das
 * angemeldete Konto geändert hat.
 */
export function kontenBereich({ api, toast, beforeOpen, geaendert }) {
  let ich = null;
  let klassen = [];
  let ausZentrale = false;
  let liste = [];
  let startPin = null; // { name, pin } nach dem Anlegen oder Zurücksetzen
  let offen = 0; // Konto, dessen Zeile gerade umbenannt oder bestätigt wird
  let art = ""; // "name", "pin" oder "loeschen"
  let anker = null;

  const fenster = $("kontenPanel");
  const inhalt = $("kontenInhalt");
  const pinFenster = $("pinPanel");

  function setze(konto) {
    ich = konto || null;
    for (const el of alle("[data-konto-name]")) {
      el.hidden = !ich || ausZentrale;
      el.textContent = ich ? `Angemeldet als ${ich.name}` : "";
    }
    // Aus der Zentrale steht in allen Apps gleich in der Leiste: 👤 Name · Lehrkraft
    // oder nur 👤 Admin. Das Zeichen ist je App eigen: hier steht die Figur vor der Tafel.
    const symbol = () => {
      const vorlage = document.createElement("template");
      vorlage.innerHTML = '<svg class="konto-symbol" viewBox="0 0 24 24" aria-hidden="true"><path class="tafel" d="M3.5 2h17A2.5 2.5 0 0 1 23 4.5v11a2.5 2.5 0 0 1-2.5 2.5h-17A2.5 2.5 0 0 1 1 15.5v-11A2.5 2.5 0 0 1 3.5 2z"/><path class="fuss" d="M8 18l-2 4.2M16 18l2 4.2"/><path class="figur" d="M12 4.4a3 3 0 1 1 0 6 3 3 0 0 1 0-6zM6.4 18a5.6 5.6 0 0 1 11.2 0z"/></svg>';
      return vorlage.content.firstChild;
    };
    for (const el of alle("[data-konto-wer]")) {
      el.hidden = !ich || !ausZentrale;
      el.title = !ich ? "" : ich.verwaltung ? "Angemeldet als Admin" : `Angemeldet als ${ich.name}, Lehrkraft`;
      el.replaceChildren(...(!ich ? [] : ich.verwaltung ? [symbol(), "Admin"] : [symbol(), h("span", { class: "konto-name" }, ich.name), " · Lehrkraft"]));
    }
    // Konten aus der Schulapp-Zentrale haben keine PIN.
    for (const el of alle('[data-konto="pin"]')) el.hidden = !ich || !!ich.zentrale;
    // Ohne Konten führt derselbe Knopf zum Einrichten.
    // Über die Zentrale angemeldet: Konten verwaltet die Zentrale.
    for (const el of alle('[data-konto="verwalten"]')) el.hidden = ausZentrale || (!!ich && !ich.verwaltung);
    for (const el of alle("[data-nur-verwaltung]")) el.hidden = !!ich && !ich.verwaltung;
    geaendert(ich, ausZentrale);
  }

  function lege(el) {
    el.style.left = el.style.top = "";
    if (window.matchMedia("(max-width: 700px)").matches || !anker) return;
    const a = anker.getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    el.style.left = `${Math.round(Math.max(8, Math.min(a.right - el.offsetWidth, vw - el.offsetWidth - 8)))}px`;
    el.style.top = `${Math.round(Math.max(8, Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8)))}px`;
  }

  function close({ focus = false } = {}) {
    const war = !fenster.hidden || !pinFenster.hidden;
    fenster.hidden = pinFenster.hidden = true;
    startPin = null; // steht danach nirgends mehr
    inhalt.replaceChildren();
    $("pinForm").reset();
    if (war && focus) anker?.focus();
  }

  const melde = (text = "") => ($("kontenFehler").textContent = text);
  async function versuche(fn) {
    melde();
    try {
      await fn();
    } catch (err) {
      melde(err.message);
    }
    if (!fenster.hidden) lege(fenster);
  }

  // ---- Konten einrichten ----
  function zeigeEinrichten() {
    $("kontenTitel").textContent = "Lehrer-Konten einrichten";
    const form = h("form", { class: "konten-form", onsubmit: (e) => {
      e.preventDefault();
      versuche(async () => {
        const pin = neuePin(form);
        setze(await api("/api/konten/einrichten", { method: "POST", body: JSON.stringify({ name: form.elements.name.value, pin }) }));
        toast("Konten sind eingerichtet. Du bist als Verwaltung angemeldet.");
        await hole();
      });
    } },
      h("label", {}, "Dein Name oder Kürzel", h("input", { name: "name", maxlength: "24", required: true, autocomplete: "username", autocapitalize: "off", spellcheck: "false" })),
      pinFeld("Neue PIN für dein Konto (mindestens 6 Zeichen)"),
      pinFeld("PIN wiederholen"),
      h("button", { class: "primary", type: "submit" }, "Konten einrichten"),
    );
    inhalt.replaceChildren(
      h("p", {}, "Bisher nutzen alle dieselbe PIN und sehen alle Tafeln. Mit Konten hat jede Lehrkraft eine eigene PIN, eigene Tafeln und eigene Vorlagen."),
      h("ul", { class: "konten-folgen small-text" },
        h("li", {}, "Dein Konto wird die Verwaltung: Es legt die anderen Konten an und setzt vergessene PINs zurück."),
        h("li", {}, "Die gemeinsame PIN gilt danach nicht mehr. Alle anderen Lehrkräfte werden abgemeldet und brauchen ein Konto."),
        h("li", {}, "Vorhandene Vorlagen und Verläufe bleiben für alle freigegeben. Ändern kann sie dann nur dein Konto, ebenso gehören dir die gerade laufenden Tafeln."),
        h("li", {}, "Zurück zur gemeinsamen PIN geht es nicht."),
      ),
      form,
    );
  }

  // ---- Konten verwalten ----
  async function hole() {
    liste = (await api("/api/konten")).konten;
    zeige();
  }

  const fertig = () => {
    offen = 0;
    zeige();
  };
  const oeffne = (k, was) => {
    offen = k.id;
    art = was;
    startPin = null;
    melde();
    zeige();
    inhalt.querySelector("[data-fokus]")?.focus();
  };

  function zeile(k) {
    if (offen === k.id && art === "name") {
      const form = h("form", { class: "row tpl-rename", onsubmit: (e) => {
        e.preventDefault();
        versuche(async () => {
          await api(`/api/konten/${k.id}/name`, { method: "PUT", body: JSON.stringify({ name: form.elements.name.value }) });
          offen = 0;
          if (k.id === ich.id) setze((await api("/api/konto")).konto);
          await hole();
        });
      } },
        h("input", { name: "name", value: k.name, maxlength: "24", required: true, "aria-label": "Neuer Name", "data-fokus": "" }),
        h("button", { class: "small primary", type: "submit" }, "OK"),
        h("button", { class: "small ghost", type: "button", onclick: fertig }, "Abbrechen"));
      return h("li", { class: "tpl-item" }, form);
    }
    if (offen === k.id) {
      const loeschen = art === "loeschen";
      return h("li", { class: "tpl-item konten-frage" },
        h("p", {}, loeschen
          ? `„${k.name}“ löschen? Laufende Tafeln werden beendet, private Vorlagen und Verläufe gelöscht. Freigegebene übernimmt die Verwaltung.`
          : `Neue Start-PIN für „${k.name}“? Die bisherige PIN gilt dann nicht mehr. Laufende Tafeln bleiben erhalten.`),
        h("div", { class: "tpl-actions" },
          h("button", { class: `small ${loeschen ? "danger" : "primary"}`, type: "button", "data-fokus": "", onclick: () => versuche(async () => {
            if (loeschen) {
              await api(`/api/konten/${k.id}`, { method: "DELETE" });
            } else {
              const { pin } = await api(`/api/konten/${k.id}/pin`, { method: "POST" });
              startPin = { name: k.name, pin };
            }
            offen = 0;
            await hole();
          }) }, loeschen ? "Konto löschen" : "Neue Start-PIN"),
          h("button", { class: "small ghost", type: "button", onclick: fertig }, "Abbrechen")));
    }
    return h("li", { class: "tpl-item" },
      h("div", { class: "tpl-info" },
        h("strong", {}, k.name),
        k.verwaltung || k.startPin || k.zentrale
          ? h("span", { class: "small-text muted" },
            k.zentrale ? "aus der Schulapp-Zentrale" : k.verwaltung ? "Verwaltung" : "hat noch die Start-PIN")
          : null),
      k.zentrale ? null : h("div", { class: "tpl-actions" },
        h("button", { class: "small ghost", type: "button", onclick: () => oeffne(k, "name") }, "Umbenennen"),
        k.verwaltung ? null : h("button", { class: "small ghost", type: "button", onclick: () => oeffne(k, "pin") }, "PIN zurücksetzen"),
        k.verwaltung ? null : h("button", { class: "small danger", type: "button", onclick: () => oeffne(k, "loeschen") }, "Löschen")));
  }

  function zeige() {
    $("kontenTitel").textContent = "Lehrer-Konten";
    const neu = h("form", { class: "tpl-save", onsubmit: (e) => {
      e.preventDefault();
      versuche(async () => {
        const { konto, pin } = await api("/api/konten", { method: "POST", body: JSON.stringify({ name: neu.elements.name.value }) });
        startPin = { name: konto.name, pin };
        offen = 0;
        await hole();
      });
    } },
      h("label", { class: "bg-label", for: "kontoNeu" }, "Neues Konto"),
      h("div", { class: "row tpl-save-row" },
        h("input", { id: "kontoNeu", name: "name", maxlength: "24", required: true, placeholder: "Name oder Kürzel", autocomplete: "off", autocapitalize: "off", spellcheck: "false" }),
        h("button", { class: "primary small", type: "submit" }, "Anlegen")));
    inhalt.replaceChildren(
      neu,
      h("div", { role: "status" }, startPin
        ? h("p", { class: "konten-startpin" },
            `Start-PIN für „${startPin.name}“: `, h("strong", { class: "select-all" }, startPin.pin),
            h("span", { class: "small-text" }, "Bitte jetzt weitergeben, sie wird nicht noch einmal angezeigt. Beim ersten Anmelden wird sie durch eine eigene PIN ersetzt."))
        : null),
      h("ul", { class: "tpl-list" }, ...liste.map(zeile)),
      h("p", { class: "muted small-text tpl-note" }, "Gespeichert werden nur Name oder Kürzel, die PIN als Prüfwert und wem Vorlagen und Verläufe gehören. "
        + "Tafeln anderer Lehrkräfte kann auch die Verwaltung nicht öffnen. Die eigene PIN der Verwaltung setzt nur der Server-Rechner zurück."),
    );
    if (!fenster.hidden) lege(fenster);
  }

  function verwalten(knopf) {
    beforeOpen();
    close();
    anker = knopf;
    offen = 0;
    melde();
    fenster.hidden = false;
    if (ich) versuche(hole);
    else zeigeEinrichten();
    lege(fenster);
  }

  // ---- Eigene PIN ----
  function pinAendern(knopf) {
    beforeOpen();
    close();
    anker = knopf;
    $("pinFehler").textContent = "";
    pinFenster.hidden = false;
    lege(pinFenster);
    $("pinAlt").focus();
  }

  function pinFormular(form, fehler, fertig) {
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      fehler.textContent = "";
      try {
        const neu = neuePin(form);
        await api("/api/konto/pin", { method: "POST", body: JSON.stringify({ alt: form.elements.alt?.value || "", neu }) });
        form.reset();
        fertig();
      } catch (err) {
        fehler.textContent = err.message;
      }
    });
  }
  pinFormular($("pinForm"), $("pinFehler"), () => {
    close({ focus: true });
    toast("Deine PIN ist geändert.");
  });

  $("kontenClose").addEventListener("click", () => close({ focus: true }));
  $("pinClose").addEventListener("click", () => close({ focus: true }));
  document.addEventListener("pointerdown", (e) => {
    if (!pinFenster.hidden && !e.target.closest("#pinPanel")) close();
    // Eine angezeigte Start-PIN soll nicht durch einen Klick daneben verschwinden.
    if (!fenster.hidden && !startPin && !e.target.closest("#kontenPanel")) close();
  }, true);
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && (!fenster.hidden || !pinFenster.hidden)) {
      e.preventDefault();
      close({ focus: true });
    }
  });

  return {
    konto: () => ich,
    /** Fragt, wer angemeldet ist. */
    async lade() {
      const antwort = await api("/api/konto");
      ausZentrale = !!antwort.zentrale;
      klassen = ausZentrale ? antwort.klassen || [] : [];
      setze(antwort.konto);
      return ich;
    },
    /** Klassen der Lehrkraft aus der Schulapp-Zentrale (leer ohne Zentrale). */
    klassen: () => klassen,
    /** Formular der Seite „Eigene PIN festlegen“ nach einer Start-PIN. */
    ersetzeStartPin: (form, fehler, weiter) => pinFormular(form, fehler, weiter),
    vergiss: () => ((ausZentrale = false), (klassen = []), setze(null)),
    verwalten,
    pinAendern,
    close,
  };
}
