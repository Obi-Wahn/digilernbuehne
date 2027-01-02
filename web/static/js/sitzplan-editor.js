// Große Ansicht der Lehrkraft zum Bearbeiten des Sitzplans, dazu Datei und
// PDF. Der Server hält den Plan; hier steht nur, was gerade ausgewählt ist.
import { h } from "/js/client.js";
import { alsPdf, einrasten, MAX_PLAETZE, RAUM_B, RAUM_H, rasterFeld, VORLAGEN, zeichne } from "/js/sitzplaene.js";

const FORMAT = "digilernbuehne-sitzplan";
// Der Server nimmt Nachrichten bis 16 KB an.
const MAX_DATEI = 15000;
const SCHMAL = matchMedia("(max-width: 700px)");

const knopf = (text, onclick, klasse = "small", attrs = {}) => h("button", { type: "button", class: klasse, onclick, ...attrs }, text);

// ---- Dialoge ----

/** Öffnet einen Dialog. bauen(zu) liefert den Inhalt, zu() schließt ihn. */
function dialog(titel, bauen, klasse = "") {
  const d = h("dialog", { class: `sp-dialog ${klasse}`, "aria-label": titel });
  const zu = () => d.close();
  d.append(
    h("div", { class: "panel-head" }, h("h2", {}, titel), knopf("✕", zu, "ghost icon-btn", { "aria-label": "Schließen", title: "Schließen (Esc)" })),
    ...[bauen(zu)].flat(),
  );
  d.addEventListener("close", () => d.remove());
  // Escape soll nur den Dialog schließen, nicht auch das Fenster dahinter.
  d.addEventListener("keydown", (e) => e.key === "Escape" && e.stopPropagation());
  d.addEventListener("click", (e) => e.target === d && zu());
  document.body.append(d);
  d.showModal();
  return d;
}

