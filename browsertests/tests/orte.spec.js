import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

/** Stellt Orte ein und liefert das Fenster „Meldungen“. */
async function orteEinstellen(lehrkraft, ...orte) {
  const fenster = await werkzeugOeffnen(lehrkraft, "meldungen");
  await fenster.getByLabel("Nach dem Ort fragen").check();
  for (const ort of orte) {
    await fenster.getByLabel("Ort hinzufügen").fill(ort);
    await fenster.getByRole("button", { name: "Hinzufügen" }).click();
    await expect(fenster.locator(".ort-chip", { hasText: ort })).toBeVisible();
  }
  return fenster;
}

async function klasseOeffnen(lehrkraft) {
  await lehrkraft.locator("#toggleStudents").click();
  await expect(lehrkraft.locator("#studentsPanel")).toBeVisible();
  return lehrkraft.locator("#studentsPanel");
}

test("Schüler geben ihren Ort an, die Tafel zeigt nur Anzahlen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const dachs = await geraet();
  await beitreten(dachs, server.adresse, code, "Dachs");
  const eule = await geraet();
  await beitreten(eule, server.adresse, code, "Eule");

  const fenster = await orteEinstellen(lehrkraft, "Pausenhalle", "U001");
  await lehrkraft.locator("#toolPanel .auf-tafel").click();
  await expect(tafel.locator(".meldungen")).toBeVisible();

  await dachs.getByRole("button", { name: "Pausenhalle" }).click();
  await expect(dachs.locator(".ort-gewaehlt strong")).toHaveText("Pausenhalle");
  // Wer gerade tippt, verliert durch Meldungen anderer nichts.
  const feld = eule.getByLabel("Anderer Ort");
  await feld.fill("Treppe");
  await dachs.getByRole("button", { name: "Ich brauche Hilfe" }).click();
  await expect(tafel.locator(".count.hilfe strong")).toHaveText("1");
  await expect(feld).toBeFocused();
  await feld.press("End");
  await feld.pressSequentially(" Nord");
  await feld.press("Enter");
  await expect(eule.locator(".ort-gewaehlt strong")).toHaveText("Treppe Nord");

  // Auf der Tafel erst nach dem Einschalten, ohne Namen und eingetippte Orte.
  await expect(tafel.locator(".ort-tafel")).toBeHidden();
  await fenster.locator('[data-ab="darstellung"] summary').click();
  await fenster.getByLabel("Orte mit Anzahl auf der Tafel zeigen").check();
  await expect(tafel.locator(".ort-tafel li")).toHaveText(["Pausenhalle1", "anderer Ort1"]);

  // Die Lehrkraft sieht, wer wo ist. Der Ort mit dem Hilferuf steht oben.
  const klasse = await klasseOeffnen(lehrkraft);
  await expect(klasse.locator(".klasse-zeile", { hasText: "Eule" }).locator(".ort-klein")).toHaveText("Treppe Nord");
  await klasse.getByRole("button", { name: "Orte", exact: true }).click();
  await expect(klasse.locator("#studentList > li strong, #studentList .klasse-name")).toHaveText(["Pausenhalle", "Dachs", "Treppe Nord", "Eule"]);
});

test("Gruppe: eine Angabe gilt für alle, zurück meldet sich jeder selbst", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const kinder = {};
  for (const name of ["Dachs", "Eule", "Hase"]) {
    kinder[name] = await geraet();
    await beitreten(kinder[name], server.adresse, code, name);
  }
  await expect(lehrkraft.locator("#studentCount")).toHaveText("3");
  await orteEinstellen(lehrkraft, "U001");
  const gruppen = await werkzeugOeffnen(lehrkraft, "gruppen");
  await gruppen.locator('input[type="number"]').first().fill("1");
  await gruppen.getByRole("button", { name: "Gruppen bilden" }).click();

  const klasse = await klasseOeffnen(lehrkraft);
  await expect(klasse.locator(".klasse-gruppe")).toHaveCount(3);
  await klasse.getByRole("button", { name: "Einschalten" }).click();
  const weiter = async (seite) => {
    const ok = seite.locator(".hinweis-pop button.primary");
    while (await ok.isVisible()) await ok.click();
  };
  await expect(kinder.Dachs.getByText("Wo arbeitet ihr?")).toBeVisible();
  await weiter(kinder.Dachs);
  await kinder.Dachs.getByRole("button", { name: "U001" }).click();
  for (const k of Object.values(kinder)) await expect(k.locator(".ort-gewaehlt strong")).toHaveText("U001");

  await klasse.getByRole("button", { name: "Alle zurückrufen" }).click();
  await klasse.getByRole("button", { name: "Rufen", exact: true }).click();
  await expect(klasse.locator(".klasse-ruf strong")).toHaveText("0 zurückgemeldet · 3 fehlen");
  await expect(kinder.Eule.locator(".hinweis-pop")).toContainText("Bitte kommt zurück");
  await weiter(kinder.Eule);
  await kinder.Eule.getByRole("button", { name: "Ich bin wieder da" }).click();
  await expect(klasse.locator(".klasse-ruf strong")).toHaveText("1 zurückgemeldet · 2 fehlen");
  // Die Lehrkraft hakt selbst ab.
  await klasse.getByRole("button", { name: "Hase ist da" }).click();
  await expect(klasse.locator(".klasse-ruf strong")).toHaveText("2 zurückgemeldet · 1 fehlt");
  await expect(kinder.Dachs.getByRole("button", { name: "Ich bin wieder da" })).toBeVisible();
  await klasse.getByRole("button", { name: "Beenden" }).click();
  await expect(klasse.locator(".klasse-ruf")).toBeHidden();
  await expect(kinder.Dachs.locator(".ort-gewaehlt strong")).toHaveText("U001");
});

