// Zeichnen von Sitzplänen und die Vorlagen für typische Anordnungen. Alles
// selbst geschrieben. Der Raum ist 1000 × 640 Einheiten groß, oben ist vorn.
//
// Ein Tisch hat seine Mitte bei x, y und cols × rows Plätze. Ein Platz ist
// PLATZ_B × PLATZ_H groß, mal scale des Plans.

export const RAUM_B = 1000;
export const RAUM_H = 640;
const PLATZ_B = 92;
const PLATZ_H = 66;
// Fläche für Tische, ohne den Streifen mit der Tafel.
const OBEN = 62;
const UNTEN = 628;
const LINKS = 20;
const RECHTS = 980;
const GROESSTE = 1.45;

export const SEITEN = { fenster: "Fensterseite", tuer: "Türseite" };
export const VORN = { tafel: "Tafel", bildschirm: "Bildschirm", beides: "Tafel / Bildschirm" };

// ---- Vorlagen ----

const tisch = (x, y, cols = 1, rows = 1, rest = {}) => ({ x: Math.round(x), y: Math.round(y), cols, rows, rot: 0, ...rest });

/** Tische gleichmäßig in Spalten und Reihen. */
function raster(n, spalten, cols, rows) {
  const anzahl = Math.ceil(n / (cols * rows));
  const sp = Math.min(spalten, anzahl);
  const reihen = Math.ceil(anzahl / sp);
  const b = (RECHTS - LINKS) / sp;
  const hoch = (UNTEN - OBEN) / reihen;
  const scale = Math.min(GROESSTE, (b - 26) / (cols * PLATZ_B), (hoch - 26) / (rows * PLATZ_H));
  // Bei wenigen Tischen nicht über den ganzen Raum verteilen.
  const dx = Math.min(b, cols * PLATZ_B * scale + 130);
  const dy = Math.min(hoch, rows * PLATZ_H * scale + 90);
  const y0 = OBEN + dy / 2 + Math.min(20, (UNTEN - OBEN - dy * reihen) / 2);
  const tables = Array.from({ length: anzahl }, (_, i) =>
    tisch(RAUM_B / 2 + ((i % sp) - (sp - 1) / 2) * dx, y0 + Math.floor(i / sp) * dy, cols, rows));
  return { scale, tables };
}

/** Zweiertische als U, offen zur Tafel. innen: Zweiertische einer inneren Reihe. */
function uForm(n, innen = 0) {
  let beste = null;
  const aussen = Math.max(1, n - innen * 2);
  for (let f = 1; f <= 8; f++) {
    const unten = Math.max(1, innen + 1, Math.ceil((aussen - 4 * f) / 2));
    const scale = Math.min(GROESSTE,
      (RECHTS - LINKS) / ((unten * 2 + 2) * PLATZ_B + 12),
      (UNTEN - OBEN) / ((f * 2 + 1) * PLATZ_H + 8));
    const zuviel = f * 4 + unten * 2 - aussen;
    const wert = scale - zuviel * 0.02;
    if (!beste || wert > beste.wert) beste = { f, unten, scale, wert };
  }
  const { f, unten, scale } = beste;
  const b = PLATZ_B * scale;
  const hoch = PLATZ_H * scale;
  const rand = unten * b + b / 2 + 6 * scale; // Abstand der Flanken von der Mitte
  const y0 = OBEN + (UNTEN - OBEN - (f * 2 + 1) * hoch - 8) / 2;
  const reihe = y0 + f * 2 * hoch + 8 + hoch / 2;
  const links = [];
  const rechts = [];
  for (let i = 0; i < f; i++) {
    links.push(tisch(RAUM_B / 2 - rand, y0 + (2 * i + 1) * hoch, 1, 2));
    rechts.unshift(tisch(RAUM_B / 2 + rand, y0 + (2 * i + 1) * hoch, 1, 2));
  }
  const quer = (anzahl, y) => Array.from({ length: anzahl }, (_, i) => tisch(RAUM_B / 2 + (i - (anzahl - 1) / 2) * 2 * b, y, 2, 1));
  return { scale, tables: [...links, ...quer(unten, reihe), ...rechts, ...quer(innen, reihe - 2.4 * hoch)] };
}

