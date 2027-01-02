// Werkzeugleiste mit Favoriten, „Alle Werkzeuge“ und das kleine Menü an der Kachel.
import { anmelden, expect, tafelAnlegen, tafelOeffnen, test, werkzeugKnopf, werkzeugOeffnen } from "../hilfen/buehne.js";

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

test("Einstellungen stehen immer rechts, Seltenes ist zugeklappt", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1366, height: 768 } });
  await tafelAnlegen(lehrkraft, server.adresse);
  const fenster = lehrkraft.locator("#toolPanel");
  const lage = async () => {
    const f = await fenster.boundingBox();
    const kopf = await lehrkraft.locator("#control > .topbar").boundingBox();
    return { rechts: f.x + f.width, unten: f.y + f.height, oben: Math.abs(f.y - kopf.height) <= 1, x: f.x };
  };

  await werkzeugOeffnen(lehrkraft, "timer");
  const timer = await lage();
  expect(timer).toMatchObject({ rechts: 1366, unten: 768, oben: true });
  // Weitere Zeiten: zugeklappt, offen sobald sie in Gebrauch sind.
  const zeitB = fenster.getByRole("checkbox", { name: "Zeit B" });
  await expect(zeitB).toBeHidden();
  await fenster.getByText("Weitere Zeiten (Prüfung)").click();
  await zeitB.check();
  await fenster.getByRole("button", { name: "Übernehmen" }).click();
  await lehrkraft.reload();
  await werkzeugOeffnen(lehrkraft, "timer");
  await expect(zeitB).toBeVisible();
  await expect(zeitB).toBeChecked();

  // Dasselbe Fenster an derselben Stelle, auch ohne Werkzeug auf der Tafel.
  await werkzeugOeffnen(lehrkraft, "nachricht");
  expect(await lage()).toEqual(timer);
  await expect(fenster.getByRole("button", { name: "Datei anhängen …" })).toBeHidden();

  // Läuft eine Abstimmung, klappt das Formular ein; entfernt man sie, steht es wieder offen da.
  await lehrkraft.keyboard.press("Escape");
  await werkzeugOeffnen(lehrkraft, "abstimmung");
  const frage = fenster.getByLabel("Frage", { exact: true });
  await expect(frage).toBeVisible();
  await expect(fenster.getByText("Frage ändern oder neu starten")).toBeHidden();
  await fenster.getByLabel("Antworten").fill("Ja\nNein");
  await fenster.getByRole("button", { name: "Abstimmung starten" }).click();
  await expect(fenster.getByRole("button", { name: "Abstimmung beenden" })).toBeVisible();
  await expect(fenster.locator(".abst-lk-status")).toBeFocused();
  await expect(frage).toBeHidden();
  await fenster.getByText("Frage ändern oder neu starten").click();
  await expect(frage).toBeVisible();
  await fenster.getByRole("button", { name: "Abstimmung entfernen" }).click();
  await expect(frage).toBeVisible();
  await expect(fenster.getByText("Frage ändern oder neu starten")).toBeHidden();
});

test("Der Kopf des Einstellungsfensters bleibt beim Scrollen stehen", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1366, height: 500 } });
  await tafelAnlegen(lehrkraft, server.adresse);
  await werkzeugOeffnen(lehrkraft, "timer");
  const fenster = lehrkraft.locator("#toolPanel");
  const schliessen = fenster.getByRole("button", { name: "Einstellungen schließen" });
  const beschreibung = lehrkraft.locator("#toolPanelDesc");

  for (const groesse of [{ width: 1366, height: 500 }, { width: 390, height: 700 }]) {
    await lehrkraft.setViewportSize(groesse);
    await fenster.evaluate((f) => { f.scrollTop = f.scrollHeight; });
    expect(await fenster.evaluate((f) => f.scrollTop)).toBeGreaterThan(50);
    // In einem Zug messen: Nach dem Wechsel der Größe kann das Fenster noch umspringen.
    const kopf = await fenster.evaluate((f) => {
      const k = f.querySelector(":scope > header").getBoundingClientRect();
      return { abstand: k.top - f.getBoundingClientRect().top, hoehe: k.height };
    });
    expect(Math.abs(kopf.abstand)).toBeLessThanOrEqual(1);
    expect(kopf.hoehe).toBeLessThan(50);
    await expect(fenster.getByRole("heading", { name: "Timer" })).toBeInViewport();

    // ⓘ zeigt die Beschreibung auch dann, wenn man weiter unten ist.
    await fenster.getByRole("button", { name: /Beschreibung/ }).click();
    await expect(beschreibung).toBeInViewport();
    const unterDemKopf = await fenster.evaluate((f) =>
      f.querySelector("#toolPanelDesc").getBoundingClientRect().top - f.querySelector(":scope > header").getBoundingClientRect().bottom);
    expect(unterDemKopf).toBeGreaterThanOrEqual(-1);
    await fenster.getByRole("button", { name: /Beschreibung/ }).click();
  }

  // Ein anderes Werkzeug beginnt wieder oben.
  await lehrkraft.evaluate(() => localStorage.setItem("dlb-favoriten", JSON.stringify(["nachricht", "gruppen"])));
  await lehrkraft.setViewportSize({ width: 1366, height: 350 });
  await lehrkraft.reload();
  await lehrkraft.locator('#toolbar [data-tool="nachricht"]').click();
  await fenster.evaluate((f) => { f.scrollTop = f.scrollHeight; });
  await lehrkraft.locator('#toolbar [data-tool="gruppen"]').click();
  await expect(fenster.getByRole("heading", { name: "Gruppen bilden" })).toBeVisible();
  expect(await fenster.evaluate((f) => f.scrollTop)).toBe(0);

  await fenster.evaluate((f) => { f.scrollTop = f.scrollHeight; });
  await schliessen.click();
  await expect(fenster).toBeHidden();
});

