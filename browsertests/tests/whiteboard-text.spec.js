// Text im Whiteboard: antippen, tippen (Tafel live), ändern, verschieben, Farbe, Größe.
import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

/** Merkt sich die Striche, die ein Gerät vom Server bekommt. */
function mithoeren(seite) {
  const stand = new Map();
  let gezeigt = ""; // gezeigte Seite; Nachrichten für andere gelten nicht
  seite.on("websocket", (ws) => ws.on("framereceived", ({ payload }) => {
    const m = JSON.parse(payload);
    if (m.type !== "live") return;
    const d = m.data;
    if (d.op === "all") gezeigt = d.page;
    else if (d.page !== gezeigt) return;
    if (d.op === "all") stand.clear(), d.strokes.forEach((s) => stand.set(s.id, s));
    if (d.op === "text") d.stroke ? stand.set(d.id, d.stroke) : stand.delete(d.id);
    if (d.op === "begin") stand.set(d.stroke.id, d.stroke);
    if (d.op === "remove") d.ids.forEach((id) => stand.delete(id));
    if (d.op === "add") d.items.forEach((i) => stand.set(i.stroke.id, i.stroke));
    if (d.op === "move") d.items.forEach((i) => Object.assign(stand.get(i.id), { lage: [i.x, i.y] }));
  }));
  return {
    texte: () => [...stand.values()].filter((s) => s.kind === "text").map((s) => s.text),
    erster: () => [...stand.values()].find((s) => s.kind === "text"),
  };
}

async function aufbau(server, geraet, optionen = { viewport: { width: 1427, height: 800 } }, adresse = server.adresse) {
  const lehrkraft = await geraet(optionen);
  const code = await tafelAnlegen(lehrkraft, adresse);
  const tafel = await geraet({ viewport: { width: 1280, height: 720 } });
  const live = mithoeren(tafel);
  await tafelOeffnen(tafel, server.adresse, code);
  await (await werkzeugOeffnen(lehrkraft, "whiteboard")).getByRole("button", { name: "Große Ansicht" }).click();
  const gross = lehrkraft.getByRole("dialog", { name: "Whiteboard, große Ansicht" });
  const flaeche = gross.locator(".wb-lk-flaeche");
  const tipp = async (x, y) => {
    const f = await flaeche.boundingBox();
    await lehrkraft.mouse.click(f.x + x * f.width, f.y + y * f.height);
  };
  return { lehrkraft, tafel, live, gross, flaeche, tipp, code, feld: gross.getByLabel("Text auf dem Whiteboard"), knopf: (name) => gross.getByRole("button", { name, exact: true }) };
}
const TEXT = "Text tippen: Stelle antippen und schreiben";
const MARKIEREN = "Markieren und verschieben: umkreisen oder antippen, dann ziehen";

test("Text tippen: Tafel schreibt live mit, Tipp daneben beendet, ein Rückgängig-Schritt", async ({ server, geraet }) => {
  const { lehrkraft, live, tipp, feld, knopf } = await aufbau(server, geraet);
  await knopf(TEXT).click();
  await tipp(0.2, 0.2);
  await expect(feld).toBeFocused();
  await lehrkraft.keyboard.type("Hallo");
  // Noch nicht fertig, aber auf der Tafel schon zu sehen.
  await expect.poll(live.texte).toEqual(["Hallo"]);
  await lehrkraft.keyboard.press("Enter");
  await lehrkraft.keyboard.type("Welt");
  await tipp(0.8, 0.8);
  await expect(feld).toHaveCount(0);
  await expect.poll(live.texte).toEqual(["Hallo\nWelt"]);
  expect(live.erster().lines).toEqual(["Hallo", "Welt"]);

  // Auf den Text tippen: weiterschreiben. Escape verwirft das.
  await tipp(0.21, 0.2);
  await expect(feld).toHaveValue("Hallo\nWelt");
  await lehrkraft.keyboard.type("!!");
  await expect.poll(live.texte).toEqual(["Hallo\nWelt!!"]);
  await lehrkraft.keyboard.press("Escape");
  await expect.poll(live.texte).toEqual(["Hallo\nWelt"]);
  await expect(knopf("Fertig")).toBeVisible(); // Escape schließt nur das Feld

  await knopf("Rückgängig").click();
  await expect.poll(live.texte).toEqual([]);
  await knopf("Wiederholen").click();
  await expect.poll(live.texte).toEqual(["Hallo\nWelt"]);

  // Ohne Text bleibt nichts zurück.
  await tipp(0.6, 0.6);
  await expect(feld).toBeFocused();
  await knopf("Stift").click();
  await expect(feld).toHaveCount(0);
  expect(live.texte()).toEqual(["Hallo\nWelt"]);
});

