// Frontend der Aufgabe: Überschrift und entweder freier Text oder Schritte
// mit bis zu drei Ebenen. Beim Durchgehen wird der aktuelle Schritt
// hervorgehoben, erledigte Schritte bekommen einen Haken.
import { abschnitt, fuss, h, kurz, selten } from "/js/client.js";
import { boardHint, studentList, teacherFiles } from "/js/dateien.js";

const SVG = "http://www.w3.org/2000/svg";

const STYLES = [
  ["nummern", "1. / 1.1 / 1.1.1"],
  ["gemischt", "1. / a) / i)"],
  ["punkte", "Aufzählungspunkte"],
  ["frei", "Freitext"],
];

const ROMAN = ["i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x"];

/** Buchstabenzählung a … z, aa, ab … */
function letters(n) {
  let s = "";
  while (n > 0) {
    n--;
    s = String.fromCharCode(97 + (n % 26)) + s;
    n = Math.floor(n / 26);
  }
  return s;
}

/** Bezeichnungen der Schritte je nach Darstellung ("" bei Punkten). */
export function labels(steps, style) {
  const count = [0, 0, 0];
  return steps.map(({ level }) => {
    count[level]++;
    for (let l = level + 1; l < count.length; l++) count[l] = 0;
    const n = count[level];
    if (style === "punkte") return "";
    if (style === "gemischt") {
      if (level === 0) return `${n}.`;
      if (level === 1) return `${letters(n)})`;
      return `${ROMAN[n - 1] || n})`;
    }
    const nr = count.slice(0, level + 1).join(".");
    return level === 0 ? `${nr}.` : nr;
  });
}

/** Indizes der übergeordneten Schritte von Schritt i. */
function ancestors(steps, i) {
  const out = new Set();
  let level = steps[i]?.level ?? 0;
  for (let j = i - 1; j >= 0 && level > 0; j--) {
    if (steps[j].level < level) {
      out.add(j);
      level = steps[j].level;
    }
  }
  return out;
}

/** Selbst gezeichneter Haken für erledigte Schritte. */
function checkMark() {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "schritt-haken");
  svg.setAttribute("aria-hidden", "true");
  const p = document.createElementNS(SVG, "path");
  p.setAttribute("d", "M4.5 12.5l5 5L19.5 6.5");
  svg.append(p);
  return svg;
}

/** Baut die Liste der Schritte; onPick macht sie anklickbar (Lehrkraft). */
function renderSteps(list, v, onPick) {
  const steps = v.steps || [];
  const marks = labels(steps, v.style);
  const walking = v.walk && v.current >= 0;
  const parents = walking ? ancestors(steps, v.current) : new Set();
  list.dataset.style = v.style;
  list.classList.toggle("walking", walking);
  list.replaceChildren(
    ...steps.map((s, i) => {
      const state = !walking ? "" : i === v.current ? "now" : parents.has(i) ? "parent" : i < v.current ? "done" : "todo";
      const marker = state === "done" ? checkMark() : h("span", { class: `schritt-nr bullet-${s.level}` }, marks[i]);
      const li = h("li", { class: `schritt lvl-${s.level} ${state}` }, h("span", { class: "schritt-marke" }, marker), h("span", { class: "schritt-text" }, s.text));
      if (state === "now") li.setAttribute("aria-current", "step");
      if (onPick) {
        li.tabIndex = 0;
        li.title = "Zu diesem Schritt springen";
        li.addEventListener("click", () => onPick(i));
        li.addEventListener("keydown", (e) => {
          if (e.key === "Enter" || e.key === " ") (e.preventDefault(), onPick(i));
        });
      }
      return li;
    }),
  );
}

/** Tab rückt die markierten Zeilen ein, Umschalt+Tab rückt sie aus. Nach Esc verlässt Tab das Feld. */
function indentOnTab(area) {
  let escaped = false;
  area.addEventListener("keydown", (e) => {
    if (e.key === "Escape") return void (escaped = true);
    if (e.key === "Enter" && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
      // Neue Zeile behält die Einrückung der aktuellen (wie in einem Editor).
      escaped = false;
      const { value, selectionStart: a } = area;
      const indent = value.slice(value.lastIndexOf("\n", a - 1) + 1, a).match(/^[\t ]*/)[0];
      if (!indent) return;
      e.preventDefault();
      area.setRangeText("\n" + indent, a, area.selectionEnd, "end");
      area.dispatchEvent(new Event("input"));
      return;
    }
    if (e.key !== "Tab" || escaped) return void (escaped = false);
    e.preventDefault();
    const { value, selectionStart: a, selectionEnd: b } = area;
    const from = value.lastIndexOf("\n", a - 1) + 1;
    const to = b > a && value[b - 1] === "\n" ? b - 1 : b;
    const lines = value.slice(from, to).split("\n");
    const changed = lines.map((l) => (e.shiftKey ? l.replace(/^(\t| {1,2})/, "") : "\t" + l));
    const first = changed[0].length - lines[0].length;
    const total = changed.join("\n").length - lines.join("\n").length;
    area.setRangeText(changed.join("\n"), from, to);
    area.selectionStart = Math.max(from, a + first);
    area.selectionEnd = Math.max(from, b + total);
    area.dispatchEvent(new Event("input"));
  });
}

