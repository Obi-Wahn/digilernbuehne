import { anmelden, beitreten, expect, tafelAnlegen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const kachel = (seite, id) => seite.locator(`#stageItems [data-tool="${id}"]`);

test("Name und kleine Leiste verdecken den Inhalt der Kachel nicht", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  const aufgabe = kachel(lehrkraft, "aufgabe");
  const name = aufgabe.locator(".stage-label");
  const weg = aufgabe.locator(".stage-remove");
  await expect(aufgabe).toBeVisible();
  await lehrkraft.mouse.move(0, 0);
  await expect(name).toBeHidden();
  await expect(weg).toBeHidden();

  // Beim Zeigen erscheinen beide, der Name in der unteren Hälfte.
  await aufgabe.hover();
  await expect(name).toHaveText("Aufgabe");
  await expect(name).toBeVisible();
  const k = await aufgabe.boundingBox();
  expect((await name.boundingBox()).y).toBeGreaterThan(k.y + k.height / 2);
  await weg.click();
  await expect(aufgabe).toHaveCount(0);

  // Per Tastatur geht es genauso.
  const timer = kachel(lehrkraft, "timer");
  await timer.focus();
  await lehrkraft.keyboard.press("Tab");
  await expect(timer.locator(".stage-remove")).toBeFocused();
  await lehrkraft.keyboard.press("Enter");
  await expect(timer).toHaveCount(0);
});

test("Antippen der Ecke nimmt ein Werkzeug nicht versehentlich von der Tafel", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ hasTouch: true });
  await tafelAnlegen(lehrkraft, server.adresse);
  await werkzeugOeffnen(lehrkraft, "timer");
  await lehrkraft.keyboard.press("Escape");
  const timer = kachel(lehrkraft, "timer");
  const weg = timer.locator(".stage-remove");
  await lehrkraft.locator("#roomCode").click();
  await expect(weg).toBeHidden();
  const k = await timer.boundingBox();
  const ecke = [k.x + k.width - 88, k.y + 22];
  await lehrkraft.touchscreen.tap(...ecke);
  await expect(lehrkraft.locator("#toolPanel")).toBeVisible();
  await expect(weg).toBeVisible();
  await expect(timer).toHaveCount(1);
  await lehrkraft.keyboard.press("Escape");
  await weg.tap();
  await expect(timer).toHaveCount(0);
});

test("Klassenliste: Brief-Symbol bleibt neben „schreiben“ und „ungelesen“", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  await beitreten(await geraet(), server.adresse, code, "Otter");
  await lehrkraft.locator("#toggleStudents").click();
  const knopf = lehrkraft.locator("#studentList .klasse-mail");
  await expect(knopf).toHaveText("schreiben");
  await expect(knopf.locator("svg")).toBeVisible();
  await knopf.click();
  await lehrkraft.getByLabel("Mitteilung an Otter").fill("Bitte komm kurz nach vorn.");
  await lehrkraft.keyboard.press("Enter");
  await expect(knopf).toHaveText("ungelesen");
  await expect(knopf.locator("svg")).toBeVisible();
});
