// Frontend des Meldungen-Werkzeugs.
// Tafel: nur Anzahlen. Lehrkraft: Liste mit Namen. Schüler: eigene Meldung.
// Auf Wunsch fragt es nach dem Ort, wenn die Klasse im Gebäude verteilt ist.
import { abschnitt, fuss, h, kurz } from "/js/client.js";
import { symbol } from "/js/symbole.js";

const LABELS = { fertig: "Ich bin fertig", hilfe: "Ich brauche Hilfe" };

export function mount(el, role, ctx) {
  el.classList.add("meldungen", `meldungen-${role}`);

  if (role === "tafel") {
    const fertig = h("strong", {}, "0");
    const hilfe = h("strong", {}, "0");
    const orte = h("ul", { class: "ort-tafel", hidden: true });
    el.append(
      h("div", { class: "counts" },
        h("div", { class: "count fertig" }, fertig, h("span", {}, "fertig")),
        h("div", { class: "count hilfe" }, hilfe, h("span", {}, "brauchen Hilfe")),
      ),
      orte,
    );
    return {
      update(v) {
        fertig.textContent = v?.counts?.fertig ?? 0;
        hilfe.textContent = v?.counts?.hilfe ?? 0;
        const liste = v?.places ?? [];
        orte.hidden = liste.length === 0;
        el.classList.toggle("mit-orten", liste.length > 0);
        orte.replaceChildren(...liste.map((o) => h("li", {}, symbol("ort"), h("span", {}, o.place), h("b", {}, o.n))));
      },
    };
  }

  if (role === "lehrkraft") {
    const list = h("ul", { class: "entries" });
    const empty = h("p", { class: "muted" }, "Keine Meldungen.");
    const ort = ortEinstellungen(ctx);
    el.append(
      ort.inhalt,
      abschnitt("bedienen", empty, list),
      ort.darstellung,
      fuss({
        datenschutz: "Meldungen, Orte und Namen liegen nur im Arbeitsspeicher. Verliert ein Gerät die Verbindung, bleiben sie, bis der Schüler die Tafel verlässt, du ihn aus der Liste nimmst oder die Tafel endet. Die Tafel zeigt nur Anzahlen, keine Namen. Geräte werden nicht geortet.",
        rechts: [h("button", { class: "danger", onclick: () => ctx.action("deleteAll") }, "Alles löschen")],
      }),
    );
    return {
      update(v) {
        const entries = v?.entries ?? [];
        ort.update(v);
        empty.hidden = entries.length > 0;
        list.replaceChildren(
          ...entries.map((e) =>
            h("li", { class: e.status },
              h("span", { class: "badge" }, e.status === "hilfe" ? "Hilfe" : "Fertig"),
              h("span", { class: "name" }, e.name,
                v?.at?.[e.clientId] ? h("span", { class: "ort-klein" }, symbol("ort"), v.at[e.clientId]) : null),
              h("span", { class: "muted" }, new Date(e.since).toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" })),
              h("button", { class: "small", onclick: () => ctx.action("clear", { clientId: e.clientId }), "aria-label": `Meldung von ${e.name} erledigt` }, "Erledigt"),
            ),
          ),
        );
      },
    };
  }

  // Schüler
  let current = "";
  const buttons = Object.entries(LABELS).map(([status, label]) =>
    h("button", { class: `big ${status}`, "data-status": status, onclick: () => ctx.action("set", { status: current === status ? "" : status }) }, label),
  );
  const hint = h("p", { class: "muted" });
  const ort = ortSchueler(ctx);
  el.append(ort.el, h("div", { class: "row stack" }, buttons), hint);
  return {
    update(v) {
      current = v?.status ?? "";
      ort.update(v);
      // Beim Rückruf geht es nur noch ums Zurückkommen.
      buttons[0].hidden = zurueckgerufen(v);
      for (const b of buttons) b.classList.toggle("active", b.dataset.status === current);
      hint.textContent = current ? "Nochmal tippen, um die Meldung zurückzunehmen." : "";
    },
  };
}

/** Der Schüler soll zurückkommen und hat sich noch nicht zurückgemeldet. */
function zurueckgerufen(v) {
  return !!v?.ask && v.recall && v.place !== v.home;
}

/** Ort auf dem Schülergerät: auswählen, ändern, zurückmelden. */
function ortSchueler(ctx) {
  const el = h("div", { class: "ort-schueler", hidden: true });
  const text = h("input", { type: "text", maxlength: "30", placeholder: "Anderer Ort …", "aria-label": "Anderer Ort" });
  const form = h("form", { class: "ort-eigener" }, text, h("button", { type: "submit" }, "OK"));
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (!text.value.trim()) return;
    waehle(text.value.trim());
    text.value = "";
  });
  let view = null;
  let offen = false; // „Ändern“ getippt
  let gezeigt = "";

  function waehle(place) {
    offen = false;
    ctx.action("place", { place });
    zeige();
  }

  function zeige() {
    const v = view;
    el.hidden = !v?.ask;
    if (!v?.ask) {
      offen = false;
      return;
    }
    // Nur neu aufbauen, wenn sich etwas ändert: Sonst verliert das Textfeld
    // bei jeder Meldung aus der Klasse den Fokus.
    const art = zurueckgerufen(v) ? "zurueck" : v.place && !offen ? "gewaehlt" : "wahl";
    const key = JSON.stringify([art, v.place, v.places, v.own, v.nr, v.members]);
    if (key === gezeigt) return;
    gezeigt = key;

    const wir = v.nr > 0;
    const gilt = wir && !v.recall ? h("p", { class: "muted ort-gilt" }, `Gilt für Gruppe ${v.nr}: ${v.members.join(", ")}`) : null;
    const teile = {
      zurueck: () => [
        h("strong", { class: "ort-frage" }, `Bitte kommt zurück: ${v.home}`),
        h("button", { class: "big primary", type: "button", onclick: () => ctx.action("back") }, "Ich bin wieder da"),
      ],
      gewaehlt: () => [
        h("div", { class: "ort-gewaehlt" }, symbol("ort"),
          h("span", {}, h("small", {}, wir ? "Ihr seid hier" : "Du bist hier"), h("strong", {}, v.place)),
          h("button", { class: "small", type: "button", onclick: () => { offen = true; zeige(); } }, "Ändern")),
        gilt,
      ],
      wahl: () => [
        h("strong", { class: "ort-frage" }, wir ? "Wo arbeitet ihr?" : "Wo arbeitest du?"),
        h("div", { class: "ort-wahl" }, [v.home, ...v.places].map((o) =>
          h("button", { type: "button", class: o === v.place ? "active" : "", onclick: () => waehle(o) }, symbol("ort"), o))),
        v.own ? form : null,
        gilt,
      ],
    };
    el.replaceChildren(...teile[art]().filter(Boolean));
  }

  return {
    el,
    update(v) {
      view = v;
      zeige();
    },
  };
}

