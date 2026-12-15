// Frontend von „Bild“: Die Lehrkraft lädt Bilder hoch und wählt, welches zu
// sehen ist. Die Tafel zeigt es randlos in der Kachel, Schüler sehen es auf
// ihren Geräten und können es antippen, um es groß zu öffnen.
// Die Bilder kommen nur vom eigenen Server (toolFileUrl).
//
// PDFs wandelt die Lehrkraft-Ansicht mit PDF.js in Seitenbilder um (js/pdf.js).
// Auf Wunsch wird das Original-PDF zusätzlich verteilt: Die Tafel zeigt dann
// nur einen Hinweis, die Schülergeräte bekommen es zum Herunterladen.
import { abschnitt, fuss, h, kurz, toolFileUrl } from "/js/client.js";
import { boardHint, studentList, teacherFiles } from "/js/dateien.js";
import { isPdf, openPdf, parsePages } from "/js/pdf.js";

const MAX_MB = 10;
const MAX_PDF_MB = 20;
const TYPES = ["image/png", "image/jpeg", "image/webp"];

const urlOf = (id) => (id ? toolFileUrl("bild", id) : "");

/** Ansicht für Tafel und Schüler: nur das gezeigte Bild. */
function displayView(el, role) {
  const img = h("img", { class: "bild-bild", alt: "Bild der Lehrkraft", decoding: "async" });
  const empty = h("p", { class: "bild-leer muted" }, "Gerade ist kein Bild zu sehen.");
  // Schüler öffnen das Bild per Antippen groß (zum Zoomen auf dem Handy).
  const frame = role === "schueler"
    ? h("a", { class: "bild-rahmen", target: "_blank", rel: "noopener", title: "Bild groß öffnen" }, img)
    : h("div", { class: "bild-rahmen" }, img);
  // Verteilte Dateien (z. B. Original-PDF): Tafel nur Hinweis, Schüler Knöpfe.
  const files = role === "schueler" ? studentList() : boardHint({ compact: true });
  files.el.classList.add("bild-dateien");
  el.append(frame, empty, files.el);
  return {
    update(v) {
      if (!v) return;
      files.update(v.files || [], "bild");
      const src = urlOf(v.current);
      frame.hidden = !src;
      empty.hidden = !!src;
      if (src && img.getAttribute("src") !== src) img.src = src;
      if (!src) img.removeAttribute("src");
      if (frame.tagName === "A") frame.href = src || "#";
      el.dataset.fit = v.fit || "ganz";
      // Mit Bild braucht die Kachel weder Rand noch eigenen Hintergrund.
      el.closest(".board-tool, .student-tool")?.classList.toggle("bild-hat-bild", !!src);
    },
  };
}

/** Seitenverhältnis eines Bildes (Breite / Höhe), sobald es geladen ist. */
function ratioOf(src) {
  return new Promise((resolve, reject) => {
    const im = new Image();
    im.onload = () => (im.naturalHeight ? resolve(im.naturalWidth / im.naturalHeight) : reject(new Error("leer")));
    im.onerror = () => reject(new Error("Bild nicht ladbar"));
    im.src = src;
  });
}

