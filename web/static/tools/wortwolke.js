// Frontend der Wortwolke. Schüler schicken Wörter, die Lehrkraft gibt sie
// frei, die Tafel zeigt die freigegebenen als Wolke: je häufiger, desto
// größer. Die Anordnung ist selbst geschrieben (Spirale um die Mitte,
// Rechtecke dürfen sich nicht überlappen) und wird als SVG gezeichnet, das
// mit der Kachel mitwächst.
import { abschnitt, fuss, h, kurz } from "/js/client.js";

const NS = "http://www.w3.org/2000/svg";
const MAX_WORDS = 80; // mehr passen lesbar nicht auf eine Tafel
const COLORS = 6; // Anzahl der Farbklassen wolke-farbe-0 … -5 (siehe app.css)

/** Kleiner, stabiler Hash, damit ein Wort immer Farbe und Startwinkel behält. */
function hash(s) {
  let x = 2166136261;
  for (let i = 0; i < s.length; i++) {
    x ^= s.charCodeAt(i);
    x = Math.imul(x, 16777619);
  }
  return x >>> 0;
}

/**
 * Ordnet Wörter in einem Feld der Größe W×H an.
 *
 * words: [{text, count}], häufigste zuerst. measure(text, size) liefert die
 * Breite eines Worts in der Schriftgröße size. Ergebnis: [{text, count, x,
 * y, size, w, h}] mit x/y als Mittelpunkt. Passt nicht alles, wird die Schrift
 * schrittweise kleiner; was auch dann nicht passt, fällt weg.
 */
export function layoutCloud(words, W, H, measure) {
  const list = words.slice(0, MAX_WORDS);
  if (!list.length || W <= 0 || H <= 0) return [];
  const counts = list.map((w) => w.count);
  const lo = Math.min(...counts);
  const hi = Math.max(...counts);
  // Relative Größe 0,3 bis 1, Wurzel dämpft sehr häufige Wörter.
  const rel = (c) => (hi === lo ? 0.75 : 0.3 + 0.7 * Math.sqrt((c - lo) / (hi - lo)));
  const gap = Math.min(W, H) * 0.012;

  let scale = H / Math.max(2.2, Math.sqrt(list.length) * 1.1);
  for (let attempt = 0; attempt < 14; attempt++) {
    const placed = [];
    let missing = 0;
    for (const word of list) {
      const size = Math.max(1, rel(word.count) * scale);
      const w = measure(word.text, size) + gap;
      const hgt = size * 1.12 + gap;
      if (w > W || hgt > H) {
        missing++;
        continue;
      }
      const spot = findSpot(placed, w, hgt, W, H, hash(word.text.toLowerCase()));
      if (!spot) {
        missing++;
        continue;
      }
      placed.push({ ...word, size, w, h: hgt, x: spot.x, y: spot.y });
    }
    if (!missing || attempt === 13) return placed;
    scale *= 0.85;
  }
  return [];
}

function overlaps(a, list) {
  for (const b of list) {
    if (Math.abs(a.x - b.x) * 2 < a.w + b.w && Math.abs(a.y - b.y) * 2 < a.h + b.h) return true;
  }
  return false;
}

/**
 * Läuft auf einer Spirale von der Mitte nach außen, bis das Wort frei liegt.
 * Die Spirale ist so gestaucht, dass sie die Form der Kachel hat.
 */
function findSpot(placed, w, hgt, W, H, seed) {
  const cx = W / 2;
  const cy = H / 2;
  const sy = H / W;
  const start = ((seed % 360) * Math.PI) / 180;
  const step = Math.max(0.5, Math.min(W, H) / 120);
  const maxR = Math.hypot(W, H) / 2;
  for (let t = 0; step * t <= maxR; t += 0.1) {
    const r = step * t;
    const x = cx + Math.cos(start + t) * r;
    const y = cy + Math.sin(start + t) * r * sy;
    if (x - w / 2 < 0 || x + w / 2 > W || y - hgt / 2 < 0 || y + hgt / 2 > H) continue;
    if (!overlaps({ x, y, w, h: hgt }, placed)) return { x, y };
  }
  return null;
}

/** Misst Text mit der Schrift des Elements (Canvas, ohne ins DOM zu schreiben). */
function measurer(el) {
  const ctx = document.createElement("canvas").getContext("2d");
  const family = getComputedStyle(el).fontFamily || "sans-serif";
  return (text, size) => {
    ctx.font = `700 ${size}px ${family}`;
    return ctx.measureText(text).width;
  };
}

