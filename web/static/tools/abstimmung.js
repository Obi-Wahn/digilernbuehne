// Frontend der anonymen Abstimmung. Die Lehrkraft stellt Frage und
// Antworten, Schüler tippen eine Antwort an, die Tafel zeigt Balken.
// Wer wie abgestimmt hat, kommt nie beim Browser an (nur die eigene Stimme).
import { abschnitt, fuss, h, selten } from "/js/client.js";

// Vorlagen für häufige Abstimmungen.
const VORLAGEN = [
  ["Ja / Nein", ["Ja", "Nein"]],
  ["Ja / Nein / Weiß nicht", ["Ja", "Nein", "Weiß nicht"]],
  ["A bis D", ["A", "B", "C", "D"]],
  ["Zustimmung", ["Stimme zu", "Stimme eher zu", "Stimme eher nicht zu", "Stimme nicht zu"]],
  ["Schulnoten", ["1", "2", "3", "4", "5", "6"]],
];

// Beispiel für Feedback zur Stunde (anders als die Vorlagen mit Frage).
const FEEDBACK = { question: "Wie gut hast du es verstanden?", answers: ["Gut", "Teilweise", "Ich habe noch Fragen"].join("\n") };

const LETTERS = "ABCDEFGH";

function percent(n, total) {
  return total ? Math.round((n * 100) / total) : 0;
}

function votesText(n) {
  return n === 1 ? "1 Stimme" : `${n} Stimmen`;
}

/**
 * Balkenliste: eine Zeile je Antwort mit Kennbuchstabe, Text, Balken und
 * Zahl. Ohne counts nur die Antworten (Ergebnis noch verdeckt).
 * mine markiert die eigene Antwort (Schüler). before sind die Anzahlen der
 * vorigen Runde, im gleichen Maßstab als schmaler Balken darunter.
 */
function bars(options, counts, total, mine = -1, before = null) {
  const max = counts ? Math.max(1, ...counts, ...(before || [])) : 1;
  const hoechste = counts ? Math.max(...counts) : 0;
  return h("ol", { class: `abst-balken${counts ? "" : " verdeckt"}` },
    ...options.map((o, i) => {
      const fill = h("span", { class: "abst-fuellung" });
      if (counts) fill.style.width = `${(counts[i] / max) * 100}%`;
      const alt = h("span", { class: "abst-vorher-balken" });
      if (before) alt.style.width = `${(before[i] / max) * 100}%`;
      const top = counts && counts[i] === hoechste && counts[i] > 0;
      return h("li", { class: `abst-zeile${top ? " vorn" : ""}${i === mine ? " eigene" : ""}` },
        h("span", { class: "abst-buchstabe", "aria-hidden": "true" }, LETTERS[i]),
        h("span", { class: "abst-antwort" }, o),
        counts
          ? h("span", { class: "abst-zahl" }, `${counts[i]}`, h("small", {}, ` · ${percent(counts[i], total)} %`))
          : null,
        counts ? h("span", { class: "abst-spur" }, fill) : null,
        counts && before ? h("span", { class: "abst-vorher" }, alt, `vorher ${votesText(before[i])}`) : null,
      );
    }),
  );
}

function boardView(el) {
  const question = h("p", { class: "abst-frage" });
  const list = h("div", { class: "abst-liste" });
  const status = h("p", { class: "abst-status" });
  el.append(question, list, status);
  return {
    update(v) {
      if (!v) return;
      const opts = v.options || [];
      el.style.setProperty("--n", String(Math.max(2, opts.length)));
      el.classList.toggle("mit-vorher", !!v.before);
      if (!opts.length) {
        question.textContent = "";
        list.replaceChildren(h("p", { class: "abst-leer" }, "Noch keine Abstimmung."));
        status.textContent = "";
        return;
      }
      question.textContent = v.question || "Abstimmung";
      list.replaceChildren(bars(opts, v.counts, v.total, -1, v.before));
      const state = v.open ? "Abstimmung läuft" : "Abstimmung beendet";
      status.textContent = `${state} · ${votesText(v.total)}`;
    },
  };
}

