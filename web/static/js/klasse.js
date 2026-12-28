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
import { h } from "/js/client.js";
import { symbol } from "/js/symbole.js";
import { groupColor } from "/tools/gruppen.js";

const MAX = 300;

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
  const pick = h("button", { type: "button", class: "small" }, "Namen ziehen");
  pick.addEventListener("click", () => {
    tools.action("zufall", "pick");
    // Sonst erfährt das gezogene Kind nichts davon.
    tools.release("zufall");
  });
  const dran = h("span", { class: "klasse-dran-info small-text" });
  const groupsBtn = h("button", { type: "button", class: "small ghost", onclick: () => tools.openTool("gruppen") }, "Gruppen …");
  const groupsInfo = h("span", { class: "small-text muted" });
  const werkzeuge = h("div", { class: "klasse-werkzeuge" }, pick, dran, h("span", { class: "spacer" }), groupsInfo, groupsBtn);

  const list = h("ul", { id: "studentList", class: "klasse-liste" });
  const empty = h("p", { class: "muted small-text" }, "Noch niemand beigetreten.");
  const note = h("p", { class: "students-note" }, "Namen sind frei gewählt und werden nicht gespeichert. Mitteilungen an einzelne sieht nur dieser Schüler.");
  el.replaceChildren(title, chips, meldHint, allForm, allLast, werkzeuge, empty, list, note);

  function send(text, to) {
    const value = text.trim();
    if (!value) return false;
    tools.action("nachricht", "send", { text: value, to });
    // Ohne Freigabe sähen die Schüler die Mitteilung nicht.
    tools.release("nachricht");
    return true;
  }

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
    const students = st.room.students ?? [];
    const t = st.tools ?? {};
    const meld = t.meldungen?.entries ?? [];
    const msgs = t.nachricht?.messages ?? [];
    const groupOf = t.gruppen?.groupOf ?? {};
    const dranId = t.zufall?.currentId || "";
    const now = Date.now();

    title.textContent = `Klasse · ${students.length} verbunden`;
    const hilfe = meld.filter((e) => e.status === "hilfe").length;
    const fertig = meld.filter((e) => e.status === "fertig").length;
    chips.replaceChildren(...[
      h("span", { class: `klasse-chip hilfe${hilfe ? "" : " leer"}` }, `✋ ${hilfe} ${hilfe === 1 ? "braucht" : "brauchen"} Hilfe`),
      h("span", { class: `klasse-chip fertig${fertig ? "" : " leer"}` }, `✓ ${fertig} fertig`),
      meld.length ? h("button", { type: "button", class: "small ghost", onclick: () => tools.action("meldungen", "clearAll") }, "Alle zurücksetzen") : null,
    ].filter(Boolean));
    meldHint.hidden = tools.released("meldungen") || students.length === 0;

    const toAll = msgs.find((m) => !m.to);
    allLast.hidden = !toAll;
    if (toAll) {
      const read = toAll.readBy.length;
      const text = toAll.text || `${toAll.files.length === 1 ? "1 Datei" : `${toAll.files.length} Dateien`}`;
      allLast.textContent = `Zuletzt an alle: „${text.length > 60 ? `${text.slice(0, 57)}…` : text}“ · gelesen ${read} von ${Math.max(students.length, read)}`;
    }
    allBtn.disabled = students.length === 0;
    pick.disabled = students.length === 0;
    const dranName = students.find((s) => s.clientId === dranId)?.name;
    dran.textContent = dranName ? `dran: ${dranName}` : "";
    const nGroups = t.gruppen?.groups?.length ?? 0;
    groupsInfo.textContent = nGroups ? `${nGroups} Gruppen` : "";

    empty.hidden = students.length > 0;
    const ids = new Set(students.map((s) => s.clientId));
    for (const id of rows.keys()) if (!ids.has(id)) rows.delete(id);
    if (offen && !ids.has(offen)) offen = null;
    const m = new Map(meld.map((e) => [e.clientId, e]));
    const lis = ordne(students, meld).map((s) => {
      const r = row(s);
      r.name.textContent = s.name;
      const e = m.get(s.clientId);
      const parts = [];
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
      r.badges.replaceChildren(...parts);
      const priv = msgs.find((x) => x.to === s.clientId);
      r.mailText.textContent = priv ? (priv.readBy.length ? "gelesen" : "ungelesen") : "schreiben";
      r.mail.title = `${s.name} eine Mitteilung schreiben`;
      r.mail.setAttribute("aria-expanded", String(offen === s.clientId));
      r.form.hidden = offen !== s.clientId;
      r.li.classList.toggle("hilfe", e?.status === "hilfe");
      return r.li;
    });
    // Nur umsortieren, wenn sich die Reihenfolge ändert: Umhängen nähme
    // einem gerade offenen Eingabefeld den Fokus.
    const same = lis.length === list.children.length && lis.every((li, i) => list.children[i] === li);
    if (!same) {
      const focus = document.activeElement;
      list.replaceChildren(...lis);
      if (focus && list.contains(focus)) focus.focus();
    }
  }

  // Wartezeiten weiterzählen.
  setInterval(() => {
    if (last && !el.closest("[hidden]")) update(last);
  }, 30000);

  return { update };
}