/**
 * U aus einzelnen Plätzen, innen stehen an beiden Flanken Zweiertische quer.
 * Hinten 7 Plätze mit den Ecken, in der Mitte ein Gang.
 */
function uInnen(n) {
  let flanke = 2;
  let innen = 1;
  suche: for (let f = 2; f <= 12; f++) {
    for (let i = 1; i <= Math.floor(f / 2); i++) {
      [flanke, innen] = [f, i];
      if (7 + 2 * f + 4 * i >= n) break suche;
    }
  }
  const scale = Math.min(GROESSTE, (UNTEN - OBEN - 10) / ((flanke + 1) * PLATZ_H));
  const x = (spalte) => RAUM_B / 2 + (spalte - 3) * PLATZ_B * scale;
  const y = (zeile) => OBEN + 10 + (zeile + 0.5) * PLATZ_H * scale;
  const tables = [];
  for (let z = 0; z < flanke; z++) tables.push(tisch(x(0), y(z)));
  for (let s = 0; s < 7; s++) tables.push(tisch(x(s), y(flanke)));
  for (let z = flanke - 1; z >= 0; z--) tables.push(tisch(x(6), y(z)));
  for (let i = 0; i < innen; i++) tables.push(tisch(x(1.5), y(2 * i), 2, 1), tisch(x(4.5), y(2 * i), 2, 1));
  return { scale, tables };
}

function fischgraete(n) {
  const r = raster(n, 3, 2, 1);
  r.scale = Math.min(r.scale, 1.15);
  for (const t of r.tables) {
    if (t.x < RAUM_B / 2 - 1) Object.assign(t, { rot: 14, y: t.y - 8 });
    else if (t.x > RAUM_B / 2 + 1) Object.assign(t, { rot: -14, y: t.y - 8 });
    else t.y += 8;
  }
  return r;
}

function stuhlkreis(n) {
  const rx = 400;
  const ry = 232;
  const umfang = Math.PI * (3 * (rx + ry) - Math.sqrt((3 * rx + ry) * (rx + 3 * ry)));
  const scale = Math.min(1.3, umfang / (n * (PLATZ_B + 14)));
  // Gleiche Abstände auf dem Rand der Ellipse: in kleinen Schritten ablaufen.
  const punkte = [];
  const schritte = 720;
  let weg = 0;
  let vorher = [RAUM_B / 2, 345 - ry];
  const ziel = (k) => ((k + 0.5) / n) * umfang;
  for (let i = 1; i <= schritte && punkte.length < n; i++) {
    const a = (i / schritte) * 2 * Math.PI - Math.PI / 2;
    const p = [RAUM_B / 2 + rx * Math.cos(a), 345 + ry * Math.sin(a)];
    weg += Math.hypot(p[0] - vorher[0], p[1] - vorher[1]);
    vorher = p;
    while (punkte.length < n && weg >= ziel(punkte.length) - 0.5) punkte.push(p);
  }
  return { scale, tables: punkte.map(([x, y]) => tisch(x, y, 1, 1, { chair: true })) };
}

/** Die Vorlagen: Name, Beschreibung und bauen(n) für mindestens n Plätze. */
export const VORLAGEN = [
  { id: "reihen", name: "Reihen", text: "Zweiertische", bauen: (n) => raster(n, n > 32 ? 4 : 3, 2, 1) },
  { id: "einzeltische", name: "Einzeltische", text: "z. B. für Klassenarbeiten", bauen: (n) => raster(n, n > 30 ? 7 : n > 20 ? 6 : 5, 1, 1) },
  { id: "u-form", name: "U-Form", text: "alle sehen sich", bauen: (n) => uForm(n) },
  { id: "doppel-u", name: "Doppel-U", text: "U mit innerer Reihe", bauen: (n) => uForm(n, n > 30 ? 3 : n > 14 ? 2 : 1) },
  { id: "u-innentische", name: "U mit Innentischen", text: "innen Tische quer an den Flanken", bauen: uInnen },
  { id: "vierertische", name: "Vierertische", text: "Gruppenarbeit zu viert", bauen: (n) => raster(n, n > 36 ? 4 : n > 16 ? 3 : 2, 2, 2) },
  { id: "sechsertische", name: "Sechsertische", text: "Gruppenarbeit zu sechst", bauen: (n) => raster(n, n > 24 ? 3 : 2, 3, 2) },
  { id: "fischgraete", name: "Fischgräte", text: "schräg, gute Sicht nach vorn", bauen: fischgraete },
  { id: "stuhlkreis", name: "Stuhlkreis", text: "ohne Tische", bauen: stuhlkreis },
  { id: "leer", name: "Leerer Raum", text: "Tische selbst stellen", bauen: () => ({ scale: 1.3, tables: [] }) },
];

