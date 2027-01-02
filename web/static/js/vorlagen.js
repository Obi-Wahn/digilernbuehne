// Unterrichtsvorlagen und Unterrichtsverlauf der Lehrkraft-Ansicht.
//
// Eine Vorlage ist der gespeicherte Aufbau einer Tafel. Ein Verlauf reiht
// Vorlagen als Phasen aneinander; auf der laufenden Tafel behält jede Phase
// ihren Stand. Beides enthält nichts von Schülern. Mitgelieferte Einträge
// (mitgeliefert: true) lassen sich laden, aber nicht ändern.
import { h } from "/js/client.js";
import { symbol } from "/js/symbole.js";

const $ = (id) => document.getElementById(id);
const SCHMAL = window.matchMedia("(max-width: 700px)");

function fmtDate(ms) {
  return new Date(ms).toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" });
}

/** Knopf, der erst beim zweiten Klick innerhalb von 4 Sekunden auslöst. */
function sicherKnopf(text, frage, fn, attrs = {}) {
  let timer = 0;
  const reset = () => {
    clearTimeout(timer);
    timer = 0;
    btn.textContent = text;
    btn.classList.remove("armed");
  };
  const btn = h("button", { type: "button", ...attrs, class: `small danger ${attrs.class || ""}`, onclick: () => {
    if (timer) {
      reset();
      fn();
      return;
    }
    btn.textContent = frage;
    btn.classList.add("armed");
    timer = setTimeout(reset, 4000);
  } }, text);
  return btn;
}

/** Gehört der Eintrag der angemeldeten Lehrkraft (ohne Konten: allen)? */
const eigen = (t) => !t.mitgeliefert && !t.von;

/** Zeile zum Umbenennen; speichern(name) darf einen Fehler werfen. */
function umbenennen(name, speichern, fertig) {
  const input = h("input", { value: name, maxlength: "60", "aria-label": "Neuer Name" });
  const form = h("form", { class: "row tpl-rename", onsubmit: async (e) => {
    e.preventDefault();
    if (await speichern(input.value)) fertig();
  } },
    input,
    h("button", { class: "small primary", type: "submit" }, "OK"),
    h("button", { class: "small ghost", type: "button", onclick: fertig }, "Abbrechen"),
  );
  queueMicrotask(() => { input.focus(); input.select(); });
  return form;
}

/**
 * Bindet die Fenster „Vorlagen“ und „Verlauf“, die Phasenleiste und die
 * Auswahl beim Anlegen einer Tafel ein.
 *
 * api(pfad, optionen) fragt den Server, token() ist die Anmeldung, room() der
 * Raumcode, action(name, daten) eine Raum-Aktion, toast(text, knopf) zeigt
 * eine Meldung, beforeOpen() schließt andere Fenster. zeigeVorschau(phase)
 * zeigt eine Phase nur auf der Bühne der Lehrkraft, null wieder die Tafel.
 */
