// Frontend des Timer-Werkzeugs. Der Server schickt nur Endzeit bzw.
// Restzeit; die Anzeige wird hier lokal hochgezählt.
import { h, serverNow, formatDuration } from "/js/client.js";

const PRESETS = [1, 3, 5, 10, 15, 20];

export function mount(el, role, ctx) {
  let view = null;
  let beepedFor = 0;

  const display = h("div", { class: "timer-display", role: "timer", "aria-live": "off" }, "–:––");
  const bar = h("div", { class: "timer-bar-fill" });
  const status = h("div", { class: "timer-status" });
  el.classList.add("timer", `timer-${role}`);
  el.append(display, h("div", { class: "timer-bar" }, bar), status);

  let startBtn, minutesInput;
  if (role === "lehrkraft") {
    startBtn = h("button", { class: "primary", onclick: () => ctx.action(view?.running ? "pause" : "start") }, "Start");
    minutesInput = h("input", { type: "number", min: "0.5", max: "1440", step: "0.5", value: "5", "aria-label": "Minuten", class: "timer-minutes" });
    el.append(
      h("div", { class: "row" },
        startBtn,
        h("button", { onclick: () => ctx.action("reset") }, "Zurücksetzen"),
      ),
      h("div", { class: "row presets" },
        PRESETS.map((m) => h("button", { class: "small", onclick: () => ctx.action("set", { seconds: m * 60 }) }, `${m} min`)),
      ),
      h("form", {
        class: "row",
        onsubmit: (e) => {
          e.preventDefault();
          const min = parseFloat(minutesInput.value.replace(",", "."));
          if (min > 0) ctx.action("set", { seconds: Math.round(min * 60) });
        },
      }, minutesInput, h("span", {}, "Minuten"), h("button", { type: "submit" }, "Setzen")),
    );
  }

  function remaining() {
    if (!view) return 0;
    return view.running ? Math.max(0, view.endsAt - serverNow()) : view.remainingMs;
  }

  function render() {
    if (!view) return;
    const rest = remaining();
    display.textContent = formatDuration(rest);
    const pct = view.durationMs > 0 ? (rest / view.durationMs) * 100 : 0;
    bar.style.width = `${Math.max(0, Math.min(100, pct))}%`;
    const done = view.running && rest <= 0;
    el.classList.toggle("done", done);
    el.classList.toggle("paused", !view.running && rest < view.durationMs && rest > 0);
    status.textContent = done ? "Die Zeit ist um!" : view.running ? "" : rest < view.durationMs ? "Pausiert" : "";
    if (startBtn) startBtn.textContent = view.running ? "Pause" : rest < view.durationMs && rest > 0 ? "Weiter" : "Start";
    if (done && role === "tafel" && beepedFor !== view.endsAt) {
      beepedFor = view.endsAt;
      beep();
    }
  }

  const interval = setInterval(render, 200);

  return {
    update(v) {
      view = v;
      render();
    },
    destroy() {
      clearInterval(interval);
    },
  };
}

// Kurzer Signalton, lokal erzeugt (keine Audiodateien, keine externen Quellen).
// Browser erlauben Ton oft erst nach einem Klick auf die Seite.
let audioCtx;
function beep() {
  try {
    audioCtx ??= new AudioContext();
    const t = audioCtx.currentTime;
    for (let i = 0; i < 3; i++) {
      const osc = audioCtx.createOscillator();
      const gain = audioCtx.createGain();
      osc.frequency.value = 880;
      gain.gain.setValueAtTime(0.0001, t + i * 0.4);
      gain.gain.exponentialRampToValueAtTime(0.3, t + i * 0.4 + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t + i * 0.4 + 0.3);
      osc.connect(gain).connect(audioCtx.destination);
      osc.start(t + i * 0.4);
      osc.stop(t + i * 0.4 + 0.32);
    }
  } catch {
    /* Ton ist optional */
  }
}
document.addEventListener("click", () => audioCtx?.resume?.(), { once: false });
