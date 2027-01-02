// Frontend von „Gruppen bilden“. Jede Gruppe hat eine Nummer und eine
// Farbe, damit Kinder ihre Gruppe auch auf dem eigenen Gerät schnell finden,
// und auf Wunsch ein Thema. Die Gruppen entstehen zufällig, oder die Schüler
// wählen sie auf ihrem Gerät selbst, bis die Lehrkraft sperrt.
import { abschnitt, fuss, h } from "/js/client.js";
import { entferneHinweis, zeigeHinweis } from "/js/hinweis.js";
import { ping } from "/js/klang.js";

const COLORS = ["#2563eb", "#dc2626", "#16a34a", "#d97706", "#7c3aed", "#0891b2", "#db2777", "#4d7c0f"];
export const groupColor = (nr) => COLORS[(nr - 1) % COLORS.length];

const MAX_GRUPPEN = 16;

/** Karte einer Gruppe. max > 0 zeigt „3/4“, name(i) kann Einträge ersetzen. */
function groupCard(g, max = 0, name = (i) => g.members[i]) {
  const li = h("li", { class: "gruppe" },
    h("h3", {}, h("span", {}, `Gruppe ${g.nr}`), max ? h("span", { class: "gruppe-zahl" }, `${g.members.length}/${max}`) : null),
    g.topic ? h("p", { class: "gruppe-thema" }, g.topic) : null,
    h("ul", {}, g.members.map((_, i) => h("li", {}, name(i)))),
  );
  // Über CSSOM statt style-Attribut, damit die Content-Security-Policy greift.
  li.style.setProperty("--g", groupColor(g.nr));
  return li;
}

export function mount(el, role, ctx) {
  el.classList.add("gruppen", `gruppen-${role}`);
  if (role === "tafel") return tafel(el);
  if (role === "lehrkraft") return lehrkraft(el, ctx);
  return schueler(el, ctx);
}

function tafel(el) {
  const list = h("ol", { class: "gruppen-list" });
  const empty = h("p", { class: "muted center" }, "Noch keine Gruppen gebildet.");
  const aufruf = h("p", { class: "gruppen-aufruf", hidden: true });
  el.append(empty, aufruf, list);
  return {
    update(v) {
      const groups = v?.groups ?? [];
      empty.hidden = groups.length > 0;
      aufruf.hidden = !v?.choosing;
      if (v?.choosing) {
        aufruf.replaceChildren(h("strong", {}, "Wählt eure Gruppe auf eurem Gerät."), v.open ? ` Noch ohne Gruppe: ${v.open}` : " Alle haben eine Gruppe.");
      }
      list.dataset.n = groups.length;
      list.replaceChildren(...groups.map((g) => groupCard(g, v.choosing ? v.max : 0)));
    },
  };
}