/** Höchste Zahl von Plätzen, die eine Vorlage anbietet. */
export const MAX_PLAETZE = 40;

// ---- Geometrie ----

/**
 * Lage aller Tische und Plätze. pult dreht den Plan um 180 Grad (Sicht vom
 * Pult); die Namen stehen trotzdem aufrecht.
 */
function lage(t, scale, pult) {
  const b = PLATZ_B * scale;
  const hoch = PLATZ_H * scale;
  const w = t.cols * b;
  const g = t.rows * hoch;
  const plaetze = Array.from({ length: t.cols * t.rows }, (_, i) => {
    let s = i % t.cols;
    let z = Math.floor(i / t.cols);
    if (pult) [s, z] = [t.cols - 1 - s, t.rows - 1 - z];
    return { x: (s + 0.5) * b - w / 2, y: (z + 0.5) * hoch - g / 2, s, z };
  });
  return { x: pult ? RAUM_B - t.x : t.x, y: pult ? RAUM_H - t.y : t.y, rot: t.rot || 0, w, g, b, hoch, plaetze };
}

/**
 * Nächster Punkt des Rasters. Ein Feld ist einen halben Platz groß, so stehen
 * gerade Tische auf den Linien bündig aneinander.
 */
export function einrasten(x, y, scale) {
  const auf = (wert, start, feld, max) => {
    const k = Math.round((wert - start) / feld);
    return Math.round(start + Math.max(Math.ceil(-start / feld), Math.min(Math.floor((max - start) / feld), k)) * feld);
  };
  const [b, hoch] = rasterFeld(scale);
  return [auf(x, RAUM_B / 2, b, RAUM_B), auf(y, OBEN, hoch, RAUM_H)];
}
export const rasterFeld = (scale) => [(PLATZ_B * scale) / 2, (PLATZ_H * scale) / 2];

// Ab dieser Drehung steht die Schrift gerade statt mit dem Tisch schräg.
const SCHRAEG = 20;

// ---- SVG ----

const NS = "http://www.w3.org/2000/svg";
function s(name, attrs = {}, ...kinder) {
  const el = document.createElementNS(NS, name);
  for (const [k, v] of Object.entries(attrs)) if (v !== undefined && v !== null && v !== false) el.setAttribute(k, v);
  el.append(...kinder.filter((k) => k !== null && k !== undefined));
  return el;
}

/** Text, der bei Bedarf schmaler wird, damit er in breite passt. */
function text(inhalt, x, y, breite, groesse, klasse) {
  // Grobe Breite der Buchstaben; reicht, um zu lange Namen zu verkleinern.
  const noetig = [...inhalt].length * 0.58 * groesse;
  const px = noetig > breite ? Math.max(groesse * 0.45, (groesse * breite) / noetig) : groesse;
  return s("text", { x, y, class: klasse, "font-size": px.toFixed(1), "text-anchor": "middle", "dominant-baseline": "central" }, inhalt);
}

/**
 * Zeichnet einen Plan als SVG. opt:
 *   pult      Sicht vom Pult
 *   mini      kleines Bild ohne Schrift und ohne Raum (Vorlagen)
 *   raster    Linien zum Ausrichten der Tische
 *   eigen     Schülergerät: größere Schrift am Rand
 *   platz(t, i, seat)  liefert für einen Platz {status, warnung, klasse, attrs} oder nichts
 *   tisch(t)  liefert {klasse, attrs} oder nichts
 */
