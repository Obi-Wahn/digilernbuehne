// Anmeldung über die Schulapp-Zentrale: Lehrkraft mit „Admin-Bereich“, Kind
// über die Kachel direkt in die Tafel seiner Klasse. Die Einmal-Schlüssel
// baut der Test selbst, so wie die Zentrale. Namen sind erfunden.
import { createHmac, randomBytes } from "node:crypto";
import { anmelden, beitreten, expect, test, werkzeugOeffnen } from "../hilfen/buehne.js";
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

test2("Ein Kind bekommt auf einem anderen Gerät Ort und Meldung zurück", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await lehrkraft.goto(`${server.adresse}/lehrkraft#zentrale=${schluessel({ rolle: "lehrkraft", id: "k-linde", name: "Frau Linde", klassen: [KLASSE] })}`);
  await lehrkraft.locator("#newBoard").click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  const fenster = await werkzeugOeffnen(lehrkraft, "meldungen");
  await fenster.getByLabel("Nach dem Ort fragen").check();
  await fenster.getByLabel("Ort hinzufügen").fill("U001");
  await fenster.getByRole("button", { name: "Hinzufügen" }).click();
  await lehrkraft.locator("#toolPanel .auf-tafel").click();

  const oeffnen = async () => {
    const seite = await geraet();
    await seite.goto(`${server.adresse}/schueler#zentrale=${schluessel({ rolle: "kind", id: "c1", name: "Mia", klassen: [KLASSE] })}`);
    await expect(seite.locator("#you")).toHaveText("Mia");
    return seite;
  };
  const altes = await oeffnen();
  await altes.getByRole("button", { name: "U001" }).click();
  await altes.getByRole("button", { name: "Ich bin fertig" }).click();
  await expect(altes.getByRole("button", { name: "Ich bin fertig" })).toHaveClass(/active/);
  await altes.close();
  await lehrkraft.locator("#toggleStudents").click();
  await expect(lehrkraft.locator("#studentsTitle")).toHaveText("Klasse · 0 verbunden, 1 offline");

  const neues = await oeffnen();
  await expect(neues.locator(".ort-gewaehlt strong")).toHaveText("U001");
  await expect(neues.getByRole("button", { name: "Ich bin fertig" })).toHaveClass(/active/);
  await expect(lehrkraft.locator("#studentsTitle")).toHaveText("Klasse · 1 verbunden");
});

test2("Klassenliste: Die Lehrkraft sieht, wer noch nicht angemeldet ist", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await lehrkraft.goto(`${server.adresse}/lehrkraft#zentrale=${schluessel({ rolle: "lehrkraft", id: "k-linde", name: "Frau Linde", klassen: [KLASSE] })}`);
  await lehrkraft.locator("#newBoard").click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  await lehrkraft.locator("#toggleStudents").click();
  await expect(lehrkraft.locator(".klasse-fehlt")).toHaveCount(0);

  const kinder = ["Ben", "Lea", "Mia"].map((name) => ({ id: `c-${name}`, name }));
  const kind = await geraet();
  await kind.goto(`${server.adresse}/schueler#zentrale=${schluessel({ rolle: "kind", id: "c-Mia", name: "Mia", klassen: [KLASSE], kinder })}`);
  await expect(kind.locator("#you")).toHaveText("Mia");
  await expect(lehrkraft.locator("#studentsTitle")).toHaveText("Klasse · 1 verbunden, 2 nicht angemeldet");
  await expect(lehrkraft.locator(".klasse-fehlt")).toHaveText("Ben, Lea");

  await kind.close();
  await expect(lehrkraft.locator("#studentsTitle")).toHaveText("Klasse · 0 verbunden, 1 offline, 2 nicht angemeldet");
});

