import { anmelden, beitreten, expect, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const phase = (seite, name) => seite.locator("#phaseList").getByRole("button", { name });

test("Demo-Tafel: ausgefüllte Vorlagen und eine Klasse, die mitmacht", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  await expect(lehrkraft.locator("#demoPill")).toBeVisible();
  await expect(lehrkraft.locator("#studentCount")).toHaveText("24");
  await expect(lehrkraft.locator("#phaseList li")).toHaveCount(10);
  const code = await lehrkraft.locator("#roomCode").textContent();

  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  await expect(tafel.locator("#demoInfo")).toBeVisible();
  await expect(tafel.locator(".wolke-wort").first()).toBeVisible();

  await phase(lehrkraft, "Gruppenarbeit").click();
  await expect(tafel.locator("#tools")).toContainText("Ada Adler");

  // Die Klasse antwortet auf eine eigene Frage.
  await phase(lehrkraft, "Abschlussrunde").click();
  const abstimmung = await werkzeugOeffnen(lehrkraft, "abstimmung");
  await abstimmung.getByRole("button", { name: "Stimmen löschen" }).click();
  await expect(abstimmung).toContainText(/[1-9]\d* Stimmen? · 24 Schüler/, { timeout: 15_000 });
  await lehrkraft.keyboard.press("Escape");

  // Ein echtes Gerät kann dazukommen.
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");
  await expect(schueler.locator("#demoPill")).toBeVisible();
  await expect(lehrkraft.locator("#studentCount")).toHaveText("25");

  await lehrkraft.getByRole("button", { name: "Hinweis ausblenden" }).click();
  await expect(lehrkraft.locator("#demoHint")).toBeHidden();
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#switchRoom").click();
  await expect(lehrkraft.locator("#roomList li").filter({ hasText: "Demo" })).toHaveCount(1);
});
