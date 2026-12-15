// Frontend des Meldungen-Werkzeugs.
// Tafel: nur Anzahlen. Lehrkraft: Liste mit Namen. Schüler: eigene Meldung.
import { abschnitt, fuss, h } from "/js/client.js";

const LABELS = { fertig: "Ich bin fertig", hilfe: "Ich brauche Hilfe" };

export function mount(el, role, ctx) {
  el.classList.add("meldungen", `meldungen-${role}`);

  if (role === "tafel") {
    const fertig = h("strong", {}, "0");
    const hilfe = h("strong", {}, "0");
    el.append(
      h("div", { class: "counts" },
        h("div", { class: "count fertig" }, fertig, h("span", {}, "fertig")),
        h("div", { class: "count hilfe" }, hilfe, h("span", {}, "brauchen Hilfe")),
      ),
    );
    return {
      update(v) {
        fertig.textContent = v?.counts?.fertig ?? 0;
        hilfe.textContent = v?.counts?.hilfe ?? 0;
      },
    };
  }

  if (role === "lehrkraft") {
    const list = h("ul", { class: "entries" });
    const empty = h("p", { class: "muted" }, "Keine Meldungen.");
    el.append(
      abschnitt("bedienen", empty, list),
      fuss({
        datenschutz: "Meldungen und Namen liegen nur im Arbeitsspeicher. Die Tafel zeigt nur Anzahlen, keine Namen.",
        rechts: [h("button", { class: "danger", onclick: () => ctx.action("clearAll") }, "Alles löschen")],
      }),
    );
    return {
      update(v) {
        const entries = v?.entries ?? [];
        empty.hidden = entries.length > 0;
        list.replaceChildren(
          ...entries.map((e) =>
            h("li", { class: e.status },
              h("span", { class: "badge" }, e.status === "hilfe" ? "Hilfe" : "Fertig"),
              h("span", { class: "name" }, e.name),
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
  el.append(h("div", { class: "row stack" }, buttons), hint);
  return {
    update(v) {
      current = v?.status ?? "";
      for (const b of buttons) b.classList.toggle("active", b.dataset.status === current);
      hint.textContent = current ? "Nochmal tippen, um die Meldung zurückzunehmen." : "";
    },
  };
}
