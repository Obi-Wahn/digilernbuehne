import { anmelden, beitreten, expect, tafelOeffnen, test } from "../hilfen/buehne.js";

const zeile = (seite, name) => seite.locator("#statusListe li").filter({ hasText: name });

test("Serverstatus: ohne Tafel und im Menü, mit aktuellen Zahlen", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  const knopf = lehrkraft.getByRole("button", { name: "Mehr" });
  await knopf.click();
  await lehrkraft.getByRole("menuitem", { name: "Serverstatus" }).click();
  const fenster = lehrkraft.getByRole("dialog", { name: "Serverstatus" });
  await expect(fenster).toContainText("Alles in Ordnung");
  await expect(zeile(lehrkraft, "Laufende Tafeln")).toContainText("0 von 50");
  await expect(zeile(lehrkraft, "Zentrale")).toContainText("nicht eingetragen");
  await lehrkraft.keyboard.press("Escape");
  await expect(fenster).toBeHidden();
  await expect(knopf).toBeFocused();

  await lehrkraft.locator("#newBoard").click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  const code = await lehrkraft.locator("#roomCode").textContent();
  await tafelOeffnen(await geraet(), server.adresse, code);
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.getByRole("menuitem", { name: "Serverstatus" }).click();
  await expect(zeile(lehrkraft, "Laufende Tafeln")).toContainText("1 von 50");
  await expect(zeile(lehrkraft, "Verbundene Geräte")).toContainText("0 Schüler · 1 Anzeige · 1 Lehrkraft");

  // Aktualisiert sich von selbst, solange das Fenster offen ist.
  const schueler = await geraet();
  await beitreten(schueler, server.adresse, code, "Otter");
  await expect(zeile(lehrkraft, "Verbundene Geräte")).toContainText("1 Schüler");
  await expect(fenster).not.toContainText("Otter");
  await lehrkraft.locator("#stageTitle").click();
  await expect(fenster).toBeHidden();
});

test("Serverstatus warnt bei knappem Speicher und wenn etwas nicht erreichbar ist", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  let antwortet = true;
  await lehrkraft.route("**/api/status", async (route) => {
    if (!antwortet) return route.abort();
    const status = await (await route.fetch()).json();
    status.storage.used = 0.87 * status.storage.max;
    status.hub = { configured: true, loading: false, ok: false, error: "Die Zentrale ist nicht erreichbar.", apps: 0 };
    return route.fulfill({ json: status });
  });
  await lehrkraft.getByRole("button", { name: "Mehr" }).click();
  await lehrkraft.getByRole("menuitem", { name: "Serverstatus" }).click();
  await expect(lehrkraft.locator("#statusLage")).toHaveText("2 Punkte brauchen Aufmerksamkeit");
  await expect(zeile(lehrkraft, "Bilder und Dateien")).toContainText("Fast voll");
  await expect(zeile(lehrkraft, "Zentrale")).toContainText("nicht erreichbar");

  antwortet = false;
  await expect(lehrkraft.locator("#statusLage")).toHaveText("Der Server antwortet nicht");
  await expect(lehrkraft.locator("#statusListe li")).toHaveCount(0);
});
