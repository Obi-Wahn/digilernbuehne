// Bereich „Klasse“ unter der Bühne: nur bei genug Platz und zuerst ohne Namen.
import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

test("Klasse unter der Bühne: erst Zahlen, dann Namen, mitteilen und ziehen", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1440, height: 960 } });
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  // Breites, flaches Fenster auf der Tafel: Unter der Bühne bleibt Platz.
  const tafel = await geraet({ viewport: { width: 1280, height: 590 } });
  await tafelOeffnen(tafel, server.adresse, code);
  const unten = lehrkraft.getByRole("region", { name: "Klasse im Überblick" });
  await expect(unten).toBeVisible();
  await expect(unten.getByRole("button", { name: "Senden" })).toBeDisabled();

  const otter = await geraet();
  await beitreten(otter, server.adresse, code, "Otter");
  const igel = await geraet();
  await beitreten(igel, server.adresse, code, "Igel");
  await expect(unten).toContainText("2 verbunden");
  await expect(unten.getByRole("button", { name: "Namen zeigen" })).toBeHidden();
  await unten.getByRole("button", { name: "Einschalten" }).click();
  await otter.getByRole("button", { name: "Ich brauche Hilfe" }).click();
  await igel.getByRole("button", { name: "Ich bin fertig" }).click();
  await expect(unten).toContainText("1braucht Hilfegerade gemeldet");
  await expect(unten).toContainText("1von 2 fertig");
  await expect(unten).not.toContainText(/Otter|Igel/);

  // Ein Knopf für beide Seiten. Wer erst Hilfe braucht und dann fertig ist, wechselt die Seite.
  await unten.getByRole("button", { name: "Namen zeigen" }).click();
  const [hilfe, fertig] = [unten.locator(".ku-seiten > div").first(), unten.locator(".ku-seiten > div").last()];
  await expect(hilfe).toContainText("Otter");
  await expect(fertig).toContainText("Igel");
  await igel.getByRole("button", { name: "Ich brauche Hilfe" }).click();
  await expect(hilfe).toContainText("Igel");
  await expect(fertig).not.toContainText("Igel");
  await igel.getByRole("button", { name: "Ich bin fertig" }).click();
  await expect(fertig).toContainText("Igel");
  await expect(hilfe).not.toContainText("Igel");
  await unten.getByRole("button", { name: "Otter: erledigt" }).click();
  await expect(unten).toContainText("0brauchen Hilfe");
  await expect(unten).not.toContainText("Otter");
  await unten.getByRole("button", { name: "Namen ausblenden" }).click();
  await expect(unten).not.toContainText("Igel");

  // Ein hier gezogener Name steht gleich da, nach dem Neuladen nicht mehr.
  await unten.getByRole("button", { name: "Namen ziehen" }).click();
  await expect(unten).toContainText(/Otter|Igel/);
  await unten.getByRole("textbox", { name: "Mitteilung an alle" }).fill("Noch fünf Minuten");
  await unten.getByRole("button", { name: "Senden" }).click();
  await expect(otter.getByText("Noch fünf Minuten").first()).toBeVisible();
  await expect(unten.getByRole("textbox")).toHaveValue("");
  await lehrkraft.reload();
  await expect(unten).toContainText("2 verbunden");
  await expect(unten).not.toContainText(/Otter|Igel/);

  // Der Tipp zum Vollbild kommt nur, bis man ihn wegklickt.
  await unten.getByRole("button", { name: "Verstanden" }).click();
  await lehrkraft.reload();
  await expect(unten).toBeVisible();
  await expect(unten.getByRole("button", { name: "Verstanden" })).toBeHidden();
});

test("Klasse unter der Bühne weicht, wenn der Platz fehlt, aber nicht beim Tippen", async ({ server, geraet }) => {
  const lehrkraft = await geraet({ viewport: { width: 1440, height: 960 } });
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const tafel = await geraet({ viewport: { width: 1280, height: 590 } });
  await tafelOeffnen(tafel, server.adresse, code);
  const unten = lehrkraft.getByRole("region", { name: "Klasse im Überblick" });
  const buehne = lehrkraft.locator("#stage");
  await expect(unten).toBeVisible();

  // Die Bühne bleibt gleich groß, auch mit offenem Werkzeugfenster.
  const vorher = await buehne.boundingBox();
  await werkzeugOeffnen(lehrkraft, "timer");
  expect(await buehne.boundingBox()).toEqual(vorher);
  await expect(unten).toBeVisible();
  await lehrkraft.keyboard.press("Escape");

  // Bildschirmtastatur: Das Fenster wird niedriger, das Feld bleibt stehen.
  const feld = unten.getByRole("textbox");
  await feld.fill("Bitte");
  await lehrkraft.setViewportSize({ width: 1440, height: 700 });
  await expect(feld).toBeFocused();
  await expect(unten).toBeVisible();
  await feld.blur();
  await expect(unten).toBeHidden();
  await lehrkraft.setViewportSize({ width: 1440, height: 960 });
  await expect(feld).toHaveValue("Bitte");
});
