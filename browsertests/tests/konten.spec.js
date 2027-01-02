import { anmelden, expect, tafelAnlegen, test, vorlagenMenue } from "../hilfen/buehne.js";

const menue = async (seite, name, wo = "board") => {
  await seite.locator(`#${wo}MenuBtn`).click();
  await seite.locator(`#${wo}Menu`).getByRole("menuitem", { name }).click();
};

/** Richtet Konten ein; die Lehrkraft wird Verwaltung. */
async function einrichten(seite, wo) {
  await menue(seite, "Lehrer-Konten", wo);
  const fenster = seite.locator("#kontenPanel");
  await fenster.getByLabel("Dein Name oder Kürzel").fill("Eule");
  await fenster.getByLabel("Neue PIN").fill("eule-123");
  await fenster.getByLabel("PIN wiederholen").fill("eule-123");
  await fenster.getByRole("button", { name: "Konten einrichten" }).click();
  await expect(fenster.locator(".tpl-item")).toHaveText(/Eule.*Verwaltung/);
  return fenster;
}

/** Legt ein Konto an und liefert die Start-PIN. */
async function anlegen(fenster, name) {
  await fenster.getByLabel("Neues Konto").fill(name);
  await fenster.getByRole("button", { name: "Anlegen" }).click();
  await expect(fenster.locator(".konten-startpin")).toContainText(name);
  return fenster.locator(".konten-startpin strong").textContent();
}

async function anmeldenAls(seite, adresse, name, pin) {
  await seite.goto(`${adresse}/lehrkraft`);
  await seite.getByLabel("Name oder Kürzel").fill(name);
  await seite.locator("#pin").fill(pin);
  await seite.locator("#loginForm").getByRole("button").click();
}

async function eigenePin(seite, pin) {
  const form = seite.locator("#startPinForm");
  await form.getByLabel("Neue PIN").fill(pin);
  await form.getByLabel("PIN wiederholen").fill(pin);
  await form.getByRole("button", { name: "Speichern und weiter" }).click();
}

test("Konten einrichten: eigene PIN, eigene Tafeln, Vorlagen freigeben", async ({ server, geraet }) => {
  const eule = await geraet();
  const code = await tafelAnlegen(eule, server.adresse);
  const kollege = await geraet();
  await tafelAnlegen(kollege, server.adresse);

  const fenster = await einrichten(eule);
  // Wer noch mit der gemeinsamen PIN angemeldet war, braucht jetzt ein Konto.
  await expect(kollege.locator("#login")).toBeVisible();
  await expect(kollege.getByLabel("Name oder Kürzel")).toBeVisible();
  const startPin = await anlegen(fenster, "Fuchs");
  await fenster.getByRole("button", { name: "Schließen" }).click();

  const fuchs = await geraet();
  await anmeldenAls(fuchs, server.adresse, "fuchs", startPin);
  await expect(fuchs.getByRole("heading", { name: "Eigene PIN festlegen" })).toBeVisible();
  await fuchs.reload();
  await eigenePin(fuchs, "fuchs-123");
  await expect(fuchs.locator("#rooms")).toBeVisible();
  await expect(fuchs.getByRole("heading", { name: "Meine Tafeln" })).toBeVisible();
  await expect(fuchs.locator("#startMenuBtn")).toHaveText("Fuchs ▾");
  await expect(fuchs.locator("#roomList button")).toHaveCount(0);

  // Auch mit dem Raumcode lässt sich die fremde Tafel nicht öffnen.
  await fuchs.locator("#codeInput").fill(code);
  await fuchs.locator("#codeForm").getByRole("button", { name: "Öffnen" }).click();
  await expect(fuchs.locator("#error")).toContainText("Diese Tafel gibt es nicht");
  await expect(fuchs.locator("#rooms")).toBeVisible();

  await fuchs.locator("#newBoard").click();
  await expect(fuchs.locator("#roomCode")).toHaveText(/-/);
  await fuchs.locator("#boardMenuBtn").click();
  await expect(fuchs.locator("#boardMenu")).toContainText("Angemeldet als Fuchs");
  await expect(fuchs.locator("#schoolBtn")).toBeHidden();
  await expect(fuchs.getByRole("menuitem", { name: "Lehrer-Konten" })).toBeHidden();
  await fuchs.keyboard.press("Escape");

  // Eine Vorlage ist privat, bis sie freigegeben wird.
  const reiter = (seite, name) => seite.locator("#tplTabs").getByRole("button", { name });
  await vorlagenMenue(fuchs, "tplButton");
  await reiter(fuchs, "Eigene").click();
  await fuchs.locator("#tplName").fill("Bruchrechnen");
  await fuchs.locator("#tplSave").getByRole("button", { name: "Speichern" }).click();
  await fuchs.locator("#tplList").getByRole("button", { name: "Bruchrechnen" }).click();
  const eigene = fuchs.locator("#tplChosen");
  const beiEule = eule.locator("#tplList").getByRole("button", { name: "Bruchrechnen" });
  await vorlagenMenue(eule, "tplButton");
  await expect(reiter(eule, "Eigene")).toHaveText("Eigene (0)");
  await eigene.getByRole("button", { name: "Mehr" }).click();
  await eigene.getByRole("button", { name: "Für alle freigeben" }).click();
  await expect(eigene).toContainText("für alle freigegeben");
  await eule.keyboard.press("Escape");
  await vorlagenMenue(eule, "tplButton");
  await reiter(eule, "Eigene").click();
  await beiEule.click();
  const gewaehlt = eule.locator("#tplChosen");
  await expect(gewaehlt).toContainText("von Fuchs");
  await expect(gewaehlt.getByRole("button", { name: /Mehr|Löschen/ })).toHaveCount(0);
  await gewaehlt.getByRole("button", { name: "Laden" }).click();
  await expect(eule.locator("#error")).toContainText("geladen");
});

