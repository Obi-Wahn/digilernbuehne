import { readFile } from "node:fs/promises";
import { beitreten, expect, tafelAnlegen, tafelOeffnen, test, werkzeugOeffnen } from "../hilfen/buehne.js";

const NAMEN = "Ameise, Biene, Dachs, Eule, Fuchs, Igel";

/** Lehrkraft mit dem Werkzeug auf der Tafel, offener großer Ansicht und einer Vorlage mit Namen. */
async function plan(server, geraet, { vorlage = "reihen", namen = NAMEN } = {}) {
  const lehrkraft = await geraet();
  const code = await tafelAnlegen(lehrkraft, server.adresse);
  const fenster = await werkzeugOeffnen(lehrkraft, "sitzplan");
  await lehrkraft.locator(".auf-tafel").click();
  await fenster.getByRole("button", { name: "Plan bearbeiten" }).click();
  const gross = lehrkraft.getByRole("dialog", { name: "Sitzplan bearbeiten" });
  await gross.getByLabel("Name ergänzen").fill(namen);
  await gross.getByLabel("Name ergänzen").press("Enter");
  await expect(gross.getByRole("heading", { name: /^Ohne Platz/ })).toHaveText(`Ohne Platz (${namen.split(",").length})`);
  await gross.getByRole("button", { name: "Vorlage …" }).click();
  await lehrkraft.locator(`[data-vorlage="${vorlage}"]`).click();
  if (vorlage !== "leer") await expect(gross.locator("[data-platz]").first()).toBeVisible();
  return { lehrkraft, code, fenster, gross };
}

const zufall = async (gross, art) => {
  await gross.getByRole("button", { name: "Zufällig setzen" }).click();
  await gross.getByRole("button", { name: art }).click();
};
/** Namen auf allen Plätzen, in der Reihenfolge der Tische. */
const plaetze = (gross) => gross.locator("[data-platz]").evaluateAll((els) => els.map((el) => el.querySelector(".sp-name")?.textContent ?? ""));

test("Plan mit Vorlage und Zufall, Tafel zeigt Vornamen, Schülergerät nur den eigenen Platz", async ({ server, geraet }) => {
  const { lehrkraft, code, gross } = await plan(server, geraet, { namen: "Mila Marder, Mila Otter, Eule" });
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const kind = await geraet();
  await beitreten(kind, server.adresse, code, "Dachs");
  await expect(gross.getByRole("button", { name: "Dachs", exact: true })).toBeVisible();
  await zufall(gross, "Nur freie Plätze füllen");

  const aufTafel = tafel.locator('[data-tool="sitzplan"] .sp-plan');
  await expect(aufTafel).toContainText("Mila M.");
  await expect(aufTafel).toContainText("Dachs");
  await expect(aufTafel).toContainText("Fensterseite");
  await expect(aufTafel).not.toContainText("Marder");
  const beimKind = kind.locator('[data-tool="sitzplan"]');
  await expect(beimKind).toContainText("Dein Platz");
  await expect(beimKind.locator(".ich")).toHaveCount(1);
  await expect(beimKind).not.toContainText("Mila");

  // Raum: Seiten tauschen gilt überall, das Menü bleibt dabei offen.
  await gross.getByRole("button", { name: "Raum" }).click();
  await gross.getByRole("button", { name: "Seiten tauschen" }).click();
  await expect(aufTafel.locator(".sp-seite-text").first()).toHaveText("Türseite");
  await expect(gross.getByRole("button", { name: "Seiten tauschen" })).toBeVisible();

  // Verbindung weg: Der Platz bleibt, „fehlt“ sagt nur die Lehrkraft.
  await kind.context().close();
  const platz = gross.getByRole("button", { name: /^Platz: Dachs/ });
  await expect(platz).toHaveAccessibleName("Platz: Dachs, offline");
  await platz.click();
  await gross.getByRole("button", { name: "Fehlt heute" }).click();
  await expect(platz).toHaveAccessibleName("Platz: Dachs, fehlt");

  // Escape schließt erst das Menü, dann die große Ansicht, nicht das Fenster.
  await lehrkraft.keyboard.press("Escape");
  await expect(gross).toBeHidden();
  await expect(lehrkraft.locator('#toolPanelBody [data-tool="sitzplan"]')).toBeVisible();
});

