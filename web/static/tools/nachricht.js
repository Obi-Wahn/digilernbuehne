// Frontend des Nachrichten-Werkzeugs: Die Lehrkraft schickt kurze
// Nachrichten an alle Schüler oder an einzelne.
// Tafel: nur Nachrichten an alle. Schüler: an alle und an sich selbst, neue
// Nachrichten erscheinen zusätzlich als Hinweis oben auf dem Bildschirm.
import { abschnitt, fuss, h, kurz } from "/js/client.js";
import { ping } from "/js/klang.js";

const MAX = 300;
const timeFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
const zeit = (ms) => timeFmt.format(new Date(ms));

// Schriftgröße so wählen, dass der Text die Fläche el möglichst füllt.
function fitText(el, min = 12, max = 400) {
  if (!el.clientHeight || !el.clientWidth) return;
  let lo = min;
  let hi = max;
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1;
    el.style.fontSize = `${mid}px`;
    if (el.scrollHeight > el.clientHeight || el.scrollWidth > el.clientWidth) hi = mid;
    else lo = mid;
  }
  el.style.fontSize = `${lo}px`;
}

export function mount(el, role, ctx) {
  el.classList.add("nachricht", `nachricht-${role}`);
  if (role === "tafel") return mountTafel(el);
  if (role === "lehrkraft") return mountLehrkraft(el, ctx);
  return mountSchueler(el, ctx);
}

// ---- Tafel: neueste Nachricht an alle groß ----
function mountTafel(el) {
  const text = h("div", { class: "nachricht-gross", "aria-live": "polite" });
  const meta = h("div", { class: "nachricht-meta" });
  el.append(meta, text);
  let lastId = null;
  const fit = () => fitText(text);
  const ro = new ResizeObserver(fit);
  ro.observe(el);
  return {
    update(v) {
      const m = v?.messages?.[0];
      el.classList.toggle("leer", !m);
      text.textContent = m ? m.text : "Keine Nachricht";
      meta.textContent = m ? `Nachricht · ${zeit(m.at)}` : "";
      if (m && lastId !== null && m.id !== lastId) {
        text.classList.remove("neu");
        void text.offsetWidth; // Animation neu starten
        text.classList.add("neu");
      }
      lastId = m?.id ?? 0;
      fit();
    },
    destroy() {
      ro.disconnect();
    },
  };
}

// ---- Lehrkraft: schreiben, Empfänger wählen, Gelesen sehen ----
function mountLehrkraft(el, ctx) {
  const text = h("textarea", {
    rows: 3, maxlength: MAX, placeholder: "z. B. Bitte packt jetzt zusammen.",
    "aria-label": "Nachricht",
  });
  const count = h("span", { class: "small-text muted" });
  const to = h("select", { "aria-label": "Empfänger" });
  const sendBtn = h("button", { class: "primary", type: "submit" }, "Senden");
  const hint = h("p", { class: "small-text muted" });
  const form = h("form", { class: "nachricht-form" },
    text,
    h("div", { class: "row" }, h("label", { class: "inline" }, "An ", to), h("span", { class: "spacer" }), count, sendBtn),
    hint,
  );
  const list = h("ul", { class: "nachricht-liste" });
  const empty = h("p", { class: "muted" }, "Noch keine Nachricht geschickt.");
  const gesendet = abschnitt("bedienen", empty, list);
  gesendet.querySelector(".ab-titel").textContent = "Gesendet";
  el.append(
    abschnitt("inhalt", form),
    gesendet,
    fuss({
      datenschutz: "Nachrichten liegen nur im Arbeitsspeicher, höchstens die letzten 20. Die Tafel zeigt nur Nachrichten an alle, nie Nachrichten an einzelne. Verlässt ein Schüler den Raum, werden Nachrichten nur an ihn und seine Lesebestätigungen gelöscht.",
      rechts: [h("button", { class: "danger", type: "button", onclick: () => ctx.action("clearAll") }, "Alles löschen")],
    }),
  );

  let students = [];
  let total = 0; // verbundene Schüler, für „gelesen 3 von 12“
  const updateCount = () => {
    const n = [...text.value].length;
    count.textContent = n > MAX - 60 ? `${n}/${MAX}` : "";
    sendBtn.disabled = !text.value.trim();
  };
  text.addEventListener("input", updateCount);
  text.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      form.requestSubmit();
    }
  });
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const value = text.value.trim();
    if (!value) return;
    ctx.action("send", { text: value, to: to.value });
    // Ohne Freigabe sähen die Schüler die Nachricht nicht.
    ctx.releaseForStudents?.();
    text.value = "";
    updateCount();
  });
  updateCount();

  function renderTo() {
    const keep = to.value;
    const options = [["", "alle Schüler"], ...students.map((s) => [s.clientId, s.name])];
    const same = to.options.length === options.length && options.every(([v, l], i) => to.options[i].value === v && to.options[i].text === l);
    if (!same) {
      to.replaceChildren(...options.map(([v, l]) => h("option", { value: v }, l)));
      to.value = options.some(([v]) => v === keep) ? keep : "";
    }
  }

  return {
    update(v) {
      students = v?.students ?? [];
      total = students.length;
      renderTo();
      hint.textContent = total ? "" : "Noch kein Schüler verbunden. Nachrichten an alle sehen auch später Beitretende.";
      const msgs = v?.messages ?? [];
      empty.hidden = msgs.length > 0;
      kurz(gesendet, msgs.length ? `${msgs.length}` : "");
      list.replaceChildren(...msgs.map((m) => {
        const read = m.readBy.length;
        const status = m.to
          ? (read ? "gelesen" : "noch nicht gelesen")
          : `gelesen: ${read} von ${Math.max(total, read)}`;
        return h("li", { class: m.to ? "einzeln" : "alle" },
          h("div", { class: "nachricht-kopf small-text" },
            h("span", { class: "badge" }, m.to ? `an ${m.toName}` : "an alle"),
            h("span", { class: "muted" }, zeit(m.at)),
            h("span", { class: "spacer" }),
            h("button", { class: "small ghost", type: "button", onclick: () => ctx.action("delete", { id: m.id }), "aria-label": "Nachricht zurücknehmen" }, "Zurücknehmen"),
          ),
          h("p", { class: "nachricht-text" }, m.text),
          h("p", { class: "small-text muted", title: m.readBy.join(", ") }, status),
        );
      }));
    },
  };
}

