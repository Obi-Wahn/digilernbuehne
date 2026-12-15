// Frontend von „Dateien“: Die Lehrkraft verteilt Dateien, die Tafel zeigt nur
// einen Hinweis mit den Namen, die Schülergeräte bekommen Knöpfe zum
// Herunterladen.
import { abschnitt, fuss, h } from "/js/client.js";
import { boardHint, studentList, teacherFiles } from "/js/dateien.js";

function boardView(el) {
  const hint = boardHint();
  const note = h("p", { class: "dateien-notiz" });
  const empty = h("p", { class: "dateien-leer muted" }, "Noch keine Dateien.");
  el.append(hint.el, note, empty);
  return {
    update(v) {
      if (!v) return;
      const files = v.files || [];
      hint.update(files);
      empty.hidden = files.length > 0;
      note.textContent = v.note || "";
      note.hidden = !v.note;
    },
  };
}

function studentView(el) {
  const title = h("p", { class: "dateien-titel" }, "Dateien zum Herunterladen");
  const note = h("p", { class: "dateien-notiz" });
  const list = studentList();
  const empty = h("p", { class: "dateien-leer muted" }, "Gerade gibt es keine Dateien.");
  el.append(title, note, list.el, empty);
  return {
    update(v) {
      if (!v) return;
      const files = v.files || [];
      list.update(files, "dateien");
      empty.hidden = files.length > 0;
      note.textContent = v.note || "";
      note.hidden = !v.note;
    },
  };
}

function teacherView(el, ctx) {
  const files = teacherFiles(ctx);
  const noteIn = h("input", { maxlength: "200", placeholder: "Hinweis (optional), z. B. Bis Freitag bearbeiten", "aria-label": "Hinweis zu den Dateien" });
  let dirty = false;
  const send = () => {
    ctx.action("note", { note: noteIn.value.trim() });
    dirty = false;
  };
  noteIn.addEventListener("input", () => (dirty = true));
  noteIn.addEventListener("change", send);
  noteIn.addEventListener("keydown", (e) => e.key === "Enter" && (e.preventDefault(), send()));
  const clear = h("button", { type: "button", class: "danger", onclick: () => ctx.action("dateien-leeren") }, "Alles löschen");
  el.append(
    abschnitt("inhalt",
      files.el,
      h("label", { class: "dateien-hinweis-feld" }, "Hinweis auf Tafel und Schülergeräten", noteIn),
      h("p", { class: "muted small-text" }, "Die Tafel zeigt nur, dass Dateien bereitstehen. Herunterladen können sie alle, die mit der Tafel verbunden sind."),
    ),
    fuss({
      datenschutz: "Die Dateien bleiben nur, bis die Tafel beendet wird. Autor, Firma und ähnliche Angaben werden beim Hochladen entfernt, soweit das Format es zulässt.",
      rechts: [clear],
    }),
  );
  return {
    update(v) {
      if (!v) return;
      files.update(v.files || [], v.max);
      clear.disabled = !(v.files || []).length;
      if (!dirty && document.activeElement !== noteIn) noteIn.value = v.note || "";
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("dateien", `dateien-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  if (role === "schueler") return studentView(el);
  return boardView(el);
}
