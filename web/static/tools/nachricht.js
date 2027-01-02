// Frontend des Werkzeugs „Mitteilung“ (ID nachricht): Die Lehrkraft schickt
// kurze Mitteilungen an alle Schüler oder an einzelne, auf Wunsch mit Dateien
// zum Herunterladen. Adressen im Text werden zu Links.
// Tafel: nur Mitteilungen an alle, bei Dateien nur ein Hinweis. Schüler: an
// alle und an sich selbst, neue Mitteilungen erscheinen zusätzlich als
// Hinweis über allem (js/hinweis.js).
import { abschnitt, fuss, h, kurz, selten } from "/js/client.js";
import { boardHint, studentList, teacherFiles } from "/js/dateien.js";
import { entferneHinweis, zeigeHinweis } from "/js/hinweis.js";
import { ping } from "/js/klang.js";

const MAX = 300;
const timeFmt = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit" });
const zeit = (ms) => timeFmt.format(new Date(ms));

// Adressen im Text: mit http(s):// oder ohne, dann aber klein geschrieben
// und mit Endung aus Buchstaben (example.org/seite, www.schule.de). Ohne
// Protokoll gilt https:// wie beim Werkzeug „Links“.
const ADRESSE = /https?:\/\/[^\s<>"]+|(?:www\.)?(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,6}(?::\d{1,5})?(?:\/[^\s<>"]*)?/gi;
const OHNE_PROTOKOLL = /^(?:www\.)?(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,6}(?::\d{1,5})?(?:\/[^\s<>"]*)?$/;

/** Teilt text in Textstücke und Adressen ({text, href}). */
export function adressen(text) {
  const out = [];
  let rest = 0;
  for (const m of text.matchAll(ADRESSE)) {
    let roh = m[0];
    const vor = text[m.index - 1];
    // Mitten in einem Wort oder einer E-Mail-Adresse beginnt keine Adresse.
    if (vor && /[\w@.\/-]/.test(vor)) continue;
    roh = roh.replace(/[.,;:!?)\]"'»“]+$/, "");
    const mitProtokoll = /^https?:\/\//i.test(roh);
    if (roh.includes("@") || (!mitProtokoll && !OHNE_PROTOKOLL.test(roh))) continue;
    let href;
    try {
      href = new URL(mitProtokoll ? roh : `https://${roh}`).href;
    } catch {
      continue;
    }
    if (m.index > rest) out.push({ text: text.slice(rest, m.index) });
    out.push({ text: roh, href });
    rest = m.index + roh.length;
  }
  if (rest < text.length) out.push({ text: text.slice(rest) });
  return out;
}

/** Text mit anklickbaren Adressen (auf der Tafel nur hervorgehoben). */
function mitLinks(text, klickbar = true) {
  return adressen(text).map((t) => {
    if (!t.href) return t.text;
    return klickbar
      ? h("a", { href: t.href, target: "_blank", rel: "noopener noreferrer", class: "mitteilung-link" }, t.text)
      : h("span", { class: "mitteilung-link" }, t.text);
  });
}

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

const dateiText = (n) => (n === 1 ? "1 Datei" : `${n} Dateien`);

export function mount(el, role, ctx) {
  el.classList.add("nachricht", `nachricht-${role}`);
  if (role === "tafel") return mountTafel(el);
  if (role === "lehrkraft") return mountLehrkraft(el, ctx);
  return mountSchueler(el, ctx);
}

// ---- Tafel: neueste Mitteilung an alle groß ----
function mountTafel(el) {
  const text = h("div", { class: "nachricht-gross", "aria-live": "polite" });
  const meta = h("div", { class: "nachricht-meta" });
  const files = boardHint({ compact: true });
  el.append(meta, text, files.el);
  let lastId = null;
  const fit = () => fitText(text);
  const ro = new ResizeObserver(fit);
  ro.observe(el);
  return {
    update(v) {
      const m = v?.messages?.[0];
      el.classList.toggle("leer", !m);
      // Ein einziges Kind, sonst wird jede Adresse ein eigener Flex-Block.
      const inhalt = m ? (m.text ? mitLinks(m.text, false) : [`${dateiText(m.files.length)} zum Herunterladen`]) : ["Keine Mitteilung"];
      text.replaceChildren(h("span", {}, ...inhalt));
      meta.textContent = m ? `Mitteilung · ${zeit(m.at)}` : "";
      files.update(m?.text ? m.files : []);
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

// ---- Lehrkraft: schreiben, Dateien anhängen, Empfänger wählen, Gelesen sehen ----
function mountLehrkraft(el, ctx) {
  const text = h("textarea", {
    rows: 3, maxlength: MAX, placeholder: "z. B. Bitte bis Freitag ausfüllen. Lösungen: example.org/loesungen",
    "aria-label": "Mitteilung",
  });
  const count = h("span", { class: "small-text muted" });
  const to = h("select", { "aria-label": "Empfänger" });
  const sendBtn = h("button", { class: "primary", type: "submit" }, "Senden");
  const hint = h("p", { class: "small-text muted" });
  const files = teacherFiles(ctx, {
    label: "Datei anhängen …",
    hint: "PDF, Bilder, Office oder Text bis 20 MB. Geht mit der nächsten Mitteilung raus.",
  });
  files.el.classList.add("nachricht-anhang");
  const anhang = selten("Datei anhängen", files.el);
  const form = h("form", { class: "nachricht-form" },
    text,
    anhang,
    h("div", { class: "row" }, h("label", { class: "inline" }, "An ", to), h("span", { class: "spacer" }), count, sendBtn),
    hint,
  );
  // Wer eine Datei ins Fenster zieht, soll die Ablage sehen.
  form.addEventListener("dragenter", (e) => {
    if (e.dataTransfer?.types.includes("Files")) anhang.open = true;
  });
  const list = h("ul", { class: "nachricht-liste" });
  const empty = h("p", { class: "muted" }, "Noch keine Mitteilung geschickt.");
  const gesendet = abschnitt("bedienen", empty, list);
  gesendet.querySelector(".ab-titel").textContent = "Gesendet";
  el.append(
    abschnitt("inhalt", form),
    gesendet,
    fuss({
      datenschutz: "Mitteilungen und Dateien liegen nur im Arbeitsspeicher, höchstens die letzten 20 Mitteilungen. Die Tafel zeigt nur Mitteilungen an alle, nie Mitteilungen an einzelne. Verlässt ein Schüler die Tafel, werden Mitteilungen nur an ihn (samt Dateien) und seine Lesebestätigungen gelöscht. Metadaten wie der Autor werden aus Dateien entfernt.",
      rechts: [h("button", { class: "danger", type: "button", onclick: () => ctx.action("clearAll") }, "Alles löschen")],
    }),
  );

  let students = [];
  let total = 0; // verbundene Schüler, für „gelesen 3 von 12“
  let draft = 0; // angehängte Dateien
  const updateCount = () => {
    const n = [...text.value].length;
    count.textContent = n > MAX - 60 ? `${n}/${MAX}` : "";
    sendBtn.disabled = !text.value.trim() && draft === 0;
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
    if (!value && draft === 0) return;
    ctx.action("send", { text: value, to: to.value });
    // Ohne Freigabe sähen die Schüler die Mitteilung nicht.
    ctx.releaseForStudents?.();
    text.value = "";
    files.say("");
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
      draft = v?.draft?.length ?? 0;
      anhang.inGebrauch(draft > 0);
      files.update(v?.draft ?? [], v?.maxFiles ?? 5);
      updateCount();
      hint.textContent = total ? "" : "Noch kein Schüler verbunden. Mitteilungen an alle sehen auch später Beitretende.";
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
            h("button", { class: "small ghost", type: "button", onclick: () => ctx.action("delete", { id: m.id }), "aria-label": "Mitteilung zurücknehmen" }, "Zurücknehmen"),
          ),
          m.text ? h("p", { class: "nachricht-text" }, ...mitLinks(m.text)) : null,
          m.files.length
            ? h("p", { class: "nachricht-dateien small-text" }, `${dateiText(m.files.length)}: ${m.files.map((f) => f.name).join(", ")}`)
            : null,
          h("p", { class: "small-text muted", title: m.readBy.join(", ") }, status),
        );
      }));
    },
  };
}