export function zeichne(plan, opt = {}) {
  const { pult, mini, eigen } = opt;
  const svg = s("svg", { viewBox: mini ? `0 0 ${RAUM_B} ${RAUM_H}` : `-70 0 ${RAUM_B + 140} ${RAUM_H}`, class: `sp-plan${mini ? " mini" : ""}`, role: "group", "aria-label": "Sitzplan" });
  if (mini) svg.setAttribute("aria-hidden", "true");
  const vorn = mini ? "Tafel" : VORN[plan.front];
  if (vorn) {
    const y = pult ? RAUM_H - 40 : 12;
    svg.append(s("rect", { x: 300, y, width: 400, height: 28, rx: 6, class: "sp-vorn" }));
    if (!mini) svg.append(text(vorn, 500, y + 14, 390, eigen ? 27 : 19, "sp-vorn-text"));
  }
  if (!mini) {
    for (const [art, links] of [[plan.left, !pult], [plan.right, !!pult]]) {
      if (!SEITEN[art]) continue;
      const x = links ? -62 : RAUM_B + 28;
      const schrift = text(SEITEN[art], 0, 0, 500, eigen ? 28 : 21, "sp-seite-text");
      schrift.setAttribute("transform", `translate(${x + 17} 325) rotate(${links ? -90 : 90})`);
      svg.append(s("rect", { x, y: 60, width: 34, height: 530, rx: 6, class: `sp-seite-${art}` }), schrift);
    }
  }
  if (opt.raster) {
    const [b, hoch] = rasterFeld(plan.scale);
    let d = "";
    for (let x = (RAUM_B / 2) % b; x <= RAUM_B; x += b) d += `M${x.toFixed(1)} ${OBEN}V${UNTEN}`;
    for (let y = OBEN; y <= UNTEN; y += hoch) d += `M0 ${y.toFixed(1)}H${RAUM_B}`;
    svg.append(s("path", { d, class: "sp-raster", transform: pult ? `rotate(180 ${RAUM_B / 2} ${RAUM_H / 2})` : null }));
  }
  for (const t of plan.tables) {
    const l = lage(t, plan.scale, pult);
    const extraT = opt.tisch?.(t) || {};
    const g = s("g", { class: `sp-tisch ${extraT.klasse || ""}`, transform: `translate(${l.x} ${l.y}) rotate(${l.rot})`, ...extraT.attrs });
    g.append(t.chair
      ? s("rect", { x: -l.w / 2 + 3, y: -l.g / 2 + 8, width: l.w - 6, height: l.g - 16, rx: l.g / 2 - 8, class: "sp-platte" })
      : s("rect", { x: -l.w / 2, y: -l.g / 2, width: l.w, height: l.g, rx: 9 * plan.scale, class: "sp-platte" }));
    l.plaetze.forEach((p, i) => {
      const seat = t.seats?.[i] || {};
      const extra = opt.platz?.(t, i, seat) || {};
      const pg = s("g", { class: `sp-platz ${extra.klasse || ""}`, transform: `translate(${p.x} ${p.y})`, ...extra.attrs });
      const r = 4;
      pg.append(s("rect", { x: -l.b / 2 + r, y: -l.hoch / 2 + r, width: l.b - 2 * r, height: l.hoch - 2 * r, rx: 7 * plan.scale, class: "sp-flaeche" }));
      if (!mini) {
        const schrift = s("g", Math.abs(l.rot) > SCHRAEG ? { transform: `rotate(${-l.rot})` } : {});
        const name = extra.name ?? seat.label;
        const groesse = 22 * plan.scale;
        if (name) schrift.append(text(name, 0, extra.status ? -7 * plan.scale : 0, l.b * 0.88, groesse, "sp-name"));
        if (extra.status) {
          const y = name ? 14 * plan.scale : 0;
          if (extra.warnung) schrift.append(s("rect", { x: -l.b * 0.43, y: y - 9 * plan.scale, width: l.b * 0.86, height: 18 * plan.scale, rx: 5 * plan.scale, class: "sp-warnung" }));
          schrift.append(text(extra.status, 0, y, l.b * (extra.warnung ? 0.8 : 0.88), 14.5 * plan.scale, extra.warnung ? "sp-warnung-text" : "sp-status"));
        }
        pg.append(schrift);
        if (extra.schloss) {
          pg.append(s("g", { class: "sp-schloss", transform: `translate(${l.b / 2 - 15 * plan.scale} ${-l.hoch / 2 + 15 * plan.scale}) scale(${plan.scale})` },
            s("rect", { x: -6, y: -1, width: 12, height: 9, rx: 2 }), s("path", { d: "M-3.5 -1v-2.5a3.5 3.5 0 0 1 7 0v2.5" })));
        }
      }
      g.append(pg);
    });
    if (!t.chair) g.append(...trenner(l));
    svg.append(g);
  }
  return svg;
}

