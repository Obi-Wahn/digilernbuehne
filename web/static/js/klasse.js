// Bereich „Klasse“ der Lehrkraft: die Schülerliste oben rechts, erweitert um
// Meldungen, Mitteilungen, Zufallsauswahl und Gruppen. Er zeigt nur, was die
// Werkzeuge der Lehrkraft ohnehin liefern, und löst ihre Aktionen aus; eigene
// Daten hat er nicht.
//
//   - Meldungen: wer Hilfe braucht steht oben, mit Wartezeit; „erledigt“
//     nimmt die Meldung zurück.
//   - Mitteilung: an alle schreiben (mit „gelesen x von y“) oder einzelnen
//     über „schreiben“ am Namen.
//   - Zufallsauswahl: Namen ziehen, „dran“ am Namen.
//   - Gruppen: Gruppennummer am Namen.
//   - Orte (Meldungen mit „Nach dem Ort fragen“): Ort am Namen oder Liste nach
//     Orten, alle zurückrufen und sehen, wer sich zurückgemeldet hat.
//   - Offline: Wer nur die Verbindung verloren hat, bleibt mit Meldung, Ort und
//     Gruppe in der Liste.
//   - Klassenliste der Schulapp-Zentrale: wer noch nicht angemeldet ist und wer
//     nicht zur Klasse gehört.
import { h, serverNow } from "/js/client.js";
import { symbol } from "/js/symbole.js";
import { groupColor } from "/tools/gruppen.js";

export const MAX = 300;

/** Schickt eine Mitteilung an alle oder (to) an ein Kind; leerer Text zählt nicht. */
export function schreibe(tools, text, to = "") {
  const value = text.trim();
  if (!value) return false;
  tools.action("nachricht", "send", { text: value, to });
  // Ohne Freigabe sähen die Schüler die Mitteilung nicht.
  tools.release("nachricht");
  return true;
}

/** Zieht einen Namen; ohne Freigabe erführe das gezogene Kind nichts davon. */
export function zieheNamen(tools) {
  tools.action("zufall", "pick");
  tools.release("zufall");
}

/** „gerade eben“, „zuletzt vor 3 min“ */
export function zuletzt(sinceMs, nowMs) {
  const zeit = wartezeit(sinceMs, nowMs);
  return zeit === "jetzt" ? "gerade eben" : `zuletzt vor ${zeit}`;
}

/** Innerhalb der Reihenfolge Gruppen zusammenhalten, ohne Gruppe zuletzt. */
function mitGruppe(students, groupOf) {
  const nr = (s) => groupOf[s.clientId] ?? Infinity;
  return [...students].sort((a, b) => (nr(a) === nr(b) ? 0 : nr(a) - nr(b)));
}

/** „jetzt“, „1 min“, „12 min“ */
export function wartezeit(sinceMs, nowMs = Date.now()) {
  const min = Math.floor((nowMs - sinceMs) / 60000);
  return min < 1 ? "jetzt" : `${min} min`;
}

/**
 * Sortiert die Schüler: wer Hilfe braucht zuerst (wer am längsten wartet
 * oben), dann wer fertig ist, dann alle anderen in der bisherigen Reihenfolge.
 */
export function ordne(students, meldungen) {
  const m = new Map(meldungen.map((e) => [e.clientId, e]));
  const rang = (s) => ({ hilfe: 0, fertig: 1 })[m.get(s.clientId)?.status] ?? 2;
  return students
    .map((s, i) => ({ s, i }))
    .sort((a, b) => rang(a.s) - rang(b.s) || (rang(a.s) < 2 ? m.get(a.s.clientId).since - m.get(b.s.clientId).since : 0) || a.i - b.i)
    .map(({ s }) => s);
}

/**
 * Ordnet Schüler nach Orten: Orte mit Hilferuf zuerst, dann die vorgegebenen in
 * ihrer Reihenfolge, dann selbst eingetippte, der Klassenraum und zuletzt alle
 * ohne Ort. Liefert [Ort, Schüler[]], Ort "" heißt ohne Angabe.
 */