// ---- Schüler: Liste in der Kachel, neue Mitteilung als Hinweis über allem ----
function mountSchueler(el, ctx) {
  const list = h("ul", { class: "nachricht-liste" });
  const empty = h("p", { class: "muted nachricht-leer" }, "Noch keine Mitteilung.");
  el.append(empty, list);

  const fileButtons = (m) => {
    if (!m.files.length) return null;
    const l = studentList();
    l.update(m.files, "nachricht");
    return l.el;
  };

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
          m.text ? h("p", { class: "nachricht-text" }, ...mitLinks(m.text)) : null,
          fileButtons(m),
          m.read ? null : h("button", { class: "small", type: "button", onclick: () => ctx.action("read", { id: m.id }) }, "Gelesen"),
        ),
      ));

      // Älteste ungelesene Mitteilung zuerst zeigen.
      const unread = msgs.filter((m) => !m.read);
      const next = unread[unread.length - 1];
      const fresh = known !== null && msgs.some((m) => !known.has(m.id) && !m.read);
      known = new Set(msgs.map((m) => m.id));
      if (!next) {
        entferneHinweis("nachricht");
        return;
      }
      const more = unread.length > 1 ? ` (1 von ${unread.length})` : "";
      zeigeHinweis("nachricht", {
        title: (next.private ? "Mitteilung nur für dich" : "Mitteilung der Lehrkraft") + more,
        text: next.text ? h("span", {}, ...mitLinks(next.text)) : `${dateiText(next.files.length)} zum Herunterladen`,
        extra: fileButtons(next),
        button: "OK, gelesen",
        onOk: () => ctx.action("read", { id: next.id }),
      });
      if (fresh) ping(740);
    },
    destroy() {
      entferneHinweis("nachricht");
    },
  };
}
