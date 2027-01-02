// Große Ansicht des Whiteboards: hohe, beschriftete Leiste, wenn sonst Platz leer bliebe.
import { expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Große Ansicht: hohe Leiste nur, wenn die Fläche gleich groß bleibt, nie mitten im Strich", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1440, height: 960 } });
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet({ viewport: { width: 1280, height: 720 } });
  await tafelOeffnen(tafel, server.adresse, code);
  await (await werkzeugOeffnen(lehrkraft, "whiteboard")).getByRole("button", { name: "Große Ansicht" }).click();

  const gross = lehrkraft.getByRole("dialog", { name: "Whiteboard, große Ansicht" });
  const flaeche = gross.locator(".wb-lk-flaeche");
  const stift = gross.getByRole("button", { name: "Stift", exact: true });
  const hoch = async (an) => {
    await expect(gross).toHaveClass(an ? /wb-hoch/ : /^wb-vollbild$/);
    await expect(stift.getByText("Stift")).toBeVisible({ visible: an });
  };

  /** Alle sichtbaren Knöpfe, Zeile für Zeile von links; Einstellungen und Fertig stehen immer rechts. */
  const reihenfolge = () => gross.locator(".wb-leiste").evaluate((l) => [...l.querySelectorAll("button, input[type=range]")]
    .filter((b) => b.offsetParent && !b.closest(".wb-menue, .wb-rechts"))
    .map((b) => ({ n: b.getAttribute("aria-label"), r: b.getBoundingClientRect() }))
    .sort((a, b) => Math.round((a.r.top + a.r.height / 2 - b.r.top - b.r.height / 2) / 40) || a.r.left - b.r.left)
    .map((b) => b.n));
  await hoch(false);
  const einzeilig = await reihenfolge();

  // Breite Kachel: unten bliebe Platz, also zwei Zeilen; die Breite bleibt voll.
  await gross.getByRole("button", { name: "Tafel füllen" }).click();
  await hoch(true);
  expect((await flaeche.boundingBox()).width).toBe(1424);
  expect(await reihenfolge()).toEqual(einzeilig);
  const knopf = await stift.boundingBox();
  expect(knopf.height).toBeGreaterThan(50);

  // „Alles löschen“ liegt in der oberen Zeile, unter der Fläche steht nichts.
  const weg = await gross.getByRole("button", { name: "Alles löschen" }).boundingBox();
  expect(Math.abs(weg.y - knopf.y)).toBeLessThan(2);
  await gross.getByRole("button", { name: "Einstellungen" }).click();
  await expect(gross.getByText("Grundfarbe")).toBeInViewport();
  await lehrkraft.keyboard.press("Escape");

  // Wird das Fenster mitten im Strich niedriger, wechselt die Leiste erst danach.
  const f = await flaeche.boundingBox();
  await lehrkraft.mouse.move(f.x + 200, f.y + 200);
  await lehrkraft.mouse.down();
  await lehrkraft.mouse.move(f.x + 300, f.y + 240, { steps: 4 });
  await lehrkraft.setViewportSize({ width: 1440, height: 800 });
  await lehrkraft.mouse.move(f.x + 320, f.y + 250, { steps: 2 });
  await hoch(true);
  await lehrkraft.mouse.up();
  await hoch(false);
  await lehrkraft.setViewportSize({ width: 1440, height: 960 });
  await hoch(true);
});
