import { anmelden, beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const phase = (seite, name) => seite.locator("#phaseList").getByRole("button", { name });

/** Zahl der bemalten Bildpunkte des Whiteboards auf der Tafel. */
const bemalt = (tafel) => tafel.evaluate(() => {
  let n = 0;
  for (const c of document.querySelectorAll("#tools .wb-flaeche canvas")) {
    if (!c.width || !c.height) continue;
    const d = c.getContext("2d").getImageData(0, 0, c.width, c.height).data;
    for (let i = 3; i < d.length; i += 4) if (d[i]) n++;
  }
  return n;
});

test("Beispielstunde: Jede Phase behält ihren Stand", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.locator("#startTemplate").selectOption({ label: "Beispielstunde" });
  await lehrkraft.locator("#newBoard").click();
  await expect(phase(lehrkraft, "Einstieg")).toHaveAttribute("aria-current", "step");
  // Auf dem Handy scrollt die Phasenleiste, die Seite wird nicht breiter.
  const groesse = lehrkraft.viewportSize();
  await lehrkraft.setViewportSize({ width: 390, height: 844 });
  await expect(lehrkraft.locator("#phaseNext")).toBeInViewport({ ratio: 1 });
  await lehrkraft.setViewportSize(groesse);
  const code = await lehrkraft.locator("#roomCode").textContent();

  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");
  await schueler.getByLabel("Dein Wort").fill("Meer");
  await schueler.getByRole("button", { name: "Schicken" }).click();
  const wolke = await werkzeugOeffnen(lehrkraft, "wortwolke");
  await wolke.getByRole("button", { name: "„Meer“ freigeben" }).click();
  await expect(tafel.locator(".wolke-wort")).toHaveText(/Meer/);

  // Getippt, aber nicht übernommen: gehört zur ersten Phase.
  const aufgabe = await werkzeugOeffnen(lehrkraft, "aufgabe");
  await aufgabe.getByLabel("Überschrift").fill("Wasser auf der Erde");
  await lehrkraft.locator("#phaseNext").click();
  await expect(phase(lehrkraft, "Stillarbeit")).toHaveAttribute("aria-current", "step");
  await expect(lehrkraft.locator("#toolPanel")).toBeHidden();
  for (const ort of [tafel, schueler]) await expect(ort.locator(".aufgabe-title")).toHaveText("Arbeite allein");
  await expect(tafel.locator(".wolke-wort")).toHaveCount(0);
  const timer = await werkzeugOeffnen(lehrkraft, "timer");
  await timer.getByRole("button", { name: "Start" }).click();
  await expect(tafel.getByRole("timer")).toHaveText(/^14:5/);

  await lehrkraft.locator("#phasePrev").click();
  await expect(tafel.locator(".wolke-wort")).toHaveText(/Meer/);
  await expect(tafel.locator(".aufgabe-title")).toHaveText("Wasser auf der Erde");
  await expect(tafel.getByRole("timer")).toHaveText("5:00");

  // Zurück in der Stillarbeit wartet der Timer angehalten.
  await phase(lehrkraft, "Stillarbeit").click();
  await expect(tafel.locator(".timer-status")).toHaveText("Pausiert");
  await expect(tafel.getByRole("timer")).toHaveText(/^14:5/);
});

test("Whiteboards der Phasen sind getrennt", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  await lehrkraft.locator("#flowButton").click();
  for (let i = 0; i < 2; i++) {
    await lehrkraft.locator("#flowAddSelect").selectOption({ label: "Tafelanschrieb" });
    await lehrkraft.locator("#flowAdd").getByRole("button", { name: "Hinzufügen" }).click();
    await expect(lehrkraft.locator("#phaseList li")).toHaveCount(i + 1);
  }
  await lehrkraft.keyboard.press("Escape");

  const wb = await werkzeugOeffnen(lehrkraft, "whiteboard");
  await wb.locator(".wb-flaeche").scrollIntoViewIfNeeded();
  const box = await wb.locator(".wb-flaeche").boundingBox();
  await lehrkraft.mouse.move(box.x + 30, box.y + 30);
  await lehrkraft.mouse.down();
  await lehrkraft.mouse.move(box.x + 150, box.y + 90, { steps: 8 });
  await lehrkraft.mouse.up();
  await expect.poll(() => bemalt(tafel)).toBeGreaterThan(100);

  await lehrkraft.locator("#phaseNext").click();
  await expect.poll(() => bemalt(tafel)).toBe(0);
  await lehrkraft.locator("#phasePrev").click();
  await expect.poll(() => bemalt(tafel)).toBeGreaterThan(100);
});