export function vorlagenBereich({ api, token, room, action, toast, beforeOpen, zeigeVorschau }) {
  let st = null; // letzter Zustand der Tafel
  let konto = null; // angemeldete Lehrkraft, null ohne Lehrer-Konten
  const verlauf = () => st?.room.flow || null;

  // ---- Laden ----
  const rueckgaengig = { text: "Rückgängig", onclick: () => action("restore") };

  async function laden(pfad, name, text, knopf) {
    const { hinweise } = await api(pfad, { method: "POST", body: JSON.stringify({ room: room() }) });
    toast(hinweise.length ? `„${name}“ ${text}, aber: ${hinweise.join("; ")}` : `„${name}“ ${text}.`, knopf);
  }

  // ---- Gespeicherte Einträge: Vorlagen nach Bereichen, Verläufe als Liste ----
  function sammlung({ pfad, wort, liste, fehler, leer, datei, laedt, bereiche }) {
    let eintraege = [];
    let umbenannt = 0;
    let gewaehlterBereich = ""; // angetippter Reiter
    let gewaehlt = 0; // angetippte Vorlage
    let mehr = false; // weitere Knöpfe der gewählten Vorlage

    const melde = (err) => { fehler.textContent = err?.message || ""; };
    async function versuche(fn) {
      melde();
      try {
        await fn();
        return true;
      } catch (err) {
        melde(err);
        return false;
      }
    }

    async function hole() {
      eintraege = (await api(`/api/${pfad}`))[pfad];
      zeige();
    }

    const umbenennZeile = (t) => umbenennen(t.name,
      (name) => versuche(() => api(`/api/${pfad}/${t.id}/name`, { method: "PUT", body: JSON.stringify({ name }) })),
      () => { umbenannt = 0; hole().catch(melde); });
    const angaben = (t) => h("div", { class: "tpl-info" },
      h("strong", {}, t.name),
      h("span", { class: "small-text muted" }, (t.inhalt.join(pfad === "verlaeufe" ? " → " : ", ") || "keine Werkzeuge auf der Tafel") + (t.mitgeliefert ? "" : ` · ${fmtDate(t.updated)}`)
        + (t.von ? ` · von ${t.von}` : konto && t.geteilt ? " · für alle freigegeben" : "")),
    );
    function ladeKnopf(t) {
      const [knopf, titel, fn] = laedt(t);
      return h("button", { class: "small primary", type: "button", title: titel, onclick: () => versuche(() => fn(t)) }, knopf);
    }
    /** Alle Knöpfe außer dem zum Laden. */
    const weitere = (t) => [
          konto && eigen(t) ? h("button", { class: "small ghost", type: "button",
            title: t.geteilt ? "Nur noch du siehst den Eintrag" : "Alle Lehrkräfte können den Eintrag laden, ändern kannst nur du",
            onclick: () => versuche(async () => {
              await api(`/api/${pfad}/${t.id}/geteilt`, { method: "PUT", body: JSON.stringify({ an: !t.geteilt }) });
              await hole();
            }) }, t.geteilt ? "Freigabe beenden" : "Für alle freigeben") : null,
          !eigen(t) ? null : h("button", { class: "small ghost", type: "button", onclick: () => { umbenannt = t.id; zeige(); } }, "Umbenennen"),
          h("button", { class: "small ghost", type: "button", title: "Als Datei herunterladen, z. B. für einen anderen Server",
            onclick: () => versuche(() => herunterladen(t)) }, "Datei"),
          !eigen(t) ? null : sicherKnopf("Löschen", "Wirklich löschen?", () =>
            versuche(() => api(`/api/${pfad}/${t.id}`, { method: "DELETE" })).then(() => hole().catch(melde))),
    ];

    function zeile(t) {
      if (umbenannt === t.id) return h("li", {}, umbenennZeile(t));
      return h("li", { class: "tpl-item" }, angaben(t), h("div", { class: "tpl-actions" }, ladeKnopf(t), ...weitere(t)));
    }

    // ---- Vorlagen: Reiter, Namen zum Antippen, darunter die gewählte ----
    function zeigeBereiche() {
      const fokus = document.activeElement?.closest?.("#tplPanel [data-merk]")?.dataset.merk;
      const inhalt = new Map([["Eigene", eintraege.filter((t) => !t.mitgeliefert)]]);
      for (const t of eintraege.filter((e) => e.mitgeliefert)) inhalt.set(t.bereich, [...(inhalt.get(t.bereich) || []), t]);
      const bereich = inhalt.has(gewaehlterBereich) ? gewaehlterBereich : inhalt.get("Eigene").length ? "Eigene" : [...inhalt.keys()][1] || "Eigene";
      const hier = inhalt.get(bereich);
      bereiche.reiter.replaceChildren(...[...inhalt].map(([name, list]) =>
        h("button", { type: "button", class: `small seg${name === bereich ? " active" : ""}`, "aria-pressed": String(name === bereich), "data-merk": name,
          onclick: () => { gewaehlterBereich = name; gewaehlt = umbenannt = 0; melde(); zeigeBereiche(); bereiche.nachWechsel(); } }, `${name} (${list.length})`)));
      for (const el of bereiche.nurEigene) el.hidden = bereich !== "Eigene";

      const gruppen = new Map();
      for (const t of hier) {
        const titel = t.mitgeliefert ? t.gruppe || "" : t.von ? "Von anderen freigegeben" : "";
        gruppen.set(titel, [...(gruppen.get(titel) || []), t]);
      }
      liste.replaceChildren(
        ...(bereich === "Eigene" && !hier.some(eigen) ? [h("p", { class: "muted small-text" }, leer)] : []),
        ...[...gruppen].flatMap(([titel, list]) => [
          titel ? h("p", { class: "tpl-gruppe" }, titel) : null,
          h("div", { class: "tpl-namen" }, ...list.map((t) =>
            h("button", { type: "button", class: `tpl-name${t.id === gewaehlt ? " gewaehlt" : ""}`, "aria-pressed": String(t.id === gewaehlt), "data-merk": t.id,
              onclick: () => { gewaehlt = t.id; umbenannt = 0; mehr = false; melde(); zeigeBereiche(); } }, t.name))),
        ].filter(Boolean)),
      );

      const t = hier.find((e) => e.id === gewaehlt);
      bereiche.auswahl.hidden = !hier.length;
      if (!t) bereiche.auswahl.replaceChildren(h("p", { class: "muted small-text" }, "Tippe eine Vorlage an, um sie zu laden."));
      else if (umbenannt === t.id) bereiche.auswahl.replaceChildren(umbenennZeile(t));
      else {
        const knoepfe = weitere(t).filter(Boolean);
        bereiche.auswahl.replaceChildren(
          h("div", { class: "tpl-zeile" }, angaben(t), h("div", { class: "tpl-actions" }, ladeKnopf(t),
            ...(eigen(t) ? [h("button", { type: "button", class: "small ghost", "aria-expanded": String(mehr), "data-merk": "mehr", onclick: () => { mehr = !mehr; zeigeBereiche(); } }, mehr ? "Weniger ▴" : "Mehr ▾")] : knoepfe))),
          ...(eigen(t) && mehr ? [h("div", { class: "tpl-actions" }, ...knoepfe)] : []),
        );
      }
      if (fokus) document.querySelector(`#tplPanel [data-merk="${CSS.escape(fokus)}"]`)?.focus({ preventScroll: true });
    }

    function zeige() {
      if (bereiche) return zeigeBereiche();
      const eigene = eintraege.filter(eigen);
      const fremde = eintraege.filter((t) => t.von);
      const mit = eintraege.filter((t) => t.mitgeliefert);
      liste.replaceChildren(
        h("li", { class: "tpl-gruppe" }, "Eigene"),
        ...(eigene.length ? eigene.map(zeile) : [h("li", { class: "muted small-text" }, leer)]),
        ...(fremde.length ? [h("li", { class: "tpl-gruppe" }, "Von anderen freigegeben"), ...fremde.map(zeile)] : []),
        ...(mit.length ? [h("li", { class: "tpl-gruppe" }, "Mitgeliefert"), ...mit.map(zeile)] : []),
      );
    }

    async function herunterladen(t) {
      const res = await fetch(`/api/${pfad}/${t.id}/datei`, { headers: { Authorization: `Bearer ${token()}` } });
      if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || "Herunterladen fehlgeschlagen");
      const url = URL.createObjectURL(await res.blob());
      const a = h("a", { href: url, download: `${t.name.replace(/[\\/:*?"<>|]/g, "-")}.dlb-${wort.toLowerCase()}.json` });
      document.body.append(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    }

    datei.addEventListener("change", (e) => {
      const file = e.target.files?.[0];
      e.target.value = "";
      if (!file) return;
      versuche(async () => {
        const t = await api(`/api/${pfad}/import`, { method: "POST", body: file });
        toast(`${wort} „${t.name}“ übernommen.`);
        await hole();
      });
    });

    return { hole, zeige, versuche, start: () => { umbenannt = gewaehlt = 0; mehr = false; melde(); zeige(); }, eintraege: () => eintraege };
  }

  /** Formular „unter einem Namen speichern“ mit Rückfrage bei gleichem Namen. */
  function speichern({ pfad, wort, form, input, row, knopf, liste }) {
    const sichere = (replace) => liste.versuche(async () => {
      try {
        const t = await api(`/api/${pfad}`, { method: "POST", body: JSON.stringify({ room: room(), name: input.value, replace }) });
        row.hidden = true;
        if (pfad === "vorlagen") input.value = "";
        toast(`${wort} „${t.name}“ gespeichert.`);
        await liste.hole();
      } catch (err) {
        if (!/es gibt schon ein/.test(err.message)) throw err;
        row.hidden = false;
        knopf.focus();
      }
    });
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      sichere(false);
    });
    knopf.addEventListener("click", () => sichere(true));
    input.addEventListener("input", () => (row.hidden = true));
  }

  const vorlagen = sammlung({
    pfad: "vorlagen", wort: "Vorlage", liste: $("tplList"), fehler: $("tplError"), datei: $("tplFile"),
    leer: "Noch keine eigene Vorlage gespeichert.",
    bereiche: {
      reiter: $("tplTabs"), auswahl: $("tplChosen"), nurEigene: [$("tplSave"), $("tplFileRow"), $("tplNote")],
      nachWechsel: () => fenster.tpl.lege(),
    },
    laedt: () => verlauf()
      ? ["Als Phase", "Hinten an den Verlauf dieser Tafel anhängen", (t) => laden(`/api/vorlagen/${t.id}/phase`, t.name, "als Phase angehängt")]
      : ["Laden", "Aufbau dieser Vorlage auf die Tafel bringen", async (t) => {
          const knopf = nichtLeer() ? rueckgaengig : null;
          await laden(`/api/vorlagen/${t.id}/laden`, t.name, "geladen", knopf);
          fenster.tpl.zu();
        }],
  });
  const verlaeufe = sammlung({
    pfad: "verlaeufe", wort: "Verlauf", liste: $("flowList"), fehler: $("flowError"), datei: $("flowFile"),
    leer: "Noch kein eigener Verlauf gespeichert.",
    laedt: () => ["Starten", "Diesen Verlauf auf der Tafel beginnen", async (t) => {
      const knopf = nichtLeer() ? rueckgaengig : null;
      await laden(`/api/verlaeufe/${t.id}/laden`, t.name, "gestartet", knopf);
      fenster.flow.zu();
    }],
  });
  const nichtLeer = () => !!verlauf() || (st?.room.shown || []).length > 0;

  speichern({ pfad: "vorlagen", wort: "Vorlage", form: $("tplSave"), input: $("tplName"), row: $("tplReplaceRow"), knopf: $("tplReplace"), liste: vorlagen });
  speichern({ pfad: "verlaeufe", wort: "Verlauf", form: $("flowSave"), input: $("flowName"), row: $("flowReplaceRow"), knopf: $("flowReplace"), liste: verlaeufe });

  // ---- Phasen im Fenster „Verlauf“ ----
  let phaseUmbenannt = 0;

  $("flowAdd").addEventListener("submit", (e) => {
    e.preventDefault();
    const id = $("flowAddSelect").value;
    if (!id) return action("phaseNew");
    const t = vorlagen.eintraege().find((v) => String(v.id) === id);
    verlaeufe.versuche(() => laden(`/api/vorlagen/${id}/phase`, t?.name || "Vorlage", "als Phase angehängt"));
  });
  for (const id of ["flowDelete", "flowEnd"]) {
    $(id).title = "Den Verlauf von dieser Tafel nehmen. Die gezeigte Phase bleibt stehen, gespeicherte Verläufe bleiben erhalten.";
    $(id).addEventListener("click", () => {
      action("flowEnd");
      toast("Verlauf gelöscht. Die gezeigte Phase bleibt auf der Tafel.", { text: "Rückgängig", onclick: () => action("flowBack") });
    });
  }
  for (const id of ["tplRestore", "flowRestore"]) $(id).addEventListener("click", () => action("restore"));

  // Ausgewählte Phase, deren Vorschau die Bühne zeigt (0 = die Tafel selbst).
  let vorschau = 0;

  async function waehle(p) {
    const f = verlauf();
    vorschau = !f || p.id === f.current ? 0 : p.id;
    const id = vorschau;
    zeigePhasen();
    if (SCHMAL.matches) $("stage").scrollIntoView({ block: "start" });
    if (!id) return zeigeVorschau(null);
    await verlaeufe.versuche(async () => {
      const bild = await api(`/api/rooms/${encodeURIComponent(room())}/phasen/${id}`);
      const i = verlauf()?.phases.findIndex((q) => q.id === id) ?? -1;
      // Inzwischen kann eine andere Phase gewählt oder das Fenster zu sein.
      if (vorschau === id && i >= 0) zeigeVorschau({ ...bild, titel: `${i + 1}. ${verlauf().phases[i].name}` });
    });
  }
  function vorschauEnde() {
    vorschau = 0;
    zeigeVorschau(null);
  }

  /** Werkzeuge einer Phase mit Symbol und Namen. */
  function werkzeuge(p) {
    const namen = Object.fromEntries((st?.available ?? []).map((i) => [i.id, i.name]));
    return h("span", { class: "phase-werkzeuge" }, ...(p.tools.length
      ? p.tools.map((id) => h("span", { class: "phase-werkzeug" }, symbol(id), namen[id] || id))
      : ["noch keine Werkzeuge"]));
  }

  function zeigePhasen() {
    const f = verlauf();
    $("flowRunning").hidden = $("flowKeep").hidden = !f;
    $("flowIntro").hidden = !!f;
    $("flowAddLabel").textContent = f ? "Phase anhängen" : "Neuen Verlauf beginnen";
    if (!f) return void $("flowPhases").replaceChildren();
    const fokus = document.activeElement?.closest?.("#flowPhases .phase-wahl")?.dataset.phase;
    $("flowPhases").replaceChildren(...f.phases.map((p, i) => {
      if (phaseUmbenannt === p.id) {
        return h("li", {}, umbenennen(p.name, async (name) => (action("phaseRename", { id: p.id, name }), true), () => { phaseUmbenannt = 0; zeigePhasen(); }));
      }
      const cur = p.id === f.current;
      const zu = vorschau ? p.id === vorschau : cur;
      return h("li", { class: `tpl-item phase-zeile${cur ? " jetzt" : ""}${zu ? " gewaehlt" : ""}`,
        onclick: (e) => e.target.closest("button, input") || waehle(p) },
        h("button", { class: "phase-wahl", type: "button", "data-phase": p.id, "aria-pressed": String(zu), title: "Auf der Bühne ansehen", onclick: () => waehle(p) },
          h("strong", {}, `${i + 1}. ${p.name}`),
          cur ? h("span", { class: "small-text muted" }, "gerade auf der Tafel") : null,
          werkzeuge(p)),
        h("div", { class: "tpl-actions" },
          h("button", { class: "small ghost", type: "button", disabled: i === 0, title: "Nach vorn", "aria-label": `${p.name} nach vorn`, onclick: () => action("phaseMove", { id: p.id, dir: -1 }) }, "↑"),
          h("button", { class: "small ghost", type: "button", disabled: i === f.phases.length - 1, title: "Nach hinten", "aria-label": `${p.name} nach hinten`, onclick: () => action("phaseMove", { id: p.id, dir: 1 }) }, "↓"),
          h("button", { class: "small ghost", type: "button", onclick: () => { phaseUmbenannt = p.id; zeigePhasen(); } }, "Umbenennen"),
          f.phases.length > 1 ? sicherKnopf("Entfernen", "Mit Stand löschen?", () => action("phaseRemove", { id: p.id })) : null,
          zu && !cur ? h("button", { class: "small primary", type: "button", title: "Die Tafel der Klasse auf diese Phase umschalten", onclick: () => geheZu(p) }, "Auf die Tafel") : null,
        ),
      );
    }));
    if (fokus) $("flowPhases").querySelector(`[data-phase="${fokus}"]`)?.focus({ preventScroll: true });
  }

  // ---- Phasenleiste über der Bühne ----
  function nachbar(dir) {
    const f = verlauf();
    if (!f) return null;
    return f.phases[f.phases.findIndex((p) => p.id === f.current) + dir] || null;
  }
  const geheZu = (p) => p && action("phase", { id: p.id });
  $("phasePrev").addEventListener("click", () => geheZu(nachbar(-1)));
  $("phaseNext").addEventListener("click", () => geheZu(nachbar(1)));

  function zeigeLeiste() {
    const f = verlauf();
    $("phaseBar").hidden = !f;
    if (!f) return;
    const hatteFokus = $("phaseList").contains(document.activeElement);
    $("phaseList").replaceChildren(...f.phases.map((p, i) => {
      const cur = p.id === f.current;
      return h("li", {},
        h("button", { type: "button", class: `phase-knopf${cur ? " jetzt" : p.opened ? " offen" : ""}`, "aria-current": cur ? "step" : null,
          title: cur ? "Gerade auf der Tafel" : p.opened ? "War schon dran, der Stand ist noch da" : "War noch nicht dran",
          onclick: () => geheZu(p) },
          h("span", { class: "phase-nr" }, String(i + 1)), h("span", { class: "phase-name" }, p.name)));
    }));
    $("phasePrev").disabled = !nachbar(-1);
    $("phaseNext").disabled = !nachbar(1);
    const jetzt = $("phaseList").querySelector(".jetzt");
    if (hatteFokus) jetzt?.focus({ preventScroll: true });
    // Nur die Leiste scrollen, nicht die Seite.
    const list = $("phaseList");
    if (jetzt) list.scrollLeft = jetzt.offsetLeft - (list.clientWidth - jetzt.offsetWidth) / 2;
  }

  // ---- Fenster ----
  function fensterFuer(el, btn, oeffne, { rechts = false, nachLage = () => {} } = {}) {
    const f = {
      offen: () => !el.hidden,
      zu() {
        const war = !el.hidden;
        el.hidden = true;
        btn.setAttribute("aria-expanded", "false");
        if (war) nachLage();
      },
      auf() {
        beforeOpen();
        for (const other of Object.values(fenster)) other.zu();
        el.hidden = false;
        btn.setAttribute("aria-expanded", "true");
        oeffne();
        f.lege();
      },
      // Unter den Knopf legen, ohne aus dem Bildschirm zu ragen. Auf schmalen
      // Bildschirmen liegt es unten am Rand (nur CSS).
      lege() {
        el.style.left = el.style.top = "";
        if (SCHMAL.matches) return nachLage();
        const a = btn.getBoundingClientRect();
        const vw = document.documentElement.clientWidth;
        el.style.left = `${Math.round(rechts ? vw - el.offsetWidth - 8 : Math.min(Math.max(8, a.left), vw - el.offsetWidth - 8))}px`;
        el.style.top = `${Math.round(Math.max(8, Math.min(a.bottom + 8, window.innerHeight - el.offsetHeight - 8)))}px`;
        nachLage();
      },
    };
    btn.addEventListener("click", () => (f.offen() ? f.zu() : f.auf()));
    document.addEventListener("pointerdown", (e) => {
      if (f.offen() && !el.contains(e.target) && !btn.contains(e.target)) f.zu();
    }, true);
    document.addEventListener("keydown", (e) => {
      if (e.key !== "Escape" || !f.offen()) return;
      f.zu();
      btn.focus();
    });
    return f;
  }
  const fenster = {};
  fenster.tpl = fensterFuer($("tplPanel"), $("tplButton"), () => {
    $("tplReplaceRow").hidden = true;
    vorlagen.start();
    vorlagen.hole().then(fenster.tpl.lege, (err) => ($("tplError").textContent = err.message));
  });
  fenster.flow = fensterFuer($("flowPanel"), $("flowButton"), () => {
    $("flowReplaceRow").hidden = true;
    $("flowName").value = verlauf()?.name || "";
    phaseUmbenannt = 0;
    zeigePhasen();
    verlaeufe.start();
    Promise.all([vorlagen.hole().then(fuelleAuswahl), verlaeufe.hole()])
      .then(fenster.flow.lege, (err) => ($("flowError").textContent = err.message));
  }, { rechts: true, nachLage: macheBuehneFrei });
  window.addEventListener("resize", () => fenster.flow.offen() && fenster.flow.lege());

  // Solange das Fenster „Verlauf planen“ rechts offen ist, rückt die Bühne
  // daneben, damit die gewählte Phase ganz zu sehen ist (wenn Platz ist).
  function macheBuehneFrei() {
    const wrap = $("stage").parentElement;
    wrap.style.paddingRight = wrap.style.paddingBottom = "";
    if ($("flowPanel").hidden) return vorschauEnde();
    if (!verlauf()) return;
    // Auf dem Handy liegt das Fenster unten: Platz zum Hochscrollen der Bühne.
    if (SCHMAL.matches) return void (wrap.style.paddingBottom = "60vh");
    const box = wrap.getBoundingClientRect();
    const weg = box.right - $("flowPanel").getBoundingClientRect().left + 8;
    if ($("stage").getBoundingClientRect().left + 360 < box.right - weg) wrap.style.paddingRight = `${Math.round(weg)}px`;
  }

  const optionen = (list, vor = "") => [
    ["Eigene", eigen], ["Freigegeben", (t) => t.von],
    ...[...new Set(list.filter((t) => t.mitgeliefert).map((t) => t.bereich))].map((b) => [b || "Mitgeliefert", (t) => t.mitgeliefert && t.bereich === b]),
  ].flatMap(([titel, passt]) => {
    const teil = list.filter(passt);
    return teil.length ? [h("optgroup", { label: vor ? `${vor}: ${titel}` : titel }, ...teil.map((t) => h("option", { value: vor ? `${vor === "Verläufe" ? "verlauf" : "vorlage"}:${t.id}` : String(t.id) }, t.name)))] : [];
  });
  function setzeOptionen(sel, ...kinder) {
    const vorher = sel.value;
    sel.replaceChildren(...kinder);
    if ([...sel.options].some((o) => o.value === vorher)) sel.value = vorher;
  }
  function fuelleAuswahl() {
    setzeOptionen($("flowAddSelect"), ...optionen(vorlagen.eintraege()), h("option", { value: "" }, "Leere Phase"));
  }

  let gezeigt = "";
  return {
    /** Neuer Zustand der Tafel (null = keine Tafel offen). */
    update(state) {
      st = state;
      $("tplRestore").hidden = $("flowRestore").hidden = !st?.room.canRestore;
      const key = JSON.stringify(verlauf());
      if (key === gezeigt) return;
      const lief = gezeigt && gezeigt !== "null";
      gezeigt = key;
      zeigeLeiste();
      const f = verlauf();
      if (vorschau && (!f || f.current === vorschau || !f.phases.some((p) => p.id === vorschau))) vorschauEnde();
      zeigePhasen();
      if (fenster.flow.offen()) fenster.flow.lege();
      // „Laden“ heißt im Verlauf „Als Phase“ und umgekehrt.
      if (!!lief !== !!verlauf()) vorlagen.zeige();
    },
    /** Angemeldete Lehrkraft (null ohne Lehrer-Konten). */
    setKonto(k) {
      konto = k;
      for (const el of document.querySelectorAll("[data-wer-sieht]")) {
        el.textContent = k
          ? "Was du speicherst, siehst nur du, bis du es für alle freigibst."
          : "Alle Lehrkräfte mit der PIN sehen, was hier gespeichert ist.";
      }
    },
    close() {
      for (const f of Object.values(fenster)) f.zu();
    },
    /** Auswahl beim Anlegen einer neuen Tafel füllen. */
    async loadStart() {
      const [a, b] = await Promise.all([api("/api/vorlagen"), api("/api/verlaeufe")]);
      setzeOptionen($("startTemplate"),
        h("option", { value: "" }, "leere Tafel"),
        ...optionen(b.verlaeufe, "Verläufe"), ...optionen(a.vorlagen, "Vorlagen"));
      $("startTemplateRow").hidden = false;
    },
    /** Womit die neue Tafel beginnen soll: {}, {vorlage: id} oder {verlauf: id}. */
    startWahl() {
      const [art, id] = $("startTemplate").value.split(":");
      return id ? { [art]: Number(id) } : {};
    },
  };
}
