// Gemeinsame Bausteine der Tests: Server, Geräte und häufige Schritte.
import { test as basis, expect } from "@playwright/test";
import { PIN, starteLeitung, starteServer } from "./server.js";

export { expect, PIN };

export const test = basis.extend({
  /** Eigener, frischer Server für jeden Test. */
  server: async ({}, use) => {
    const server = await starteServer();
    await use(server);
    await server.stopp();
  },

  /** Leitung zum Server, die ein Test unterbrechen kann. */
  leitung: async ({ server }, use) => {
    const leitung = await starteLeitung(server.port);
    await use(leitung);
    await leitung.stopp();
  },

  /**
   * geraet() liefert die Seite eines eigenen Geräts (getrennter Speicher).
   * Am Ende schlägt der Test fehl, wenn auf einem Gerät ein JavaScript-Fehler
   * auftrat oder eine Seite etwas von einem fremden Server laden wollte.
   */
  geraet: async ({ browser, contextOptions }, use) => {
    const kontexte = [];
    const fehler = [];
    await use(async (optionen = {}) => {
      const kontext = await browser.newContext({ ...contextOptions, ...optionen });
      kontexte.push(kontext);
      const seite = await kontext.newPage();
      seite.on("pageerror", (e) => fehler.push(`JavaScript-Fehler: ${e.message}`));
      seite.on("request", (r) => {
        const url = new URL(r.url());
        if (/^(http|ws)s?:$/.test(url.protocol) && url.hostname !== "127.0.0.1") {
          fehler.push(`Fremde Adresse: ${r.url()}`);
        }
      });
      return seite;
    });
    for (const k of kontexte) await k.close();
    expect(fehler, "Fehler auf den Seiten").toEqual([]);
  },
});

/** Meldet die Lehrkraft an. */
export async function anmelden(seite, adresse, pin = PIN) {
  await seite.goto(`${adresse}/lehrkraft`);
  await seite.locator("#pin").fill(pin);
  await seite.locator("#loginForm").getByRole("button").click();
}

/** Meldet die Lehrkraft an, legt eine Tafel an und liefert den Raumcode. */
export async function tafelAnlegen(seite, adresse) {
  await anmelden(seite, adresse);
  await seite.locator("#newBoard").click();
  const code = seite.locator("#roomCode");
  await expect(code).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  return code.textContent();
}

/** Zeigt die Tafel mit diesem Raumcode an. */
export async function tafelOeffnen(seite, adresse, code) {
  await seite.goto(`${adresse}/tafel?raum=${code}`);
  await expect(seite.locator("#footerCode")).toHaveText(code);
}

/** Füllt das Beitrittsformular der Schüler aus und schickt es ab. */
export async function beitreten(seite, adresse, code, name) {
  await seite.goto(`${adresse}/schueler`);
  await seite.locator("#code").fill(code);
  await seite.locator("#name").fill(name);
  await seite.getByRole("button", { name: "Beitreten" }).click();
}

/**
 * Knopf eines Werkzeugs: in der Leiste oder, wenn es dort nicht steht, im
 * Fenster „Alle Werkzeuge“, das dafür aufgeht.
 */
export async function werkzeugKnopf(seite, id) {
  await expect(seite.locator("#toolbar [data-tool]").first()).toBeVisible();
  const leiste = seite.locator(`#toolbar [data-tool="${id}"]`);
  if (await leiste.isVisible()) return leiste;
  await expect(seite.locator("#allTools")).toBeHidden();
  await seite.locator("#allToolsBtn").click();
  return seite.locator(`#allToolsList .tool-btn[data-tool="${id}"]`);
}

/**
 * Klickt ein Werkzeug an und liefert sein Einstellungsfenster. Was dabei auf
 * die Tafel kommt, öffnet sein Fenster erst über den Knopf an der Kachel.
 */
export async function werkzeugOeffnen(seite, id) {
  await (await werkzeugKnopf(seite, id)).click();
  const fenster = seite.locator(`#toolPanelBody [data-tool="${id}"]`);
  const kachel = seite.locator(`.stage-item[data-tool="${id}"]`);
  await expect(fenster.or(kachel).filter({ visible: true }).first()).toBeVisible();
  if (!(await fenster.isVisible())) await kachel.locator(".stage-einst").click();
  await expect(fenster).toBeVisible();
  return fenster;
}

/** Wählt „Vorlage laden oder speichern“ (tplButton) oder „Verlauf planen“ (flowButton). */
export async function vorlagenMenue(seite, knopf) {
  await seite.locator("#vorlagenMenuBtn").click();
  await seite.locator(`#${knopf}`).click();
}

/** Wechselt über die aufgeklappte Liste in der Kopfzeile zu einer Phase. */
export async function zuPhase(seite, name) {
  await seite.locator("#phaseNow").click();
  await seite.locator("#phaseList").getByRole("button", { name }).click();
  await expect(seite.locator("#phaseMenu")).toBeHidden();
}