function lehrkraft(el, ctx) {
  let v = null;
  let art = null; // gewählter Reiter, null: wie auf dem Server
  let wahl = null; // angetipptes Kind (ID)
  const zahl = (feld) => parseInt(feld.value, 10) || 0;
  const knopf = (text, onclick, klasse = "") => h("button", { type: "button", class: klasse, onclick }, text);
  const feld = (wert, max, label, onchange) => h("input", { type: "number", min: "1", max: String(max), value: String(wert), class: "num", "aria-label": label, onchange });
  const selbst = () => art ?? !!v?.max;

  const reiter = [[false, "Zufällig"], [true, "Schüler wählen selbst"]].map(([wert, text]) => {
    const b = knopf(text, () => {
      art = wert;
      male();
    });
    b.male = () => b.setAttribute("aria-pressed", String(selbst() === wert));
    return b;
  });

  // Zufällig
  const by = h("select", { "aria-label": "Art der Einteilung", onchange: () => male() },
    h("option", { value: "anzahl" }, "Anzahl Gruppen"),
    h("option", { value: "groesse" }, "Personen pro Gruppe"),
  );
  const n = feld(4, 50, "Zahl", () => male());
  const alle = h("option", { value: "" });
  const verbunden = h("option", { value: "1" });
  const wen = h("select", { "aria-label": "Wer eingeteilt wird" }, alle, verbunden);
  const zufall = h("form", { class: "row", onsubmit: (e) => {
    e.preventDefault();
    art = null;
    ctx.action("make", { by: by.value, n: zahl(n), online: !wen.hidden && wen.value === "1" });
  } }, by, n, wen, h("button", { class: "primary", type: "submit" }, "Gruppen bilden"));

  // Schüler wählen selbst
  const groesse = () => {
    if (v?.max) ctx.action("resize", { n: zahl(anzahl), max: zahl(hoechstens) });
    else male();
  };
  const beimTippen = () => v?.max || male();
  const anzahl = feld(6, MAX_GRUPPEN, "Anzahl Gruppen", groesse);
  const hoechstens = feld(4, 50, "Höchstzahl je Gruppe", groesse);
  for (const f of [anzahl, hoechstens]) f.addEventListener("input", beimTippen);
  const warnung = h("p", { class: "late small-text", role: "status" });
  const starten = knopf("Auswahl starten", () => {
    art = wahl = null;
    ctx.action("choose", { n: zahl(anzahl), max: zahl(hoechstens) });
    ctx.releaseForStudents?.();
  }, "primary");
  const sperren = knopf("Gruppen sperren", () => ctx.action("lock"), "primary");
  const oeffnen = knopf("Auswahl wieder öffnen", () => {
    ctx.action("open");
    ctx.releaseForStudents?.();
  });
  const wahlTeil = h("div", { class: "gruppen-auswahl" },
    h("div", { class: "row" }, h("span", {}, "Gruppen"), anzahl, h("span", {}, "je höchstens"), hoechstens),
    warnung,
    h("div", { class: "row" }, sperren, oeffnen, starten));

  // Themen
  const themenZahl = h("span", { class: "muted" });
  const themenFelder = h("div", { class: "small-text" });
  const themen = h("details", { class: "gruppen-themen" }, h("summary", { class: "small-text" }, h("strong", {}, "Themen"), " ", themenZahl), themenFelder);
  const themaFeld = [];
  function maleThemen(anz) {
    while (themaFeld.length < anz) {
      const nr = themaFeld.length + 1;
      const f = h("input", { type: "text", maxlength: "40", "aria-label": `Thema der Gruppe ${nr}`, onchange: () => ctx.action("topics", { topics: themaFeld.map((x) => x.value) }) });
      f.zeile = h("span", {}, `Gruppe ${nr}`);
      themaFeld.push(f);
      themenFelder.append(f.zeile, f);
    }
    themaFeld.forEach((f, i) => {
      f.hidden = f.zeile.hidden = i >= anz;
      // Während des Tippens nichts überschreiben.
      if (f !== document.activeElement) f.value = v.topics?.[i] ?? "";
    });
    const gefuellt = (v.topics ?? []).slice(0, anz).filter(Boolean).length;
    themenZahl.textContent = gefuellt ? `(${gefuellt} eingetragen)` : "(freiwillig)";
  }

  const info = h("p", { class: "muted small-text", role: "status" });
  const menue = h("div", { class: "gruppen-menue", role: "group", hidden: true });
  const ohne = h("div", { class: "gruppen-ohne small-text", hidden: true });
  const list = h("ol", { class: "gruppen-list compact" });
  const fehlt = h("p", { class: "small-text", hidden: true });
  const kursiv = h("p", { class: "small-text muted", hidden: true }, "Kursiv: noch nicht angemeldet.");
  const rueck = knopf("↶ Rückgängig", () => ctx.action("undo"), "small");
  const rueckZeile = h("div", { class: "row" }, rueck);
  const clearBtn = knopf("Gruppen auflösen", () => {
    art = null;
    ctx.action("clear");
  }, "danger");
  el.append(
    abschnitt("bedienen",
      h("div", { class: "sp-wahl", role: "group", "aria-label": "Wie die Gruppen entstehen" }, reiter),
      zufall, wahlTeil, themen, info, menue, ohne, list, fehlt, kursiv,
      rueckZeile,
    ),
    fuss({
      datenschutz: "Namen und Gruppen liegen nur im Arbeitsspeicher und sind mit der Tafel weg. Die Klassenliste kommt, falls eingerichtet, aus der Schulapp-Zentrale. Jedes Gerät sieht nur seine eigene Gruppe. Nur solange die Schüler selbst wählen, sehen sie alle Gruppen mit Namen; wer nicht auf der Klassenliste steht, sieht dann nur die freien Plätze.",
      rechts: [clearBtn],
    }),
  );

  function kindKnopf(k) {
    return [
      h("button", {
        type: "button", class: `gruppen-kind${v.roster && !k.online ? " wartet" : ""}`, "data-kind": k.id, "aria-pressed": String(k.id === wahl),
        title: k.online ? "Umsetzen oder „Fehlt heute“" : "Nicht angemeldet. Umsetzen oder „Fehlt heute“",
        onclick: () => {
          wahl = wahl === k.id ? null : k.id;
          male();
        },
      }, k.name),
      k.guest ? h("span", { class: "gast-hinweis" }, "nicht in Klasse") : null,
    ];
  }

  function maleMenue(groups) {
    const gruppe = groups.find((g) => g.kids?.some((k) => k.id === wahl));
    const fehlend = v.absent.find((k) => k.id === wahl);
    const k = gruppe?.kids.find((x) => x.id === wahl) ?? fehlend ?? v.without.find((x) => x.id === wahl);
    if (!k) wahl = null;
    menue.hidden = !k;
    if (!k) return;
    menue.setAttribute("aria-label", `${k.name} umsetzen`);
    const tu = (aktion, daten) => () => {
      wahl = null;
      ctx.action(aktion, { clientId: k.id, ...daten });
      male();
    };
    menue.replaceChildren(...[
      h("strong", {}, k.name),
      groups.length ? h("span", { class: "small-text" }, "in Gruppe") : null,
      ...groups.map((g) => {
        const b = knopf(String(g.nr), tu("move", { group: g.nr }), "small");
        b.disabled = g === gruppe;
        b.setAttribute("aria-label", `In Gruppe ${g.nr}`);
        return b;
      }),
      gruppe ? knopf("Herausnehmen", tu("move", { group: 0 }), "small") : null,
      knopf(fehlend ? "Ist da" : "Fehlt heute", tu("absent", { on: !fehlend }), "small"),
    ].filter(Boolean));
  }

  function male() {
    if (!v) return;
    const groups = v.groups ?? [];
    const un = v.without ?? [];
    const liste = v.roster > 0;
    const modus = selbst();
    const laeuft = v.max > 0;
    const key = el.contains(document.activeElement) ? document.activeElement.dataset.kind : null;
    for (const b of reiter) b.male();

    zufall.hidden = modus;
    wen.hidden = !liste;
    alle.textContent = `Ganze Klasse (${v.everyone})`;
    verbunden.textContent = `Nur Angemeldete (${v.total})`;

    wahlTeil.hidden = !modus;
    for (const [f, wert] of [[anzahl, groups.length], [hoechstens, v.max]]) {
      if (laeuft && f !== document.activeElement) f.value = wert;
    }
    const plaetze = zahl(anzahl) * zahl(hoechstens);
    warnung.hidden = plaetze >= v.everyone || v.everyone === 0;
    warnung.textContent = `Die Plätze reichen nicht: ${plaetze} ${plaetze === 1 ? "Platz" : "Plätze"} für ${v.everyone} Schüler.`;
    sperren.hidden = !v.choosing;
    oeffnen.hidden = !laeuft || v.choosing;
    starten.hidden = v.choosing;
    starten.textContent = laeuft ? "Neu starten" : "Auswahl starten";
    starten.classList.toggle("primary", !laeuft);

    const geplant = modus ? zahl(anzahl) : by.value === "anzahl" ? zahl(n) : Math.floor(v.everyone / Math.max(1, zahl(n)));
    maleThemen(Math.min(MAX_GRUPPEN, Math.max(1, laeuft === modus && groups.length ? groups.length : geplant)));

    const alleKinder = [...groups.flatMap((g) => g.kids ?? []), ...un, ...v.absent];
    const gaeste = alleKinder.filter((k) => k.guest).length;
    const da = liste
      ? `${v.roster} in der Klassenliste, ${alleKinder.filter((k) => k.online && !k.guest).length} angemeldet${gaeste ? ` · ${gaeste} nicht in der Klasse` : ""}`
      : `${v.total} Schüler verbunden`;
    const drin = groups.reduce((s, g) => s + g.members.length, 0);
    info.replaceChildren(...(v.choosing
      ? [h("strong", {}, "Auswahl läuft. "), `${drin} von ${drin + un.length} haben eine Gruppe. Wechseln ist möglich, bis du sperrst.`]
      : laeuft ? [h("strong", {}, "Gesperrt. "), `${drin} von ${drin + un.length} haben eine Gruppe. Jedes Gerät zeigt nur die eigene.`]
        : [groups.length ? `${groups.length} Gruppen · ${da}. ${modus ? "Die Auswahl beginnt mit leeren Gruppen, die Themen bleiben." : "Nochmal klicken mischt neu."}` : `${da}.`]));

    maleMenue(groups);
    ohne.hidden = !un.length || !(groups.length || liste);
    ohne.classList.toggle("late", groups.length > 0);
    ohne.replaceChildren(
      h("strong", {}, groups.length ? "Noch ohne Gruppe: " : "Klasse: "), ...un.flatMap(kindKnopf).filter(Boolean).flatMap((x) => [x, " "]),
      groups.length ? h("div", {}, knopf(`Übrige verteilen (${un.length})`, () => ctx.action("addLate"), "small")) : "");
    list.replaceChildren(...groups.map((g) => groupCard(g, v.max, (i) => (g.kids ? kindKnopf(g.kids[i]) : g.members[i]))));
    fehlt.hidden = !v.absent.length;
    fehlt.replaceChildren("Fehlt heute: ", ...v.absent.flatMap((k) => [...kindKnopf({ ...k, online: true }).filter(Boolean), " "]));
    kursiv.hidden = !(liste && [...groups.flatMap((g) => g.kids ?? []), ...un].some((k) => !k.online));
    rueckZeile.hidden = !v.undo;
    clearBtn.hidden = !groups.length;
    if (key) [...el.querySelectorAll("[data-kind]")].find((b) => b.dataset.kind === key)?.focus({ preventScroll: true });
  }

  return {
    update(neu) {
      if (!neu) return;
      if (v && !!v.max !== !!neu.max) art = null;
      v = neu;
      male();
    },
  };
}