test2("Mit der Liste vorab: Sitzplan und Gruppen stehen, bevor ein Kind da ist", async ({ server, geraet }) => {
  const kinder = ["Ben", "Lea", "Mia", "Tom"].map((name) => ({ id: `c-${name}`, name }));
  const listeSchicken = async (liste) => {
    const antwort = await fetch(`${server.adresse}/api/zentrale/klassenliste`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ key: schluessel({ rolle: "klassenliste", klassen: [KLASSE], kinder: liste }) }),
    });
    expect(antwort.status).toBe(200);
  };
  await listeSchicken(kinder);
  const lehrkraft = await geraet();
  await lehrkraft.goto(`${server.adresse}/lehrkraft#zentrale=${schluessel({ rolle: "lehrkraft", id: "k-linde", name: "Frau Linde", klassen: [KLASSE] })}`);
  await lehrkraft.locator("#newBoard").click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);

  // Gruppen: Tom fehlt, die anderen werden verteilt.
  const gruppen = await werkzeugOeffnen(lehrkraft, "gruppen");
  await gruppen.getByRole("button", { name: "Tom", exact: true }).click();
  await gruppen.getByRole("button", { name: "Fehlt heute" }).click();
  await gruppen.getByLabel("Zahl", { exact: true }).fill("3");
  await gruppen.getByText("Themen", { exact: true }).click();
  await gruppen.getByLabel("Thema der Gruppe 1").fill("Wolken");
  await gruppen.getByRole("button", { name: "Gruppen bilden" }).click();
  await expect(gruppen.locator(".gruppen-kind.wartet")).toHaveCount(3);
  await expect(gruppen.locator(".gruppe-thema")).toHaveText(["Wolken"]);
  await gruppen.getByRole("button", { name: "Mia", exact: true }).click();
  const ziel = gruppen.getByRole("button", { name: "In Gruppe 1" });
  if (await ziel.isEnabled()) await ziel.click();
  else await gruppen.getByRole("button", { name: "Mia", exact: true }).click();
  await expect(gruppen.locator(".gruppe").first()).toContainText("Mia");

  // Sitzplan: dieselben Namen, Tom fehlt auch hier. Mia bekommt einen Platz.
  const fenster = await werkzeugOeffnen(lehrkraft, "sitzplan");
  await fenster.getByRole("button", { name: "Plan bearbeiten" }).click();
  const plan = lehrkraft.getByRole("dialog", { name: "Sitzplan bearbeiten" });
  await expect(plan.locator(".sp-klasse")).toContainText("Klasse: 4 Namen");
  await expect(plan.locator(".sp-name-knopf")).toHaveText(["Ben", "Lea", "Mia", "Tom fehlt"]);
  await plan.getByRole("button", { name: "+ Zweiertisch" }).click();
  await plan.getByRole("button", { name: "Namen", exact: true }).click();
  await plan.locator(".sp-name-knopf", { hasText: "Mia" }).click();
  await plan.locator("[data-platz]").first().click();
  await expect(plan.locator(".sp-plan .wartet")).toHaveText("Mia");

  // Mia meldet sich an und hat Platz und Gruppe. Ein Gast ist erkennbar.
  const mia = await geraet();
  await mia.goto(`${server.adresse}/schueler#zentrale=${schluessel({ rolle: "kind", id: "c-Mia", name: "Mia", klassen: [KLASSE], kinder })}`);
  await expect(mia.locator("#you")).toHaveText("Mia");
  await expect(plan.locator(".sp-plan .wartet")).toHaveCount(0);
  await expect(plan.locator(".sp-plan .sp-name")).toHaveText("Mia");
  const gast = await geraet();
  await beitreten(gast, server.adresse, await lehrkraft.locator("#roomCode").textContent(), "Igel");
  await expect(plan.locator(".sp-ohne li", { hasText: "Igel" }).locator(".gast-hinweis")).toHaveText("nicht in Klasse");
  // Aus der Klasse genommen: Der Platz bleibt, der Hinweis erscheint.
  await listeSchicken(kinder.filter((k) => k.name !== "Mia"));
  await expect(plan.locator(".sp-plan .sp-warnung-text")).toHaveText("nicht in Klasse");
  await plan.getByRole("button", { name: "Fertig" }).click();
  await lehrkraft.locator("#toggleStudents").click();
  await expect(lehrkraft.locator("#studentList .gast-hinweis")).toHaveCount(2);
});

test2("Ohne gültigen Schlüssel bleibt die PIN", async ({ server, geraet }) => {
  const seite = await geraet();
  await seite.goto(`${server.adresse}/lehrkraft#zentrale=kaputt`);
  await expect(seite.locator("#loginError")).toContainText("PIN");
  await anmelden(seite, server.adresse);
  await expect(seite.locator("#neueTafelTitel")).toBeVisible();
  await expect(seite.locator("#startKlasseRow")).toBeHidden();
});