// Feine Linien zwischen den Plätzen eines Tisches.
function trenner(l) {
  const rand = l.hoch * 0.14;
  return l.plaetze.flatMap((p) => [
    p.s > 0 && s("path", { d: `M${p.x - l.b / 2} ${p.y - l.hoch / 2 + rand}v${l.hoch - 2 * rand}`, class: "sp-teil" }),
    p.z > 0 && s("path", { d: `M${p.x - l.b / 2 + rand} ${p.y - l.hoch / 2}h${l.b - 2 * rand}`, class: "sp-teil" }),
  ]).filter(Boolean);
}

// ---- PDF ----
//
// Die Seiten werden auf eine Zeichenfläche gemalt und als Bild in ein kleines,
// selbst geschriebenes PDF gelegt. So stimmen alle Buchstaben, auch solche,
// die den eingebauten PDF-Schriften fehlen (ł, ş, ć …). Im PDF steht nichts
// außer den Seiten: kein Autor, kein Programm, kein Datum.

const SEITE_B = 2480; // A4 quer, rund 212 dpi
const SEITE_H = 1754;

function rund(c, x, y, w, g, r) {
  c.beginPath();
  c.moveTo(x + r, y);
  c.arcTo(x + w, y, x + w, y + g, r);
  c.arcTo(x + w, y + g, x, y + g, r);
  c.arcTo(x, y + g, x, y, r);
  c.arcTo(x, y, x + w, y, r);
  c.closePath();
}

function schreibe(c, inhalt, x, y, breite, px, { fett = true, farbe = "#1d2733" } = {}) {
  const schrift = (n) => `${fett ? "600" : "400"} ${n}px system-ui, "Segoe UI", Roboto, "Noto Sans", sans-serif`;
  c.font = schrift(px);
  const w = c.measureText(inhalt).width;
  if (w > breite) c.font = schrift((px * breite) / w);
  c.fillStyle = farbe;
  c.fillText(inhalt, x, y);
}

function malSeite(plan, { titel, unterzeile, pult }) {
  const leinwand = document.createElement("canvas");
  leinwand.width = SEITE_B;
  leinwand.height = SEITE_H;
  const c = leinwand.getContext("2d");
  c.fillStyle = "#ffffff";
  c.fillRect(0, 0, SEITE_B, SEITE_H);
  c.textBaseline = "middle";
  c.textAlign = "left";
  schreibe(c, titel, 120, 130, SEITE_B - 240, 72);
  schreibe(c, unterzeile, 120, 205, SEITE_B - 240, 36, { fett: false, farbe: "#555555" });
  c.textAlign = "center";
  const m = Math.min((SEITE_B - 200) / (RAUM_B + 140), (SEITE_H - 340) / RAUM_H);
  c.translate(SEITE_B / 2 - (RAUM_B / 2) * m, 270);
  c.scale(m, m);
  c.lineWidth = 1.6;
  c.strokeStyle = "#333333";
  if (VORN[plan.front]) {
    const y = pult ? RAUM_H - 40 : 12;
    rund(c, 300, y, 400, 28, 6);
    c.fillStyle = "#444444";
    c.fill();
    schreibe(c, VORN[plan.front], 500, y + 15, 390, 18, { farbe: "#ffffff" });
  }
  for (const [art, links] of [[plan.left, !pult], [plan.right, !!pult]]) {
    if (!SEITEN[art]) continue;
    const x = links ? -62 : RAUM_B + 28;
    rund(c, x, 60, 34, 530, 6);
    c.fillStyle = art === "tuer" ? "#dddddd" : "#ffffff";
    c.fill();
    c.stroke();
    c.save();
    c.translate(x + 17, 325);
    c.rotate(((links ? -90 : 90) * Math.PI) / 180);
    schreibe(c, SEITEN[art], 0, 1, 500, 20);
    c.restore();
  }
  for (const t of plan.tables) {
    const l = lage(t, plan.scale, pult);
    c.save();
    c.translate(l.x, l.y);
    c.rotate((l.rot * Math.PI) / 180);
    if (t.chair) rund(c, -l.w / 2 + 3, -l.g / 2 + 8, l.w - 6, l.g - 16, l.g / 2 - 8);
    else rund(c, -l.w / 2, -l.g / 2, l.w, l.g, 9 * plan.scale);
    c.fillStyle = "#ffffff";
    c.fill();
    c.stroke();
    l.plaetze.forEach((p, i) => {
      c.save();
      c.translate(p.x, p.y);
      c.strokeStyle = "#999999";
      c.lineWidth = 1.1;
      c.beginPath();
      if (!t.chair && p.s > 0) c.moveTo(-l.b / 2, -l.hoch * 0.36), c.lineTo(-l.b / 2, l.hoch * 0.36);
      if (!t.chair && p.z > 0) c.moveTo(-l.b * 0.4, -l.hoch / 2), c.lineTo(l.b * 0.4, -l.hoch / 2);
      c.stroke();
      if (Math.abs(l.rot) > SCHRAEG) c.rotate((-l.rot * Math.PI) / 180);
      const name = t.seats?.[i]?.label;
      if (name) schreibe(c, name, 0, 1, l.b * 0.88, 22 * plan.scale);
      c.restore();
    });
    c.restore();
  }
  return leinwand;
}

