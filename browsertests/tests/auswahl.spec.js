import { anmelden, expect, tafelAnlegen, test } from "../hilfen/buehne.js";
import { PIN } from "../hilfen/server.js";

test("Neue Tafel: wartende Anzeige antippen, danach steht sie unter „Laufende Tafeln“", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await expect(lehrkraft.locator("#displayNone")).toContainText("Gerade wartet keine Anzeige");
  await expect(lehrkraft.locator("#roomList")).toContainText("Noch keine Tafel geöffnet");

  const tafel = await geraet();
  await tafel.goto(`${server.adresse}/tafel`);
  const anzeige = lehrkraft.locator("#displayList").getByRole("button", { name: /^Neue Tafel auf Anzeige/ });
  await expect(anzeige).toHaveCount(1);
  await expect(lehrkraft.locator("#displayNone")).toBeHidden();

  // Das regelmäßige Nachfragen nimmt den Tastaturfokus nicht weg.
  await anzeige.focus();
  await lehrkraft.waitForResponse("**/api/displays");
  await lehrkraft.waitForResponse("**/api/displays");
  await expect(anzeige).toBeFocused();
  await lehrkraft.keyboard.press("Enter");
  await expect(lehrkraft.locator("#roomCode")).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  const code = await lehrkraft.locator("#roomCode").textContent();
  await expect(tafel.locator("#footerCode")).toHaveText(code);

  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#switchRoom").click();
  await lehrkraft.locator("#roomList").getByRole("button", { name: code }).click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(code);
});

for (const [name, width, height] of [["Handy", 360, 740], ["Tablet hoch", 768, 1024], ["Tablet quer", 1024, 768], ["Laptop", 1366, 768], ["großer Bildschirm", 1920, 1080]]) {
  test(`Neue Tafel passt auf den Bildschirm: ${name}`, async ({ server, geraet }) => {
    const lehrkraft = await geraet({ viewport: { width, height } });
    await tafelAnlegen(lehrkraft, server.adresse);
    await (await geraet()).goto(`${server.adresse}/tafel`);
    await lehrkraft.locator("#boardMenuBtn").click();
    await lehrkraft.locator("#switchRoom").click();
    await expect(lehrkraft.locator("#displayList button")).toHaveCount(1);
    await expect(lehrkraft.locator("#roomList button")).toHaveCount(1);
    await expect(lehrkraft.locator("#startTemplate")).toBeVisible();
    const mass = await lehrkraft.evaluate(() => {
      const d = document.documentElement;
      return { breiter: d.scrollWidth - d.clientWidth, hoeher: d.scrollHeight - d.clientHeight };
    });
    expect(mass.breiter).toBeLessThanOrEqual(0);
    if (width > 700) expect(mass.hoeher).toBeLessThanOrEqual(0); // ohne Scrollen
  });
}

test("Demo-Tafel von der Startseite: nach der PIN startet genau eine", async ({ server, geraet }) => {
  const seite = await geraet();
  await seite.goto(server.adresse);
  await seite.getByRole("link", { name: "Demo-Tafel starten" }).click();
  await seite.locator("#pin").fill(PIN);
  await seite.locator("#loginForm").getByRole("button").click();
  await expect(seite.locator("#demoPill")).toBeVisible();
  const code = await seite.locator("#roomCode").textContent();
  await seite.reload();
  await expect(seite.locator("#roomCode")).toHaveText(code);
  await seite.locator("#boardMenuBtn").click();
  await expect(seite.locator("#demoBtn")).toBeHidden(); // läuft ja schon
  await seite.locator("#switchRoom").click();
  await expect(seite.locator("#roomList button")).toHaveCount(1);
});

test("Demo-Tafel aus dem Menü: die eigene Tafel läuft weiter", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.getByRole("menuitem", { name: "Demo-Tafel starten" }).click();
  await expect(lehrkraft.locator("#demoPill")).toBeVisible();
  await expect(lehrkraft.locator("#roomCode")).not.toHaveText(code);
  await lehrkraft.locator("#boardMenuBtn").click();
  await lehrkraft.locator("#switchRoom").click();
  await expect(lehrkraft.locator("#roomList button")).toHaveCount(2);
  await lehrkraft.locator("#roomList").getByRole("button", { name: code }).click();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(code);
  await expect(lehrkraft.locator("#demoPill")).toBeHidden();
});
