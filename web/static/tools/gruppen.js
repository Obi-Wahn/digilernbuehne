// Frontend von „Gruppen bilden“. Jede Gruppe hat eine Nummer und eine
// Farbe, damit Kinder ihre Gruppe auch auf dem eigenen Gerät schnell finden.
import { abschnitt, fuss, h } from "/js/client.js";
import { entferneHinweis, zeigeHinweis } from "/js/hinweis.js";
import { ping } from "/js/klang.js";

const COLORS = ["#2563eb", "#dc2626", "#16a34a", "#d97706", "#7c3aed", "#0891b2", "#db2777", "#4d7c0f"];
export const groupColor = (nr) => COLORS[(nr - 1) % COLORS.length];

function groupCard(g) {
  const li = h("li", { class: "gruppe" },
    h("h3", {}, `Gruppe ${g.nr}`),
    h("ul", {}, g.members.map((n) => h("li", {}, n))),
  );
  // Über CSSOM statt style-Attribut, damit die Content-Security-Policy greift.
  li.style.setProperty("--g", groupColor(g.nr));
  return li;
}

export function mount(el, role, ctx) {
  el.classList.add("gruppen", `gruppen-${role}`);

  if (role === "tafel") {
    const list = h("ol", { class: "gruppen-list" });
    const empty = h("p", { class: "muted center" }, "Noch keine Gruppen gebildet.");
    el.append(empty, list);
    return {
      update(v) {
        const groups = v?.groups ?? [];
        empty.hidden = groups.length > 0;
        list.dataset.n = groups.length;
        list.replaceChildren(...groups.map((g) => groupCard(g)));
      },
    };
  }

  if (role === "lehrkraft") {
    const by = h("select", { "aria-label": "Art der Einteilung" },
      h("option", { value: "anzahl" }, "Anzahl Gruppen"),
      h("option", { value: "groesse" }, "Personen pro Gruppe"),
    );
    const n = h("input", { type: "number", min: "1", max: "50", value: "4", class: "num", "aria-label": "Zahl" });
    const make = () => ctx.action("make", { by: by.value, n: parseInt(n.value, 10) || 0 });
    const info = h("p", { class: "muted small-text" });
    const late = h("div", { class: "row late" });
    const list = h("ol", { class: "gruppen-list compact" });
    const clearBtn = h("button", { class: "danger", onclick: () => ctx.action("clear") }, "Gruppen auflösen");
    el.append(
      abschnitt("bedienen",
        h("form", { class: "row", onsubmit: (e) => (e.preventDefault(), make()) },
          by, n, h("button", { class: "primary", type: "submit" }, "Gruppen bilden"),
        ),
        info,
        late,
        list,
      ),
      fuss({
        datenschutz: "Die Gruppen entstehen nur aus den gerade verbundenen Schülern. Es wird keine Namensliste gespeichert; jedes Gerät sieht nur seine eigene Gruppe.",
        rechts: [clearBtn],
      }),
    );
    return {
      update(v) {
        if (!v) return;
        const groups = v.groups ?? [];
        info.textContent = groups.length
          ? `${groups.length} Gruppen · ${v.total} Schüler verbunden. Nochmal klicken mischt neu.`
          : `${v.total} Schüler verbunden.`;
        const un = v.unassigned ?? [];
        late.hidden = !(groups.length && un.length);
        late.replaceChildren(
          h("span", {}, `Noch ohne Gruppe: ${un.join(", ")}`),
          h("button", { class: "small", onclick: () => ctx.action("addLate") }, "Auf Gruppen verteilen"),
        );
        list.replaceChildren(...groups.map((g) => groupCard(g)));
        clearBtn.hidden = !groups.length;
      },
    };
  }

  // Schüler: nur die eigene Gruppe. Bei neuer Einteilung zusätzlich ein
  // Hinweis über allem (js/hinweis.js), auch wenn die Kachel nicht zu sehen ist.
  const box = h("div", { class: "gruppe-eigene" });
  el.append(box);
  let last = null; // {nr, members} der vorigen Ansicht
  return {
    update(v) {
      // Neu eingeteilt: andere Gruppe oder jemand ist nicht mehr dabei. Kommen
      // nur Nachzügler dazu, gibt es keinen neuen Hinweis.
      const now = { nr: v?.nr ?? 0, members: v?.members ?? [] };
      const changed = last !== null && now.nr !== 0 &&
        (now.nr !== last.nr || last.members.some((n) => !now.members.includes(n)));
      last = now;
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
        zeigeHinweis("gruppen", { title: "Gruppen", text: `Du bist in Gruppe ${v.nr}.`, extra: andere, color: groupColor(v.nr) });
      }
      box.className = "gruppe-eigene";
      box.style.setProperty("--g", groupColor(v.nr));
      box.replaceChildren(
        h("p", { class: "label" }, "Deine Gruppe"),
        h("p", { class: "nr" }, String(v.nr)),
        h("ul", {}, v.members.map((n) => h("li", {}, n))),
      );
    },
    destroy() {
      entferneHinweis("gruppen");
    },
  };
}