test("Verlauf vorbereiten, speichern und auf einer neuen Tafel halten", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await werkzeugOeffnen(lehrkraft, "uhr");
  await lehrkraft.locator("#flowButton").click();
  const fenster = lehrkraft.locator("#flowPanel");
  await fenster.locator("#flowAddSelect").selectOption({ label: "Abschlussrunde" });
  await fenster.getByRole("button", { name: "Hinzufügen" }).click();
  const phasen = fenster.locator("#flowPhases > li");
  await expect(phasen).toHaveCount(2);
  await phasen.nth(0).getByRole("button", { name: "Umbenennen" }).click();
  await fenster.getByLabel("Neuer Name").fill("Ankommen");
  await fenster.getByRole("button", { name: "OK" }).click();
  await expect(phase(lehrkraft, "Ankommen")).toBeVisible();

  // Nur vorbereitete, nicht gestartete Abstimmung wird mitgespeichert.
  await phase(lehrkraft, "Abschlussrunde").click();
  const abstimmung = await werkzeugOeffnen(lehrkraft, "abstimmung");
  await expect(abstimmung.getByLabel("Frage")).toHaveValue("Wie gut hast du es verstanden?");
  await abstimmung.getByLabel("Frage").fill("Wie war die Stunde?");
  await phase(lehrkraft, "Ankommen").click();
  await lehrkraft.locator("#flowButton").click();
  await fenster.locator("#flowName").fill("Meine Stunde");
  await fenster.locator("#flowSave").getByRole("button", { name: "Speichern" }).click();
  await expect(fenster.locator("#flowList")).toContainText("Ankommen → Abschlussrunde");
  await lehrkraft.keyboard.press("Escape");

  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#switchRoom").click();
  await lehrkraft.locator("#startTemplate").selectOption({ label: "Meine Stunde" });
  await lehrkraft.locator("#newBoard").click();
  await expect(phase(lehrkraft, "Ankommen")).toHaveAttribute("aria-current", "step");
  await phase(lehrkraft, "Abschlussrunde").click();
  const neu = await werkzeugOeffnen(lehrkraft, "abstimmung");
  await expect(neu.getByLabel("Frage")).toHaveValue("Wie war die Stunde?");
});

test("Vorlage laden und die vorherige Tafel zurückholen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  const wolke = await werkzeugOeffnen(lehrkraft, "wortwolke");
  await wolke.getByLabel("Frage oder Impuls").fill("Was schwimmt?");
  await lehrkraft.locator("#tplButton").click();
  await lehrkraft.locator("#tplList").getByRole("button", { name: "Tafelanschrieb" }).click();
  await lehrkraft.locator("#tplChosen").getByRole("button", { name: "Laden" }).click();
  await expect(lehrkraft.locator("#stageItems [data-tool=whiteboard]")).toBeVisible();
  await expect(lehrkraft.locator("#phaseBar")).toBeHidden();
  await lehrkraft.locator("#error").getByRole("button", { name: "Rückgängig" }).click();
  await expect(lehrkraft.locator("#stageItems [data-tool=whiteboard]")).toHaveCount(0);
  await expect((await werkzeugOeffnen(lehrkraft, "wortwolke")).getByLabel("Frage oder Impuls")).toHaveValue("Was schwimmt?");
});

test("Phase beim Planen ansehen, ohne die Tafel umzuschalten", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1440, height: 900 } });
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.locator("#startTemplate").selectOption({ label: "Beispielstunde" });
  await lehrkraft.locator("#newBoard").click();
  await expect(phase(lehrkraft, "Einstieg")).toHaveAttribute("aria-current", "step");
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, await lehrkraft.locator("#roomCode").textContent());
  const buehne = lehrkraft.locator("#stageContent");

  await lehrkraft.getByRole("button", { name: "Verlauf planen" }).click();
  const fenster = lehrkraft.getByRole("dialog", { name: "Unterrichtsverlauf planen" });
  const zeile = fenster.locator("#flowPhases > li").filter({ hasText: "Stillarbeit" }).first();
  await expect(zeile.locator(".phase-werkzeug")).toHaveText(["Aufgabe", "Arbeitsform und Ampel", "Timer", "Meldungen"]);
  await zeile.getByRole("button", { name: /Stillarbeit/ }).first().click();
  await expect(buehne.locator(".aufgabe-title")).toHaveText("Arbeite allein");
  await expect(lehrkraft.locator("#stagePreview")).toHaveText("Vorschau: 2. Stillarbeit");
  await expect(fenster).toBeVisible();
  // Die Bühne liegt ganz neben dem Fenster, die Tafel zeigt weiter den Einstieg.
  const rechts = await lehrkraft.locator("#stage").evaluate((el) => el.getBoundingClientRect().right);
  expect(rechts).toBeLessThan((await fenster.boundingBox()).x);
  await expect(tafel.locator(".aufgabe-title")).toHaveText("Was weißt du schon über …?");

  // Fenster zu: Die Bühne zeigt wieder die Tafel.
  await lehrkraft.keyboard.press("Escape");
  await expect(lehrkraft.locator("#stagePreview")).toBeHidden();
  await expect(buehne.locator(".aufgabe-title")).toHaveText("Was weißt du schon über …?");

  // Erst „Auf die Tafel“ schaltet wirklich um.
  await lehrkraft.locator("#flowButton").click();
  await zeile.getByRole("button", { name: /Stillarbeit/ }).first().click();
  await zeile.getByRole("button", { name: "Auf die Tafel" }).click();
  await expect(tafel.locator(".aufgabe-title")).toHaveText("Arbeite allein");
  await expect(lehrkraft.locator("#stagePreview")).toBeHidden();
});

test("Verlauf löschen und zurücknehmen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.locator("#startTemplate").selectOption({ label: "Beispielstunde" });
  await lehrkraft.locator("#newBoard").click();
  const leiste = lehrkraft.getByRole("navigation", { name: "Phasen des Unterrichtsverlaufs" });
  await leiste.getByRole("button", { name: "Nächste Phase" }).click();
  await expect(phase(lehrkraft, "Stillarbeit")).toHaveAttribute("aria-current", "step");
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, await lehrkraft.locator("#roomCode").textContent());

  await leiste.getByRole("button", { name: "Verlauf löschen" }).click();
  await expect(leiste).toBeHidden();
  await expect(tafel.locator(".aufgabe-title")).toHaveText("Arbeite allein");

  await lehrkraft.getByRole("button", { name: "Rückgängig" }).click();
  await expect(phase(lehrkraft, "Stillarbeit")).toHaveAttribute("aria-current", "step");
  await leiste.getByRole("button", { name: "Vorige Phase" }).click();
  await expect(tafel.locator(".aufgabe-title")).toHaveText("Was weißt du schon über …?");
});
