// Startet das echte Programm mit eigenem Datenordner und freiem Port.
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import net from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";

/** Erfundene PIN, gilt nur für die Tests. */
export const PIN = "4711";

/**
 * Startet einen Server; stopp() beendet ihn und löscht seine Daten.
 * umgebung: weitere Umgebungsvariablen, z. B. das Geheimnis der Schulapp-Zentrale.
 */
export async function starteServer({ umgebung = {} } = {}) {
  const daten = await mkdtemp(join(tmpdir(), "dlb-daten-"));
  const aufraeumen = () => rm(daten, { recursive: true, force: true });
  let prozess;
  const beende = async () => {
    if (prozess && prozess.exitCode === null && prozess.signalCode === null) {
      const ende = once(prozess, "exit");
      prozess.kill("SIGKILL"); // nicht auf offene Verbindungen warten
      await ende;
    }
  };
  try {
    execFileSync(process.env.DLB_PROGRAMM, ["-daten", daten, "-pin", PIN], { stdio: "pipe" });
    prozess = spawn(process.env.DLB_PROGRAMM, ["-daten", daten, "-addr", "127.0.0.1:0"], {
      stdio: ["ignore", "pipe", "pipe"],
      env: { ...process.env, ...umgebung },
    });
    const port = await gemeldeterPort(prozess);
    return {
      port,
      adresse: `http://127.0.0.1:${port}`,
      async stopp() {
        await beende();
        await aufraeumen();
      },
    };
  } catch (e) {
    await beende();
    await aufraeumen();
    throw e;
  }
}

// Der Server wählt den Port selbst und nennt ihn beim Start.
function gemeldeterPort(prozess) {
  return new Promise((ok, fehler) => {
    let text = "";
    const frist = setTimeout(() => fehler(new Error(`Server startet nicht:\n${text}`)), 15_000);
    const lesen = (teil) => {
      text += teil;
      const treffer = text.match(/http:\/\/127\.0\.0\.1:(\d+)\/tafel/);
      if (treffer) {
        clearTimeout(frist);
        ok(Number(treffer[1]));
      }
    };
    prozess.stdout.on("data", lesen);
    prozess.stderr.on("data", lesen);
    prozess.once("error", fehler);
    prozess.once("exit", (code) => {
      clearTimeout(frist);
      fehler(new Error(`Server beendet (Code ${code}):\n${text}`));
    });
  });
}

/**
 * Eine Netzwerkleitung zwischen einem Gerät und dem Server, die sich
 * unterbrechen und wieder verbinden lässt, wie bei einem WLAN-Ausfall. Der
 * Server läuft dabei weiter.
 */
export async function starteLeitung(zielPort) {
  const offen = new Set();
  let unterbrochen = false;
  const leitung = net.createServer((geraet) => {
    if (unterbrochen) {
      geraet.destroy();
      return;
    }
    const server = net.connect(zielPort, "127.0.0.1");
    for (const [a, b] of [[geraet, server], [server, geraet]]) {
      offen.add(a);
      a.on("error", () => {});
      a.on("close", () => {
        offen.delete(a);
        b.destroy();
      });
      a.pipe(b);
    }
  });
  leitung.listen(0, "127.0.0.1");
  await once(leitung, "listening");
  const trenne = () => {
    unterbrochen = true;
    for (const s of offen) s.destroy();
  };
  return {
    adresse: `http://127.0.0.1:${leitung.address().port}`,
    trenne,
    verbinde() {
      unterbrochen = false;
    },
    async stopp() {
      trenne();
      leitung.close();
      await once(leitung, "close");
    },
  };
}