function teacherView(el, ctx) {
  let view = { images: [], current: "", fit: "ganz", max: 30, files: [] };

  const file = h("input", { type: "file", accept: [...TYPES, "application/pdf", ".pdf"].join(","), multiple: true, class: "bild-datei", "aria-label": "Bilder oder PDF auswählen" });
  const pick = h("button", { type: "button", class: "primary", onclick: () => file.click() }, "Bilder oder PDF hochladen …");
  const status = h("p", { class: "bild-status muted", role: "status" });
  const drop = h("div", { class: "bild-ablage" },
    pick,
    h("p", { class: "muted" }, `PNG, JPEG, WebP bis ${MAX_MB} MB oder PDF bis ${MAX_PDF_MB} MB. Auch hierher ziehen oder mit Strg+V einfügen.`),
    file,
  );

  // PDF: Seiten wählen, ggf. Original verteilen, dann als Bilder hochladen.
  const pdfName = h("p", { class: "bild-pdf-name" });
  const pdfPages = h("input", { class: "bild-pdf-seiten", placeholder: "alle", "aria-label": "Seiten, z. B. 1-3, 5" });
  const pdfOriginal = h("input", { type: "checkbox" });
  const pdfGo = h("button", { type: "button", class: "primary" }, "Seiten zeigen");
  const pdfCancel = h("button", { type: "button", class: "ghost" }, "Abbrechen");
  const pdfBox = h("div", { class: "bild-pdf", hidden: true },
    pdfName,
    h("label", { class: "inline" }, "Seiten ", pdfPages),
    h("label", { class: "inline" }, pdfOriginal, " Original-PDF zusätzlich zum Herunterladen verteilen"),
    h("p", { class: "muted small-text" }, "Die Seiten erscheinen als Bilder auf Tafel und Schülergeräten. Das Original bekommen die Schülergeräte nur mit Haken; die Tafel zeigt dann einen Hinweis."),
    h("div", { class: "row" }, pdfGo, pdfCancel),
  );
  let pdfDoc = null;
  let pdfFile = null;
  const downloads = teacherFiles(ctx, { art: "download", label: "Datei hinzufügen …" });
  const downloadBox = h("details", { class: "bild-downloads" },
    h("summary", {}, "Dateien zum Herunterladen"),
    h("p", { class: "muted small-text" }, "Zum Beispiel das Original-PDF. Die Tafel zeigt nur einen Hinweis, die Schülergeräte bekommen die Datei."),
    downloads.el,
  );
  const list = h("ul", { class: "bild-liste" });
  const prev = h("button", { type: "button", onclick: () => ctx.action("step", { dir: -1 }) }, "‹ Vorheriges");
  const next = h("button", { type: "button", onclick: () => ctx.action("step", { dir: 1 }) }, "Nächstes ›");
  const hide = h("button", { type: "button", onclick: () => ctx.action("hide") }, "Kein Bild zeigen");
  const nav = h("div", { class: "row bild-nav" }, prev, next, hide);

  const group = `bild-fit-${Math.random().toString(36).slice(2)}`;
  const fitRadios = [["ganz", "Ganzes Bild"], ["fuellen", "Kachel füllen (Ränder abschneiden)"]].map(([key, label]) => {
    const input = h("input", { type: "radio", name: group, value: key, onchange: () => ctx.action("fit", { fit: key }) });
    return { key, input, label: h("label", { class: "inline" }, input, ` ${label}`) };
  });
  const fitTile = h("button", { type: "button", onclick: fit }, "Kachel ans Bild anpassen");
  const fitRow = h("div", { class: "bild-darstellung" },
    ...fitRadios.map((r) => r.label),
    fitTile,
  );
  const bedienen = abschnitt("bedienen", nav);
  const darstellung = abschnitt("darstellung", fitRow);
  el.append(
    abschnitt("inhalt", drop, pdfBox, status, list, downloadBox),
    bedienen,
    darstellung,
    fuss({ datenschutz: "Die Bilder bleiben nur, bis die Tafel beendet wird. Aufnahmeort, Kameradaten und Kommentare werden beim Hochladen entfernt. PDF-Seiten werden in diesem Browser zu Bildern umgewandelt, ohne die Angaben des PDFs (z. B. Autor)." }),
  );

  function closePdf() {
    pdfDoc?.close();
    pdfDoc = pdfFile = null;
    pdfBox.hidden = true;
    pick.disabled = false;
  }
  pdfCancel.addEventListener("click", () => (closePdf(), say("")));

  async function preparePdf(f) {
    if (f.size > MAX_PDF_MB * 1024 * 1024) return say(`${f.name || "PDF"} ist zu groß (höchstens ${MAX_PDF_MB} MB).`, true);
    closePdf();
    say("Öffne PDF …");
    try {
      pdfDoc = await openPdf(f);
    } catch (err) {
      return say(err.message, true);
    }
    pdfFile = f;
    const free = (view.max || 30) - (view.images || []).length;
    pdfName.textContent = `${f.name || "PDF"}: ${pdfDoc.pages === 1 ? "1 Seite" : `${pdfDoc.pages} Seiten`}`;
    pdfPages.value = pdfDoc.pages > free ? `1-${Math.max(1, free)}` : "";
    pdfOriginal.checked = false;
    pdfBox.hidden = false;
    say(pdfDoc.pages > free ? `Es passen noch ${free} Bilder dazu; wähle die Seiten.` : "");
    pdfPages.focus();
  }

  pdfGo.addEventListener("click", async () => {
    if (!pdfDoc) return;
    let pages;
    try {
      pages = parsePages(pdfPages.value, pdfDoc.pages);
    } catch (err) {
      return say(err.message, true);
    }
    const free = (view.max || 30) - (view.images || []).length;
    if (pages.length > free) return say(`Es passen nur noch ${free} Bilder dazu; bitte weniger Seiten wählen.`, true);
    const doc = pdfDoc;
    const original = pdfOriginal.checked ? pdfFile : null;
    pdfBox.hidden = true;
    pick.disabled = true;
    const first = (view.images || []).length; // Stelle der ersten neuen Seite
    try {
      for (const [i, nr] of pages.entries()) {
        say(`Wandle Seite ${nr} um (${i + 1} von ${pages.length}) …`);
        const blob = await doc.render(nr);
        await ctx.upload(new File([blob], `seite-${nr}.jpg`, { type: "image/jpeg" }));
      }
      // Mit der ersten gewählten Seite beginnen, nicht mit der letzten.
      if (pages.length > 1) ctx.action("show", { index: first });
      if (original) {
        say("Lade das Original-PDF hoch …");
        await ctx.upload(original, { art: "download", name: original.name });
      }
      say(pages.length === 1 ? "Seite auf der Tafel." : `${pages.length} Seiten hochgeladen.`);
    } catch (err) {
      say(err.message, true);
    } finally {
      closePdf();
    }
  });

  async function fit() {
    const src = urlOf(view.current);
    if (!src || !ctx.fitTile) return;
    try {
      if (!ctx.fitTile(await ratioOf(src))) say("Das Bild liegt gerade nicht auf der Tafel.", true);
      else say("");
    } catch (err) {
      say(err.message, true);
    }
  }

  function say(msg, error = false) {
    status.textContent = msg;
    status.classList.toggle("bild-fehler", error);
  }

  async function upload(files) {
    const pics = Array.from(files || []);
    if (!pics.length) return;
    if (!ctx.upload) return say("Hochladen ist hier nicht möglich.", true);
    // Ein PDF wird zuerst geöffnet; die Seiten wählt die Lehrkraft danach.
    const pdf = pics.find(isPdf);
    if (pdf) {
      if (pics.length > 1) say("Bitte ein PDF einzeln hochladen.", true);
      else preparePdf(pdf);
      return;
    }
    let done = 0;
    for (const f of pics) {
      if (f.type && !TYPES.includes(f.type)) {
        say(`${f.name || "Datei"}: bitte ein PNG-, JPEG- oder WebP-Bild wählen.`, true);
        continue;
      }
      if (f.size > MAX_MB * 1024 * 1024) {
        say(`${f.name || "Bild"} ist zu groß (höchstens ${MAX_MB} MB).`, true);
        continue;
      }
      say(pics.length > 1 ? `Lade ${done + 1} von ${pics.length} hoch …` : "Lade hoch …");
      try {
        await ctx.upload(f);
        done++;
      } catch (err) {
        say(err.message, true);
        return;
      }
    }
    if (done) say(done === 1 ? "Hochgeladen und auf der Tafel." : `${done} Bilder hochgeladen.`);
  }

  file.addEventListener("change", () => {
    const files = file.files;
    upload(files).finally(() => (file.value = ""));
  });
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
  // Einfügen aus der Zwischenablage (z. B. ein Bildschirmfoto), solange die
  // Einstellungen von „Bild“ offen sind und kein Textfeld den Fokus hat.
  const onPaste = (e) => {
    if (!el.isConnected || el.offsetParent === null) return;
    if (e.target.closest?.("input, textarea, [contenteditable]")) return;
    const files = Array.from(e.clipboardData?.files || []).filter((f) => TYPES.includes(f.type) || isPdf(f));
    if (!files.length) return;
    e.preventDefault();
    upload(files);
  };
  document.addEventListener("paste", onPaste);

  function render() {
    const imgs = view.images || [];
    list.replaceChildren(
      ...imgs.map((im, i) => {
        const on = im.id === view.current;
        return h("li", { class: on ? "bild-eintrag gezeigt" : "bild-eintrag" },
          h("button", {
            type: "button", class: "bild-vorschau", "aria-pressed": String(on),
            title: on ? "Wird gerade gezeigt" : "Dieses Bild zeigen",
            onclick: () => ctx.action("show", { id: im.id }),
          }, h("img", { src: urlOf(im.id), alt: `Bild ${i + 1}`, loading: "lazy", decoding: "async" })),
          h("button", {
            type: "button", class: "bild-loeschen small", title: `Bild ${i + 1} löschen`, "aria-label": `Bild ${i + 1} löschen`,
            onclick: () => ctx.action("remove", { id: im.id }),
          }, "✕"),
        );
      }),
    );
    list.hidden = imgs.length === 0;
    bedienen.hidden = imgs.length === 0;
    prev.disabled = next.disabled = imgs.length < 2;
    hide.disabled = !view.current;
    fitTile.disabled = !view.current || !ctx.fitTile;
    for (const r of fitRadios) r.input.checked = r.key === (view.fit || "ganz");
    kurz(darstellung, view.fit === "fuellen" ? "Kachel füllen" : "Ganzes Bild");
    pick.disabled = imgs.length >= (view.max || 30) || !!pdfDoc;
    pick.title = pick.disabled ? "Höchstens so viele Bilder; bitte erst eins löschen." : "";
  }

  return {
    update(v) {
      if (!v) return;
      view = v;
      render();
      downloads.update(v.files || []);
      if ((v.files || []).length && !downloadBox.dataset.auf) (downloadBox.open = true, downloadBox.dataset.auf = "1");
    },
    destroy() {
      closePdf();
      document.removeEventListener("paste", onPaste);
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("bild", `bild-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  return displayView(el, role);
}
