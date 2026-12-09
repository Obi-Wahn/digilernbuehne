// Töne der DigiLernbühne, vollständig im Browser erzeugt (Web Audio).
// Es gibt keine Audiodateien und keine externen Quellen.
//
// Browser erlauben Ton oft erst, nachdem jemand auf die Seite geklickt hat.
// Deshalb wird der AudioContext beim ersten Klick vorbereitet.

let ctx = null;
let muted = false;

/** Schaltet alle Töne dieser Seite ab (z. B. für die Vorschau der Lehrkraft). */
export function stumm() {
  muted = true;
}

function audio() {
  try {
    ctx ??= new AudioContext();
    if (ctx.state === "suspended") ctx.resume();
    return ctx;
  } catch {
    return null;
  }
}

document.addEventListener("pointerdown", () => audio(), { passive: true });
document.addEventListener("keydown", () => audio());

/**
 * Ein weicher Gong: mehrere Sinus-Teiltöne mit unharmonischen Abständen,
 * die unterschiedlich schnell ausklingen.
 */
export function gong({ times = 1, base = 220 } = {}) {
  if (muted) return;
  const ac = audio();
  if (!ac) return;
  const partials = [
    // [Frequenzfaktor, Lautstärke, Ausklingzeit in Sekunden]
    [1, 0.5, 4.5],
    [2, 0.25, 3.2],
    [2.74, 0.18, 2.4],
    [4.07, 0.1, 1.6],
    [5.43, 0.06, 1.1],
  ];
  const master = ac.createGain();
  master.gain.value = 0.6;
  master.connect(ac.destination);
  for (let n = 0; n < times; n++) {
    const t0 = ac.currentTime + 0.05 + n * 1.6;
    for (const [f, vol, decay] of partials) {
      const osc = ac.createOscillator();
      const g = ac.createGain();
      osc.type = "sine";
      osc.frequency.value = base * f;
      g.gain.setValueAtTime(0.0001, t0);
      g.gain.exponentialRampToValueAtTime(vol, t0 + 0.015);
      g.gain.exponentialRampToValueAtTime(0.0001, t0 + decay);
      osc.connect(g).connect(master);
      osc.start(t0);
      osc.stop(t0 + decay + 0.05);
    }
  }
}

/** Kurzer, heller Ton, z. B. wenn ein Name gezogen wurde. */
export function ping(freq = 880) {
  if (muted) return;
  const ac = audio();
  if (!ac) return;
  const t0 = ac.currentTime + 0.02;
  const osc = ac.createOscillator();
  const g = ac.createGain();
  osc.frequency.value = freq;
  g.gain.setValueAtTime(0.0001, t0);
  g.gain.exponentialRampToValueAtTime(0.25, t0 + 0.01);
  g.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.35);
  osc.connect(g).connect(ac.destination);
  osc.start(t0);
  osc.stop(t0 + 0.4);
}