test("Lehrkraft sieht den Plan vom Pult aus, Tafel und Schülergerät aus Sicht der Klasse", async ({ server, geraet }) => {
  const { lehrkraft, code, fenster, gross } = await plan(server, geraet);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const kind = await geraet();
  await beitreten(kind, server.adresse, code, "Otter");

  // Liegt die Tafel im gezeichneten Plan oben oder unten?
  // Suchen und Messen in einem Schritt, denn der Plan kann gerade neu gezeichnet werden.
  const vorn = async (bereich) => {
    await expect(bereich.locator(".sp-plan")).toBeVisible();
    return bereich.evaluate(lageVorn);
  };
  const lageVorn = (el) => {
    const svg = el.querySelector(".sp-plan");
    const balken = svg.querySelector(".sp-vorn").getBoundingClientRect();
    const ganz = svg.getBoundingClientRect();
    return balken.top + balken.height / 2 < ganz.top + ganz.height / 2 ? "oben" : "unten";
  };
  const gerade = () => Promise.all([tafel, kind].map((g) => vorn(g.locator('[data-tool="sitzplan"]'))));
  await expect(gross.getByRole("button", { name: "vom Pult" })).toHaveAttribute("aria-pressed", "true");
  expect(await vorn(gross)).toBe("unten");
  expect(await vorn(fenster.locator(".sp-vorschau"))).toBe("unten");
  await expect(fenster).toContainText("Sicht vom Pult");
  // Das Schülergerät ist gerade erst beigetreten und zeichnet den Plan vielleicht noch.
  await expect.poll(gerade).toEqual(["oben", "oben"]);

  // Umschalten gilt auch für die Vorschau im Fenster, sonst nirgends.
  await gross.getByRole("button", { name: "Sicht der Klasse" }).click();
  expect(await vorn(gross)).toBe("oben");
  expect(await vorn(fenster.locator(".sp-vorschau"))).toBe("oben");
  await expect(fenster).toContainText("Sicht der Klasse");
  expect(await gerade()).toEqual(["oben", "oben"]);
  await expect(lehrkraft.locator("#error")).toBeHidden();
});

test("Setzen durch Antippen, Ziehen und Tastatur, Festhalten beim Mischen", async ({ server, geraet }) => {
  const { lehrkraft, gross } = await plan(server, geraet);
  const platz = gross.locator("[data-platz]");
  await gross.getByRole("button", { name: "Ameise", exact: true }).click();
  await platz.nth(0).click();
  await expect.poll(() => plaetze(gross)).toEqual(["Ameise", "", "", "", "", ""]);

  // Ziehen: aus der Liste auf einen Platz, dann tauschen.
  const ziehe = async (von, nach) => {
    await von.hover();
    await lehrkraft.mouse.down();
    await nach.hover();
    await lehrkraft.mouse.up();
  };
  await ziehe(gross.getByRole("button", { name: "Biene", exact: true }), platz.nth(1));
  await expect.poll(() => plaetze(gross)).toEqual(["Ameise", "Biene", "", "", "", ""]);
  await ziehe(platz.nth(0), platz.nth(1));
  await expect.poll(() => plaetze(gross)).toEqual(["Biene", "Ameise", "", "", "", ""]);

  // Nur mit der Tastatur.
  await gross.getByRole("button", { name: "Dachs", exact: true }).focus();
  await lehrkraft.keyboard.press("Enter");
  await platz.nth(2).focus();
  await lehrkraft.keyboard.press("Enter");
  await expect.poll(() => plaetze(gross)).toEqual(["Biene", "Ameise", "Dachs", "", "", ""]);

  await platz.nth(2).click();
  await gross.getByRole("button", { name: "Festhalten", exact: true }).click();
  await expect(platz.nth(2)).toHaveAccessibleName("Platz: Dachs, festgehalten");
  await platz.nth(3).click();
  await gross.getByRole("button", { name: "Platz freihalten" }).click();
  await expect(platz.nth(3)).toHaveAccessibleName("Platz: freigehalten");
  await zufall(gross, "Alle neu mischen");
  await expect.poll(async () => (await plaetze(gross)).filter(Boolean).length).toBe(5);
  const danach = await plaetze(gross);
  expect(danach[2]).toBe("Dachs");
  expect(danach[3]).toBe("");
  await expect(gross.getByRole("heading", { name: "Ohne Platz (1)" })).toBeVisible();

  await gross.getByRole("button", { name: "Rückgängig" }).click();
  await expect.poll(() => plaetze(gross)).toEqual(["Biene", "Ameise", "Dachs", "", "", ""]);
});