// ---- Schüler: Liste in der Kachel, neue Nachricht als Hinweis oben ----
function mountSchueler(el, ctx) {
  const list = h("ul", { class: "nachricht-liste" });
  const empty = h("p", { class: "muted nachricht-leer" }, "Noch keine Nachricht.");
  el.append(empty, list);

  // Hinweis über allem, damit niemand eine neue Nachricht übersieht.
  const popText = h("p", { class: "nachricht-text" });
  const popTitle = h("strong", {});
  const okBtn = h("button", { class: "primary", type: "button" }, "OK, gelesen");
  const pop = h("div", { class: "nachricht-pop", role: "alertdialog", "aria-live": "assertive", hidden: true },
    h("div", { class: "nachricht-pop-karte card" }, popTitle, popText, h("div", { class: "row" }, okBtn)),
  );
  document.body.append(pop);
  let popId = null;
  okBtn.addEventListener("click", () => {
    if (popId !== null) ctx.action("read", { id: popId });
    pop.hidden = true;
  });

  let known = null; // bekannte IDs; null bis zur ersten Ansicht
  return {
    update(v) {
      const msgs = v?.messages ?? [];
      empty.hidden = msgs.length > 0;
      list.replaceChildren(...msgs.map((m) =>
        h("li", { class: `${m.private ? "einzeln" : "alle"}${m.read ? "" : " ungelesen"}` },
          h("div", { class: "nachricht-kopf small-text" },
            h("span", { class: "badge" }, m.private ? "nur für dich" : "an alle"),
            h("span", { class: "muted" }, zeit(m.at)),
          ),
          h("p", { class: "nachricht-text" }, m.text),
          m.read ? null : h("button", { class: "small", type: "button", onclick: () => ctx.action("read", { id: m.id }) }, "Gelesen"),
        ),
      ));

      // Älteste ungelesene Nachricht zuerst zeigen.
      const unread = msgs.filter((m) => !m.read);
      const next = unread[unread.length - 1];
      const fresh = known !== null && msgs.some((m) => !known.has(m.id) && !m.read);
      known = new Set(msgs.map((m) => m.id));
      if (!next) {
        pop.hidden = true;
        popId = null;
        return;
      }
      popId = next.id;
      const more = unread.length > 1 ? ` (1 von ${unread.length})` : "";
      popTitle.textContent = (next.private ? "Nachricht nur für dich" : "Nachricht der Lehrkraft") + more;
      popText.textContent = next.text;
      pop.hidden = false;
      if (fresh) ping(740);
    },
    destroy() {
      pop.remove();
    },
  };
}
