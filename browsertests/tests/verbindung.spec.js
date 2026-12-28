import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Schülergerät und Tafel verbinden sich nach einem Netzausfall von selbst", async ({ server, leitung, geraet }) => {
  // Die Lehrkraft bleibt verbunden, Tafel und Schüler hängen an der Leitung.
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, leitung.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, leitung.adresse, code, "Dachs");
  await expect(lehrkraft.locator("#studentCount")).toHaveText("1");
  await expect(lehrkraft.locator("#boardState")).toHaveText("Tafel verbunden");

  leitung.trenne();
  for (const ort of [tafel, schueler]) await expect(ort.locator("#status")).not.toHaveText("");
  await expect(lehrkraft.locator("#studentCount")).toHaveText("0");
  await expect(lehrkraft.locator("#boardState")).toHaveText("Tafel nicht verbunden");

  // Was die Lehrkraft in der Zwischenzeit ändert, kommt danach an.
  const fenster = await werkzeugOeffnen(lehrkraft, "timer");
  await fenster.getByRole("button", { name: "10 min" }).click();

  leitung.verbinde();
  for (const ort of [tafel, schueler]) {
    await expect(ort.locator("#status")).toHaveText("");
    await expect(ort.getByRole("timer")).toHaveText("10:00");
  }
  await expect(schueler.locator("#you")).toHaveText("Dachs");
  await expect(lehrkraft.locator("#studentCount")).toHaveText("1");
  await expect(lehrkraft.locator("#boardState")).toHaveText("Tafel verbunden");
});

test("Lehrkraft steuert nach einem Netzausfall ohne neue Anmeldung weiter", async ({ server, leitung, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, leitung.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  await werkzeugOeffnen(lehrkraft, "timer");
  await expect(tafel.getByRole("timer")).toBeVisible();

  leitung.trenne();
  await expect(lehrkraft.locator("#status")).not.toHaveText("");
  // Die Tafel zeigt weiter, was zuletzt darauf lag.
  await expect(tafel.getByRole("timer")).toBeVisible();

  leitung.verbinde();
  await expect(lehrkraft.locator("#status")).toHaveText("");
  await expect(lehrkraft.locator("#roomCode")).toHaveText(code);
  await werkzeugOeffnen(lehrkraft, "wuerfel");
  await expect(tafel.locator('[data-tool="wuerfel"]')).toBeVisible();
});

test("Schüler sehen einen Hinweis, wenn die Tafel während des Ausfalls beendet wurde", async ({ server, leitung, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const schueler = await geraet();
  await beitreten(schueler, leitung.adresse, code, "Hase");
  await expect(schueler.locator("#welcome")).toBeVisible();

  leitung.trenne();
  await expect(schueler.locator("#status")).not.toHaveText("");
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#endBoard").click();
  await lehrkraft.getByRole("menuitem", { name: "Wirklich beenden?" }).click();
  await expect(lehrkraft.locator("#rooms")).toBeVisible();

  leitung.verbinde();
  await expect(schueler.locator("#join")).toBeVisible();
  await expect(schueler.locator("#joinError")).toContainText("Diese Tafel gibt es nicht");
});
