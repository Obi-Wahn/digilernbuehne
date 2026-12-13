// Gemeinsame Bausteine für verteilte Dateien (Werkzeug „Dateien“, Anhänge der
// Aufgabe, Original-PDF bei „Bild“). Die Dateien liegen im Werkzeug auf dem
// Server; die Adressen baut toolFileUrl aus Raumcode und zufälliger ID.
//
// Tafel: nur ein Hinweis, dass Dateien auf den Schülergeräten bereitstehen.
// Schüler: je Datei ein Knopf zum Herunterladen.
// Lehrkraft: Hochladen, Umbenennen, Entfernen.
import { h, toolFileUrl } from "/js/client.js";

const NS = "http://www.w3.org/2000/svg";

/** Größte Datei in MB (wie ablage.MaxFile auf dem Server). */
export const MAX_MB = 20;

/** Dateitypen für das Auswahlfenster (geprüft wird auf dem Server am Inhalt). */
export const ACCEPT = [
  ".pdf", ".png", ".jpg", ".jpeg", ".webp", ".docx", ".xlsx", ".pptx", ".odt", ".ods", ".odp", ".txt", ".csv", ".md",
].join(",");

function svg(cls, paths) {
  const s = document.createElementNS(NS, "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("class", cls);
  s.setAttribute("aria-hidden", "true");
  for (const d of paths) {
    const p = document.createElementNS(NS, "path");
    p.setAttribute("d", d);
    s.append(p);
  }
  return s;
}

/** Selbst gezeichnet: Pfeil nach unten in eine Schale. */
export function downloadIcon(cls = "datei-symbol") {
  return svg(cls, ["M12 3.5v11", "M7 10l5 5 5-5", "M4 16.5v2.5a1.5 1.5 0 0 0 1.5 1.5h13a1.5 1.5 0 0 0 1.5-1.5v-2.5"]);
}

/** Selbst gezeichnet: Blatt mit Eselsohr, Zeichen je nach Art. */
function fileIcon(kind) {
  const base = ["M6 2.5h8l4.5 4.5v13a1.5 1.5 0 0 1-1.5 1.5H6A1.5 1.5 0 0 1 4.5 20V4A1.5 1.5 0 0 1 6 2.5z", "M14 2.5V7h4.5"];
  const marks = {
    pdf: ["M8 12h8", "M8 15h8", "M8 18h5"],
    text: ["M8 11h8", "M8 14h8", "M8 17h6"],
    tabelle: ["M8 11h8v7H8z", "M12 11v7", "M8 14.5h8"],
    praesentation: ["M8 11h8v5H8z", "M12 16v2.5"],
    bild: ["M8 18l2.5-3 2 2 1.5-1.5 2 2.5", "M10 12a1 1 0 1 0 0 .01"],
  };
  return svg(`datei-art datei-art-${kind}`, [...base, ...(marks[kind] || [])]);
}

/** Größe für Menschen: „350 KB“, „2,4 MB“. */
export function formatSize(bytes) {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / 1024 / 1024).toLocaleString("de-DE", { maximumFractionDigits: 1 })} MB`;
}

/**
 * Hinweis für die Tafel: „Zum Herunterladen auf euren Geräten“ mit den
 * Dateinamen. compact zeigt nur Symbol und Anzahl (für kleine Ecken).
 */
export function boardHint({ compact = false } = {}) {
  const count = h("span", { class: "datei-hinweis-text" });
  const names = h("ul", { class: "datei-hinweis-namen" });
  const el = h("div", { class: compact ? "datei-hinweis kompakt" : "datei-hinweis", hidden: true },
    downloadIcon("datei-hinweis-symbol"), h("div", { class: "datei-hinweis-inhalt" }, count, compact ? null : names));
  return {
    el,
    update(files = []) {
      el.hidden = files.length === 0;
      const n = files.length;
      count.textContent = compact
        ? (n === 1 ? "1 Datei auf euren Geräten" : `${n} Dateien auf euren Geräten`)
        : (n === 1 ? "Zum Herunterladen auf euren Geräten:" : `${n} Dateien zum Herunterladen auf euren Geräten:`);
      if (!compact) names.replaceChildren(...files.map((f) => h("li", {}, fileIcon(f.kind), h("span", {}, f.name))));
    },
  };
}

/** Knöpfe zum Herunterladen für Schülergeräte. */
export function studentList() {
  const el = h("ul", { class: "datei-knoepfe", hidden: true });
  return {
    el,
    update(files = [], tool) {
      el.hidden = files.length === 0;
      el.replaceChildren(
        ...files.map((f) => {
          const url = toolFileUrl(tool, f.id);
          return h("li", {},
            h("a", { class: "datei-knopf", href: url || "#", download: f.name, title: `${f.name} herunterladen` },
              fileIcon(f.kind),
              h("span", { class: "datei-name" }, f.name),
              h("span", { class: "datei-groesse" }, formatSize(f.size)),
              downloadIcon("datei-pfeil"),
            ));
        }),
      );
    },
  };
}

/**
 * Verwaltung für die Lehrkraft: Auswahlknopf (auch Ziehen und Ablegen) und
 * Liste mit Umbenennen und Entfernen. ctx.upload(file, {art, name}) lädt hoch.
 * opts.art ist die Art beim Hochladen ("download" bei Werkzeugen, deren
 * übliche Dateien etwas anderes sind, z. B. Bilder).
 */
export function teacherFiles(ctx, { art = "", label = "Dateien hinzufügen …", hint = "" } = {}) {
  const input = h("input", { type: "file", accept: ACCEPT, multiple: true, class: "datei-auswahl", "aria-label": "Dateien auswählen" });
  const pick = h("button", { type: "button", onclick: () => input.click() }, label);
  const status = h("p", { class: "datei-status muted", role: "status" });
  const list = h("ul", { class: "datei-verwaltung" });
  const drop = h("div", { class: "datei-ablage" },
    pick,
    h("p", { class: "muted" }, hint || `PDF, Bilder, Word, Excel, PowerPoint, LibreOffice oder Text bis ${MAX_MB} MB. Auch hierher ziehen.`),
    input,
  );
  const el = h("div", { class: "datei-lehrkraft" }, drop, status, list);
  let max = 10;
  let count = 0;

  function say(msg, error = false) {
    status.textContent = msg;
    status.classList.toggle("datei-fehler", error);
  }

  async function upload(files) {
    const all = Array.from(files || []);
    if (!all.length) return;
    if (!ctx.upload) return say("Hochladen ist hier nicht möglich.", true);
    let done = 0;
    for (const f of all) {
      if (f.size > MAX_MB * 1024 * 1024) {
        say(`${f.name} ist zu groß (höchstens ${MAX_MB} MB).`, true);
        continue;
      }
      say(all.length > 1 ? `Lade ${done + 1} von ${all.length} hoch …` : "Lade hoch …");
      try {
        await ctx.upload(f, { art, name: f.name });
        done++;
      } catch (err) {
        say(`${f.name}: ${err.message}`, true);
        return;
      }
    }
    if (done) say(done === 1 ? "Bereit zum Herunterladen." : `${done} Dateien bereit zum Herunterladen.`);
  }

  input.addEventListener("change", () => upload(input.files).finally(() => (input.value = "")));
  drop.addEventListener("dragover", (e) => {
    if (!e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    drop.classList.add("ziel");
  });
  drop.addEventListener("dragleave", () => drop.classList.remove("ziel"));
  drop.addEventListener("drop", (e) => {
    e.preventDefault();
    drop.classList.remove("ziel");
    upload(e.dataTransfer?.files);
  });

  function rename(f) {
    const base = f.name.replace(/\.[^.]+$/, "");
    const field = h("input", { value: base, maxlength: "100", "aria-label": "Neuer Name", class: "datei-umbenennen" });
    const row = list.querySelector(`[data-id="${f.id}"] .datei-name`);
    if (!row) return;
    const done = (save) => {
      if (save && field.value.trim() && field.value.trim() !== base) ctx.action("datei-umbenennen", { id: f.id, name: field.value });
      else render(last);
    };
    field.addEventListener("keydown", (e) => {
      if (e.key === "Enter") (e.preventDefault(), done(true));
      if (e.key === "Escape") done(false);
    });
    field.addEventListener("blur", () => done(true));
    row.replaceWith(field);
    field.focus();
    field.select();
  }

  let last = [];
  function render(files) {
    last = files;
    list.hidden = files.length === 0;
    list.replaceChildren(
      ...files.map((f) =>
        h("li", { class: "datei-zeile", "data-id": f.id },
          fileIcon(f.kind),
          h("span", { class: "datei-name", title: f.name }, f.name),
          h("span", { class: "datei-groesse muted" }, formatSize(f.size)),
          f.cleaned === false
            ? h("span", { class: "datei-warnung", title: "Metadaten (z. B. Autor) ließen sich nicht entfernen, etwa bei geschützten PDFs. Die Datei wird unverändert verteilt." }, "unverändert")
            : null,
          h("button", { type: "button", class: "small ghost datei-stift", title: "Umbenennen", "aria-label": `${f.name} umbenennen`, onclick: () => rename(f) },
            svg("datei-stift-symbol", ["M4 20l1-4.5L15.5 5a2 2 0 0 1 3 3L8 18.5z", "M13.5 7l3 3", "M4 20h5"])),
          h("button", { type: "button", class: "small ghost", title: `${f.name} entfernen`, "aria-label": `${f.name} entfernen`, onclick: () => ctx.action("datei-entfernen", { id: f.id }) }, "✕"),
        )),
    );
    count = files.length;
    pick.disabled = count >= max;
    pick.title = pick.disabled ? `Höchstens ${max} Dateien; bitte erst eine entfernen.` : "";
  }

  return {
    el,
    upload,
    say,
    update(files = [], maxFiles = 10) {
      max = maxFiles;
      if (list.contains(document.activeElement) && document.activeElement.tagName === "INPUT") return;
      render(files);
    },
  };
}