/** Wortwolke als SVG, das sich bei Größenänderung neu anordnet. */
function cloud(box) {
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("class", "wolke-svg");
  svg.setAttribute("role", "img");
  box.append(svg);
  let words = [];
  let seen = new Set();
  let frame = 0;
  let lastKey = "";

  function draw() {
    frame = 0;
    const r = box.getBoundingClientRect();
    if (r.width < 20 || r.height < 20) return;
    // Feste Breite, Höhe im Seitenverhältnis der Kachel: Das SVG skaliert
    // dann mit, neu angeordnet wird nur bei anderer Form oder anderen Wörtern.
    const W = 1000;
    const H = Math.round((1000 * r.height) / r.width);
    const key = `${H}|${words.map((w) => `${w.text}:${w.count}`).join("|")}`;
    if (key === lastKey) return;
    lastKey = key;
    const placed = layoutCloud(words, W, H, measurer(box));
    // Auf die belegte Fläche zoomen, damit die Wolke die Kachel füllt.
    let box4 = [0, 0, W, H];
    if (placed.length) {
      const x0 = Math.min(...placed.map((p) => p.x - p.w / 2));
      const x1 = Math.max(...placed.map((p) => p.x + p.w / 2));
      const y0 = Math.min(...placed.map((p) => p.y - p.h / 2));
      const y1 = Math.max(...placed.map((p) => p.y + p.h / 2));
      box4 = [x0, y0, x1 - x0, y1 - y0];
    }
    svg.setAttribute("viewBox", box4.map((n) => n.toFixed(1)).join(" "));
    svg.setAttribute("aria-label", `Wortwolke: ${words.map((w) => w.text).join(", ")}`);
    svg.replaceChildren(
      ...placed.map((p) => {
        const t = document.createElementNS(NS, "text");
        t.setAttribute("x", p.x.toFixed(1));
        t.setAttribute("y", p.y.toFixed(1));
        t.setAttribute("font-size", p.size.toFixed(1));
        t.setAttribute("text-anchor", "middle");
        t.setAttribute("dominant-baseline", "central");
        const cls = [`wolke-wort`, `wolke-farbe-${hash(p.text.toLowerCase()) % COLORS}`];
        if (seen.size && !seen.has(p.text.toLowerCase())) cls.push("neu");
        t.setAttribute("class", cls.join(" "));
        t.textContent = p.text;
        const title = document.createElementNS(NS, "title");
        title.textContent = p.count === 1 ? "1 Nennung" : `${p.count} Nennungen`;
        t.append(title);
        return t;
      }),
    );
    seen = new Set(words.map((w) => w.text.toLowerCase()));
  }
  const schedule = () => {
    if (!frame) frame = requestAnimationFrame(draw);
  };
  const ro = new ResizeObserver(schedule);
  ro.observe(box);
  return {
    set(list) {
      words = list;
      schedule();
    },
    destroy() {
      ro.disconnect();
      if (frame) cancelAnimationFrame(frame);
    },
  };
}

function boardView(el) {
  const prompt = h("p", { class: "wolke-frage" });
  const box = h("div", { class: "wolke-flaeche" });
  const empty = h("p", { class: "wolke-leer" }, "Noch keine Wörter.");
  el.append(prompt, box, empty);
  const c = cloud(box);
  return {
    update(v) {
      if (!v) return;
      prompt.textContent = v.prompt || "";
      prompt.hidden = !v.prompt;
      const words = v.words || [];
      empty.hidden = words.length > 0;
      empty.textContent = v.open ? "Noch keine Wörter. Schickt sie von euren Geräten!" : "Noch keine Wörter.";
      c.set(words);
    },
    destroy: () => c.destroy(),
  };
}

const STATUS = { wartet: "wartet auf Freigabe", frei: "an der Tafel", abgelehnt: "nicht freigegeben" };

function studentView(el, ctx) {
  const prompt = h("p", { class: "wolke-frage" });
  const input = h("input", { maxlength: "30", placeholder: "Dein Wort", "aria-label": "Dein Wort", autocomplete: "off", enterkeyhint: "send" });
  const send = h("button", { class: "primary", type: "submit" }, "Schicken");
  const form = h("form", { class: "wolke-eingabe", onsubmit: (e) => {
    e.preventDefault();
    if (!input.value.trim()) return input.focus();
    ctx.action("submit", { text: input.value });
    input.value = "";
    input.focus();
  } }, input, send);
  const hint = h("p", { class: "wolke-hinweis" });
  const mine = h("ul", { class: "wolke-meine" });
  el.append(prompt, form, hint, mine);
  return {
    update(v) {
      if (!v) return;
      prompt.textContent = v.prompt || "Schick ein Wort für die Wortwolke.";
      const left = v.limit ? v.limit - v.used : Infinity;
      const can = v.open && left > 0;
      input.disabled = send.disabled = !can;
      if (!v.open) hint.textContent = "Gerade können keine Wörter geschickt werden.";
      else if (left <= 0) hint.textContent = "Danke! Du hast alle deine Wörter geschickt.";
      else if (v.limit) hint.textContent = `Noch ${left} von ${v.limit} ${v.limit === 1 ? "Wort" : "Wörtern"}. Die Lehrkraft gibt sie frei, niemand sieht deinen Namen.`;
      else hint.textContent = "Die Lehrkraft gibt die Wörter frei, niemand sieht deinen Namen.";
      mine.replaceChildren(
        ...(v.mine || []).map((m) =>
          h("li", { class: `wolke-mein ${m.status}` }, h("span", { class: "wolke-mein-text" }, m.text), h("span", { class: "wolke-mein-status" }, STATUS[m.status] || "")),
        ),
      );
    },
  };
}

