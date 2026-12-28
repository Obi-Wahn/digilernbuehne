import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const sekunden = async (anzeige) => {
  const [min, sek] = (await anzeige.textContent()).split(":").map(Number);
  return min * 60 + sek;
};

test("Timer läuft auf allen Geräten, pausiert und meldet das Ende", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafel.clock.install(); // damit der Test die Zeit der Tafel vorstellen kann
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");

  const fenster = await werkzeugOeffnen(lehrkraft, "timer");
  await fenster.getByRole("button", { name: "3 min", exact: true }).click();
  const anzeigen = [fenster, tafel, schueler].map((ort) => ort.getByRole("timer"));
  for (const a of anzeigen) await expect(a).toHaveText("3:00");

  await fenster.getByRole("button", { name: "Start" }).click();
  for (const a of anzeigen) await expect.poll(() => sekunden(a)).toBeLessThan(179);

  // Pausiert zeigen alle Geräte dieselbe Restzeit, und sie bleibt stehen.
  await fenster.getByRole("button", { name: "Pause" }).click();
  for (const ort of [fenster, tafel, schueler]) await expect(ort.locator(".timer-status")).toHaveText("Pausiert");
  const rest = await anzeigen[0].textContent();
  await tafel.clock.runFor(5000);
  for (const a of anzeigen) await expect(a).toHaveText(rest);

  // Weiter bis zum Ende: Auf der Tafel vergehen drei Minuten sofort.
  await fenster.getByRole("button", { name: "Weiter" }).click();
  await expect(tafel.locator(".timer-status")).toHaveText("");
  await tafel.clock.fastForward("03:00");
  await expect(tafel.locator(".timer-status")).toHaveText("Die Zeit ist um!");
  await expect(anzeigen[1]).toHaveText("0:00");

  await fenster.getByRole("button", { name: "Zurücksetzen" }).click();
  for (const a of anzeigen) await expect(a).toHaveText("3:00");
});

test("Von der Tafel genommen verschwindet der Timer überall", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Luchs");

  await werkzeugOeffnen(lehrkraft, "timer");
  for (const ort of [tafel, schueler]) await expect(ort.getByRole("timer")).toBeVisible();
  await lehrkraft.locator(".auf-tafel").click();
  for (const ort of [tafel, schueler]) {
    await expect(ort.getByRole("timer")).toHaveCount(0);
    await expect(ort.locator("#welcome")).toBeVisible();
  }
});
