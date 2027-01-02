import { expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Tafel leeren und zurücknehmen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const kacheln = tafel.locator(".stage-slot[data-tool]");
  const leeren = lehrkraft.getByRole("button", { name: "Leeren", exact: true });
  const gestalten = lehrkraft.locator("#gestaltenMenuBtn");
  await gestalten.click();
  await expect(leeren).toBeDisabled();
  await lehrkraft.keyboard.press("Escape");

  await werkzeugOeffnen(lehrkraft, "timer");
  await werkzeugOeffnen(lehrkraft, "wuerfel");
  await expect(kacheln).toHaveCount(2);

  await gestalten.click();
  await leeren.click();
  await expect(kacheln).toHaveCount(0);
  await gestalten.click();
  await expect(leeren).toBeDisabled();
  await expect(lehrkraft.locator("#stageEmpty")).toBeVisible();

  await lehrkraft.getByRole("button", { name: "Rückgängig" }).click();
  await expect(kacheln).toHaveCount(2);
  await gestalten.click();
  await expect(leeren).toBeEnabled();
});