function teacherView(el, ctx) {
  const prompt = h("input", { maxlength: "150", placeholder: "Frage oder Impuls, z. B. Was fällt dir zu Wasser ein?", "aria-label": "Frage oder Impuls" });
  let promptTimer = 0;
  const sendPrompt = () => {
    clearTimeout(promptTimer);
    promptTimer = 0;
    ctx.action("prompt", { text: prompt.value });
  };
  prompt.addEventListener("input", () => {
    clearTimeout(promptTimer);
    promptTimer = setTimeout(sendPrompt, 400);
  });
  const limit = h("select", { "aria-label": "Wörter pro Gerät", onchange: () => ctx.action("limit", { limit: Number(limit.value) }) },
    ...[1, 3, 5, 10, 0].map((n) => h("option", { value: String(n) }, n ? String(n) : "beliebig viele")));
  const open = h("input", { type: "checkbox", onchange: () => ctx.action("open", { on: open.checked }) });

  const pendingHead = h("h3", { class: "wolke-lk-titel" });
  const approveAll = h("button", { type: "button", class: "small", onclick: () => ctx.action("approveAll") }, "Alle freigeben");
  const pending = h("ul", { class: "wolke-lk-liste wartend" });
  const approvedHead = h("h3", { class: "wolke-lk-titel" });
  const approved = h("ul", { class: "wolke-lk-liste" });
  const rejectedBox = h("details", { class: "wolke-lk-abgelehnt" });
  const rejectedHead = h("summary", {});
  const rejected = h("ul", { class: "wolke-lk-liste" });
  rejectedBox.append(rejectedHead, rejected);
  const clear = h("button", { type: "button", class: "danger", onclick: () => ctx.action("clear") }, "Alles löschen");

  const item = (w, buttons) =>
    h("li", { class: "wolke-lk-wort" },
      h("span", { class: "wolke-lk-text" }, w.text),
      w.count > 1 ? h("span", { class: "wolke-lk-zahl", title: `${w.count}-mal geschickt` }, `×${w.count}`) : null,
      h("span", { class: "wolke-lk-knoepfe" }, ...buttons),
    );
  const btn = (label, cls, title, action, key) =>
    h("button", { type: "button", class: `small ${cls}`, title, "aria-label": title, onclick: () => ctx.action(action, { key }) }, label);

  const schueler = abschnitt("schueler", h("label", { class: "inline" }, "Wörter pro Gerät ", limit));
  el.append(
    abschnitt("inhalt", prompt),
    abschnitt("bedienen",
      h("label", { class: "inline" }, open, " Schüler können Wörter schicken"),
      h("div", { class: "row wolke-lk-kopf" }, pendingHead, approveAll),
      pending,
      approvedHead,
      approved,
      rejectedBox,
      h("p", { class: "small-text muted" }, "✓ gibt frei, ✕ lehnt ab. Gleiche Wörter werden zusammengezählt; ein Wort, das schon an der Tafel steht, zählt sofort mit."),
    ),
    schueler,
    fuss({
      datenschutz: "Niemand sieht, wer welches Wort geschickt hat. Die Wörter liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ gelöscht.",
      rechts: [clear],
    }),
  );

  return {
    update(v) {
      if (!v) return;
      if (document.activeElement !== prompt) prompt.value = v.prompt || "";
      limit.value = String(v.limit);
      kurz(schueler, `${v.limit ? v.limit : "beliebig viele"} ${v.limit === 1 ? "Wort" : "Wörter"} pro Gerät`);
      open.checked = v.open;
      const p = v.pending || [];
      const a = v.approved || [];
      const r = v.rejected || [];
      pendingHead.textContent = p.length ? `Warten auf Freigabe (${p.length})` : "Keine neuen Wörter";
      approveAll.hidden = p.length < 2;
      pending.replaceChildren(...p.map((w) => item(w, [
        btn("✓", "primary", `„${w.text}“ freigeben`, "approve", w.key),
        btn("✕", "ghost", `„${w.text}“ ablehnen`, "reject", w.key),
      ])));
      approvedHead.textContent = `An der Tafel (${a.length})`;
      approved.replaceChildren(...a.map((w) => item(w, [btn("✕", "ghost", `„${w.text}“ von der Tafel nehmen`, "reject", w.key)])));
      rejectedBox.hidden = !r.length;
      rejectedHead.textContent = `Abgelehnt (${r.length})`;
      rejected.replaceChildren(...r.map((w) => item(w, [btn("↺", "ghost", `„${w.text}“ doch freigeben`, "approve", w.key)])));
    },
    destroy() {
      if (promptTimer) sendPrompt();
    },
  };
}

export function mount(el, role, ctx) {
  el.classList.add("wortwolke", `wortwolke-${role}`);
  if (role === "lehrkraft") return teacherView(el, ctx);
  if (role === "schueler") return studentView(el, ctx);
  return boardView(el);
}
