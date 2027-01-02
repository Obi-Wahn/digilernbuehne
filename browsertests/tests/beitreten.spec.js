import { devices } from "@playwright/test";
import { anmelden, beitreten, expect, tafelAnlegen, tafelOeffnen, test } from "../hilfen/buehne.js";

test("Wartende Anzeige bekommt eine Tafel und kehrt am Ende zurück", async ({ server, geraet }) => {
  const tafel = await geraet();
  await tafel.goto(`${server.adresse}/tafel`);
  const anzeige = tafel.locator("#displayCode");
  await expect(anzeige).toHaveText(/^[A-Z0-9]{3}$/);

  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: `Neue Tafel auf Anzeige ${await anzeige.textContent()}` }).click();
  await expect(lehrkraft.locator("#boardState")).toHaveText("Tafel verbunden");
  await expect(tafel.locator("#code")).toHaveText(await lehrkraft.locator("#roomCode").textContent());
  await expect.poll(() => tafel.locator("#qr").evaluate((bild) => bild.naturalWidth)).toBeGreaterThan(0);

  // Beenden braucht zwei Klicks.
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#endBoard").click();
  await expect(tafel.locator("#standby")).toBeHidden();
  await lehrkraft.getByRole("menuitem", { name: "Wirklich beenden?" }).click();
  await expect(tafel.locator("#standby")).toBeVisible();
  await expect(lehrkraft.locator("#rooms")).toBeVisible();
});

test("Schüler treten bei und verlassen die Tafel", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);

  const fuchs = await geraet({ ...devices["Pixel 7"] });
  await beitreten(fuchs, server.adresse, code, "Fuchs");
  await expect(fuchs.locator("#welcome")).toContainText("Du bist verbunden");
  await expect(fuchs.locator("#you")).toHaveText("Fuchs");

  // Der Code gilt auch klein geschrieben und ohne Bindestrich.
  const eule = await geraet();
  await beitreten(eule, server.adresse, code.replace("-", "").toLowerCase(), "Eule");
  await expect(eule.locator("#welcome")).toBeVisible();

  await expect(lehrkraft.locator("#studentCount")).toHaveText("2");
  await expect(tafel.locator("#students")).toHaveText("2");
  await lehrkraft.locator("#toggleStudents").click();
  await expect(lehrkraft.locator("#studentsPanel")).toContainText("Fuchs");
  await expect(lehrkraft.locator("#studentsPanel")).toContainText("Eule");
  // Namen sieht nur die Lehrkraft.
  await expect(tafel.locator("body")).not.toContainText("Fuchs");

  await fuchs.getByRole("button", { name: "Verlassen" }).click();
  await expect(fuchs.locator("#join")).toBeVisible();
  await expect(lehrkraft.locator("#studentCount")).toHaveText("1");
  await expect(lehrkraft.locator("#studentsPanel")).not.toContainText("Fuchs");
});

test("Kopfzeile auf dem Handy bleibt einzeilig, auch mit langem Namen", async ({ server, geraet }) => {
  const code = await tafelAnlegen(await geraet(), server.adresse);
  for (const name of ["Fuchs", "Wolkenkratzer-Waschbaer"]) {
    const handy = await geraet({ ...devices["Pixel 7"] });
    await beitreten(handy, server.adresse, code, name);
    await expect(handy.locator("#you")).toHaveText(name);
    await expect(handy.locator("#roomCode")).toHaveText(code);
    // Solange „Verbinde …“ dasteht, darf die Zeile umbrechen.
    await expect(handy.locator("#status")).toBeEmpty();
    for (const breite of [390, 320]) {
      await handy.setViewportSize({ width: breite, height: 800 });
      const verlassen = await handy.getByRole("button", { name: "Verlassen" }).boundingBox();
      const raumcode = await handy.locator("#roomCode").boundingBox();
      // Dieselbe Zeile und ganz auf dem Bildschirm.
      expect(Math.abs(verlassen.y + verlassen.height / 2 - raumcode.y - raumcode.height / 2)).toBeLessThan(6);
      expect(verlassen.x + verlassen.width).toBeLessThanOrEqual(breite);
      expect(raumcode.x + raumcode.width).toBeLessThanOrEqual(verlassen.x);
    }
  }
});

test("Link aus dem QR-Code trägt den Raumcode schon ein", async ({ server, geraet }) => {
  const code = await tafelAnlegen(await geraet(), server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  // Der Link nennt die Adresse im Schulnetz, der Testserver lauscht aber nur
  // auf diesem Rechner. Geprüft wird deshalb alles hinter der Adresse.
  const link = new URL(await tafel.locator("#joinUrl").textContent());

  const schueler = await geraet();
  await schueler.goto(server.adresse + link.pathname + link.search);
  await expect(schueler.locator("#code")).toHaveValue(code);
  await schueler.locator("#name").fill("Biber");
  await schueler.getByRole("button", { name: "Beitreten" }).click();
  await expect(schueler.locator("#welcome")).toBeVisible();
});

test("Falscher Raumcode führt zurück zum Formular", async ({ server, geraet }) => {
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, "AAAA-AAAA", "Igel");
  await expect(schueler.locator("#joinError")).toContainText("Diese Tafel gibt es nicht");
  await expect(schueler.locator("#join")).toBeVisible();
  await expect(schueler.locator("#room")).toBeHidden();
});
