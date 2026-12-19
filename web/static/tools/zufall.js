// Frontend der Zufallsauswahl. Gezogen wird auf dem Server aus den gerade
// verbundenen Schülern. Schüler sehen nur, ob sie selbst dran sind; wer
// gezogen wird, bekommt zusätzlich einen Hinweis über allem (js/hinweis.js).
import { abschnitt, fuss, h } from "/js/client.js";
import { entferneHinweis, zeigeHinweis } from "/js/hinweis.js";
import { ping } from "/js/klang.js";

const SUSPENSE_MS = 1200;

export function mount(el, role, ctx) {
  el.classList.add("zufall", `zufall-${role}`);
  let lastSeq = null;

  if (role === "tafel") {
    const name = h("div", { class: "zufall-name", "aria-live": "polite" });
    const hint = h("div", { class: "zufall-hint muted" }, "Wer ist dran?");
    el.append(name, hint);
    let timer;
    return {
      update(v) {
        if (!v || v.seq === lastSeq) return;
        const first = lastSeq === null;
        lastSeq = v.seq;
        clearTimeout(timer);
        hint.hidden = !!v.name;
        if (!v.name) {
          name.textContent = "?";
          name.className = "zufall-name empty";
          return;
        }
        // Lange Namen etwas kleiner, damit sie auf eine Zeile passen.
        name.style.setProperty("--len", Math.max(4, [...v.name].length));
        if (first) {
          name.textContent = v.name;
          name.className = "zufall-name";
          return;
        }
        // Kurze Spannung, dann erscheint der Name.
        name.textContent = "";
        name.className = "zufall-name rolling";
        timer = setTimeout(() => {
          name.textContent = v.name;
          name.className = "zufall-name reveal";
          ping(660);
        }, SUSPENSE_MS);
      },
      destroy() {
        clearTimeout(timer);
      },
    };
  }

  if (role === "lehrkraft") {
    const current = h("div", { class: "zufall-current" });
    const info = h("p", { class: "muted small-text" });
    const noRepeat = h("input", { type: "checkbox", onchange: (e) => ctx.action("options", { noRepeat: e.target.checked }) });
    const history = h("ol", { class: "zufall-history" });
    el.append(
      abschnitt("bedienen",
        h("div", { class: "row" },
          h("button", { class: "primary big", onclick: () => ctx.action("pick") }, "Namen ziehen"),
          h("button", { onclick: () => ctx.action("clear") }, "Ausblenden"),
        ),
        current,
        info,
        h("div", { class: "row" },
          h("label", { class: "inline" }, noRepeat, " Jeder nur einmal pro Runde"),
          h("button", { class: "small ghost", onclick: () => ctx.action("reset") }, "Neue Runde"),
        ),
        h("details", {}, h("summary", {}, "Zuletzt gezogen"), history),
      ),
      fuss({ datenschutz: "Gezogen wird nur aus den gerade verbundenen Schülern. Es wird keine Namensliste gespeichert; die Tafel zeigt nur den gezogenen Namen." }),
    );
    return {
      update(v) {
        if (!v) return;
        current.textContent = v.name || "–";
        noRepeat.checked = v.noRepeat;
        const parts = [`${v.total} Schüler verbunden`];
        if (v.noRepeat) parts.push(`${v.open} noch nicht dran`);
        if (v.newRound) parts.push("neue Runde begonnen");
        info.textContent = parts.join(" · ");
        history.replaceChildren(...v.history.map((n) => h("li", {}, n)));
      },
    };
  }

  // Schüler
  const box = h("div", { class: "zufall-you" });
  el.append(box);
  return {
    update(v) {
      if (!v) return;
      const changed = lastSeq !== null && v.seq !== lastSeq;
      lastSeq = v.seq;
      box.classList.toggle("active", v.you);
      box.textContent = v.you ? "Du bist dran!" : "Zufallsauswahl läuft";
      // Hinweis über allem, auch wenn die Kachel gerade nicht zu sehen ist.
      if (v.you && changed) {
        navigator.vibrate?.(200);
        ping(660);
        zeigeHinweis("zufall", { title: "Zufallsauswahl", text: "Du bist dran!" });
      } else if (!v.you) {
        entferneHinweis("zufall");
      }
    },
    destroy() {
      entferneHinweis("zufall");
    },
  };
}
