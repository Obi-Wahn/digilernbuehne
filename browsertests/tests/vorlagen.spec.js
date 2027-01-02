// Mitgelieferte Vorlagen nach Bereichen, „Prüfung“ mit weiteren Zeiten und die
// zweite Runde einer Abstimmung.
import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, vorlagenMenue, werkzeugOeffnen } from "../hilfen/buehne.js";

async function ladeVorlage(seite, bereich, name) {
  await vorlagenMenue(seite, "tplButton");
  await seite.locator("#tplTabs").getByRole("button", { name: bereich }).click();
  await seite.locator("#tplList").getByRole("button", { name, exact: true }).click();
  await seite.locator("#tplChosen").getByRole("button", { name: "Laden" }).click();
  await expect(seite.locator("#tplPanel")).toBeHidden();
}

test("Liste der Vorlagen: Reiter, Speichern, Umbenennen und Löschen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await vorlagenMenue(lehrkraft, "tplButton");
  const reiter = lehrkraft.locator("#tplTabs button");
  await expect(reiter).toHaveText(["Eigene (0)", "Unterricht (13)", "Schulleben (4)"]);
  // Ohne eigene Vorlagen beginnt die Liste beim Unterricht.
  await expect(reiter.nth(1)).toHaveAttribute("aria-pressed", "true");
  await expect(lehrkraft.locator("#tplSave")).toBeHidden();
  await reiter.nth(2).click();
  await expect(lehrkraft.locator("#tplList button")).toHaveText(["Klassenrat", "Projekttag", "Tag der offenen Tür", "Erster Schultag"]);
  await expect(reiter.nth(2)).toBeFocused();

  await reiter.nth(0).click();
  await lehrkraft.locator("#tplName").fill("Montagsrunde");
  await lehrkraft.locator("#tplSave").getByRole("button", { name: "Speichern" }).click();
  const unten = lehrkraft.locator("#tplChosen");
  await lehrkraft.locator("#tplList").getByRole("button", { name: "Montagsrunde" }).click();
  await unten.getByRole("button", { name: "Mehr" }).click();
  await unten.getByRole("button", { name: "Umbenennen" }).click();
  await unten.getByLabel("Neuer Name").fill("Morgenkreis");
  await unten.getByRole("button", { name: "OK" }).click();
  await expect(lehrkraft.locator("#tplList button")).toHaveText(["Morgenkreis"]);
  await unten.getByRole("button", { name: "Löschen" }).click();
  await unten.getByRole("button", { name: "Wirklich löschen?" }).click();
  await expect(reiter.nth(0)).toHaveText("Eigene (0)");
});

test("Prüfung: drei Zeiten laufen nacheinander ab", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafel.clock.install(); // damit der Test die Zeit der Tafel vorstellen kann
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");
  await ladeVorlage(lehrkraft, "Unterricht", "Prüfung");

  const zeilen = (ort) => ort.locator(".timer .zeit:visible .zeit-rest");
  for (const ort of [tafel, schueler]) await expect(zeilen(ort)).toHaveText(["45:00", "1:00:00", "1:15:00"]);

  // Eine Änderung gilt erst mit „Übernehmen“.
  const fenster = await werkzeugOeffnen(lehrkraft, "timer");
  await fenster.getByLabel("Verlängerung für Zeit B").fill("10");
  await expect(fenster.locator(".zeit-summe").first()).toHaveText("= 55 min");
  await expect(zeilen(tafel).nth(1)).toHaveText("1:00:00");
  await fenster.getByRole("button", { name: "Übernehmen" }).click();
  await expect(zeilen(tafel)).toHaveText(["45:00", "55:00", "1:15:00"]);

  await fenster.getByRole("button", { name: "Start" }).click();
  await expect(tafel.locator(".zeit-bis").first()).toHaveText(/^bis \d\d:\d\d Uhr$/);
  await tafel.clock.fastForward("46:00");
  await expect(zeilen(tafel).first()).toHaveText("Zeit ist um");
  await expect(zeilen(tafel).nth(1)).toHaveText(/^8:\d\d$/);
  await expect(tafel.locator(".timer")).not.toHaveClass(/done/);
  await tafel.clock.fastForward("30:00");
  await expect(zeilen(tafel)).toHaveText(["Zeit ist um", "Zeit ist um", "Zeit ist um"]);

  // Nur eine Zeit, z. B. für eine mündliche Prüfung: wieder der einfache Timer.
  await fenster.getByRole("checkbox", { name: "Zeit B" }).uncheck();
  await fenster.getByRole("checkbox", { name: "Zeit C" }).uncheck();
  await fenster.getByRole("button", { name: "Übernehmen" }).click();
  await expect(tafel.locator(".timer-zeiten")).toBeHidden();
  await expect(tafel.locator(".timer-display")).toBeVisible();
});

test("Debatte: noch einmal abstimmen und vergleichen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Igel");
  await ladeVorlage(lehrkraft, "Unterricht", "Diskussion oder Debatte");

  const fenster = await werkzeugOeffnen(lehrkraft, "abstimmung");
  const nochmal = fenster.getByRole("button", { name: "Noch einmal abstimmen" });
  await fenster.getByRole("button", { name: "Abstimmung starten" }).click();
  await expect(nochmal).toBeDisabled();
  await schueler.getByRole("button", { name: "Dagegen" }).click();
  await nochmal.click();
  await expect(tafel.locator(".abst-status")).toHaveText("Abstimmung läuft · 0 Stimmen");
  await schueler.getByRole("button", { name: "Dafür" }).click();
  await expect(tafel.locator(".abst-vorher")).toHaveCount(0);
  await fenster.getByRole("button", { name: "Abstimmung beenden" }).click();
  for (const ort of [tafel, schueler]) {
    await expect(ort.locator(".abst-vorher")).toHaveText(["vorher 0 Stimmen", "vorher 1 Stimme", "vorher 0 Stimmen"]);
  }
});

test("Laden ändert das Aussehen der laufenden Tafel nicht", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  await lehrkraft.locator("#gestaltenMenuBtn").click();
  await lehrkraft.locator("#bgButton").click();
  await lehrkraft.locator("#bgTab-motiv").click();
  await lehrkraft.locator('#bgMotifs [data-motiv="wald"]').click();
  await expect(tafel.locator("body")).toHaveAttribute("data-motiv", "wald");
  await lehrkraft.keyboard.press("Escape");

  // „Erster Schultag“ hat ein eigenes Motiv, die Tafel behält trotzdem ihres.
  await ladeVorlage(lehrkraft, "Schulleben", "Erster Schultag");
  await expect(tafel.locator('[data-tool="wuerfel"]:visible').first()).toBeVisible();
  await expect(tafel.locator("body")).toHaveAttribute("data-motiv", "wald");
});