test("Antippen wählt nur aus, erst der Einstellungsknopf öffnet das Fenster", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1366, height: 768 } });
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const fenster = lehrkraft.locator("#toolPanel");
  const schalter = lehrkraft.locator("#toolPanelOn");
  const kachel = (id) => lehrkraft.locator(`.stage-item[data-tool="${id}"]`);
  const inLeiste = (id) => lehrkraft.locator(`#toolbar [data-tool="${id}"]`);

  // Auf die Tafel legen und noch einmal anklicken: ausgewählt, kein Fenster.
  await inLeiste("timer").click();
  await expect(kachel("timer")).toHaveClass(/selected/);
  await expect(kachel("timer").locator(".stage-einst")).toBeVisible();
  await inLeiste("timer").click();
  await expect(fenster).toBeHidden();
  await inLeiste("aufgabe").click();
  await expect(kachel("aufgabe")).toHaveClass(/selected/);
  await expect(kachel("timer")).not.toHaveClass(/selected/);

  // Knopf und Leertaste öffnen; eine andere Kachel antippen schließt wieder.
  await kachel("aufgabe").locator(".stage-einst").click();
  await expect(fenster).toBeVisible();
  const text = fenster.getByRole("textbox").first();
  await text.fill("Noch nicht fertig");
  await kachel("timer").click({ position: { x: 20, y: 60 } });
  await expect(fenster).toBeHidden();
  await expect(kachel("timer")).toHaveClass(/selected/);
  await kachel("aufgabe").press(" ");
  await expect(text).toHaveValue("Noch nicht fertig");
  await lehrkraft.keyboard.press("Escape");

  // Neben die Kacheln klicken hebt die Auswahl auf.
  await kachel("timer").click({ position: { x: 20, y: 60 } });
  await lehrkraft.locator("#roomCode").click();
  await expect(kachel("timer")).not.toHaveClass(/selected/);

  // „Einstellen“ bereitet vor, ohne etwas auf die Tafel zu legen.
  await lehrkraft.locator("#allToolsBtn").click();
  await lehrkraft.getByRole("button", { name: "Würfel einstellen" }).click();
  await expect(lehrkraft.locator("#allTools")).toBeHidden();
  await expect(fenster.getByRole("heading", { name: "Würfel" })).toBeVisible();
  await expect(schalter).not.toBeChecked();
  await expect(tafel.locator('.stage-slot[data-tool="wuerfel"]')).toHaveCount(0);
  await fenster.getByText("Auf der Tafel zeigen", { exact: true }).click();
  await expect(tafel.locator('.stage-slot[data-tool="wuerfel"]')).toHaveCount(1);
  await expect(schalter).toBeChecked();
  await fenster.getByText("Auf der Tafel zeigen", { exact: true }).click();
  await expect(tafel.locator('.stage-slot[data-tool="wuerfel"]')).toHaveCount(0);
  await expect(fenster).toBeVisible();
});

test("Doppelklick auf eine Kachel macht sie groß, auch am rechten Rand", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1366, height: 768 } });
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  const wolke = lehrkraft.locator('.stage-item[data-tool="wortwolke"]');
  const k = await wolke.boundingBox();
  await lehrkraft.mouse.dblclick(k.x + k.width - 120, k.y + k.height / 2, { delay: 40 });
  await expect.poll(() => wolke.evaluate((el) => el.style.width)).toBe("100%");
});