function studentView(el, ctx) {
  const question = h("p", { class: "abst-frage" });
  const buttons = h("div", { class: "abst-knoepfe" });
  const hint = h("p", { class: "abst-hinweis" });
  const result = h("div", { class: "abst-ergebnis" });
  el.append(question, buttons, result, hint);
  return {
    update(v) {
      if (!v) return;
      const opts = v.options || [];
      el.style.setProperty("--n", String(Math.max(2, opts.length)));
      if (!opts.length) {
        question.textContent = "Gleich geht es los …";
        buttons.replaceChildren();
        hint.textContent = "";
        result.replaceChildren();
        return;
      }
      question.textContent = v.question || "Abstimmung";
      // Ist das Ergebnis freigegeben, zeigt das Gerät wie die Tafel die
      // Balken (eigene Antwort markiert) statt der Knöpfe.
      const showResult = !!v.counts;
      buttons.hidden = showResult;
      const locked = !v.open || v.done;
      buttons.replaceChildren(
        ...opts.map((o, i) =>
          h("button", {
            type: "button",
            class: `abst-knopf${v.mine === i ? " gewaehlt" : ""}`,
            "aria-pressed": v.mine === i ? "true" : "false",
            disabled: locked,
            onclick: () => ctx.action("vote", { option: v.mine === i ? -1 : i }),
          }, h("span", { class: "abst-buchstabe", "aria-hidden": "true" }, LETTERS[i]), h("span", {}, o)),
        ),
      );
      if (showResult) hint.textContent = v.mine >= 0 ? `Ergebnis · ${votesText(v.total)} · deine Antwort ist markiert` : `Ergebnis · ${votesText(v.total)}`;
      else if (v.done) hint.textContent = "Deine Stimme ist gezählt.";
      else if (!v.open) hint.textContent = v.mine >= 0 ? "Die Abstimmung ist beendet. Deine Stimme ist gezählt." : "Die Abstimmung ist beendet.";
      else if (v.mine >= 0) hint.textContent = "Abgestimmt. Bis zum Ende kannst du deine Stimme noch ändern oder zurücknehmen.";
      else hint.textContent = "Tippe eine Antwort an. Die Abstimmung ist anonym.";
      result.replaceChildren(...(v.counts ? [bars(opts, v.counts, v.total, v.mine, v.before)] : []));
    },
  };
}

