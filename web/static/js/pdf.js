// Wandelt ein PDF in der Lehrkraft-Ansicht in Seitenbilder um, damit es wie
// jedes Bild auf Tafel und Schülergeräten erscheint (auch auf Geräten, deren
// Browser keine PDFs anzeigt). Dazu dient PDF.js (Mozilla, Apache-2.0), das
// beim Bauen geholt und mit eingebettet wird (web/pdfjs-holen); es kommt
// also vom eigenen Server, nicht aus dem Internet.
//
// Die Bilder entstehen im Browser auf einer Zeichenfläche. Sie enthalten
// darum keine Metadaten des PDFs (Autor, Programm usw.).

const BASE = "/vendor/pdfjs/";

let lib = null;

/** Lädt PDF.js beim ersten Gebrauch. Wirft, wenn es im Build fehlt. */
async function load() {
  if (!lib) {
    lib = import(`${BASE}pdf.min.mjs`).then((m) => {
      m.GlobalWorkerOptions.workerSrc = `${BASE}pdf.worker.min.mjs`;
      return m;
    }).catch((err) => {
      lib = null;
      console.error(err);
      throw new Error("PDFs lassen sich hier nicht umwandeln: PDF.js fehlt in dieser Version der DigiLernbühne.");
    });
  }
  return lib;
}

/** Erkennt ein PDF am Dateinamen oder Typ. */
export function isPdf(file) {
  return file?.type === "application/pdf" || /\.pdf$/i.test(file?.name || "");
}

/**
 * Öffnet ein PDF. Liefert { pages, render(nr), close() }. render liefert die
 * Seite nr (ab 1) als JPEG-Blob mit höchstens maxSide Pixeln an der längeren
 * Seite.
 */
export async function openPdf(file, { maxSide = 2000, quality = 0.88 } = {}) {
  const pdfjs = await load();
  const data = new Uint8Array(await file.arrayBuffer());
  let task, doc;
  try {
    task = pdfjs.getDocument({
      data,
      // Strenge CSP: kein eval, kein WebAssembly; alles vom eigenen Server.
      isEvalSupported: false,
      useWasm: false,
      wasmUrl: BASE,
      cMapUrl: `${BASE}cmaps/`,
      cMapPacked: true,
      standardFontDataUrl: `${BASE}standard_fonts/`,
      enableXfa: false,
      disableAutoFetch: true,
    });
    doc = await task.promise;
  } catch (err) {
    task?.destroy();
    if (err?.name === "PasswordException") throw new Error("Das PDF ist mit einem Passwort geschützt.");
    throw new Error("Das PDF lässt sich nicht öffnen.");
  }

  async function render(nr) {
    const page = await doc.getPage(nr);
    const base = page.getViewport({ scale: 1 });
    const scale = Math.min(4, maxSide / Math.max(base.width, base.height));
    const vp = page.getViewport({ scale });
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(vp.width);
    canvas.height = Math.round(vp.height);
    const c2d = canvas.getContext("2d", { alpha: false });
    c2d.fillStyle = "#fff"; // PDF-Seiten ohne Hintergrund sind weiß gemeint
    c2d.fillRect(0, 0, canvas.width, canvas.height);
    await page.render({ canvasContext: c2d, canvas, viewport: vp, annotationMode: pdfjs.AnnotationMode.ENABLE }).promise;
    page.cleanup();
    const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", quality));
    canvas.width = canvas.height = 0; // Speicher sofort freigeben
    if (!blob) throw new Error(`Seite ${nr} ließ sich nicht umwandeln.`);
    return blob;
  }

  return { pages: doc.numPages, render, close: () => task.destroy() };
}

/**
 * Liest eine Seitenauswahl wie „1-3, 5“ (leer = alle). Liefert die
 * Seitennummern in Reihenfolge ohne Doppelte oder wirft eine Meldung.
 */
export function parsePages(text, total) {
  const s = (text || "").replace(/\s+/g, "");
  if (!s) return Array.from({ length: total }, (_, i) => i + 1);
  const out = new Set();
  for (const part of s.split(/[,;]/)) {
    if (!part) continue;
    const m = part.match(/^(\d+)(?:[-–](\d*))?$/);
    if (!m) throw new Error(`„${part}“ ist keine Seitenangabe, z. B. 1-3, 5.`);
    const a = Number(m[1]);
    const b = m[2] === undefined ? a : m[2] === "" ? total : Number(m[2]);
    if (a < 1 || b > total || a > b) throw new Error(`Das PDF hat die Seiten 1 bis ${total}.`);
    for (let i = a; i <= b; i++) out.add(i);
  }
  return [...out].sort((x, y) => x - y);
}
