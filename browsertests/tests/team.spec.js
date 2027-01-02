// Team-Teaching: Zwei Lehrkräfte steuern dieselbe Tafel. Namen sind erfunden.
import { anmelden, expect, tafelAnlegen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const PIN_NEU = "geheim-123";

async function api(server, pfad, { token = "", ...rest } = {}) {
  const res = await fetch(`${server.adresse}${pfad}`, {
    method: rest.method || "POST",
    headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}` },
    body: rest.body ? JSON.stringify(rest.body) : undefined,
  });
  expect(res.ok, `${pfad}: ${res.status}`).toBe(true);
  return res.status === 204 ? null : res.json();
}

/** Richtet Konten ein: Eule (Verwaltung) und Fuchs. */
async function konten(server) {
  const { token } = await api(server, "/api/login", { body: { pin: "4711" } });
  await api(server, "/api/konten/einrichten", { token, body: { name: "Eule", pin: PIN_NEU } });
  const { pin } = await api(server, "/api/konten", { token, body: { name: "Fuchs" } });
  const fuchs = await api(server, "/api/login", { body: { name: "Fuchs", pin } });
  await api(server, "/api/konto/pin", { token: fuchs.token, body: { neu: PIN_NEU } });
}

async function anmeldenAls(seite, server, name) {
  await seite.goto(`${server.adresse}/lehrkraft`);
  await seite.getByLabel("Name oder Kürzel").fill(name);
  await seite.locator("#pin").fill(PIN_NEU);
  await seite.locator("#loginForm").getByRole("button").click();
  await expect(seite.locator("#rooms")).toBeVisible();
}

const menue = async (seite, name) => {
  await seite.locator("#boardMenuBtn").click();
  await seite.locator("#boardMenu").getByRole("menuitem", { name }).click();
};

/** Eule öffnet eine Tafel, lädt Fuchs ein, und Fuchs öffnet sie auch. */
async function zuZweit(server, geraet, optionen) {
  await konten(server);
  const eule = await geraet(optionen);
  await anmeldenAls(eule, server, "Eule");
  await eule.locator("#newBoard").click();
  await menue(eule, "Lehrkraft einladen");
  const fenster = eule.getByRole("dialog", { name: "Lehrkraft einladen" });
  await fenster.getByLabel("Wen einladen?").fill("fuchs");
  await fenster.getByRole("button", { name: "Einladen" }).click();
  await expect(fenster.locator("li")).toContainText("gerade nicht da");
  const fuchs = await geraet(optionen);
  await anmeldenAls(fuchs, server, "Fuchs");
  await expect(fuchs.locator("#roomList button")).toContainText("von Eule");
  await fuchs.locator("#roomList button").click();
  await expect(fenster.locator("li")).toContainText("steuert gerade mit");
  return { eule, fuchs, fenster };
}

test("Einladen, mitsteuern, aufhören und entfernen", async ({ server, geraet }) => {
  const { eule, fuchs, fenster } = await zuZweit(server, geraet, { viewport: { width: 1366, height: 768 } });
  await expect(eule.locator("#teamPill")).toHaveText("mit Fuchs");
  await expect(fuchs.locator("#teamPill")).toHaveText("mit Eule");

  // Unbekannter Name: Hinweis im Fenster, nichts passiert.
  await fenster.getByLabel("Wen einladen?").fill("Dachs");
  await fenster.getByRole("button", { name: "Einladen" }).click();
  await expect(fenster.getByRole("alert")).toContainText("gibt es hier nicht");
  await eule.keyboard.press("Escape");
  await expect(fenster).toBeHidden();

  // Was Fuchs auf die Tafel legt, sieht auch Eule.
  await (await werkzeugOeffnen(fuchs, "timer")).waitFor();
  await expect(eule.locator('.stage-item[data-tool="timer"]')).toBeVisible();
  await fuchs.locator("#gestaltenMenuBtn").click();
  await fuchs.locator("#clearBoard").click();
  await expect(eule.locator("#error")).toHaveText("Fuchs hat die Tafel geleert.");

  // Fuchs kann weder einladen noch beenden, nur aufhören.
  await fuchs.locator("#boardMenuBtn").click();
  await expect(fuchs.locator("#inviteBtn")).toBeHidden();
  const ende = fuchs.locator("#endBoard");
  await expect(ende).toHaveText("Nicht mehr mitsteuern");
  await ende.click();
  await expect(ende).toHaveText("Wirklich aufhören?");
  await ende.click();
  await expect(fuchs.locator("#rooms")).toBeVisible();
  await expect(fuchs.locator("#roomList button")).toHaveCount(0);
  await expect(eule.locator("#teamPill")).toBeHidden();

  // Noch einmal einladen und dann entfernen: Die Ansicht schließt sofort.
  await menue(eule, "Lehrkraft einladen");
  await expect(fenster.locator("li")).toHaveCount(0);
  await fenster.getByLabel("Wen einladen?").fill("Fuchs");
  await fenster.getByRole("button", { name: "Einladen" }).click();
  await fuchs.locator("#roomList button").click();
  await expect(fuchs.locator("#control")).toBeVisible();
  await fenster.getByRole("button", { name: "Fuchs entfernen" }).click();
  await expect(fuchs.locator("#rooms")).toBeVisible();
  await expect(fuchs.locator("#error")).toContainText("nicht mehr mit");
  await eule.keyboard.press("Escape");
  await eule.locator("#boardMenuBtn").click();
  await expect(eule.locator("#endBoard")).toHaveText("Tafel beenden");
});

test("Aufgabe: nachfragen statt überschreiben", async ({ server, geraet }) => {
  const { eule, fuchs } = await zuZweit(server, geraet);
  await eule.keyboard.press("Escape");
  const a = await werkzeugOeffnen(eule, "aufgabe");
  await expect(fuchs.locator('.stage-item[data-tool="aufgabe"]')).toBeVisible();
  await fuchs.locator('.stage-item[data-tool="aufgabe"]').hover();
  await fuchs.locator('.stage-item[data-tool="aufgabe"] .stage-einst').click();
  const b = fuchs.locator('#toolPanelBody [data-tool="aufgabe"]');
  const text = (f) => f.getByRole("textbox", { name: "Aufgabe", exact: true });
  const uebernehmen = (f) => f.getByRole("button", { name: "Übernehmen", exact: true });
  const tafel = eule.locator("#stageContent");

  await text(b).fill("Text von Fuchs");
  await text(a).fill("Text von Eule");
  await uebernehmen(a).click();
  await expect(b.getByText("Eule hat die Aufgabe inzwischen geändert.")).toBeVisible();
  await expect(uebernehmen(b)).toBeHidden();
  await expect(text(b)).toHaveValue("Text von Fuchs");
  await b.getByRole("button", { name: "Meinen Text nehmen" }).click();
  await expect(tafel).toContainText("Text von Fuchs");
  await expect(text(a)).toHaveValue("Text von Fuchs");

  // Ein Häkchen schickt den halb getippten Text nicht mit.
  await text(b).fill("halb getippt");
  await b.getByLabel("Schritte durchgehen").check();
  await expect(a.getByLabel("Schritte durchgehen")).toBeChecked();
  await expect(tafel).toContainText("Text von Fuchs");
  await expect(text(b)).toHaveValue("halb getippt");

  // Den neuen Text holen; ein anderes Feld ist kein Konflikt.
  await text(a).fill("Neu von Eule");
  await uebernehmen(a).click();
  await b.getByRole("button", { name: "Text von Eule holen" }).click();
  await expect(text(b)).toHaveValue("Neu von Eule");
  await expect(uebernehmen(b)).toBeVisible();
});

test("Whiteboard: Rückgängig nimmt nur eigene Striche", async ({ server, geraet }) => {
  const { eule, fuchs } = await zuZweit(server, geraet);
  await eule.keyboard.press("Escape");
  const a = await werkzeugOeffnen(eule, "whiteboard");
  await fuchs.locator('.stage-item[data-tool="whiteboard"]').hover();
  await fuchs.locator('.stage-item[data-tool="whiteboard"] .stage-einst').click();
  const b = fuchs.locator('#toolPanelBody [data-tool="whiteboard"]');
  const strich = async (seite, f, y, fertig = true) => {
    const r = await f.locator(".wb-lk-flaeche").boundingBox();
    await seite.mouse.move(r.x + 30, r.y + y);
    await seite.mouse.down();
    await seite.mouse.move(r.x + 150, r.y + y + 5, { steps: 4 });
    if (fertig) await seite.mouse.up();
  };
  /** Ist bei Eule in Höhe y etwas gezeichnet? */
  const farbig = (y) => a.locator(".wb-lk-flaeche").evaluate((f, hoehe) => [...f.querySelectorAll("canvas")].some((c) => {
    const k = c.width / c.getBoundingClientRect().width;
    const d = c.getContext("2d").getImageData(60 * k, (hoehe - 6) * k, 40 * k, 14 * k).data;
    return d.some((v, i) => i % 4 === 3 && v > 100);
  }), y);
  await strich(eule, a, 30);
  await strich(fuchs, b, 70);
  await expect.poll(() => farbig(30)).toBe(true);
  await expect.poll(() => farbig(70)).toBe(true);
  await a.getByRole("button", { name: "Rückgängig", exact: true }).click();
  await expect.poll(() => farbig(30)).toBe(false);
  expect(await farbig(70)).toBe(true);
  // Fuchs zeichnet gerade: Eules Rückgängig lässt den Strich in Ruhe.
  await strich(fuchs, b, 110, false);
  await expect.poll(() => farbig(110)).toBe(true);
  await a.getByRole("button", { name: "Rückgängig", exact: true }).click();
  await fuchs.mouse.up();
  await eule.waitForTimeout(200);
  expect(await farbig(110)).toBe(true);
});

test("Gemeinsame PIN: Zahl der Geräte, kein Einladen, Kopfzeile bleibt einzeilig", async ({ server, geraet }) => {
  const a = await geraet({ viewport: { width: 1366, height: 768 } });
  await tafelAnlegen(a, server.adresse);
  await a.locator("#vorlagenMenuBtn").waitFor();
  const hoehe = () => a.locator("#control > .topbar").evaluate((k) => k.offsetHeight);
  const b = await geraet();
  await anmelden(b, server.adresse);
  await b.locator("#roomList button").click();
  await expect(a.locator("#teamPill")).toHaveText("2 Lehrkraft-Geräte");
  for (const breite of [1366, 1000, 390]) {
    await a.setViewportSize({ width: breite, height: 768 });
    // Niedriger darf sie werden: Je nach Schrift und Raumcode bricht sie mit der Anzeige günstiger um.
    await expect.poll(async () => {
      const mit = await hoehe();
      return a.locator("#teamPill").evaluate((p, m) => {
        p.style.display = "none";
        const ohne = p.closest(".topbar").offsetHeight;
        p.style.display = "";
        return m - ohne;
      }, mit);
    }).toBeLessThanOrEqual(0);
  }
  // Auf dem Handy passt nicht einmal das Zeichen, dann steht es im „Menü“.
  await a.locator("#boardMenuBtn").click();
  await expect(a.locator("#teamMenu")).toHaveText("Gesteuert von 2 Lehrkraft-Geräten");
  await expect(a.locator("#inviteBtn")).toBeHidden();
  await expect(a.locator("#endBoard")).toHaveText("Tafel beenden");
});
