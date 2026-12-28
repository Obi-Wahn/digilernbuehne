import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Feedback-Frage eintragen, zurückholen und abstimmen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");

  const abstimmung = await werkzeugOeffnen(lehrkraft, "abstimmung");
  const frage = abstimmung.getByLabel("Frage", { exact: true });
  const antworten = abstimmung.getByLabel("Antworten");
  const eintragen = abstimmung.getByRole("button", { name: "Feedback-Frage eintragen" });
  const zurueck = abstimmung.getByRole("button", { name: "Vorherige Eingabe zurückholen" });
  await expect(zurueck).toBeHidden();

  // Schon Eingetipptes geht nicht verloren, auch nicht bei doppeltem Klick.
  await frage.fill("Wohin geht der Ausflug?");
  await antworten.fill("Wald\nSee");
  await eintragen.click();
  await eintragen.click();
  await expect(frage).toHaveValue("Wie gut hast du es verstanden?");
  await zurueck.click();
  await expect(frage).toHaveValue("Wohin geht der Ausflug?");
  await expect(antworten).toHaveValue("Wald\nSee");
  await expect(zurueck).toBeHidden();

  // Eintragen allein startet nichts.
  await eintragen.click();
  await expect(tafel.locator(".abst-leer")).toBeVisible();
  await abstimmung.getByRole("button", { name: "Abstimmung starten" }).click();
  await expect(zurueck).toBeHidden();
  await expect(tafel.locator(".abst-frage")).toHaveText("Wie gut hast du es verstanden?");
  await schueler.getByRole("button", { name: "Ich habe noch Fragen" }).click();
  await expect(tafel.locator(".abst-status")).toHaveText("Abstimmung läuft · 1 Stimme");
});