// Schüler: nur die eigene Gruppe, beim Wählen alle. Bei neuer Einteilung
// zusätzlich ein Hinweis über allem (js/hinweis.js), auch wenn die Kachel nicht
// zu sehen ist.
function schueler(el, ctx) {
  const box = h("div", {});
  el.append(box);
  let last = null; // {nr, members, choosing} der vorigen Ansicht

  function waehlen(v) {
    box.style.removeProperty("--g");
    box.className = "gruppen-waehlen";
    const nr = document.activeElement?.dataset.nr;
    box.replaceChildren(
      h("p", {}, h("strong", {}, v.nr ? `Du bist in Gruppe ${v.nr}. ` : "Wähle deine Gruppe. "), "Du kannst wechseln, bis die Lehrkraft sperrt."),
      h("ul", { class: "gruppen-wahl" }, v.groups.map((g) => {
        const ich = g.nr === v.nr;
        const frei = v.max - g.n;
        const namen = [...(g.members ?? []), ...(ich ? ["Du"] : [])].join(", ");
        const b = h("button", { type: "button", "aria-pressed": String(ich), "data-nr": g.nr, disabled: !ich && frei <= 0, onclick: () => ich || ctx.action("join", { group: g.nr }) },
          h("span", { class: "kopf" }, h("span", {}, `Gruppe ${g.nr}${ich ? " · deine Gruppe" : ""}`), h("span", {}, frei > 0 ? `noch ${frei} frei` : "voll")),
          g.topic ? h("strong", {}, g.topic) : null,
          namen ? h("span", {}, namen) : null);
        b.style.setProperty("--g", groupColor(g.nr));
        return h("li", {}, b);
      })),
      ...(v.nr ? [h("button", { type: "button", class: "small", onclick: () => ctx.action("quit") }, "Gruppe verlassen")] : []),
    );
    if (nr) box.querySelector(`[data-nr="${nr}"]`)?.focus({ preventScroll: true });
  }

  return {
    update(v) {
      // Neu eingeteilt: andere Gruppe oder jemand ist nicht mehr dabei. Kommen
      // nur Nachzügler dazu, gibt es keinen neuen Hinweis. Beim Wählen ändern
      // sich die Gruppen ständig, und das Kind hat sie vor sich.
      const now = { nr: v?.nr ?? 0, members: v?.members ?? [], choosing: !!v?.choosing };
      const changed = last !== null && now.nr !== 0 && !now.choosing &&
        (now.nr !== last.nr || (!last.choosing && last.members.some((n) => !now.members.includes(n))));
      last = now;
      if (v?.choosing) {
        entferneHinweis("gruppen");
        waehlen(v);
        return;
      }
      if (!v?.nr) {
        entferneHinweis("gruppen");
        box.style.removeProperty("--g");
        box.className = "gruppe-eigene none";
        box.replaceChildren(h("p", { class: "muted" }, "Du bist noch in keiner Gruppe."));
        return;
      }
      if (changed) {
        ping(600);
        const andere = v.members.length > 1 ? h("p", { class: "muted" }, `In deiner Gruppe: ${v.members.join(", ")}`) : null;
        zeigeHinweis("gruppen", { title: "Gruppen", text: `Du bist in Gruppe ${v.nr}${v.topic ? `: ${v.topic}` : "."}`, extra: andere, color: groupColor(v.nr) });
      }
      box.className = "gruppe-eigene";
      box.style.setProperty("--g", groupColor(v.nr));
      box.replaceChildren(
        h("p", { class: "label" }, "Deine Gruppe"),
        h("p", { class: "nr" }, String(v.nr)),
        ...(v.topic ? [h("p", { class: "thema" }, v.topic)] : []),
        h("ul", {}, v.members.map((n) => h("li", {}, n))),
      );
    },
    destroy() {
      entferneHinweis("gruppen");
    },
  };
}