for (const hasTouch of [false, true]) {
  test(`Nach dem Aufstellen der Tische lassen sich gleich Namen setzen (${hasTouch ? "Finger" : "Maus"})`, async ({ server, geraet }) => {
    const lehrkraft = await geraet({ hasTouch });
    await tafelAnlegen(lehrkraft, server.adresse);
    const fenster = await werkzeugOeffnen(lehrkraft, "sitzplan");
    await fenster.getByRole("button", { name: "Plan bearbeiten" }).click();
    const gross = lehrkraft.getByRole("dialog", { name: "Sitzplan bearbeiten" });
    await gross.getByLabel("Name ergänzen").fill("Ameise, Biene");
    await gross.getByLabel("Name ergänzen").press("Enter");
    const name = (n) => gross.getByRole("button", { name: n, exact: true });
    const platz = gross.locator("[data-platz]");
    const tippe = (ziel) => (hasTouch ? ziel.tap() : ziel.click());

    await gross.getByRole("button", { name: "+ Zweiertisch" }).click();
    await expect(name("Tische")).toHaveAttribute("aria-pressed", "true");
    await expect(gross.locator("[data-tisch]")).toHaveCount(1);
    await tippe(name("Ameise"));
    await expect(name("Namen")).toHaveAttribute("aria-pressed", "true");
    await tippe(platz.nth(0));
    await expect.poll(() => plaetze(gross)).toEqual(["Ameise", ""]);

    // Ziehen schaltet ebenso um, auch mitten in der Bewegung.
    await name("Tische").click();
    const mitte = async (ziel) => {
      const b = await ziel.boundingBox();
      return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
    };
    const von = await mitte(name("Biene"));
    const tisch = await gross.locator("[data-tisch]").boundingBox();
    // Vom Pult aus liegt der zweite Platz links.
    const nach = { x: tisch.x + tisch.width / 4, y: tisch.y + tisch.height / 2 };
    const wege = Array.from({ length: 8 }, (_, i) => ({ x: von.x + ((nach.x - von.x) * (i + 1)) / 8, y: von.y + ((nach.y - von.y) * (i + 1)) / 8 }));
    if (hasTouch) {
      const cdp = await lehrkraft.context().newCDPSession(lehrkraft);
      const finger = (type, touchPoints) => cdp.send("Input.dispatchTouchEvent", { type, touchPoints });
      await finger("touchStart", [von]);
      for (const p of wege) await finger("touchMove", [p]);
      await finger("touchEnd", []);
    } else {
      await lehrkraft.mouse.move(von.x, von.y);
      await lehrkraft.mouse.down();
      for (const p of wege) await lehrkraft.mouse.move(p.x, p.y);
      await lehrkraft.mouse.up();
    }
    await expect.poll(() => plaetze(gross)).toEqual(["Ameise", "Biene"]);
  });
}