/** Einstellungen der Lehrkraft: nach dem Ort fragen, Orte vorgeben. */
function ortEinstellungen(ctx) {
  let v = {};
  const sende = (neu) => ctx.action("places", { ask: !!v.ask, own: !!v.own, board: !!v.board, places: v.places ?? [], ...neu });
  const schalter = (feld, text) => {
    const input = h("input", { type: "checkbox", onchange: () => sende({ [feld]: input.checked }) });
    return { input, el: h("label", { class: "ort-schalter" }, input, h("span", {}, text)) };
  };
  const ask = schalter("ask", "Nach dem Ort fragen");
  const own = schalter("own", "Schüler dürfen einen anderen Ort eintippen");
  const board = schalter("board", "Orte mit Anzahl auf der Tafel zeigen");

  const chips = h("div", { class: "ort-chips" });
  const neu = h("input", { type: "text", maxlength: "30", placeholder: "Ort, z. B. U001", "aria-label": "Ort hinzufügen" });
  const form = h("form", { class: "ort-eigener" }, neu, h("button", { type: "submit", class: "small" }, "Hinzufügen"));
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const ort = neu.value.trim();
    if (!ort) return;
    sende({ places: [...(v.places ?? []), ort] });
    neu.value = "";
  });
  const box = h("div", { class: "ort-box", hidden: true },
    h("p", { class: "small-text muted" }, "Diese Orte tippen die Schüler an:"),
    chips, form, own.el,
    h("p", { class: "small-text muted" }, "Sind Gruppen gebildet, gilt eine Angabe für die ganze Gruppe. Wer wo ist, steht im Bereich „Klasse“ oben rechts."),
  );
  const boardHinweis = h("p", { class: "small-text muted" }, "Selbst eingetippte Orte heißen dort nur „anderer Ort“.");
  const inhalt = abschnitt("inhalt", ask.el, box);
  const darstellung = abschnitt("darstellung", board.el, boardHinweis);

  return {
    inhalt,
    darstellung,
    update(view) {
      v = view ?? {};
      ask.input.checked = !!v.ask;
      own.input.checked = !!v.own;
      board.input.checked = !!v.board;
      board.input.disabled = !v.ask;
      box.hidden = !v.ask;
      kurz(inhalt, v.ask ? "mit Ort" : "ohne Ort");
      kurz(darstellung, v.ask && v.board ? "mit Orten" : "nur Anzahlen");
      chips.replaceChildren(
        h("span", { class: "ort-chip fest", title: "Gehört immer dazu" }, symbol("ort"), v.home ?? ""),
        ...(v.places ?? []).map((o) => h("span", { class: "ort-chip" }, symbol("ort"), o,
          h("button", { type: "button", "aria-label": `${o} entfernen`, onclick: () => sende({ places: v.places.filter((x) => x !== o) }) }, "✕"))),
      );
    },
  };
}