function teacherView(el, ctx) {
  let view = { options: [] };
  const question = h("input", { placeholder: "Frage (optional), z. B. Wie sicher fühlst du dich beim Thema?", maxlength: "200", "aria-label": "Frage" });
  const answers = h("textarea", { rows: "4", placeholder: "Eine Antwort pro Zeile (2 bis 8)", "aria-label": "Antworten" });
  const problem = h("p", { class: "links-fehler small-text", role: "alert", hidden: true });
  const startBtn = h("button", { class: "primary", type: "submit" }, "Abstimmung starten");
  const templates = h("div", { class: "row abst-vorlagen" },
    h("span", { class: "small-text muted" }, "Vorlagen:"),
    ...VORLAGEN.map(([label, opts]) =>
      h("button", { type: "button", class: "small ghost", onclick: () => { answers.value = opts.join("\n"); problem.hidden = true; merke(); } }, label)),
  );

  // Hinweis auf Feedback zur Stunde. Ein Klick trägt nur ein, er startet nichts.
  // Stand schon etwas anderes im Formular, lässt es sich zurückholen.
  let replaced = null;
  const undoBtn = h("button", { type: "button", class: "small ghost", hidden: true, onclick: () => {
    if (replaced) [question.value, answers.value] = replaced;
    forget();
    problem.hidden = true;
    formular.open = true;
    question.focus();
    merke();
  } }, "Vorherige Eingabe zurückholen");
  function forget() {
    replaced = null;
    undoBtn.hidden = true;
  }
  const feedback = h("div", { class: "abst-tipp" },
    h("p", { class: "small-text" }, h("strong", {}, "Tipp: "), "Damit kannst du dir am Ende auch anonymes Feedback zur Stunde holen."),
    h("div", { class: "row" },
      h("button", { type: "button", class: "small", onclick: () => {
        if (question.value === FEEDBACK.question && answers.value === FEEDBACK.answers) return;
        const before = [question.value, answers.value];
        question.value = FEEDBACK.question;
        answers.value = FEEDBACK.answers;
        problem.hidden = true;
        formular.open = true;
        if (before.some((s) => s.trim())) {
          replaced = before;
          undoBtn.hidden = false;
        }
        merke();
      } }, "Feedback-Frage eintragen"),
      undoBtn,
    ),
  );

  // Eingetipptes als Entwurf merken, damit es beim Wechsel der Phase und beim
  // Speichern als Vorlage dabei ist. Läuft schon eine Abstimmung, gilt deren Frage.
  let draftTimer = 0;
  const sendDraft = () => {
    clearTimeout(draftTimer);
    draftTimer = 0;
    if (view.options?.length) return;
    ctx.action("draft", { question: question.value, options: answers.value.split("\n").map((s) => s.trim()).filter(Boolean) });
  };
  function merke() {
    clearTimeout(draftTimer);
    draftTimer = setTimeout(sendDraft, 400);
  }
  for (const feld of [question, answers]) feld.addEventListener("input", merke);

  function start(e) {
    e.preventDefault();
    clearTimeout(draftTimer);
    draftTimer = 0;
    const opts = answers.value.split("\n").map((s) => s.trim()).filter(Boolean);
    if (opts.length < 2 || opts.length > 8) {
      problem.textContent = opts.length < 2 ? "Bitte mindestens zwei Antworten eingeben." : "Es sind höchstens 8 Antworten möglich.";
      problem.hidden = false;
      return answers.focus();
    }
    if (view.options?.length && view.total > 0 && !confirmRestart.checked) {
      problem.textContent = "Es gibt schon Stimmen. Zum Neustarten bitte das Häkchen setzen.";
      problem.hidden = false;
      confirmRestartRow.hidden = false;
      return;
    }
    problem.hidden = true;
    confirmRestart.checked = false;
    confirmRestartRow.hidden = true;
    forget();
    formular.open = false;
    gestartet = true;
    ctx.action("start", { question: question.value, options: opts });
  }
  const confirmRestart = h("input", { type: "checkbox" });
  const confirmRestartRow = h("label", { class: "small-text", hidden: true }, confirmRestart, " Ja, die bisherigen Stimmen löschen");

  // Laufende Abstimmung
  const live = h("div", { class: "abst-live" });
  const status = h("p", { class: "abst-lk-status", tabindex: "-1" });
  let gestartet = false; // gerade gestartet: Der Fokus soll aus dem zugeklappten Formular heraus
  const results = h("div", { class: "abst-lk-ergebnis" });
  const reveal = h("input", { type: "checkbox", onchange: () => ctx.action("reveal", { on: reveal.checked }) });
  const openBtn = h("button", { type: "button", onclick: () => ctx.action(view.open ? "close" : "open") });
  const resetBtn = h("button", { type: "button", class: "ghost", title: "Alle Stimmen löschen und mit derselben Frage neu abstimmen", onclick: () => ctx.action("reset") }, "Stimmen löschen");
  const againBtn = h("button", { type: "button", title: "Gleiche Frage, neue Stimmen. Das bisherige Ergebnis bleibt zum Vergleich stehen.", onclick: () => ctx.action("again") }, "Noch einmal abstimmen");
  const clearBtn = h("button", { type: "button", class: "ghost danger", onclick: () => ctx.action("clear") }, "Abstimmung entfernen");
  live.append(
    status, results,
    h("label", { class: "inline" }, reveal, " Ergebnis auf Tafel und Schülergeräten zeigen"),
    h("div", { class: "row" }, openBtn, againBtn, resetBtn),
  );
  const bedienen = abschnitt("bedienen", live);
  const foot = fuss({
    datenschutz: "Die Abstimmung ist anonym: Niemand sieht, wer was gewählt hat. Die Stimmen liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ gelöscht.",
    rechts: [clearBtn],
  });

  // Solange nichts läuft, steht das Formular offen da. Danach klappt es ein,
  // damit Ergebnis und Knöpfe oben stehen.
  const formular = selten("Frage ändern oder neu starten",
    h("form", { class: "abst-form", onsubmit: start },
      question, answers, templates, problem, confirmRestartRow,
      h("div", { class: "row" }, startBtn),
    ));
  formular.open = true;
  formular.classList.add("ohne-kopf");

  el.append(
    abschnitt("inhalt", formular, feedback),
    bedienen,
    foot,
  );

  let lastDraft = "";
  return {
    update(v) {
      if (!v) return;
      const had = view.options?.length > 0;
      const has = (v.options || []).length > 0;
      const fresh = !had && has;
      view = v;
      if (had !== has) {
        formular.open = !has;
        formular.classList.toggle("ohne-kopf", !has);
      }
      bedienen.hidden = !has;
      clearBtn.hidden = !has;
      startBtn.textContent = has ? "Neu starten" : "Abstimmung starten";
      // Eingaben nur füllen, wenn sie leer sind (sonst stört es beim Tippen).
      if (has && (fresh || (!answers.value && document.activeElement !== answers))) {
        if (!question.value) question.value = v.question;
        if (!answers.value) answers.value = v.options.join("\n");
      }
      // Vorbereitete Frage: ins Formular legen, aber nicht beim Tippen stören.
      const draftKey = v.draft ? JSON.stringify(v.draft) : "";
      if (!has && draftKey && draftKey !== lastDraft && !draftTimer && ![question, answers].includes(document.activeElement)) {
        question.value = v.draft.question || "";
        answers.value = v.draft.options.join("\n");
      }
      lastDraft = draftKey;
      if (!has) return;
      const who = `${votesText(v.total)} · ${v.students === 1 ? "1 Schüler" : `${v.students || 0} Schüler`} verbunden`;
      status.textContent = `${v.open ? "Läuft" : "Beendet"} · ${who}`;
      status.classList.toggle("laeuft", v.open);
      if (gestartet) {
        gestartet = false;
        status.focus({ preventScroll: true });
      }
      results.replaceChildren(bars(v.options, v.counts, v.total, -1, v.before));
      againBtn.disabled = !v.total;
      reveal.checked = v.reveal;
      openBtn.textContent = v.open ? "Abstimmung beenden" : "Wieder öffnen";
      openBtn.className = v.open ? "primary" : "";
      openBtn.title = v.open ? "Keine Stimmen mehr annehmen und das Ergebnis zeigen" : "Wieder Stimmen annehmen";
    },
    destroy() {
      if (draftTimer) sendDraft();
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("abstimmung", `abstimmung-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  if (role === "schueler") return studentView(el, ctx);
  return boardView(el);
}
