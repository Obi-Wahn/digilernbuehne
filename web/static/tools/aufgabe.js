// Frontend der Aufgabe: Titel und Text auf der Tafel, auf Wunsch auch auf
// den Schülergeräten.
import { h } from "/js/client.js";

export function mount(el, role, ctx) {
  el.classList.add("aufgabe", `aufgabe-${role}`);
  const title = h("h2", { class: "aufgabe-title" });
  const text = h("div", { class: "aufgabe-text" });

  if (role !== "lehrkraft") {
    el.append(title, text);
    return {
      update(v) {
        if (!v) return;
        el.dataset.size = v.size || "m";
        title.textContent = v.title;
        title.hidden = !v.title;
        text.textContent = v.text || (v.title ? "" : "Noch keine Aufgabe.");
      },
    };
  }

  // Lehrkraft: Formular. Eingaben werden nicht überschrieben, solange sie
  // noch nicht übernommen wurden.
  const titleIn = h("input", { placeholder: "Überschrift (optional)", maxlength: "120", "aria-label": "Überschrift" });
  const textIn = h("textarea", { rows: "5", maxlength: "4000", placeholder: "Aufgabenstellung, z. B. Buch S. 12, Nr. 3", "aria-label": "Aufgabenstellung" });
  const size = h("select", { "aria-label": "Schriftgröße auf der Tafel" },
    h("option", { value: "s" }, "klein"),
    h("option", { value: "m" }, "mittel"),
    h("option", { value: "l" }, "groß"),
  );
  const students = h("input", { type: "checkbox" });
  const state = h("span", { class: "muted small-text" });
  let dirty = false;

  const send = (extra = {}) => {
    ctx.action("set", { title: titleIn.value, text: textIn.value, size: size.value, students: students.checked, ...extra });
    dirty = false;
  };
  for (const input of [titleIn, textIn]) input.addEventListener("input", () => { dirty = true; state.textContent = "Noch nicht übernommen"; });
  size.addEventListener("change", () => send());
  students.addEventListener("change", () => send());

  el.append(
    h("form", { class: "aufgabe-form", onsubmit: (e) => (e.preventDefault(), send()) },
      titleIn,
      textIn,
      h("div", { class: "row" },
        h("label", { class: "inline" }, "Schrift ", size),
        h("label", { class: "inline" }, students, " auch auf Schülergeräten"),
      ),
      h("div", { class: "row" },
        h("button", { class: "primary", type: "submit" }, "Übernehmen"),
        h("button", { type: "button", class: "ghost", onclick: () => { titleIn.value = ""; textIn.value = ""; send(); } }, "Leeren"),
        state,
      ),
    ),
  );

  return {
    update(v) {
      if (!v) return;
      size.value = v.size || "m";
      students.checked = v.students;
      if (!dirty) {
        titleIn.value = v.title;
        textIn.value = v.text;
        state.textContent = "";
      }
    },
  };
}