test("Text markieren: verschieben, größer ziehen, umfärben, ändern, radieren", async ({ server, geraet }) => {
  const { lehrkraft, live, flaeche, tipp, feld, gross, knopf } = await aufbau(server, geraet);
  await knopf(TEXT).click();
  await tipp(0.2, 0.3);
  await lehrkraft.keyboard.type("Dreieck");
  await knopf("Text fertig").click();
  await expect.poll(() => live.erster()?.text).toBe("Dreieck");
  const alt = structuredClone(live.erster());

  await knopf(MARKIEREN).click();
  await tipp(0.22, 0.3);
  await expect(knopf("Text ändern")).toBeVisible();
  await knopf("Rot").click();
  await expect.poll(() => live.erster().color).toBe("rot");

  const f = await flaeche.boundingBox();
  const e = f.width / 10000;
  const ziehen = async (x0, y0, x1, y1) => {
    await lehrkraft.mouse.move(f.x + x0 * e, f.y + y0 * e);
    await lehrkraft.mouse.down();
    await lehrkraft.mouse.move(f.x + x1 * e, f.y + y1 * e, { steps: 5 });
    await lehrkraft.mouse.up();
  };
  const [x, y, , x1, y1] = alt.pts;
  await ziehen(x1, y1, x1 + (x1 - x), y1 + (y1 - y)); // Griff: doppelt so groß
  await expect.poll(() => Math.abs(live.erster().size - 2 * alt.size)).toBeLessThan(20);
  await ziehen(x + 200, y + 200, x + 1200, y + 700);
  await expect.poll(() => live.erster().lage?.map((v, i) => Math.abs(v - [x + 1000, y + 500][i]) < 20)).toEqual([true, true]);

  await knopf("Text ändern").click();
  await expect(feld).toHaveValue("Dreieck");
  await lehrkraft.keyboard.type("e");
  await gross.getByRole("button", { name: "Text fertig" }).click();
  await expect.poll(live.texte).toEqual(["Dreiecke"]);
  await expect(knopf("Text ändern")).toBeVisible();

  await knopf("Radierer (löscht ganze Striche)").click();
  await lehrkraft.mouse.click(f.x + (x + 1300) * e, f.y + (y + 900) * e);
  await expect.poll(live.texte).toEqual([]);
  await knopf("Rückgängig").click();
  await expect.poll(live.texte).toEqual(["Dreiecke"]);
});

test("Langer Text bricht am Rand um, die Leiste bleibt auch mit Seiten einzeilig, neue Geräte sehen ihn", async ({ server, geraet }) => {
  const { lehrkraft, live, tipp, gross, flaeche, knopf, code } = await aufbau(server, geraet);
  await knopf("Tafel füllen").click();
  await knopf("Neue Seite").click();
  await expect(knopf("Seite löschen")).toBeVisible();
  await expect.poll(async () => (await gross.locator(".wb-leiste").boundingBox()).height).toBeLessThan(60);
  await knopf(TEXT).click();
  await tipp(0.5, 0.95);
  const satz = "Bitte lest den Text auf Seite zwölf und schreibt drei Fragen dazu in euer Heft.";
  await lehrkraft.keyboard.insertText(satz);
  await expect.poll(live.texte).toEqual([satz]);
  const t = live.erster();
  expect(t.lines.length).toBeGreaterThan(1);
  expect(t.lines.join(" ")).toBe(satz);
  expect(t.pts[3]).toBeLessThanOrEqual(10000);
  const f = await flaeche.boundingBox();
  expect(t.pts[4]).toBeLessThanOrEqual(Math.ceil((10000 * f.height) / f.width)); // wächst nach oben
  // Umblättern übernimmt den Text auf seiner Seite.
  await knopf("Vorige Seite").click();
  await expect.poll(live.texte).toEqual([]);
  await knopf("Nächste Seite").click();
  await expect.poll(live.texte).toEqual([satz]);

  const schueler = await geraet({ viewport: { width: 390, height: 760 } });
  const bekommt = mithoeren(schueler);
  await beitreten(schueler, server.adresse, code, "Hugo Hase");
  await expect.poll(bekommt.texte).toEqual([satz]);
});

test("Tablet: Die Bildschirmtastatur schiebt nur die Fläche hoch", async ({ server, geraet }) => {
  const { lehrkraft, live, gross, flaeche, feld, knopf } = await aufbau(server, geraet, { viewport: { width: 1180, height: 820 }, hasTouch: true });
  await knopf(TEXT).tap();
  const f = await flaeche.boundingBox();
  const leiste = await gross.locator(".wb-leiste").boundingBox();
  await lehrkraft.touchscreen.tap(f.x + 300, f.y + f.height - 40);
  await expect(feld).toBeFocused();
  // Die Tastatur gibt es im Test nicht, sie macht aber nur die sichtbare Höhe kleiner.
  await lehrkraft.evaluate(() => {
    Object.defineProperty(window.visualViewport, "height", { configurable: true, get: () => 480 });
    window.visualViewport.dispatchEvent(new Event("resize"));
  });
  await expect.poll(async () => (await feld.boundingBox()).y + 30).toBeLessThan(480);
  expect(await gross.locator(".wb-leiste").boundingBox()).toEqual(leiste);
  await lehrkraft.keyboard.type("unten");
  await knopf("Text fertig").tap();
  await expect.poll(live.texte).toEqual(["unten"]);
  expect(await flaeche.boundingBox()).toEqual(f);
});

test("Verbindung weg: offener und gerade fertiger Text kommen nach dem Verbinden an", async ({ server, leitung, geraet }) => {
  const { lehrkraft, live, tipp, feld, knopf } = await aufbau(server, geraet, undefined, leitung.adresse);
  await knopf(TEXT).click();
  await tipp(0.2, 0.2);
  await lehrkraft.keyboard.type("eins");
  await expect.poll(live.texte).toEqual(["eins"]);
  const zu = lehrkraft.evaluate(() => new Promise((weiter) => window.addEventListener("dlb-verbunden", weiter, { once: true })));
  leitung.trenne();
  await lehrkraft.waitForTimeout(300);
  await lehrkraft.keyboard.type(" zwei");
  await tipp(0.8, 0.8);
  await expect(feld).toHaveCount(0);
  await tipp(0.2, 0.6);
  await lehrkraft.keyboard.type("drei");
  leitung.verbinde();
  await zu;
  await expect.poll(live.texte).toEqual(["eins zwei", "drei"]);
  await expect(feld).toHaveValue("drei");
});