function alsJpeg(leinwand) {
  return new Promise((ok, fehler) => {
    leinwand.toBlob((b) => (b ? b.arrayBuffer().then((a) => ok(new Uint8Array(a)), fehler) : fehler(new Error("Das PDF ließ sich nicht erstellen."))), "image/jpeg", 0.92);
  });
}

/** Baut ein PDF im Format A4 quer mit je einem JPEG pro Seite. */
function bauePdf(bilder) {
  const enc = new TextEncoder();
  const teile = [];
  const stellen = [];
  let laenge = 0;
  const dazu = (x) => {
    const b = typeof x === "string" ? enc.encode(x) : x;
    teile.push(b);
    laenge += b.length;
  };
  const objekt = (nr, kopf, daten) => {
    stellen[nr] = laenge;
    dazu(`${nr} 0 obj\n${kopf}\n`);
    if (daten) {
      dazu("stream\n");
      dazu(daten);
      dazu("\nendstream\n");
    }
    dazu("endobj\n");
  };
  const B = 841.89;
  const H = 595.28;
  dazu("%PDF-1.4\n");
  objekt(1, "<< /Type /Catalog /Pages 2 0 R >>");
  objekt(2, `<< /Type /Pages /Count ${bilder.length} /Kids [${bilder.map((_, i) => `${3 + i * 3} 0 R`).join(" ")}] >>`);
  bilder.forEach((jpeg, i) => {
    const nr = 3 + i * 3;
    const inhalt = `q ${B} 0 0 ${H} 0 0 cm /Bild Do Q`;
    objekt(nr, `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${B} ${H}] /Resources << /XObject << /Bild ${nr + 2} 0 R >> >> /Contents ${nr + 1} 0 R >>`);
    objekt(nr + 1, `<< /Length ${inhalt.length} >>`, inhalt);
    objekt(nr + 2, `<< /Type /XObject /Subtype /Image /Width ${SEITE_B} /Height ${SEITE_H} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${jpeg.length} >>`, jpeg);
  });
  const xref = laenge;
  dazu(`xref\n0 ${stellen.length}\n0000000000 65535 f \n`);
  for (let nr = 1; nr < stellen.length; nr++) dazu(`${String(stellen[nr]).padStart(10, "0")} 00000 n \n`);
  dazu(`trailer\n<< /Size ${stellen.length} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`);
  return new Blob(teile, { type: "application/pdf" });
}

/** PDF des Plans. sichten: Liste aus "klasse" und "pult", je eine Seite. */
export async function alsPdf(plan, { titel, sichten }) {
  const plaetze = plan.tables.reduce((n, t) => n + t.cols * t.rows, 0);
  const datum = new Date().toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" });
  const bilder = [];
  for (const sicht of sichten) {
    const pult = sicht === "pult";
    bilder.push(await alsJpeg(malSeite(plan, { titel, pult, unterzeile: `${pult ? "Sicht vom Pult" : "Sicht der Klasse"} · ${plaetze} Plätze · Stand ${datum}` })));
  }
  return bauePdf(bilder);
}
