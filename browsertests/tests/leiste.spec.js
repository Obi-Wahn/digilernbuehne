// Werkzeugleiste mit Favoriten, „Alle Werkzeuge“ und das kleine Menü an der Kachel.
import { anmelden, expect, tafelAnlegen, test, werkzeugKnopf, werkzeugOeffnen } from "../hilfen/buehne.js";

const inLeiste = (seite) => seite.locator("#toolbar [data-tool]:visible");

test("Leiste: Favoriten wählen, was auf der Tafel liegt kommt dazu", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await expect(inLeiste(lehrkraft)).toHaveCount(7);

  // Würfel ist kein Favorit, steht aber in der Leiste, solange er auf der Tafel liegt.
  await werkzeugOeffnen(lehrkraft, "wuerfel");
  const wuerfel = lehrkraft.locator('#toolbar [data-tool="wuerfel"]');
  await expect(wuerfel).toBeVisible();
  await lehrkraft.locator("#toolPanel .auf-tafel").click();
  await expect(wuerfel).toBeHidden();

  // Stern setzen und wegnehmen; das Gerät merkt es sich.
  await lehrkraft.locator("#allToolsBtn").click();
  await lehrkraft.getByRole("button", { name: "Uhr immer in der Leiste" }).click();
  await lehrkraft.getByRole("button", { name: "Bild immer in der Leiste" }).click();
  await expect(lehrkraft.getByRole("button", { name: "Uhr immer in der Leiste" })).toHaveAttribute("aria-pressed", "true");
  await lehrkraft.keyboard.press("Escape");
  await expect(lehrkraft.locator("#allTools")).toBeHidden();
  await lehrkraft.reload();
  await expect(lehrkraft.locator('#toolbar [data-tool="uhr"]')).toBeVisible();
  await expect(lehrkraft.locator('#toolbar [data-tool="bild"]')).toBeHidden();

  // Einklappen macht die Bühne breiter oder lässt sie mindestens gleich groß.
  await lehrkraft.getByRole("button", { name: "Werkzeuge einklappen" }).click();
  await expect(inLeiste(lehrkraft)).toHaveCount(0);
  await lehrkraft.getByRole("button", { name: "Werkzeuge zeigen" }).click();
  await expect(inLeiste(lehrkraft)).toHaveCount(7);
});

test("„Alle Werkzeuge“ öffnet sich auch bei offenem Werkzeugfenster mit einem Klick", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await werkzeugOeffnen(lehrkraft, "gruppen");
  await expect(lehrkraft.locator("#allTools")).toBeHidden();
  await lehrkraft.locator("#allToolsBtn").click();
  await expect(lehrkraft.locator("#allTools")).toBeVisible();
  await expect(lehrkraft.locator("#toolPanel")).toBeHidden();
});

test("Kachel-Menü: ganze Bühne, festhalten und lösen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await (await werkzeugKnopf(lehrkraft, "timer")).click();
  await lehrkraft.keyboard.press("Escape");
  const timer = lehrkraft.locator('.stage-item[data-tool="timer"]');
  const menue = lehrkraft.getByRole("menu", { name: "Kachel" });
  const waehle = async (name) => {
    await timer.hover();
    await timer.getByRole("button", { name: "Timer: mehr" }).click();
    await menue.getByRole("menuitem", { name }).click();
    await expect(menue).toBeHidden();
  };
  const ort = () => timer.evaluate((el) => [el.style.left, el.style.top, el.style.width].join());
  const schiebe = async () => {
    const k = await timer.boundingBox();
    await lehrkraft.mouse.move(k.x + 30, k.y + k.height / 2);
    await lehrkraft.mouse.down();
    await lehrkraft.mouse.move(k.x + 330, k.y + k.height / 2, { steps: 6 });
    await lehrkraft.mouse.up();
    await lehrkraft.keyboard.press("Escape");
  };

  const klein = await ort();
  await waehle("Ganze Bühne");
  await expect.poll(ort).toBe("0%,0%,100%");
  await waehle("Vorherige Größe");
  await expect.poll(ort).toBe(klein);

  await waehle("Festhalten");
  await expect(timer).toHaveClass(/fest/);
  await schiebe();
  await timer.press("ArrowRight");
  await timer.press("Enter");
  await expect(timer.locator(".stage-resize")).toBeHidden();
  expect(await ort()).toBe(klein);

  await waehle("Lösen");
  await schiebe();
  await expect.poll(ort).not.toBe(klein);
  await timer.press("Delete");
  await expect(timer).toHaveCount(0);
});

test("Phasen blättern: Nummer und Name stehen in der Kopfzeile", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1366, height: 768 } });
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  const jetzt = lehrkraft.locator("#phaseNow");
  await expect(jetzt).toContainText("1/10 Stundeneinstieg");
  await expect(lehrkraft.locator("#phaseMenu")).toBeHidden();
  await lehrkraft.getByRole("button", { name: "nächste Phase" }).click();
  await expect(jetzt).toContainText("2/10 Tafelanschrieb");
  await jetzt.click();
  await expect(lehrkraft.locator('#phaseList [aria-current="step"]')).toContainText("Tafelanschrieb");
  await lehrkraft.keyboard.press("Escape");
  await expect(jetzt).toBeFocused();
});