export function nachOrten(students, { at = {}, places = [], home = "", entries = [] }) {
  const hilfe = new Set(entries.filter((e) => e.status === "hilfe").map((e) => e.clientId));
  const orte = new Map();
  for (const s of students) {
    const ort = at[s.clientId] ?? "";
    if (!orte.has(ort)) orte.set(ort, []);
    orte.get(ort).push(s);
  }
  const rang = (ort) => {
    if (orte.get(ort).some((s) => hilfe.has(s.clientId))) return -1;
    if (ort === "") return places.length + 2;
    if (ort === home) return places.length + 1;
    const i = places.indexOf(ort);
    return i < 0 ? places.length : i;
  };
  return [...orte].sort(([a], [b]) => rang(a) - rang(b) || a.localeCompare(b, "de"));
}

/**
 * Wer in den Listen der Lehrkraft steht: alle Verbundenen und ohne Verbindung
 * nur, wer dort noch etwas hat. students ist nach Namen sortiert, weg nach
 * clientId.
 */
export function inDerListe(st) {
  const t = st.tools ?? {};
  const verbunden = st.room.students ?? [];
  const meld = t.meldungen?.entries ?? [];
  const groupOf = t.gruppen?.groupOf ?? {};
  const weg = new Map((st.room.away ?? [])
    .filter((s) => t.meldungen?.ask || s.listed || groupOf[s.clientId] || meld.some((e) => e.clientId === s.clientId))
    .map((s) => [s.clientId, s]));
  const students = [...verbunden, ...weg.values()].sort((a, b) => a.name.localeCompare(b.name, "de"));
  return { verbunden, weg, students };
}

/**
 * el: Container im schwebenden Fenster. tools: Zugriff auf die Tafel:
 * action(tool, action, data), released(id) (für Schüler sichtbar?),
 * release(id) (für Schülergeräte freigeben), openTool(id).
 */