export function mount(el, role, ctx) {
  el.classList.add("aufgabe", `aufgabe-${role}`);
  const title = h("h2", { class: "aufgabe-title" });
  const text = h("div", { class: "aufgabe-text" });
  const list = h("ol", { class: "schritte" });

  if (role !== "lehrkraft") {
    // Angehängte Dateien: auf der Tafel nur ein Hinweis, bei Schülern Knöpfe.
    const files = role === "schueler" ? studentList() : boardHint({ compact: true });
    el.append(title, text, list, files.el);
    return {
      update(v) {
        if (!v) return;
        files.update(v.files || [], "aufgabe");
        if (v.onlyFiles) {
          // Aufgabentext nur auf der Tafel: Schüler bekommen nur die Dateien.
          title.textContent = "Dateien zur Aufgabe";
          title.hidden = false;
          text.hidden = true;
          list.hidden = true;
          return;
        }
        el.dataset.size = v.size || "m";
        title.textContent = v.title;
        title.hidden = !v.title;
        const free = v.style === "frei";
        const empty = free ? !v.text : !(v.steps || []).length;
        text.hidden = !free && !(empty && !v.title);
        const hasFiles = (v.files || []).length > 0;
        text.textContent = empty ? (v.title || hasFiles ? "" : "Noch keine Aufgabe.") : free ? v.text : "";
        if (empty && !v.title && hasFiles) text.hidden = true;
        list.hidden = free;
        if (!free) renderSteps(list, v);
        list.querySelector(".now")?.scrollIntoView({ block: "nearest" });
      },
    };
  }

  // Lehrkraft: Formular. Eingaben werden nicht überschrieben, solange sie
  // noch nicht übernommen wurden.
  const titleIn = h("input", { placeholder: "Überschrift (optional)", maxlength: "120", "aria-label": "Überschrift" });
  const textIn = h("textarea", {
    rows: "6", maxlength: "4000", class: "aufgabe-eingabe", "aria-label": "Aufgabe",
    "aria-describedby": "aufgabe-hinweis",
  });
  indentOnTab(textIn);
  const hint = h("p", { class: "small-text muted", id: "aufgabe-hinweis" });
  const style = h("select", { "aria-label": "Darstellung" }, ...STYLES.map(([v, l]) => h("option", { value: v }, l)));
  const size = h("select", { "aria-label": "Schriftgröße auf der Tafel" },
    h("option", { value: "s" }, "klein"),
    h("option", { value: "m" }, "mittel"),
    h("option", { value: "l" }, "groß"),
  );
  const students = h("input", { type: "checkbox" });
  const walk = h("input", { type: "checkbox" });
  const walkLabel = h("label", { class: "inline" }, walk, " Schritte durchgehen");
  const state = h("span", { class: "muted small-text" });
  const files = teacherFiles(ctx, { label: "Dateien anhängen …" });
  let view = { steps: [], current: -1 };

  // Titel und Text gelten erst mit „Übernehmen“. Ändert inzwischen eine andere
  // Lehrkraft dasselbe Feld, fragt das Fenster nach, statt zu überschreiben.
  const felder = [["title", titleIn], ["text", textIn]].map(([name, input]) => ({ name, input, stand: "", offen: false, neu: null }));
  const offen = () => felder.filter((f) => f.offen);
  const konflikt = () => felder.some((f) => f.neu !== null);
  const konfliktText = h("strong");
  const holen = h("button", { type: "button", class: "small", onclick: () => {
    for (const f of felder) if (f.neu !== null) uebernimm(f, f.neu);
    zeigeStand();
    textIn.focus();
  } });
  const konfliktBox = h("div", { class: "aufgabe-konflikt", role: "status", hidden: true },
    konfliktText,
    h("div", { class: "row" },
      h("button", { type: "button", class: "small", onclick: () => send() }, "Meinen Text nehmen"),
      holen,
    ),
  );
  const submit = h("button", { class: "primary", type: "submit" }, "Übernehmen");

  function uebernimm(f, wert) {
    f.stand = f.input.value = wert;
    f.offen = false;
    f.neu = null;
  }
  function zeigeStand() {
    state.textContent = offen().length ? "Noch nicht übernommen" : "";
    const k = konflikt();
    submit.hidden = k; // dann entscheiden die Knöpfe der Nachfrage
    if (k) {
      const von = view.von?.[felder.find((f) => f.neu !== null).name];
      konfliktText.textContent = von ? `${von} hat die Aufgabe inzwischen geändert.` : "Die Aufgabe wurde inzwischen auf einem anderen Gerät geändert.";
      holen.textContent = von ? `Text von ${von} holen` : "Neuen Text holen";
    }
    if (konfliktBox.hidden === k) konfliktBox.hidden = !k;
  }
  // Schickt nur, was hier geändert wurde, damit nichts anderes überschrieben wird.
  const meine = () => Object.fromEntries(offen().map((f) => [f.name, f.input.value]));
  function send() {
    const data = meine();
    if (Object.keys(data).length) ctx.action("set", data);
    for (const f of offen()) uebernimm(f, f.input.value);
    zeigeStand();
  }
  const go = (i) => ctx.action("step", { index: i });

  const prev = h("button", { type: "button", onclick: () => go(view.current - 1) }, "‹ zurück");
  const next = h("button", { type: "button", class: "primary", onclick: () => go(view.current + 1) }, "weiter ›");
  const position = h("span", { class: "muted small-text" });
  const walkPanel = h("div", { class: "aufgabe-durchgehen" },
    h("div", { class: "row" }, prev, next, position),
    list,
  );

  function showStyle() {
    const free = style.value === "frei";
    textIn.placeholder = free
      ? "Aufgabenstellung, z. B. Buch S. 12, Nr. 3"
      : "Lies den Text auf S. 34.\n\tMarkiere unbekannte Wörter.\n\tSchlage sie nach.\nBeantworte die Fragen 1 bis 3.";
    hint.textContent = free
      ? "Der Text erscheint so, wie du ihn schreibst."
      : "Jede Zeile ist ein Schritt, die Nummern kommen von selbst. Tab rückt ein, Umschalt+Tab aus.";
    walk.disabled = free;
    walkLabel.classList.toggle("muted", free);
  }

  for (const input of [titleIn, textIn]) input.addEventListener("input", () => {
    felder.find((f) => f.input === input).offen = true;
    zeigeStand();
  });
  style.addEventListener("change", () => { showStyle(); ctx.action("set", { style: style.value }); });
  size.addEventListener("change", () => ctx.action("set", { size: size.value }));
  students.addEventListener("change", () => ctx.action("set", { students: students.checked }));
  walk.addEventListener("change", () => ctx.action("set", { walk: walk.checked }));

  const darstellung = abschnitt("darstellung",
    h("div", { class: "row" },
      h("label", { class: "inline" }, "Nummerierung ", style),
      h("label", { class: "inline" }, "Schrift ", size),
    ),
  );
  const schueler = abschnitt("schueler",
    h("label", { class: "inline" }, students, " Aufgabe auch auf den Schülergeräten zeigen"),
    h("p", { class: "muted small-text" }, "Dateien zur Aufgabe bekommen die Schülergeräte immer, auch wenn der Text nur auf der Tafel steht."),
  );
  const anhang = selten("Dateien zur Aufgabe",
    h("p", { class: "muted small-text" }, "Zum Herunterladen auf den Schülergeräten. Die Tafel zeigt nur einen Hinweis."),
    files.el,
  );
  el.append(
    abschnitt("inhalt",
      h("form", { class: "aufgabe-form", onsubmit: (e) => (e.preventDefault(), konflikt() || send()) },
        titleIn,
        textIn,
        konfliktBox,
        hint,
        h("div", { class: "row" },
          submit,
          state,
        ),
      ),
      anhang,
    ),
    abschnitt("bedienen", walkLabel, walkPanel),
    darstellung,
    schueler,
    fuss({ rechts: [h("button", { type: "button", class: "danger", onclick: () => {
      for (const f of felder) uebernimm(f, "");
      ctx.action("set", { title: "", text: "" });
      zeigeStand();
    } }, "Alles löschen")] }),
  );
  showStyle();

  return {
    update(v) {
      if (!v) return;
      view = v;
      files.update(v.files || []);
      anhang.inGebrauch((v.files || []).length > 0);
      size.value = v.size || "m";
      style.value = v.style || "nummern";
      students.checked = v.students;
      walk.checked = v.walk;
      showStyle();
      kurz(darstellung, `${style.selectedOptions[0]?.textContent || ""} · Schrift ${size.selectedOptions[0]?.textContent || ""}`);
      kurz(schueler, v.students ? "Aufgabe auch dort" : "nur Dateien");
      for (const f of felder) {
        const wert = v[f.name] || "";
        if (!f.offen || wert === f.input.value) uebernimm(f, wert);
        else f.neu = wert === f.stand ? null : wert;
      }
      zeigeStand();
      const n = (v.steps || []).length;
      walkPanel.hidden = !v.walk || n === 0;
      prev.disabled = v.current <= 0;
      next.disabled = v.current >= n - 1;
      position.textContent = n ? `Schritt ${v.current + 1} von ${n}` : "";
      renderSteps(list, v, go);
    },
    // Beim Wechsel der Phase geht Getipptes nicht verloren.
    destroy() {
      const data = meine();
      if (!konflikt()) return send();
      ctx.toast?.("Dein Text zur Aufgabe wurde nicht übernommen, weil sie inzwischen geändert wurde.", { text: "Doch übernehmen", onclick: () => ctx.action("set", data) });
    },
  };
}