function herunterladen(blob, name) {
  const url = URL.createObjectURL(blob);
  const a = h("a", { href: url, download: name });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

const heute = () => new Date().toLocaleDateString("sv-SE"); // JJJJ-MM-TT

// ---- Datei und PDF ----

/** Speichert den Plan als Datei zum Wiederhochladen auf diesem Gerät. */
export function alsDateiSpeichern(v) {
  const personen = new Map(v.people.map((p) => [p.id, p]));
  const plan = {
    format: FORMAT,
    version: 1,
    scale: v.scale,
    front: v.front,
    left: v.left,
    right: v.right,
    tables: v.tables.map((t) => ({
      x: t.x, y: t.y, cols: t.cols, rows: t.rows, rot: t.rot, chair: t.chair,
      seats: t.seats.map((s) => ({ name: personen.get(s.person)?.name, manual: personen.get(s.person)?.manual, fixed: s.fixed, blocked: s.blocked })),
    })),
    without: v.people.filter((p) => !p.seated).map((p) => p.name),
  };
  herunterladen(new Blob([JSON.stringify(plan, null, 1)], { type: "application/json" }), `Sitzplan-${heute()}.dlb-sitzplan.json`);
}

/** Lässt eine Datei wählen und liefert den Plan darin, null ohne Auswahl. */
export function dateiWaehlen() {
  return new Promise((ok, fehler) => {
    const feld = h("input", { type: "file", accept: ".json,application/json", class: "visually-hidden", "data-sitzplan-datei": "" });
    const fertig = (fn, wert) => (feld.remove(), fn(wert));
    feld.addEventListener("cancel", () => fertig(ok, null));
    feld.addEventListener("change", async () => {
      const falsch = new Error("Das ist keine gültige Sitzplan-Datei.");
      try {
        const datei = feld.files[0];
        if (!datei) return fertig(ok, null);
        if (datei.size > 200_000) throw falsch;
        const p = JSON.parse(await datei.text());
        if (p?.format !== FORMAT || !Array.isArray(p.tables)) throw falsch;
        // Nur Bekanntes weitergeben; geprüft wird auf dem Server.
        const { format, version, scale, front, left, right, tables, without } = p;
        const plan = { format, version, scale, front, left, right, tables, without };
        if (new TextEncoder().encode(JSON.stringify(plan)).length > MAX_DATEI) throw new Error("Diese Sitzplan-Datei ist zu groß.");
        fertig(ok, plan);
      } catch (e) {
        fertig(fehler, e instanceof SyntaxError ? falsch : e);
      }
    });
    document.body.append(feld);
    feld.click();
  });
}

/** Fragt nach Überschrift und Seiten und lädt das PDF herunter. */
export function pdfDialog(v) {
  dialog("Als PDF speichern", (zu) => {
    const titel = h("input", { value: "Sitzplan", maxlength: "60", autocomplete: "off" });
    const klasse = h("input", { type: "checkbox", checked: true });
    const pult = h("input", { type: "checkbox", checked: true });
    const fehler = h("p", { class: "error small-text", role: "alert" });
    const form = h("form", { class: "sp-form", onsubmit: async (e) => {
      e.preventDefault();
      const sichten = [klasse.checked && "klasse", pult.checked && "pult"].filter(Boolean);
      if (!sichten.length) return void (fehler.textContent = "Bitte mindestens eine Seite wählen.");
      try {
        herunterladen(await alsPdf(v, { titel: titel.value.trim() || "Sitzplan", sichten }), `Sitzplan-${heute()}.pdf`);
        zu();
      } catch (err) {
        fehler.textContent = err.message;
      }
    } },
      h("label", {}, "Überschrift ", titel),
      h("label", { class: "inline" }, klasse, " Seite mit Sicht der Klasse (Tafel oben)"),
      h("label", { class: "inline" }, pult, " Seite mit Sicht vom Pult (Tafel unten)"),
      h("p", { class: "muted small-text" }, "Das PDF enthält die Namen und entsteht auf deinem Gerät."),
      fehler,
      h("div", { class: "row sp-rechts" }, knopf("Abbrechen", zu, ""), h("button", { type: "submit", class: "primary" }, "PDF speichern")),
    );
    return form;
  }, "schmal");
}

// ---- Große Ansicht ----

/** beiSicht() meldet, dass die Lehrkraft die Blickrichtung umgeschaltet hat. */
export function sitzplanEditor(ctx, beiSicht) {
  let v = null;
  let offen = false;
  let modus = "namen"; // oder "tische"
  let pult = true; // Sicht der Lehrkraft; Tafel und Schülergeräte zeigen die der Klasse
  let raster = false; // Tische rasten beim Verschieben ein
  let gewaehlt = null; // Person, die als Nächstes einen Platz bekommt
  let reiter = "plan"; // schmale Geräte: "plan" oder "liste"
  let geladen = false; // nach dem Laden einer Datei die Zusammenfassung zeigen
  let wartet = null; // danach öffnen, sobald der Zustand da ist
  let zug = null; // laufendes Ziehen
  let menue = null; // {el, anker, bauen}
  let toastUhr;
  let vorher = null; // Fokus vor dem Öffnen

  const titel = h("h2", {}, "Sitzplan");
  const rueck = knopf("↶ Rückgängig", () => tu("undo"));
  const vorlageBtn = knopf("Vorlage …", () => vorlagen());
  const raumBtn = knopf("Raum ▾", () => zeigeMenue(raumBtn, raumMenue));
  const zufallBtn = knopf("Zufällig setzen ▾", () => zeigeMenue(zufallBtn, zufallMenue), "small primary");
  const sichernBtn = knopf("Sichern ▾", () => zeigeMenue(sichernBtn, sichernMenue));
  const modusWahl = wahl("Was lässt sich bewegen?", [["namen", "Namen"], ["tische", "Tische"]], () => modus, (w) => {
    modus = w;
    gewaehlt = null;
    male();
  });
  const rasterBtn = knopf("Raster", () => {
    raster = !raster;
    // Zu sehen und zu gebrauchen ist es nur bei „Tische“.
    if (raster) {
      modus = "tische";
      gewaehlt = null;
    }
    male();
  }, "small sp-raster-knopf", { title: "Tische rasten beim Verschieben ein" });
  const sichtWahl = wahl("Ansicht", [[false, "Sicht der Klasse"], [true, "vom Pult"]], () => pult, (w) => {
    pult = w;
    male();
    beiSicht();
  });
  const reiterWahl = wahl("Darstellung", [["plan", "Plan"], ["liste", "Liste"]], () => reiter, (w) => ((reiter = w), male()));
  reiterWahl.el.classList.add("sp-reiter");
  const meldung = h("div", { class: "sp-hinweis", role: "status" });
  const ohneTitel = h("h3", {});
  const klassenInfo = h("p", { class: "sp-klasse small-text", hidden: true });
  const ohneHilfe = h("p", { class: "muted small-text" });
  const ohne = h("ul", { class: "sp-ohne" });
  const tipp = h("p", { class: "sp-tipp small-text", role: "status" });
  const neu = h("input", { placeholder: "Name ergänzen …", "aria-label": "Name ergänzen, mehrere mit Komma", maxlength: "600", autocomplete: "off" });
  const seite = h("aside", {}, ohneTitel, klassenInfo, ohne, tipp,
    h("form", { class: "sp-neu", onsubmit: (e) => {
      e.preventDefault();
      if (neu.value.trim()) tu("addPeople", { names: neu.value });
      neu.value = "";
    } }, neu, h("button", { type: "submit", class: "small", "aria-label": "Hinzufügen" }, "+")),
    ohneHilfe);
  const flaeche = h("div", { class: "sp-haupt" });
  const toast = h("div", { class: "sp-toast", role: "status", hidden: true });
  const wurzel = h("div", { class: "sp-gross", role: "dialog", "aria-modal": "true", "aria-label": "Sitzplan bearbeiten" },
    h("header", { class: "sp-leiste" }, titel, vorlageBtn,
      knopf("+ Einzeltisch", () => neuerTisch(1)), knopf("+ Zweiertisch", () => neuerTisch(2)),
      raumBtn, zufallBtn, rueck, modusWahl.el, rasterBtn, h("span", { class: "spacer" }), sichtWahl.el, sichernBtn, knopf("✕ Fertig", () => schliessen(), "small sp-fertig")),
    meldung, reiterWahl.el, h("div", { class: "sp-inhalt" }, seite, flaeche), toast);

  const tu = (action, data) => ctx.action(action, data);
  const person = (id) => v.people.find((p) => p.id === id);
  const tischVon = (id) => v.tables.find((t) => t.id === id);

  /** Umschalter aus mehreren Knöpfen. */
  function wahl(name, werte, lies, setze) {
    const knoepfe = werte.map(([w, text]) => h("button", { type: "button", onclick: () => setze(w) }, text));
    const el = h("div", { class: "sp-wahl", role: "group", "aria-label": name }, knoepfe);
    const male = () => knoepfe.forEach((b, i) => b.setAttribute("aria-pressed", String(werte[i][0] === lies())));
    male();
    return { el, male };
  }

  function sageMit(text, rueckgaengig) {
    clearTimeout(toastUhr);
    toast.replaceChildren(text, ...(rueckgaengig ? [knopf("Rückgängig", () => ((toast.hidden = true), tu("undo")))] : []));
    toast.hidden = false;
    toastUhr = setTimeout(() => (toast.hidden = true), 8000);
  }

  // ---- Menüs ----
  function schliesseMenue() {
    menue?.el.remove();
    menue = null;
  }
  function zeigeMenue(anker, bauen, klasse = "") {
    const gleich = menue?.anker === anker;
    schliesseMenue();
    if (gleich) return;
    menue = { el: h("div", { class: `sp-menue ${klasse}`, role: "group" }), anker, bauen };
    wurzel.append(menue.el);
    fuelleMenue();
    menue?.el.querySelector("button:not(:disabled)")?.focus();
  }
  function fuelleMenue() {
    const inhalt = menue.bauen();
    if (!inhalt) return schliesseMenue();
    // Den Fokus beim Neuaufbau auf demselben Knopf lassen.
    const knoepfe = [...menue.el.querySelectorAll("button")];
    const stelle = knoepfe.indexOf(document.activeElement);
    menue.el.replaceChildren(...inhalt);
    if (stelle >= 0) menue.el.querySelectorAll("button")[stelle]?.focus();
    // Der Anker kann neu gezeichnet sein (Plätze und Tische).
    const ziel = menue.anker.isConnected ? menue.anker : menue.anker.dataset?.key && wurzel.querySelector(`[data-key="${menue.anker.dataset.key}"]`);
    if (!ziel) return schliesseMenue();
    menue.anker = ziel;
    const a = ziel.getBoundingClientRect();
    const m = menue.el.getBoundingClientRect();
    const unten = a.bottom + 6 + m.height <= innerHeight - 8;
    menue.el.style.left = `${Math.max(8, Math.min(a.left, innerWidth - m.width - 8))}px`;
    menue.el.style.top = `${unten ? a.bottom + 6 : Math.max(8, Math.min(a.top - m.height - 6, innerHeight - m.height - 8))}px`;
  }
  const eintrag = (text, fn, attrs = {}) => knopf(text, () => (schliesseMenue(), fn()), attrs.klasse || "small", { disabled: attrs.aus });

  function raumMenue() {
    const zeile = (name, feld, werte) => h("div", { class: "sp-zeile" }, h("span", {}, name),
      wahl(name, werte, () => v[feld], (w) => tu("room", { front: v.front, left: v.left, right: v.right, [feld]: w })).el);
    const seiten = [["fenster", "Fensterseite"], ["tuer", "Türseite"], ["", "nichts"]];
    return [
      h("h3", {}, "Raum"),
      zeile("Vorn", "front", [["tafel", "Tafel"], ["bildschirm", "Bildschirm"], ["beides", "beides"], ["", "nichts"]]),
      zeile("Links", "left", seiten),
      zeile("Rechts", "right", seiten),
      knopf("⇄ Seiten tauschen", () => tu("room", { front: v.front, left: v.right, right: v.left })),
      h("p", { class: "muted small-text" }, "Links und rechts aus Sicht der Klasse. Gilt auch für Tafel, Schülergeräte und PDF und wird mit der Datei gesichert."),
    ];
  }

  function zufallMenue() {
    const warten = v.people.filter((p) => !p.seated && !p.absent);
    const fest = v.tables.flatMap((t) => t.seats).filter((s) => s.fixed).length;
    const gross = (name, text, all, aus) => {
      const b = knopf("", () => (schliesseMenue(), tu("random", { all })), "sp-eintrag", { disabled: aus });
      b.append(h("strong", {}, name), h("span", { class: "muted small-text" }, text));
      return b;
    };
    return [
      gross("Nur freie Plätze füllen", warten.length ? `${warten.length} ohne Platz ${warten.length === 1 ? "bekommt" : "bekommen"} einen zufälligen Platz, alle anderen bleiben sitzen.` : "Alle haben schon einen Platz.", false, !warten.length),
      gross("Alle neu mischen", fest ? `Alle bekommen einen zufälligen Platz, außer ${fest === 1 ? "dem festgehaltenen" : `den ${fest} festgehaltenen`}.` : "Alle bekommen einen zufälligen Platz.", true, !v.people.length),
      h("p", { class: "muted small-text" }, "Ein Schloss hält einen Platz fest: Platz antippen, dann „Festhalten“. Mit „Rückgängig“ kommt der vorige Plan zurück."),
    ];
  }

  function sichernMenue() {
    const leer = !v.tables.length;
    return [
      eintrag("Als Datei speichern", () => alsDateiSpeichern(v), { aus: leer }),
      eintrag("Als PDF …", () => pdfDialog(v), { aus: leer }),
      eintrag("Plan aus Datei laden …", async () => {
        try {
          const plan = await dateiWaehlen();
          if (!plan) return;
          geladen = true;
          tu("load", plan);
        } catch (e) {
          sageMit(e.message);
        }
      }),
      h("p", { class: "muted small-text" }, "Datei und PDF enthalten Namen und liegen nur auf deinem Gerät."),
    ];
  }

  function platzMenue(tid, i) {
    return () => {
      const s = tischVon(tid)?.seats[i];
      if (!s) return null;
      const p = person(s.person);
      if (!p) {
        return [h("strong", { class: "small-text" }, s.blocked ? "Freigehalten" : "Freier Platz"),
          eintrag(s.blocked ? "Nicht mehr freihalten" : "Platz freihalten", () => tu("block", { table: tid, seat: i, on: !s.blocked }))];
      }
      return [h("strong", { class: "small-text" }, p.name),
        eintrag(p.absent ? "✓ Fehlt heute" : "Fehlt heute", () => tu("absent", { person: p.id, on: !p.absent })),
        eintrag(s.fixed ? "Nicht mehr festhalten" : "Festhalten", () => tu("fix", { table: tid, seat: i, on: !s.fixed })),
        eintrag("Umsetzen", () => waehle(p.id)),
        eintrag("Vom Platz nehmen", () => tu("unseat", { person: p.id }))];
    };
  }

  function tischMenue(tid) {
    return () => tischVon(tid) && [
      knopf("⟳ Drehen", () => tu("turnTable", { id: tid })),
      eintrag("Löschen", () => tischWeg(tid), { klasse: "small danger" }),
    ];
  }

  // ---- Aktionen ----
  function waehle(id) {
    gewaehlt = gewaehlt === id ? null : id;
    // Bei „Tische“ nehmen die Plätze keine Namen an.
    if (gewaehlt !== null) modus = "namen";
    male();
  }

  function tippePlatz(tid, i, anker) {
    if (gewaehlt !== null) {
      const p = gewaehlt;
      gewaehlt = null;
      tu("seat", { person: p, table: tid, seat: i });
      male();
      return;
    }
    zeigeMenue(anker, platzMenue(tid, i), "reihe");
  }

  function tischWeg(tid) {
    const namen = tischVon(tid).seats.filter((s) => s.person).map((s) => s.label);
    tu("removeTable", { id: tid });
    const liste = namen.length > 1 ? `${namen.slice(0, -1).join(", ")} und ${namen.at(-1)}` : namen[0];
    sageMit(liste ? `Tisch gelöscht. ${liste} ${namen.length > 1 ? "stehen" : "steht"} jetzt unter „Ohne Platz“.` : "Tisch gelöscht.", true);
  }

  function neuerTisch(cols) {
    // Erste Stelle, an der kein Tisch steht; sonst die Mitte.
    const b = 92 * v.scale;
    const g = 66 * v.scale;
    const frei = (x, y) => v.tables.every((t) => {
      const dreh = t.rot ? Math.hypot(t.cols * b, t.rows * g) : 0;
      return Math.abs(t.x - x) >= ((dreh || t.cols * b) + cols * b) / 2 + 4 || Math.abs(t.y - y) >= ((dreh || t.rows * g) + g) / 2 + 4;
    });
    let ort = [RAUM_B / 2, 350];
    suche: for (let y = 70 + g / 2; y <= RAUM_H - g / 2; y += 20) {
      for (let x = 20 + (cols * b) / 2; x <= RAUM_B - 20 - (cols * b) / 2; x += 20) {
        const stelle = raster ? einrasten(x, y, v.scale) : [x, y];
        if (frei(...stelle)) {
          ort = stelle;
          break suche;
        }
      }
    }
    modus = "tische";
    gewaehlt = null;
    tu("addTable", { x: ort[0], y: ort[1], cols });
    male();
  }

  function vorlagen() {
    schliesseMenue();
    const anzahl = Math.min(MAX_PLAETZE, v.people.filter((p) => !p.absent).length || 24);
    dialog("Vorlage wählen", (zu) => {
      const feld = h("input", { type: "number", class: "num", min: "1", max: String(MAX_PLAETZE), value: String(anzahl) });
      const liste = h("ul", { class: "sp-vorlagen" });
      const baue = () => {
        const n = Math.max(1, Math.min(MAX_PLAETZE, parseInt(feld.value, 10) || 1));
        liste.replaceChildren(...VORLAGEN.map((vl) => {
          const plan = vl.bauen(n);
          const b = h("button", { type: "button", "data-vorlage": vl.id, onclick: () => (zu(), nimmVorlage(vl, plan)) },
            zeichne(plan, { mini: true, pult }), h("strong", {}, vl.name), h("span", { class: "muted small-text" }, vl.text));
          return h("li", {}, b);
        }));
      };
      feld.addEventListener("input", baue);
      baue();
      return [
        h("label", { class: "inline sp-anzahl" }, "Plätze (mindestens) ", feld), liste,
        h("p", { class: "muted small-text" }, "Danach kannst du jederzeit Tische verschieben, drehen, dazustellen oder löschen, auch während der Stunde."),
      ];
    }, "breit");
  }

  function nimmVorlage(vl, plan) {
    const setze = (keep) => tu("layout", { scale: plan.scale, tables: plan.tables, keep });
    const sitzend = v.tables.flatMap((t) => t.seats).filter((s) => s.person).map((s) => s.label);
    if (!sitzend.length) return setze(false);
    const plaetze = plan.tables.reduce((n, t) => n + t.cols * t.rows, 0);
    const uebrig = Math.max(0, sitzend.length - plaetze);
    let k = 0;
    const neuerPlan = { ...v, ...plan, tables: plan.tables.map((t) => ({ ...t, seats: Array.from({ length: t.cols * t.rows }, () => ({ label: sitzend[k++] })) })) };
    dialog(`Zu „${vl.name}“ wechseln?`, (zu) => [
      h("div", { class: "sp-paar" },
        h("figure", {}, h("figcaption", {}, "Bisher"), zeichne(v, { pult })),
        h("figure", {}, h("figcaption", {}, `Neu: ${vl.name}`), zeichne(neuerPlan, { pult }))),
      h("p", {}, uebrig ? `${uebrig} Schüler ${uebrig === 1 ? "hat" : "haben"} danach keinen Platz mehr und ${uebrig === 1 ? "steht" : "stehen"} unter „Ohne Platz“. ` : "Alle behalten einen Platz, der Reihe nach verteilt. ",
        "Den bisherigen Plan holst du mit „Rückgängig“ zurück."),
      h("div", { class: "row sp-rechts" }, knopf("Abbrechen", zu, ""),
        knopf("Nur Tische, Namen neu setzen", () => (zu(), setze(false)), ""),
        knopf("Übernehmen", () => (zu(), setze(true)), "primary")),
    ], "breit");
  }

  // ---- Zeichnen ----
  const GAST = "nicht in Klasse";
  function status(p) {
    if (v.people.some((q) => q.maybe?.includes(p.id))) return "wer?";
    if (p.guest) return GAST; // „fehlt“ zeigt dann der durchgestrichene Name
    if (p.absent) return "fehlt";
    return p.online || p.manual || p.waiting ? "" : "offline";
  }

  function maleMeldung() {
    const fragen = v.people.filter((p) => p.maybe?.length);
    const teile = [];
    if (geladen) {
      const sitzend = v.people.filter((p) => p.seated);
      const weg = sitzend.filter((p) => !p.online && !p.absent);
      const neue = v.people.filter((p) => p.online && !p.seated && !p.maybe?.length);
      const namen = (l) => (l.length && l.length <= 4 ? ` (${l.map((p) => p.label).join(", ")})` : "");
      teile.push(h("p", {}, h("strong", {}, "Plan aus Datei geladen. "), [
        `${sitzend.filter((p) => p.online).length} Namen zugeordnet`,
        weg.length ? `${weg.length} nicht verbunden${namen(weg)}, der Platz bleibt` : null,
        neue.length ? `${neue.length} neu${namen(neue)}` : null,
      ].filter(Boolean).join(" · "), " ", knopf("OK", () => ((geladen = false), male()))));
    }
    for (const p of fragen.slice(0, 3)) {
      teile.push(h("p", { class: "sp-frage" }, h("strong", {}, `„${p.name}“ könnte schon auf dem Plan stehen. Wer ist es?`),
        ...p.maybe.map((id) => person(id)).filter(Boolean).map((q) => knopf(q.label, () => tu("same", { person: p.id, as: q.id }), "small", { title: q.name })),
        knopf("Jemand anderes", () => tu("notSame", { person: p.id }))));
    }
    meldung.hidden = !teile.length;
    meldung.replaceChildren(...teile);
  }

  function maleOhne() {
    const liste = v.people.filter((p) => !p.seated);
    ohneTitel.textContent = `Ohne Platz (${liste.length})`;
    klassenInfo.hidden = !v.roster;
    if (v.roster) {
      const gaeste = v.people.filter((p) => p.guest).length;
      klassenInfo.replaceChildren(h("strong", {}, `Klasse: ${v.roster} ${v.roster === 1 ? "Name" : "Namen"}`), h("br"),
        h("span", { class: "muted" }, `${v.people.filter((p) => p.listed && p.online).length} angemeldet${gaeste ? `, ${gaeste} nicht in der Klasse` : ""}`));
    }
    ohneHilfe.textContent = `${v.roster ? "Hier stehen alle Kinder der Klasse ohne Platz, auch ohne Anmeldung. Kursiv: noch nicht angemeldet." : "Hier stehen verbundene und von Hand ergänzte Schüler ohne Platz."} Mehrere Namen mit Komma trennen.`;
    ohne.replaceChildren(...liste.map((p) => {
      const b = h("button", { type: "button", class: `sp-name-knopf${p.id === gewaehlt ? " an" : ""}${p.absent ? " fehlt" : ""}${p.waiting ? " wartet" : ""}`, "data-key": `p${p.id}`, "aria-pressed": String(p.id === gewaehlt) },
        p.name, p.absent ? h("span", { class: "small-text" }, " fehlt") : null, p.guest ? [" ", h("span", { class: "gast-hinweis" }, GAST)] : null);
      b.addEventListener("click", () => zug?.gezogen || waehle(p.id));
      b.addEventListener("pointerdown", (e) => beginne(e, { art: "name", person: p.id }));
      return h("li", {}, b,
        knopf(p.absent ? "da" : "fehlt", () => tu("absent", { person: p.id, on: !p.absent }), "small ghost", { "aria-label": `${p.name} ${p.absent ? "ist da" : "fehlt heute"}` }),
        p.online || p.listed ? null : knopf("✕", () => tu("removePerson", { person: p.id }), "small ghost", { "aria-label": `${p.name} von der Liste nehmen`, title: "Von der Liste nehmen" }));
    }));
    const p = gewaehlt !== null && person(gewaehlt);
    tipp.hidden = !p;
    tipp.replaceChildren(...(p ? [h("strong", {}, `${p.name} gewählt. `), "Tippe auf einen Platz. Sitzt dort schon jemand, tauschen die beiden."] : []));
  }

  function platzInfo(t, i, s) {
    const p = person(s.person);
    const st = p ? status(p) : s.blocked ? "freihalten" : gewaehlt === null ? "frei" : "";
    const beschriftung = `Platz: ${p ? p.name : s.blocked ? "freigehalten" : "frei"}${p && st ? `, ${st}` : ""}${p?.guest && p.absent ? ", fehlt" : ""}${p?.waiting ? ", noch nicht angemeldet" : ""}${s.fixed ? ", festgehalten" : ""}`;
    return {
      status: st, warnung: st === GAST, schloss: s.fixed,
      klasse: [p?.absent && "fehlt", p?.waiting && "wartet", !p && gewaehlt !== null && "ziel", p && p.id === gewaehlt && "an", s.blocked && "zu"].filter(Boolean).join(" "),
      attrs: modus === "namen" ? { "data-platz": `${t.id}:${i}`, "data-key": `s${t.id}-${i}`, tabindex: 0, role: "button", "aria-label": beschriftung } : {},
    };
  }

  function malePlan() {
    const svg = zeichne(v, {
      pult, platz: platzInfo, raster: raster && modus === "tische",
      tisch: (t) => (modus === "tische" ? { klasse: "beweglich", attrs: { "data-tisch": t.id, "data-key": `t${t.id}`, tabindex: 0, role: "button", "aria-label": `Tisch mit ${t.seats.length} ${t.seats.length === 1 ? "Platz" : "Plätzen"}, Pfeiltasten verschieben` } } : null),
    });
    svg.addEventListener("pointerdown", (e) => {
      const tisch = e.target.closest("[data-tisch]");
      const platz = e.target.closest("[data-platz]");
      if (tisch) beginne(e, { art: "tisch", id: Number(tisch.dataset.tisch), el: tisch, svg });
      else if (platz) {
        const [tid, i] = platz.dataset.platz.split(":").map(Number);
        beginne(e, { art: "platz", tid, i, el: platz, person: tischVon(tid).seats[i].person || null });
      }
    });
    svg.addEventListener("keydown", tasteImPlan);
    const leer = v.tables.length ? null : h("p", { class: "sp-leer muted" }, "Noch keine Tische. Wähle eine ", knopf("Vorlage", vorlagen), " oder stelle einzelne Tische dazu.");
    flaeche.replaceChildren(svg, ...(leer ? [leer] : []));
  }

  function maleListe() {
    flaeche.replaceChildren(h("ol", { class: "sp-liste" }, v.tables.map((t, n) => h("li", {},
      h("span", { class: "muted small-text" }, `${t.chair ? "Stuhl" : "Tisch"} ${n + 1}`),
      h("div", {}, t.seats.map((s, i) => {
        const info = platzInfo(t, i, s);
        const p = person(s.person);
        const b = h("button", { type: "button", class: info.klasse, "data-key": `s${t.id}-${i}`, "aria-label": info.attrs["aria-label"] },
          p ? s.label : s.blocked ? "freigehalten" : "frei", p && info.status ? h("span", { class: "small-text" }, ` ${info.status}`) : null, s.fixed ? " 🔒︎" : null);
        b.addEventListener("click", () => tippePlatz(t.id, i, b));
        return b;
      }))))));
  }

  function male() {
    if (!offen || !v || zug?.gezogen) return;
    if (gewaehlt !== null && !person(gewaehlt)) gewaehlt = null;
    // Nach dem Neuzeichnen steht der Fokus wieder auf demselben Platz.
    const key = wurzel.contains(document.activeElement) && document.activeElement.dataset.key;
    const liste = SCHMAL.matches && reiter === "liste";
    if (liste) modus = "namen";
    for (const w of [modusWahl, sichtWahl, reiterWahl]) w.male();
    rasterBtn.setAttribute("aria-pressed", String(raster));
    wurzel.classList.toggle("liste", liste);
    rueck.disabled = !v.undo;
    zufallBtn.disabled = !v.tables.length;
    maleMeldung();
    maleOhne();
    if (liste) maleListe();
    else malePlan();
    if (key) wurzel.querySelector(`[data-key="${key}"]`)?.focus({ preventScroll: true });
    if (menue) fuelleMenue();
  }

  // ---- Ziehen und Tasten ----
  function beginne(e, was) {
    if (e.button !== 0 || zug) return;
    zug = { ...was, zeiger: e.pointerId, x: e.clientX, y: e.clientY, gezogen: false };
    if (was.art === "tisch") {
      const t = tischVon(was.id);
      zug.von = [t.x, t.y];
      zug.matrix = was.svg.getScreenCTM().inverse();
    }
  }
  function ziehe(e) {
    if (!zug || e.pointerId !== zug.zeiger) return;
    const dx = e.clientX - zug.x;
    const dy = e.clientY - zug.y;
    if (!zug.gezogen) {
      if (Math.hypot(dx, dy) < 8 || (zug.art !== "tisch" && !zug.person)) return;
      zug.gezogen = true;
      schliesseMenue();
      if (zug.art !== "tisch") {
        zug.schild = h("div", { class: "sp-zug" }, person(zug.person)?.label || "");
        wurzel.append(zug.schild);
        if (modus === "tische") {
          // Nur den Plan neu zeichnen: Der gezogene Knopf muss stehen bleiben.
          modus = "namen";
          modusWahl.male();
          malePlan();
        }
      }
    }
    if (zug.art === "tisch") {
      const richtung = pult ? -1 : 1;
      const grenze = (w, max) => Math.max(0, Math.min(max, Math.round(w / 5) * 5));
      const t = tischVon(zug.id);
      if (!t) return;
      // Die Lage merkt sich das Ziehen selbst: Währenddessen kann ein neuer
      // Zustand kommen, etwa weil jemand beitritt.
      let [x, y] = [grenze(zug.von[0] + dx * zug.matrix.a * richtung, RAUM_B), grenze(zug.von[1] + dy * zug.matrix.d * richtung, RAUM_H)];
      if (raster) [x, y] = einrasten(x, y, v.scale);
      zug.ort = [x, y];
      const el = flaeche.querySelector(`[data-tisch="${zug.id}"]`);
      el?.setAttribute("transform", `translate(${pult ? RAUM_B - x : x} ${pult ? RAUM_H - y : y}) rotate(${t.rot || 0})`);
      return;
    }
    zug.schild.style.left = `${e.clientX + 8}px`;
    zug.schild.style.top = `${e.clientY + 8}px`;
    const ziel = document.elementFromPoint(e.clientX, e.clientY)?.closest("[data-platz]");
    if (ziel !== zug.ziel) {
      zug.ziel?.classList.remove("unter");
      ziel?.classList.add("unter");
      zug.ziel = ziel;
    }
  }
  function lasse(e) {
    if (!zug || e.pointerId !== zug.zeiger) return;
    const z = zug;
    z.schild?.remove();
    const abbruch = e.type === "pointercancel";
    if (z.gezogen) {
      // Der Klick nach dem Ziehen zählt nicht; er kommt gleich danach.
      setTimeout(() => {
        zug = null;
        male();
      });
      if (abbruch) return;
      if (z.art === "tisch") {
        const t = tischVon(z.id);
        if (t && z.ort) {
          [t.x, t.y] = z.ort; // bis die Antwort des Servers da ist
          tu("moveTable", { id: z.id, x: t.x, y: t.y });
        }
      } else if (z.ziel) {
        const [table, seat] = z.ziel.dataset.platz.split(":").map(Number);
        gewaehlt = null;
        tu("seat", { person: z.person, table, seat });
      } else if (z.art === "platz" && document.elementFromPoint(e.clientX, e.clientY)?.closest(".sp-inhalt aside")) {
        tu("unseat", { person: z.person });
      }
      return;
    }
    zug = null;
    if (abbruch) return;
    if (z.art === "platz") tippePlatz(z.tid, z.i, z.el);
    else if (z.art === "tisch") zeigeMenue(z.el, tischMenue(z.id), "reihe");
  }

  function tasteImPlan(e) {
    const platz = e.target.closest("[data-platz]");
    const tisch = e.target.closest("[data-tisch]");
    const los = e.key === "Enter" || e.key === " ";
    if (platz && los) {
      const [tid, i] = platz.dataset.platz.split(":").map(Number);
      tippePlatz(tid, i, platz);
    } else if (tisch) {
      const id = Number(tisch.dataset.tisch);
      const t = tischVon(id);
      // Mit Raster ein Feld weiter, mit Umschalt immer in kleinen Schritten.
      const feld = raster && !e.shiftKey;
      const [rx, ry] = (feld ? rasterFeld(v.scale) : e.shiftKey ? [5, 5] : [20, 20]).map((n) => (pult ? -n : n));
      const weg = { ArrowLeft: [-rx, 0], ArrowRight: [rx, 0], ArrowUp: [0, -ry], ArrowDown: [0, ry] }[e.key];
      if (weg) {
        const ziel = [t.x + weg[0], t.y + weg[1]];
        const [x, y] = feld ? einrasten(...ziel, v.scale) : ziel;
        tu("moveTable", { id, x, y });
      } else if (e.key === "Delete" || e.key === "Backspace") tischWeg(id);
      else if (los) zeigeMenue(tisch, tischMenue(id), "reihe");
      else return;
    } else return;
    e.preventDefault();
  }

  function taste(e) {
    if (e.target.closest?.("dialog")) return;
    const tippt = e.target.matches?.("input, textarea");
    if (e.key === "Escape") {
      if (menue) {
        const a = menue.anker;
        schliesseMenue();
        a.focus?.();
      } else if (gewaehlt !== null) waehle(gewaehlt);
      else schliessen();
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z" && !tippt) {
      if (v?.undo) tu("undo");
    } else return;
    e.preventDefault();
    e.stopPropagation(); // Escape schließt sonst auch das Einstellungsfenster
  }
  function daneben(e) {
    if (menue && !menue.el.contains(e.target) && !menue.anker.contains(e.target)) schliesseMenue();
  }

  // ---- Öffnen und Schließen ----
  let gesperrt = [];
  function oeffnen(dann = null) {
    if (!offen) {
      offen = true;
      vorher = document.activeElement;
      // Alles dahinter ist solange nicht bedienbar, nur Fehlermeldungen bleiben.
      gesperrt = [...document.body.children].filter((el) => !el.inert && el.id !== "error" && el.tagName !== "SCRIPT");
      for (const el of gesperrt) el.inert = true;
      document.body.append(wurzel);
      document.documentElement.classList.add("sp-offen");
      document.addEventListener("keydown", taste, true);
      document.addEventListener("pointerdown", daneben, true);
      window.addEventListener("pointermove", ziehe);
      window.addEventListener("pointerup", lasse);
      window.addEventListener("pointercancel", lasse);
      SCHMAL.addEventListener("change", male);
      vorlageBtn.focus();
    }
    if (!v) wartet = dann;
    else {
      male();
      if (dann === "vorlagen") vorlagen();
    }
  }
  function schliessen() {
    if (!offen) return;
    offen = false;
    zug?.schild?.remove();
    zug = gewaehlt = null;
    geladen = false;
    toast.hidden = true;
    schliesseMenue();
    wurzel.remove();
    for (const el of gesperrt) el.inert = false;
    document.documentElement.classList.remove("sp-offen");
    document.removeEventListener("keydown", taste, true);
    document.removeEventListener("pointerdown", daneben, true);
    window.removeEventListener("pointermove", ziehe);
    window.removeEventListener("pointerup", lasse);
    window.removeEventListener("pointercancel", lasse);
    SCHMAL.removeEventListener("change", male);
    vorher?.focus?.();
  }

  return {
    oeffnen,
    schliessen,
    /** Gilt gerade die Sicht vom Pult? */
    vomPult: () => pult,
    /** Beim nächsten Zustand die Zusammenfassung nach dem Laden zeigen. */
    geladen: () => (geladen = true),
    update(neuV) {
      v = neuV;
      male();
      if (offen && wartet) {
        wartet = null;
        vorlagen();
      }
    },
  };
}