test("PIN ändern, zurücksetzen und Konto löschen", async ({ server, geraet }) => {
  const eule = await geraet();
  await tafelAnlegen(eule, server.adresse);
  const fenster = await einrichten(eule);
  const startPin = await anlegen(fenster, "Fuchs");
  const fuchs = await geraet();
  await anmeldenAls(fuchs, server.adresse, "Fuchs", startPin);
  await eigenePin(fuchs, "fuchs-123");
  await fuchs.locator("#newBoard").click();

  await menue(fuchs, "Meine PIN ändern");
  const form = fuchs.locator("#pinForm");
  await form.getByLabel("Bisherige PIN").fill("falsch");
  await form.getByLabel("Neue PIN").fill("fuchs-456");
  await form.getByLabel("PIN wiederholen").fill("fuchs-456");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(fuchs.locator("#pinFehler")).toContainText("bisherige PIN ist falsch");
  await form.getByLabel("Bisherige PIN").fill("fuchs-123");
  await form.getByRole("button", { name: "Speichern" }).click();
  await expect(fuchs.locator("#error")).toContainText("geändert");
  await expect(fuchs.locator("#control")).toBeVisible();

  const zeile = fenster.locator(".tpl-item", { hasText: "Fuchs" });
  await zeile.getByRole("button", { name: "PIN zurücksetzen" }).click();
  await zeile.getByRole("button", { name: "Neue Start-PIN" }).click();
  await expect(fenster.locator(".konten-startpin")).toBeVisible();
  const neu = await fenster.locator(".konten-startpin strong").textContent();
  await expect(fuchs.locator("#login")).toBeVisible();
  await anmeldenAls(fuchs, server.adresse, "Fuchs", neu);
  await eigenePin(fuchs, "fuchs-789");
  await expect(fuchs.locator("#roomList button")).toHaveCount(1);
  await fuchs.locator("#roomList button").click();
  await expect(fuchs.locator("#control")).toBeVisible();

  await zeile.getByRole("button", { name: "Löschen" }).click();
  await zeile.getByRole("button", { name: "Konto löschen" }).click();
  await expect(zeile).toHaveCount(0);
  await expect(fuchs.locator("#login")).toBeVisible();
});

test("Konten auf der Seite „Neue Tafel“ einrichten und PIN dort ändern", async ({ server, geraet }) => {
  const eule = await geraet({ viewport: { width: 390, height: 780 } });
  await anmelden(eule, server.adresse);
  await expect(eule.getByRole("heading", { name: "Laufende Tafeln" })).toBeVisible();
  const fenster = await einrichten(eule, "start");
  await fenster.getByRole("button", { name: "Schließen" }).click();
  await expect(eule.getByRole("heading", { name: "Meine Tafeln" })).toBeVisible();
  await menue(eule, "Meine PIN ändern", "start");
  await expect(eule.locator("#pinPanel")).toBeVisible();
  await eule.keyboard.press("Escape");

  // Nach dem Abmelden steht der Name nicht mehr da.
  await eule.locator("#startMenuBtn").click();
  await eule.locator("#logout1").click();
  await expect(eule.locator("#login")).toBeVisible();
  await expect(eule.locator("#startMenuName")).toHaveText("Mehr");
});
