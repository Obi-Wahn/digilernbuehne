// Anmeldung über die Schulapp-Zentrale: Lehrkraft mit „Admin-Bereich“, Kind
// über die Kachel direkt in die Tafel seiner Klasse. Die Einmal-Schlüssel
// baut der Test selbst, so wie die Zentrale. Namen sind erfunden.
import { createHmac, randomBytes } from "node:crypto";
import { anmelden, expect, test } from "../hilfen/buehne.js";
import { starteServer } from "../hilfen/server.js";

const GEHEIMNIS = "geheimnis-nur-fuer-browsertests-0123456789";
const KLASSE = { id: "kl-5a", name: "5a" };

function schluessel(inhalt) {
  const b64 = (b) => Buffer.from(b).toString("base64url");
  const teil = b64(JSON.stringify({ v: 1, app: "digilernbuehne", klassen: [], exp: Math.floor(Date.now() / 1000) + 60,
    n: randomBytes(9).toString("hex"), ...inhalt }));
  return `${teil}.${b64(createHmac("sha256", GEHEIMNIS).update(teil).digest())}`;
}

const test2 = test.extend({
  // Server, den die Zentrale gestartet hätte (mit Geheimnis).
  server: async ({}, use) => {
    const server = await starteServer({ umgebung: { ZENTRALE_SCHLUESSEL: GEHEIMNIS } });
    await use(server);
    await server.stopp();
  },
});

test2("Lehrkraft und Kinder kommen über die Zentrale an", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const k = schluessel({ rolle: "lehrkraft", id: "k-mueller", name: "Frau Müller", klassen: [KLASSE] });
  await lehrkraft.goto(`${server.adresse}/lehrkraft#zentrale=${k}`);
  // Ohne PIN angemeldet, der Schlüssel ist aus der Adresse verschwunden.
  await expect(lehrkraft.locator("#neueTafelTitel")).toBeVisible();
  expect(lehrkraft.url()).not.toContain("zentrale=");
  await expect(lehrkraft.locator("#startKlasse")).toHaveValue("kl-5a");
  // Wer angemeldet ist, steht in der Leiste.
  await expect(lehrkraft.locator("#rooms .konto-wer")).toHaveText("Frau Müller · Lehrkraft");
  await expect(lehrkraft.locator("#rooms .konto-wer svg")).toBeVisible();
  await expect(lehrkraft.locator("#startMenuBtn")).toHaveText("Mehr ▾");
  await expect(lehrkraft.locator("#startMenu [data-konto=\"pin\"]")).toBeHidden();

  // Das Kind wartet, bis die Tafel seiner Klasse startet.
  const mia = await geraet();
  await mia.goto(`${server.adresse}/schueler#zentrale=${schluessel({ rolle: "kind", id: "c1", name: "Mia", klassen: [KLASSE] })}`);
  await expect(mia.locator("#klasseHallo")).toHaveText("Hallo Mia!");
  await expect(mia.locator("#klasseText")).toContainText("Warte auf die Tafel der Klasse 5a");

  await lehrkraft.locator("#newBoard").click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);

  // Ohne Raumcode und ohne Namen tippen: direkt in der Tafel, mit dem Namen aus der Zentrale.
  await expect(mia.locator("#you")).toHaveText("Mia");
  await expect(mia.locator("#room")).toBeVisible();

  // Gäste kommen weiter mit Raumcode und frei gewähltem Namen.
  const code = await lehrkraft.locator("#roomCode").textContent();
  const gast = await geraet();
  await gast.goto(`${server.adresse}/schueler`);
  await gast.locator("#code").fill(code);
  await gast.locator("#name").fill("Igel");
  await gast.getByRole("button", { name: "Beitreten" }).click();
  await expect(gast.locator("#you")).toHaveText("Igel");

  // „Alle abmelden“ in der Zentrale trennt Mia, den Gast nicht.
  const antwort = await lehrkraft.request.post(`${server.adresse}/api/zentrale/abmelden`, {
    data: { key: schluessel({ rolle: "abmelden", klassen: [KLASSE] }) },
  });
  expect(antwort.ok()).toBeTruthy();
  await expect(mia.locator("#joinError")).toContainText("abgemeldet");
  await expect(gast.locator("#you")).toHaveText("Igel");
});

test2("Ohne gültigen Schlüssel bleibt die PIN", async ({ server, geraet }) => {
  const seite = await geraet();
  await seite.goto(`${server.adresse}/lehrkraft#zentrale=kaputt`);
  await expect(seite.locator("#loginError")).toContainText("PIN");
  await anmelden(seite, server.adresse);
  await expect(seite.locator("#neueTafelTitel")).toBeVisible();
  await expect(seite.locator("#startKlasseRow")).toBeHidden();
});