test("Tische verschieben, drehen, dazustellen und löschen", async ({ server, geraet }) => {
  const { lehrkraft, gross } = await plan(server, geraet);
  await zufall(gross, "Nur freie Plätze füllen");
  await gross.getByRole("button", { name: "+ Einzeltisch" }).click();
  const tische = gross.locator("[data-tisch]");
  await expect(tische).toHaveCount(4);
  const lage = (i) => tische.nth(i).getAttribute("transform");

  const vorher = await lage(3);
  await tische.nth(3).hover();
  await lehrkraft.mouse.down();
  const box = await tische.nth(3).boundingBox();
  await lehrkraft.mouse.move(box.x + box.width / 2 + 60, box.y + box.height / 2 + 200, { steps: 4 });
  await lehrkraft.mouse.up();
  await expect.poll(() => lage(3)).not.toBe(vorher);
  const gezogen = await lage(3);
  await tische.nth(3).focus();
  await lehrkraft.keyboard.press("ArrowDown");
  await expect.poll(() => lage(3)).not.toBe(gezogen);
  await expect(tische.nth(3)).toBeFocused();

  await lehrkraft.keyboard.press("Enter");
  await gross.getByRole("button", { name: "Drehen" }).click();
  await expect.poll(() => lage(3)).toContain("rotate(45)");

  await tische.nth(0).click();
  await gross.getByRole("button", { name: "Löschen" }).click();
  await expect(gross.locator(".sp-toast")).toContainText("unter „Ohne Platz“");
  await expect(gross.getByRole("heading", { name: "Ohne Platz (2)" })).toBeVisible();
  await gross.locator(".sp-toast").getByRole("button", { name: "Rückgängig" }).click();
  await expect(tische).toHaveCount(4);
  await expect(gross.getByRole("heading", { name: "Ohne Platz (0)" })).toBeVisible();

  // Andere Vorlage: erst die Vorschau, dann behalten alle einen Platz.
  await gross.getByRole("button", { name: "Vorlage …" }).click();
  await lehrkraft.locator('[data-vorlage="u-innentische"]').click();
  const frage = lehrkraft.getByRole("dialog", { name: /U mit Innentischen/ });
  await expect(frage).toContainText("Alle behalten einen Platz");
  await frage.getByRole("button", { name: "Übernehmen" }).click();
  await gross.getByRole("button", { name: "Namen", exact: true }).click();
  await expect.poll(async () => (await plaetze(gross)).filter(Boolean).length).toBe(6);
});

test("Raster: Tische rasten ein, zu sehen nur beim Verschieben", async ({ server, geraet }) => {
  const { lehrkraft, code, gross } = await plan(server, geraet, { vorlage: "leer", namen: "Ameise" });
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, code);
  const raster = gross.getByRole("button", { name: "Raster", exact: true });
  const linien = gross.locator(".sp-raster");
  const tische = gross.locator("[data-tisch]");
  await gross.getByRole("button", { name: "+ Zweiertisch" }).click();
  await expect(tische).toHaveCount(1);
  await gross.getByRole("button", { name: "+ Zweiertisch" }).click();
  await expect(tische).toHaveCount(2);
  await expect(linien).toHaveCount(0);
  await raster.click();
  await expect(raster).toHaveAttribute("aria-pressed", "true");
  await expect(linien).toHaveCount(1);

  // Ungefähr nebeneinander abgelegt, stehen die Tische genau bündig.
  // Suchen und Messen in einem Schritt, denn der Plan kann gerade neu gezeichnet werden.
  const mitte = (i) => gross.evaluate((el, n) => {
    const b = el.querySelectorAll("[data-tisch] .sp-platte")[n].getBoundingClientRect();
    return { x: b.x + b.width / 2, y: b.y + b.height / 2, b: b.width };
  }, i);
  const ziehe = async (i, x, y) => {
    const m = await mitte(i);
    await lehrkraft.mouse.move(m.x, m.y);
    await lehrkraft.mouse.down();
    await lehrkraft.mouse.move(x, y, { steps: 4 });
    await lehrkraft.mouse.up();
  };
  const flaeche = await gross.locator(".sp-plan").boundingBox();
  await ziehe(0, flaeche.x + flaeche.width / 2, flaeche.y + flaeche.height / 2);
  const a = await mitte(0);
  await ziehe(1, a.x + a.b + 7, a.y - 6);
  const abstand = async () => {
    const [p, q] = [await mitte(0), await mitte(1)];
    return [Math.abs(q.x - p.x - p.b) < 2, Math.abs(q.y - p.y) < 2];
  };
  await expect.poll(abstand).toEqual([true, true]);

  // Pfeiltaste: genau ein Feld, einen halben Platz breit.
  const vorher = await mitte(1);
  await tische.nth(1).focus();
  await lehrkraft.keyboard.press("ArrowRight");
  await expect.poll(async () => Math.abs((await mitte(1)).x - vorher.x - vorher.b / 4) < 2).toBe(true);

  // Beim Setzen der Namen und auf der Tafel ist es nicht zu sehen.
  await expect(tafel.locator('[data-tool="sitzplan"] .sp-tisch')).toHaveCount(2);
  await expect(tafel.locator(".sp-raster")).toHaveCount(0);
  await gross.getByRole("button", { name: "Ameise", exact: true }).click();
  await expect(linien).toHaveCount(0);
});