test("Nach einem Netzausfall sind Ort und Meldung noch da", async ({ server, leitung, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const dachs = await geraet();
  await beitreten(dachs, leitung.adresse, code, "Dachs");
  await orteEinstellen(lehrkraft, "U001");
  const klasse = await klasseOeffnen(lehrkraft);
  await klasse.getByRole("button", { name: "Einschalten" }).click();
  await dachs.getByRole("button", { name: "U001" }).click();
  await dachs.getByRole("button", { name: "Ich brauche Hilfe" }).click();
  const zeile = klasse.locator(".klasse-zeile", { hasText: "Dachs" });
  await expect(zeile.locator(".klasse-chip.hilfe")).toBeVisible();

  leitung.trenne();
  await expect(zeile.locator(".klasse-chip.offline")).toBeVisible();
  await expect(klasse.locator("#studentsTitle")).toHaveText("Klasse · 0 verbunden, 1 offline");
  await expect(zeile.locator(".klasse-chip.hilfe")).toBeVisible();
  leitung.verbinde();
  await expect(zeile.locator(".klasse-chip.offline")).toHaveCount(0);
  await expect(dachs.locator(".ort-gewaehlt strong")).toHaveText("U001");
  await expect(dachs.getByRole("button", { name: "Ich brauche Hilfe" })).toHaveClass(/active/);

  // Offline aus der Liste nehmen: Danach fängt das Gerät neu an.
  leitung.trenne();
  await zeile.getByRole("button", { name: "Dachs aus der Liste nehmen" }).click();
  await expect(zeile).toHaveCount(0);
  leitung.verbinde();
  await expect(dachs.getByText("Wo arbeitest du?")).toBeVisible();

  // „Verlassen“ löscht sofort, niemand bleibt als offline stehen.
  await dachs.getByRole("button", { name: "Verlassen" }).click();
  await expect(klasse.locator("#studentsTitle")).toHaveText("Klasse · 0 verbunden");
});

test("Meldungen: alle Schüler stehen mit Ort in der Liste, auch ohne Meldung", async ({ server, leitung, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const fenster = await werkzeugOeffnen(lehrkraft, "meldungen");
  await expect(fenster).toContainText("Noch niemand beigetreten.");
  const dachs = await geraet();
  await beitreten(dachs, leitung.adresse, code, "Dachs");
  const eule = await geraet();
  await beitreten(eule, server.adresse, code, "Eule");
  const block = (art) => fenster.locator(`.meld-block.${art}`);

  // Solange niemand etwas melden kann, steht dort nicht „Arbeitet“.
  await expect(block("arbeitet").locator("summary")).toHaveText("Verbunden 2");
  await fenster.getByRole("button", { name: "Einschalten" }).click();
  await expect(block("arbeitet").locator("summary")).toHaveText("Arbeitet 2");
  await expect(block("arbeitet").locator("li")).toHaveText(["Dachs", "Eule"]);
  await expect(fenster.locator(".klasse-chip.arbeitet")).toHaveText("2 arbeiten");

  await fenster.getByLabel("Nach dem Ort fragen").check();
  await fenster.getByLabel("Ort hinzufügen").fill("U001");
  await fenster.getByRole("button", { name: "Hinzufügen" }).click();
  await expect(block("arbeitet").locator("li")).toHaveText(["Dachsnoch kein Ort", "Eulenoch kein Ort"]);
  await expect(fenster).toContainText("2 ohne Ort");
  await dachs.getByRole("button", { name: "U001" }).click();
  await expect(block("arbeitet").locator("li")).toHaveText(["DachsU001", "Eulenoch kein Ort"]);

  // Ein zugeklappter Block bleibt zu, auch wenn sich etwas ändert.
  await block("arbeitet").locator("summary").click();
  await eule.getByRole("button", { name: "Ich bin fertig" }).click();
  await expect(block("fertig").locator("li")).toContainText(["Eule"]);
  await expect(block("arbeitet").locator("summary")).toHaveText("Arbeitet 1");
  await expect(block("arbeitet").locator("li")).toBeHidden();
  await block("arbeitet").locator("summary").click();

  await dachs.getByRole("button", { name: "Ich brauche Hilfe" }).click();
  await expect(fenster.locator(".meld-block:visible .name")).toHaveText(["Dachs", "Eule"]);
  await fenster.getByRole("button", { name: "Meldung von Dachs erledigt" }).click();
  await expect(block("hilfe")).toBeHidden();
  // Der Fokus bleibt in der Liste, aber nicht auf der Meldung eines anderen.
  await expect(fenster.locator(".meld-liste .klasse-chips")).toBeFocused();
  await expect(block("arbeitet").locator("li")).toHaveText(["DachsU001"]);

  // Ohne Verbindung bleibt der letzte Ort stehen.
  leitung.trenne();
  await expect(block("offline").locator("li")).toHaveText(["DachsU001gerade eben"]);
  await expect(block("arbeitet")).toBeHidden();
  leitung.verbinde();
  await expect(block("arbeitet").locator("li")).toHaveText(["DachsU001"]);

  const klasse = await klasseOeffnen(lehrkraft);
  await expect(klasse.locator(".klasse-chip.arbeitet")).toHaveText("1 arbeitet");
});
