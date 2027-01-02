// „Gruppen bilden“: Die Schüler wählen ihre Gruppe selbst, die Lehrkraft setzt
// um, sperrt und öffnet wieder. Namen sind erfunden.
import { beitreten, expect, tafelAnlegen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Schüler wählen selbst, bis die Lehrkraft sperrt", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const kinder = {};
  for (const name of ["Dachs", "Eule", "Hase"]) {
    kinder[name] = await geraet();
    await beitreten(kinder[name], server.adresse, code, name);
  }
  const { Dachs, Eule, Hase } = kinder;
  await expect(lehrkraft.locator("#studentCount")).toHaveText("3");

  const fenster = await werkzeugOeffnen(lehrkraft, "gruppen");
  await fenster.getByRole("button", { name: "Schüler wählen selbst" }).click();
  await fenster.getByLabel("Anzahl Gruppen").fill("2");
  await fenster.getByLabel("Höchstzahl je Gruppe").fill("1");
  await expect(fenster.getByText("Die Plätze reichen nicht: 2 Plätze für 3 Schüler.")).toBeVisible();
  await fenster.getByText("Themen", { exact: true }).click();
  await fenster.getByLabel("Thema der Gruppe 2").fill("Regen");
  await fenster.getByRole("button", { name: "Auswahl starten" }).click();

  // Die Auswahl erscheint von selbst auf den Geräten.
  const gruppe = (seite, nr) => seite.locator(`.gruppen-wahl [data-nr="${nr}"]`);
  await expect(gruppe(Dachs, 2)).toContainText("Regen");
  await gruppe(Dachs, 1).click();
  await expect(gruppe(Dachs, 1)).toContainText("deine Gruppe");
  await expect(gruppe(Eule, 1)).toBeDisabled();
  await expect(gruppe(Eule, 1)).toContainText("Dachs");
  await gruppe(Dachs, 2).click(); // wechseln
  await expect(gruppe(Eule, 2)).toBeDisabled();
  await gruppe(Eule, 1).click();
  await expect(fenster.locator(".gruppen-ohne")).toContainText("Hase");

  // Die Lehrkraft darf die Höchstzahl überschreiten.
  await fenster.getByRole("button", { name: "Hase", exact: true }).click();
  await fenster.getByRole("button", { name: "In Gruppe 2" }).click();
  await expect(fenster.locator(".gruppe-zahl")).toHaveText(["1/1", "2/1"]);

  // Gesperrt sieht jedes Gerät nur die eigene Gruppe, auch nach dem Neuladen.
  await fenster.getByRole("button", { name: "Gruppen sperren" }).click();
  await expect(Hase.locator(".gruppen-wahl")).toHaveCount(0);
  await Hase.reload();
  await expect(Hase.locator(".gruppe-eigene .nr")).toHaveText("2");
  await expect(Hase.locator(".gruppe-eigene .thema")).toHaveText("Regen");
  await expect(Hase.locator(".gruppe-eigene")).not.toContainText("Eule");

  await fenster.getByRole("button", { name: "Auswahl wieder öffnen" }).click();
  await Hase.getByRole("button", { name: "Gruppe verlassen" }).click();
  await expect(fenster.locator(".gruppen-ohne")).toContainText("Hase");

  // Auflösen nimmt auch die Themen mit, „Rückgängig“ holt beides zurück.
  await fenster.getByRole("button", { name: "Gruppen auflösen" }).click();
  await expect(fenster.locator(".gruppe")).toHaveCount(0);
  await fenster.getByRole("button", { name: "Rückgängig" }).click();
  await expect(fenster.locator(".gruppe-thema")).toHaveText("Regen");
});