test("Tisch bleibt beim Ziehen, auch wenn gerade ein Kind beitritt", async ({ server, geraet }) => {
  const { lehrkraft, code, gross } = await plan(server, geraet);
  await gross.getByRole("button", { name: "Tische", exact: true }).click();
  const tisch = gross.locator("[data-tisch]").first();
  const lage = () => tisch.getAttribute("transform");
  const box = await tisch.boundingBox();
  const [x, y] = [box.x + box.width / 2, box.y + box.height / 2];
  const kind = await geraet();
  const da = gross.getByRole("button", { name: "Otter", exact: true });
  const info = lehrkraft.locator("#studentCount");
  const vorher = await info.textContent();

  await lehrkraft.mouse.move(x, y);
  await lehrkraft.mouse.down();
  await lehrkraft.mouse.move(x - 60, y - 90, { steps: 3 });
  const gezogen = await lage();
  await beitreten(kind, server.adresse, code, "Otter");
  await expect(info).not.toHaveText(vorher);
  await lehrkraft.mouse.up();
  await expect(da).toBeVisible();
  await expect.poll(lage).toBe(gezogen);
});

test("Als Datei sichern, löschen, wieder laden und als PDF speichern", async ({ server, geraet }) => {
  const { lehrkraft, fenster, gross } = await plan(server, geraet);
  await zufall(gross, "Nur freie Plätze füllen");
  await expect(gross.getByRole("heading", { name: "Ohne Platz (0)" })).toBeVisible();
  const vorher = await plaetze(gross);
  await gross.getByRole("button", { name: "Fertig" }).click();

  await fenster.getByText("Sichern", { exact: true }).click();
  let laedt = lehrkraft.waitForEvent("download");
  await fenster.getByRole("button", { name: "Als Datei speichern" }).click();
  const datei = await laedt;
  expect(datei.suggestedFilename()).toMatch(/^Sitzplan-\d{4}-\d\d-\d\d\.dlb-sitzplan\.json$/);
  const inhalt = await readFile(await datei.path());

  laedt = lehrkraft.waitForEvent("download");
  await fenster.getByRole("button", { name: "Als PDF" }).click();
  await lehrkraft.getByRole("button", { name: "PDF speichern" }).click();
  const pdf = (await readFile(await (await laedt).path())).toString("latin1");
  expect(pdf).toMatch(/^%PDF-1\.4/);
  expect(pdf).toContain("/Count 2");
  expect(pdf).not.toMatch(/\/(Author|Producer|Creator|CreationDate)/);
  // Die Tabelle am Ende nennt die richtige Stelle jedes Objekts.
  const stellen = [...pdf.slice(pdf.lastIndexOf("xref\n0 ")).matchAll(/^(\d{10}) 00000 n /gm)].map((m) => Number(m[1]));
  expect(stellen.length).toBe(8);
  stellen.forEach((s, i) => expect(pdf.slice(s).startsWith(`${i + 1} 0 obj`)).toBe(true));

  await fenster.getByRole("button", { name: "Alles löschen" }).click();
  await fenster.getByRole("button", { name: "Wirklich löschen?" }).click();
  await expect(fenster).toContainText("Noch kein Plan");

  const lade = async (buffer) => {
    const wahl = lehrkraft.waitForEvent("filechooser");
    await fenster.getByRole("button", { name: "Plan aus Datei laden" }).click();
    await (await wahl).setFiles({ name: "plan.json", mimeType: "application/json", buffer });
  };
  await lade(Buffer.from('{"format":"anders"}'));
  await expect(fenster.getByRole("alert")).toHaveText("Das ist keine gültige Sitzplan-Datei.");
  await lade(inhalt);
  await expect(gross).toContainText("Plan aus Datei geladen");
  await expect.poll(() => plaetze(gross)).toEqual(vorher);
});

