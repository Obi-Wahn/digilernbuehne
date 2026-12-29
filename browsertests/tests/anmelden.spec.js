import { anmelden, expect, tafelAnlegen, test } from "../hilfen/buehne.js";

test("Lehrkraft meldet sich mit der PIN an und wieder ab", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await expect(lehrkraft.getByRole("heading", { name: "Neue Tafel" })).toBeVisible();
  await expect(lehrkraft.locator("#login")).toBeHidden();

  await lehrkraft.getByRole("button", { name: "Mehr" }).click();
  await lehrkraft.getByRole("menuitem", { name: "Abmelden" }).click();
  await expect(lehrkraft.locator("#login")).toBeVisible();
  await lehrkraft.reload();
  await expect(lehrkraft.locator("#login")).toBeVisible();
  await expect(lehrkraft.locator("#rooms")).toBeHidden();
});

test("Falsche PIN wird abgelehnt, nach fünf Versuchen ist gesperrt", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await lehrkraft.goto(`${server.adresse}/lehrkraft`);
  const versuche = async (pin) => {
    const antwort = lehrkraft.waitForResponse("**/api/login");
    await lehrkraft.locator("#pin").fill(pin);
    await lehrkraft.locator("#loginForm").getByRole("button").click();
    await antwort;
  };
  await versuche("0000");
  await expect(lehrkraft.locator("#loginError")).toHaveText("PIN ist falsch");
  await expect(lehrkraft.locator("#rooms")).toBeHidden();

  for (let i = 0; i < 4; i++) await versuche("0000");
  await versuche("4711"); // richtig, aber jetzt gesperrt
  await expect(lehrkraft.locator("#loginError")).toContainText("zu viele Fehlversuche");
  await expect(lehrkraft.locator("#rooms")).toBeHidden();
});

test("Nach dem Neuladen bleibt die Lehrkraft in ihrer Tafel", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  await lehrkraft.reload();
  await expect(lehrkraft.locator("#control")).toBeVisible();
  await expect(lehrkraft.locator("#roomCode")).toHaveText(code);
});
