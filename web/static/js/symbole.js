// Selbst gezeichnete Symbole für die Werkzeugleiste der Lehrkraft.
// Jedes Symbol ist eine Liste einfacher SVG-Formen in einem 24×24-Raster,
// gezeichnet mit der Textfarbe (currentColor).

const NS = "http://www.w3.org/2000/svg";

// [Form, Attribute]; "fill" in den Attributen füllt die Form statt sie nur zu umranden.
const SYMBOLE = {
  // Serverstatus: Haken im Kreis und Warndreieck
  ok: [
    ["circle", { cx: 12, cy: 12, r: 9.5 }],
    ["path", { d: "M7.5 12.5l3 3 6-6.5" }],
  ],
  warnung: [
    ["path", { d: "M12 3L2.5 20h19z" }],
    ["path", { d: "M12 10v4.5M12 17.3v.1" }],
  ],
  // Zufallsauswahl: zwei sich kreuzende Pfeile
  zufall: [
    ["path", { d: "M3 7h4c4 0 6 10 10 10h4" }],
    ["path", { d: "M3 17h4c4 0 6-10 10-10h4" }],
    ["path", { d: "M18 4l3 3-3 3" }],
    ["path", { d: "M18 14l3 3-3 3" }],
  ],
  // Gruppen: drei Köpfe mit Schultern
  gruppen: [
    ["circle", { cx: 12, cy: 7, r: 3 }],
    ["path", { d: "M6.5 19c0-3.5 2.5-6 5.5-6s5.5 2.5 5.5 6" }],
    ["circle", { cx: 5, cy: 9.5, r: 2.2 }],
    ["path", { d: "M1.5 18c0-2.5 1.5-4.5 3.5-4.5" }],
    ["circle", { cx: 19, cy: 9.5, r: 2.2 }],
    ["path", { d: "M22.5 18c0-2.5-1.5-4.5-3.5-4.5" }],
  ],
  // Sitzplan: Tafel vorn, davor vier Tische, einer davon gefüllt
  sitzplan: [
    ["path", { d: "M7 3.5h10" }],
    ["rect", { x: 3, y: 7.5, width: 7.5, height: 5, rx: 1 }],
    ["rect", { x: 13.5, y: 7.5, width: 7.5, height: 5, rx: 1, fill: true }],
    ["rect", { x: 3, y: 16, width: 7.5, height: 5, rx: 1 }],
    ["rect", { x: 13.5, y: 16, width: 7.5, height: 5, rx: 1 }],
  ],
  // Arbeitsform/Ampel: Ampelgehäuse mit drei Lampen
  arbeitsform: [
    ["rect", { x: 7, y: 2, width: 10, height: 20, rx: 3 }],
    ["circle", { cx: 12, cy: 7, r: 2, fill: true }],
    ["circle", { cx: 12, cy: 12, r: 2 }],
    ["circle", { cx: 12, cy: 17, r: 2 }],
  ],
  // Uhr: Zifferblatt mit zwei Zeigern
  uhr: [
    ["circle", { cx: 12, cy: 12, r: 9.5 }],
    ["path", { d: "M12 6.5V12l3.5 2.5" }],
  ],
  // Timer: Stoppuhr mit Knopf oben
  timer: [
    ["circle", { cx: 12, cy: 13.5, r: 8 }],
    ["path", { d: "M10 2.5h4M12 2.5v3" }],
    ["path", { d: "M12 13.5l3-3" }],
    ["path", { d: "M19 5.5l1.5 1.5" }],
  ],
  // Würfel: Fläche mit fünf Augen
  wuerfel: [
    ["rect", { x: 3, y: 3, width: 18, height: 18, rx: 4 }],
    ["circle", { cx: 8, cy: 8, r: 1.4, fill: true }],
    ["circle", { cx: 16, cy: 8, r: 1.4, fill: true }],
    ["circle", { cx: 12, cy: 12, r: 1.4, fill: true }],
    ["circle", { cx: 8, cy: 16, r: 1.4, fill: true }],
    ["circle", { cx: 16, cy: 16, r: 1.4, fill: true }],
  ],
  // Aufgabe: Blatt mit Zeilen
  aufgabe: [
    ["path", { d: "M6 2.5h8.5L19 7v14.5H6z" }],
    ["path", { d: "M14.5 2.5V7H19" }],
    ["path", { d: "M9 11h7M9 14.5h7M9 18h4.5" }],
  ],
  // Ort eines Schülers: Stecknadel
  ort: [
    ["path", { d: "M12 21.5C8 16.5 5 13.2 5 9.5a7 7 0 0 1 14 0c0 3.7-3 7-7 12z" }],
    ["circle", { cx: 12, cy: 9.5, r: 2.4 }],
  ],
  // Meldungen: Sprechblase mit Ausrufezeichen
  meldungen: [
    ["path", { d: "M4 4h16a1.5 1.5 0 0 1 1.5 1.5v10A1.5 1.5 0 0 1 20 17h-9l-5 4v-4H4a1.5 1.5 0 0 1-1.5-1.5v-10A1.5 1.5 0 0 1 4 4z" }],
    ["path", { d: "M12 7.5v4.5" }],
    ["circle", { cx: 12, cy: 14.3, r: 1, fill: true }],
  ],
  // Mitteilung (Werkzeug „nachricht“): Papierflieger
  nachricht: [
    ["path", { d: "M21.5 2.5L2.5 10l7 3 3 7.5z" }],
    ["path", { d: "M21.5 2.5L9.5 13" }],
  ],
  // Schreiben an einen einzelnen Schüler: Briefumschlag mit Klappe
  brief: [
    ["rect", { x: 2, y: 4.5, width: 20, height: 15, rx: 2 }],
    ["path", { d: "M2.8 6l9.2 7.5L21.2 6" }],
  ],
  // Beitreten: angedeuteter QR-Code mit drei Ecken und ein paar Punkten
  beitreten: [
    ["rect", { x: 3, y: 3, width: 7, height: 7, rx: 1 }],
    ["rect", { x: 14, y: 3, width: 7, height: 7, rx: 1 }],
    ["rect", { x: 3, y: 14, width: 7, height: 7, rx: 1 }],
    ["rect", { x: 5.5, y: 5.5, width: 2, height: 2, fill: true }],
    ["rect", { x: 16.5, y: 5.5, width: 2, height: 2, fill: true }],
    ["rect", { x: 5.5, y: 16.5, width: 2, height: 2, fill: true }],
    ["rect", { x: 14, y: 14, width: 2.5, height: 2.5, fill: true }],
    ["rect", { x: 18.5, y: 14, width: 2.5, height: 2.5, fill: true }],
    ["rect", { x: 16.25, y: 16.25, width: 2.5, height: 2.5, fill: true }],
    ["rect", { x: 14, y: 18.5, width: 2.5, height: 2.5, fill: true }],
    ["rect", { x: 18.5, y: 18.5, width: 2.5, height: 2.5, fill: true }],
  ],
  // Links: zwei ineinandergreifende Kettenglieder
  links: [
    ["path", { d: "M10.5 13.5a4 4 0 0 0 5.7 0l3.3-3.3a4 4 0 0 0-5.7-5.7l-1.6 1.6" }],
    ["path", { d: "M13.5 10.5a4 4 0 0 0-5.7 0l-3.3 3.3a4 4 0 0 0 5.7 5.7l1.6-1.6" }],
  ],
  // Abstimmung: drei waagerechte Balken unterschiedlicher Länge an einer Achse
  abstimmung: [
    ["path", { d: "M3.5 3v18" }],
    ["rect", { x: 3.5, y: 4.5, width: 9, height: 3.5, rx: 1 }],
    ["rect", { x: 3.5, y: 10.25, width: 16, height: 3.5, rx: 1, fill: true }],
    ["rect", { x: 3.5, y: 16, width: 5.5, height: 3.5, rx: 1 }],
  ],
  // Wortwolke: Wolke mit drei Wortzeilen unterschiedlicher Länge
  wortwolke: [
    ["path", { d: "M6.5 19.5h11a4 4 0 0 0 .6-7.95A6 6 0 0 0 6.6 10a4.75 4.75 0 0 0-.1 9.5z" }],
    ["path", { d: "M8.5 13.5h5M7.5 16.5h3.5M13.5 16.5h3" }],
  ],
  // Bild: Rahmen mit Sonne und zwei Bergen
  bild: [
    ["rect", { x: 2.5, y: 4, width: 19, height: 16, rx: 2 }],
    ["circle", { cx: 8, cy: 9, r: 1.8 }],
    ["path", { d: "M2.5 17.5l5.5-5 4 3.5 3.5-3 6 5" }],
  ],
  // Whiteboard: Tafel auf Ständer mit einer geschwungenen Linie und Stift
  whiteboard: [
    ["rect", { x: 2.5, y: 3.5, width: 19, height: 13, rx: 1.5 }],
    ["path", { d: "M8 16.5l-2 5M16 16.5l2 5" }],
    ["path", { d: "M5.5 12c1.5-3 3-3 4 0s2.5 3 4 0" }],
    ["path", { d: "M15.5 12.5l3.5-5" }],
  ],
  // Kleine Leiste an der Kachel: Papierkorb, Regler, drei Punkte
  weg: [
    ["path", { d: "M4.5 7h15M9.5 7V4.5h5V7M6.5 7l.9 12.5h9.2L17.5 7M10 10.8v5.2M14 10.8v5.2" }],
  ],
  regler: [
    ["path", { d: "M3.5 8h9M18.5 8h2M3.5 16h2M11.5 16h9" }],
    ["circle", { cx: 15.5, cy: 8, r: 2.6 }],
    ["circle", { cx: 8.5, cy: 16, r: 2.6 }],
  ],
  mehr: [
    ["circle", { cx: 12, cy: 5.5, r: 1.6, fill: true }],
    ["circle", { cx: 12, cy: 12, r: 1.6, fill: true }],
    ["circle", { cx: 12, cy: 18.5, r: 1.6, fill: true }],
  ],
  // Ganze Bühne: vier Ecken; Festhalten: Schloss; Favorit: Stern
  ganz: [
    ["path", { d: "M4 9.5V4h5.5M14.5 4H20v5.5M20 14.5V20h-5.5M9.5 20H4v-5.5" }],
  ],
  schloss: [
    ["rect", { x: 5, y: 11, width: 14, height: 9, rx: 2 }],
    ["path", { d: "M8.2 11V8a3.8 3.8 0 0 1 7.6 0v3" }],
  ],
  stern: [
    ["path", { d: "M12 3.6l2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z" }],
  ],
  // Schul-Apps: vier abgerundete App-Kacheln, eine davon gefüllt
  schulapps: [
    ["rect", { x: 3, y: 3, width: 7.5, height: 7.5, rx: 2 }],
    ["rect", { x: 13.5, y: 3, width: 7.5, height: 7.5, rx: 2, fill: true }],
    ["rect", { x: 3, y: 13.5, width: 7.5, height: 7.5, rx: 2 }],
    ["rect", { x: 13.5, y: 13.5, width: 7.5, height: 7.5, rx: 2 }],
  ],
};

/** Liefert das Symbol eines Werkzeugs als SVG-Element (Ersatz: Anfangsbuchstabe). */
export function symbol(id) {
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "symbol");
  svg.setAttribute("aria-hidden", "true");
  const shapes = SYMBOLE[id];
  if (!shapes) {
    const t = document.createElementNS(NS, "text");
    t.setAttribute("x", "12");
    t.setAttribute("y", "17");
    t.setAttribute("text-anchor", "middle");
    t.setAttribute("class", "symbol-letter");
    t.textContent = (id[0] || "?").toUpperCase();
    svg.append(t);
    return svg;
  }
  for (const [tag, attrs] of shapes) {
    const el = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "fill") el.setAttribute("class", "filled");
      else el.setAttribute(k, String(v));
    }
    svg.append(el);
  }
  return svg;
}
