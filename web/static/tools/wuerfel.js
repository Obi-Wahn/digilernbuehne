// Frontend des Würfels. Die Augenzahlen bestimmt der Server; die Geräte
// zeigen beim neuen Wurf kurz eine Animation. Die Würfel sind selbst als
// SVG gezeichnet.
import { abschnitt, h } from "/js/client.js";

const SVG = "http://www.w3.org/2000/svg";
const ROLL_MS = 800;

// Positionen der Augen in einem 3×3-Raster.
const PIPS = {
  1: [[1, 1]],
  2: [[0, 0], [2, 2]],
  3: [[0, 0], [1, 1], [2, 2]],
  4: [[0, 0], [2, 0], [0, 2], [2, 2]],
  5: [[0, 0], [2, 0], [1, 1], [0, 2], [2, 2]],
  6: [[0, 0], [2, 0], [0, 1], [2, 1], [0, 2], [2, 2]],
};

function die(value) {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 100 100");
  svg.setAttribute("class", "die");
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", `Würfel: ${value}`);
  const face = document.createElementNS(SVG, "rect");
  Object.entries({ x: 4, y: 4, width: 92, height: 92, rx: 18, class: "die-face" }).forEach(([k, v]) => face.setAttribute(k, v));
  svg.append(face);
  for (const [cx, cy] of PIPS[value] ?? []) {
    const c = document.createElementNS(SVG, "circle");
    c.setAttribute("cx", 25 + cx * 25);
    c.setAttribute("cy", 25 + cy * 25);
    c.setAttribute("r", 9);
    c.setAttribute("class", "pip");
    svg.append(c);
  }
  return svg;
}

export function mount(el, role, ctx) {
  el.classList.add("wuerfel", `wuerfel-${role}`);
  const dice = h("div", { class: "dice" });
  const sum = h("div", { class: "dice-sum" });
  el.append(dice, sum);

  let countBtns = [];
  if (role === "lehrkraft") {
    countBtns = [1, 2, 3, 4, 5, 6].map((n) => h("button", { class: "small seg", "data-n": n, onclick: () => ctx.action("count", { n }) }, String(n)));
    el.append(abschnitt("bedienen",
      ...el.childNodes,
      h("div", { class: "row" }, h("button", { class: "primary big", onclick: () => ctx.action("roll") }, "Würfeln")),
      h("div", { class: "row segmented" }, h("span", { class: "muted small-text" }, "Anzahl Würfel"), countBtns),
    ));
  }

  let lastSeq = null;
  let anim;
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;

  function show(values) {
    dice.style.setProperty("--n", values.length);
    dice.replaceChildren(...values.map(die));
    sum.textContent = values.length > 1 ? `Summe: ${values.reduce((a, b) => a + b, 0)}` : "";
  }

  return {
    update(v) {
      if (!v) return;
      for (const b of countBtns) b.classList.toggle("active", Number(b.dataset.n) === v.values.length);
      const rolled = lastSeq !== null && v.seq !== lastSeq;
      lastSeq = v.seq;
      if (!rolled || reduce) {
        if (!anim) show(v.values);
        return;
      }
      clearInterval(anim);
      const start = performance.now();
      sum.textContent = "";
      dice.style.setProperty("--n", v.values.length);
      dice.classList.add("rolling");
      anim = setInterval(() => {
        if (performance.now() - start >= ROLL_MS) {
          clearInterval(anim);
          anim = null;
          dice.classList.remove("rolling");
          show(v.values);
          return;
        }
        dice.replaceChildren(...v.values.map(() => die(1 + Math.floor(Math.random() * 6))));
      }, 90);
    },
    destroy() {
      clearInterval(anim);
    },
  };
}