export function klasse(el, tools) {
  const title = h("h2", { id: "studentsTitle" }, "Klasse");
  const chips = h("div", { class: "klasse-chips" });
  const meldHint = h("p", { class: "klasse-hinweis small-text", hidden: true },
    "Meldungen sind auf den Schülergeräten aus. ",
    h("button", { type: "button", class: "small", onclick: () => tools.release("meldungen") }, "Einschalten"),
  );

  // An alle schreiben
  const allText = h("input", { type: "text", maxlength: String(MAX), placeholder: "An alle schreiben …", "aria-label": "Mitteilung an alle" });
  const allBtn = h("button", { class: "primary small", type: "submit" }, "Senden");
  const allForm = h("form", { class: "klasse-schreiben" }, allText, allBtn);
  const allLast = h("p", { class: "klasse-letzte small-text muted" });
  allForm.addEventListener("submit", (e) => {
    e.preventDefault();
    if (send(allText.value, "")) allText.value = "";
  });

  // Zufall und Gruppen
  const pick = h("button", { type: "button", class: "small", onclick: () => zieheNamen(tools) }, "Namen ziehen");
  const dran = h("span", { class: "klasse-dran-info small-text" });
  const groupsBtn = h("button", { type: "button", class: "small ghost", onclick: () => tools.openTool("gruppen") }, "Gruppen …");
  const groupsInfo = h("span", { class: "small-text muted" });
  const werkzeuge = h("div", { class: "klasse-werkzeuge" }, pick, dran, h("span", { class: "spacer" }), groupsInfo, groupsBtn);

  // Orte
  const ansicht = { orte: false };
  const ansichtBtn = (orte, text) => h("button", {
    type: "button", class: "small", "aria-pressed": "false",
    onclick: () => {
      ansicht.orte = orte;
      update(last);
    },
  }, text);
  const namenBtn = ansichtBtn(false, "Namen");
  const orteBtn = ansichtBtn(true, "Orte");
  const rufText = h("input", { type: "text", maxlength: String(MAX), "aria-label": "Text des Rückrufs" });
  const rufForm = h("form", { class: "klasse-schreiben", hidden: true }, rufText, h("button", { class: "primary small", type: "submit" }, "Rufen"));
  const rufBtn = h("button", { type: "button", class: "small", "aria-expanded": "false" }, "Alle zurückrufen");
  rufBtn.addEventListener("click", () => {
    rufForm.hidden = !rufForm.hidden;
    rufBtn.setAttribute("aria-expanded", String(!rufForm.hidden));
    if (rufForm.hidden) return;
    rufText.value = "Bitte kommt zurück in den Klassenraum.";
    rufText.focus();
  });
  rufForm.addEventListener("submit", (e) => {
    e.preventDefault();
    if (!send(rufText.value, "")) return;
    tools.action("meldungen", "recall");
    tools.release("meldungen");
    rufForm.hidden = true;
    rufBtn.setAttribute("aria-expanded", "false");
  });
  const orteZeile = h("div", { class: "klasse-orte", hidden: true },
    h("div", { class: "klasse-ansicht", role: "group", "aria-label": "Liste ordnen" }, namenBtn, orteBtn),
    h("span", { class: "spacer" }), rufBtn);
  const rufZahl = h("strong", { role: "status" });
  const rufBalken = h("progress", { max: "1", value: "0", "aria-hidden": "true" });
  const rufHinweis = h("p", { class: "klasse-hinweis small-text" });
  const rufStand = h("div", { class: "klasse-ruf", hidden: true },
    h("div", {}, rufZahl, rufBalken,
      h("button", { type: "button", class: "small", onclick: () => tools.action("meldungen", "recallEnd") }, "Beenden")),
    rufHinweis);

  const list = h("ul", { id: "studentList", class: "klasse-liste" });
  const empty = h("p", { class: "muted small-text" }, "Noch niemand beigetreten.");
  const note = h("p", { class: "students-note" }, "Namen sind frei gewählt und werden nicht gespeichert. Mitteilungen an einzelne sieht nur dieser Schüler.");
  el.replaceChildren(title, chips, meldHint, allForm, allLast, werkzeuge, orteZeile, rufForm, rufStand, empty, list, note);

  const send = (text, to) => schreibe(tools, text, to);

  const rows = new Map(); // clientId -> {li, name, badges, mail, mailText, form, input}
  let offen = null; // clientId, an den gerade geschrieben wird

  function row(s) {
    let r = rows.get(s.clientId);
    if (r) return r;
    const name = h("span", { class: "klasse-name" });
    const badges = h("span", { class: "klasse-badges" });
    const mailText = h("span");
    const mail = h("button", { type: "button", class: "small ghost klasse-mail" }, symbol("brief"), mailText);
    const input = h("input", { type: "text", maxlength: String(MAX), "aria-label": `Mitteilung an ${s.name}` });
    const form = h("form", { class: "klasse-schreiben einzeln", hidden: true },
      input, h("button", { class: "primary small", type: "submit" }, "Senden"));
    const li = h("li", { class: "klasse-zeile" }, h("div", { class: "klasse-kopf" }, name, badges, mail), form);
    mail.addEventListener("click", () => {
      offen = offen === s.clientId ? null : s.clientId;
      for (const [id, x] of rows) x.form.hidden = id !== offen;
      if (offen) input.focus();
    });
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      if (send(input.value, s.clientId)) {
        input.value = "";
        offen = null;
        form.hidden = true;
      }
    });
    input.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        offen = null;
        form.hidden = true;
        mail.focus();
      }
    });
    r = { li, name, badges, mail, mailText, form, input };
    rows.set(s.clientId, r);
    return r;
  }

  let last = null;
  function update(st) {
    last = st;
    const { verbunden, weg, students } = inDerListe(st);
    const t = st.tools ?? {};
    const meld = t.meldungen?.entries ?? [];
    const ort = t.meldungen?.ask ? t.meldungen : null;
    const msgs = t.nachricht?.messages ?? [];
    const groupOf = t.gruppen?.groupOf ?? {};
    const dranId = t.zufall?.currentId || "";
    const now = serverNow();

    const fehlend = st.room.roster?.missing ?? [];
    title.textContent = `Klasse · ${verbunden.length} verbunden${weg.size ? `, ${weg.size} offline` : ""}${fehlend.length ? `, ${fehlend.length} nicht angemeldet` : ""}`;
    note.textContent = `${st.room.roster ? "Die Klassenliste kommt aus der Schulapp-Zentrale und wird hier nicht gespeichert." : "Namen sind frei gewählt und werden nicht gespeichert."} Mitteilungen an einzelne sieht nur dieser Schüler.`;
    const hilfe = meld.filter((e) => e.status === "hilfe").length;
    const fertig = meld.filter((e) => e.status === "fertig").length;
    // Ohne Meldung, aber verbunden. Sind Meldungen aus, sagt die Zahl nichts.
    const arbeiten = verbunden.filter((s) => !meld.some((e) => e.clientId === s.clientId)).length;
    chips.replaceChildren(...[
      h("span", { class: `klasse-chip hilfe${hilfe ? "" : " leer"}` }, `✋ ${hilfe} ${hilfe === 1 ? "braucht" : "brauchen"} Hilfe`),
      h("span", { class: `klasse-chip fertig${fertig ? "" : " leer"}` }, `✓ ${fertig} fertig`),
      arbeiten && tools.released("meldungen") ? h("span", { class: "klasse-chip arbeitet" }, `${arbeiten} ${arbeiten === 1 ? "arbeitet" : "arbeiten"}`) : null,
      meld.length ? h("button", { type: "button", class: "small ghost", onclick: () => tools.action("meldungen", "clearAll") }, "Alle zurücksetzen") : null,
    ].filter(Boolean));
    meldHint.hidden = tools.released("meldungen") || verbunden.length === 0;
    zeigeOrte(ort, students, weg, fehlend.length);

    const toAll = msgs.find((m) => !m.to);
    allLast.hidden = !toAll;
    if (toAll) {
      const read = toAll.readBy.length;
      const text = toAll.text || `${toAll.files.length === 1 ? "1 Datei" : `${toAll.files.length} Dateien`}`;
      allLast.textContent = `Zuletzt an alle: „${text.length > 60 ? `${text.slice(0, 57)}…` : text}“ · gelesen ${read} von ${Math.max(verbunden.length + weg.size, read)}`;
    }
    allBtn.disabled = verbunden.length === 0;
    pick.disabled = verbunden.length === 0;
    const dranName = students.find((s) => s.clientId === dranId)?.name;
    dran.textContent = dranName ? `dran: ${dranName}` : "";
    const nGroups = t.gruppen?.groups?.length ?? 0;
    groupsInfo.textContent = nGroups ? `${nGroups} Gruppen` : "";

    empty.hidden = students.length > 0;
    const ids = new Set(students.map((s) => s.clientId));
    for (const id of rows.keys()) if (!ids.has(id)) rows.delete(id);
    if (offen && !ids.has(offen)) offen = null;
    const m = new Map(meld.map((e) => [e.clientId, e]));
    const zeile = (s) => {
      const r = row(s);
      r.name.textContent = s.name;
      const e = m.get(s.clientId);
      const parts = [];
      const offline = weg.get(s.clientId);
      const platz = ort?.at?.[s.clientId];
      if (s.guest) parts.push(h("span", { class: "gast-hinweis", title: "Steht nicht auf der Klassenliste der Zentrale" }, "nicht in Klasse"));
      if (platz && !ansicht.orte) parts.push(h("span", { class: "ort-klein" }, symbol("ort"), platz));
      if (offline) parts.push(h("span", { class: "klasse-chip offline" }, `offline, ${zuletzt(offline.since, now)}`));
      if (e?.status === "hilfe") {
        parts.push(h("button", {
          type: "button", class: "klasse-chip hilfe", title: "Braucht Hilfe. Klicken: erledigt",
          "aria-label": `${s.name} braucht Hilfe (${wartezeit(e.since, now)}), als erledigt markieren`,
          onclick: () => tools.action("meldungen", "clear", { clientId: s.clientId }),
        }, `✋ ${wartezeit(e.since, now)}`, h("span", { class: "klasse-erledigt" }, " ✓")));
      } else if (e?.status === "fertig") {
        parts.push(h("span", { class: "klasse-chip fertig" }, "✓ fertig"));
      }
      if (s.clientId === dranId) parts.push(h("span", { class: "klasse-chip dran" }, "dran"));
      const nr = groupOf[s.clientId];
      if (nr) {
        const g = h("span", { class: "klasse-gruppe", title: `Gruppe ${nr}` }, `G${nr}`);
        g.style.setProperty("--g", groupColor(nr));
        parts.push(g);
      }
      const fehlt = !!ort?.recall && platz !== ort.home;
      if (fehlt) {
        parts.push(h("button", {
          type: "button", class: "small", "aria-label": `${s.name} ist da`,
          onclick: () => tools.action("meldungen", "present", { clientId: s.clientId }),
        }, "ist da"));
      } else if (offline) {
        parts.push(h("button", {
          type: "button", class: "small ghost", title: "Aus der Liste nehmen", "aria-label": `${s.name} aus der Liste nehmen`,
          onclick: () => tools.action("", "forget", { clientId: s.clientId }),
        }, "✕"));
      }
      r.mail.hidden = fehlt || !!offline;
      r.badges.replaceChildren(...parts);
      const priv = msgs.find((x) => x.to === s.clientId);
      r.mailText.textContent = priv ? (priv.readBy.length ? "gelesen" : "ungelesen") : "schreiben";
      r.mail.title = `${s.name} eine Mitteilung schreiben`;
      r.mail.setAttribute("aria-expanded", String(offen === s.clientId));
      if (r.mail.hidden && offen === s.clientId) offen = null;
      r.form.hidden = offen !== s.clientId;
      r.li.classList.toggle("hilfe", e?.status === "hilfe");
      r.li.classList.toggle("offline", !!offline);
      return r.li;
    };
    const geordnet = ordne(students, meld);
    const lis = ort && ansicht.orte
      ? nachOrten(mitGruppe(geordnet, groupOf), ort).flatMap(([name, kinder]) => [ortKopf(name, kinder.length), ...kinder.map(zeile)])
      : geordnet.map(zeile);
    if (fehlend.length) {
      fehltKopf.lastChild.textContent = fehlend.length;
      fehltNamen.textContent = fehlend.join(", ");
      lis.push(fehltKopf, fehltNamen);
    }
    // Nur umsortieren, wenn sich die Reihenfolge ändert: Umhängen nähme
    // einem gerade offenen Eingabefeld den Fokus.
    const same = lis.length === list.children.length && lis.every((li, i) => list.children[i] === li);
    if (!same) {
      const focus = document.activeElement;
      list.replaceChildren(...lis);
      if (focus && list.contains(focus)) focus.focus();
    }
  }

  // Wer laut Klassenliste noch gar nicht in der Tafel war
  const fehltKopf = h("li", { class: "klasse-ort ohne" }, h("strong", {}, "Nicht angemeldet"), h("span", { class: "muted" }));
  const fehltNamen = h("li", { class: "klasse-fehlt" });

  const koepfe = new Map(); // Ort -> Überschrift
  function ortKopf(name, n) {
    let k = koepfe.get(name);
    if (!k) {
      k = h("li", { class: `klasse-ort${name ? "" : " ohne"}` }, symbol("ort"), h("strong", {}, name || "Noch ohne Ort"), h("span", { class: "muted" }));
      koepfe.set(name, k);
    }
    k.lastChild.textContent = n;
    return k;
  }

  /** Umschalter, Rückruf und wie viele sich zurückgemeldet haben. */
  function zeigeOrte(ort, students, weg, nichtDa) {
    orteZeile.hidden = !ort;
    namenBtn.setAttribute("aria-pressed", String(!ansicht.orte));
    orteBtn.setAttribute("aria-pressed", String(ansicht.orte));
    rufBtn.hidden = !!ort?.recall;
    rufBtn.disabled = students.length === 0;
    if (!ort || ort.recall) rufForm.hidden = true;
    rufStand.hidden = !ort?.recall;
    if (!ort?.recall) return;
    const fehlen = students.filter((s) => ort.at[s.clientId] !== ort.home);
    const offline = fehlen.filter((s) => weg.has(s.clientId)).length;
    rufZahl.textContent = `${students.length - fehlen.length} zurückgemeldet · ${fehlen.length} ${fehlen.length === 1 ? "fehlt" : "fehlen"}`;
    rufBalken.value = students.length ? (students.length - fehlen.length) / students.length : 0;
    rufHinweis.textContent = (offline ? `${offline} ${offline === 1 ? "Gerät ist" : "Geräte sind"} offline und ${offline === 1 ? "hat" : "haben"} den Rückruf vielleicht nicht bekommen. ` : "")
      + (nichtDa ? `${nichtDa} ${nichtDa === 1 ? "Kind ist" : "Kinder sind"} nicht angemeldet und nicht mitgezählt. ` : "")
      + "Gezählt werden nur Meldungen, bitte im Raum nachzählen.";
  }

  // Wartezeiten weiterzählen.
  setInterval(() => {
    if (last && !el.closest("[hidden]")) update(last);
  }, 30000);

  return { update };
}