test("Gleiche Namen: nach dem Laden fragt die Ansicht nach", async ({ server, geraet }) => {
  const { lehrkraft, code, gross } = await plan(server, geraet, { namen: "Mila Marder, Mila Otter" });
  await zufall(gross, "Nur freie Plätze füllen");
  const kind = await geraet();
  await beitreten(kind, server.adresse, code, "Mila");
  await expect(gross).toContainText("„Mila“ könnte schon auf dem Plan stehen");
  await gross.getByRole("button", { name: "Mila O.", exact: true }).click();
  await expect(gross.locator(".sp-frage")).toHaveCount(0);
  await expect(kind.locator('[data-tool="sitzplan"]')).toContainText("Dein Platz");
  await expect(lehrkraft.locator("#error")).toBeHidden();
});

test("Schmales Gerät: Liste statt Zeichnung", async ({ server, geraet }) => {
  const { lehrkraft, gross } = await plan(server, geraet);
  await lehrkraft.setViewportSize({ width: 390, height: 800 });
  await gross.getByRole("button", { name: "Liste", exact: true }).click();
  await gross.getByRole("button", { name: "Igel", exact: true }).click();
  await gross.getByRole("button", { name: "Platz: frei" }).first().click();
  await expect(gross.getByRole("button", { name: "Platz: Igel" })).toBeVisible();
  expect(await lehrkraft.evaluate(() => document.querySelector(".sp-gross").scrollWidth <= innerWidth)).toBe(true);
});

test("Vorlagen haben für jede Klassengröße genug Plätze und passen in den Raum", async ({ server, geraet }) => {
  const seite = await geraet();
  await seite.goto(`${server.adresse}/schueler`);
  const fehler = await seite.evaluate(async () => {
    const { MAX_PLAETZE, VORLAGEN } = await import("/js/sitzplaene.js");
    const falsch = [];
    for (const v of VORLAGEN.filter((x) => x.id !== "leer")) {
      for (let n = 1; n <= MAX_PLAETZE; n++) {
        const { tables, scale } = v.bauen(n);
        const plaetze = tables.reduce((s, t) => s + t.cols * t.rows, 0);
        const drin = tables.every((t) => {
          const b = (t.cols * 92 * scale) / 2;
          const h = (t.rows * 66 * scale) / 2;
          return t.x - b >= 0 && t.x + b <= 1000 && t.y - h >= 40 && t.y + h <= 640;
        });
        if (plaetze < n || plaetze > 60 || scale < 0.4 || scale > 1.6 || !drin) falsch.push(`${v.id} ${n}`);
      }
    }
    return falsch;
  });
  expect(fehler).toEqual([]);
});
