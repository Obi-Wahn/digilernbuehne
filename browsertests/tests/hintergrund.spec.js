// Mitgelieferte Motive: wählen, auf der Tafel zeigen, Werkzeuge liegen davor.
import { expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Motiv wählen: Tafel zeigt es, Werkzeuge liegen davor", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  await werkzeugOeffnen(lehrkraft, "uhr");
  await lehrkraft.locator("#toolPanelClose").click();
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const kachel = tafel.locator('[data-tool="uhr"]:visible').first();
  await expect(kachel).toBeVisible();

  await lehrkraft.locator("#gestaltenMenuBtn").click();
  await lehrkraft.locator("#bgButton").click();
  await lehrkraft.locator("#bgTab-motiv").click();
  for (const motiv of ["musik", "sport", "kunst", "unterwasser", "wald", "berge", "dschungel", "stadt"]) {
    const knopf = lehrkraft.locator(`#bgMotifs [data-motiv="${motiv}"]`);
    await knopf.click();
    await expect(knopf).toHaveAttribute("aria-pressed", "true");
    const buehne = tafel.locator("body");
    await expect(buehne).toHaveAttribute("data-motiv", motiv);
    await expect(buehne).toHaveCSS("background-image", new RegExp(`/hintergruende/${motiv}\\.svg`));
    // In der Mitte der Kachel ist die Kachel das Vorderste.
    expect(await kachel.evaluate((el) => {
      const r = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
    })).toBe(true);
  }
});
