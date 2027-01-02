import { anmelden, expect, tafelAnlegen, tafelOeffnen, test, werkzeugKnopf, werkzeugOeffnen, zuPhase } from "../hilfen/buehne.js";

/** Rechtecke aller Kacheln der Tafel, sobald nichts mehr nachlädt. */
const kacheln = (seite) => seite.locator(".stage-slot[data-tool]").evaluateAll((els) =>
  Object.fromEntries(els.map((el) => {
    const r = el.getBoundingClientRect();
    return [el.dataset.tool, [r.left, r.top, r.right, r.bottom].map(Math.round)];
  })));

const ueberdeckt = (alle) => {
  const paare = [];
  const liste = Object.entries(alle);
  liste.forEach(([a, p], i) => liste.slice(i + 1).forEach(([b, q]) => {
    if (p[0] < q[2] - 2 && q[0] < p[2] - 2 && p[1] < q[3] - 2 && q[1] < p[3] - 2) paare.push(`${a}/${b}`);
  }));
  return paare;
};

test("Volle Tafel: Kacheln rücken für ein neues Werkzeug zusammen und wieder zurück", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  const code = lehrkraft.locator("#roomCode");
  await expect(code).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, await code.textContent());
  await zuPhase(lehrkraft, "Gruppenarbeit");
  await expect(tafel.locator(".stage-slot[data-tool]")).toHaveCount(5);
  const vorher = await kacheln(tafel);
  expect(ueberdeckt(vorher)).toEqual([]);

  await (await werkzeugKnopf(lehrkraft, "wuerfel")).click();
  await expect(tafel.locator(".stage-slot[data-tool]")).toHaveCount(6);
  await expect.poll(async () => ueberdeckt(await kacheln(tafel))).toEqual([]);
  const mit = await kacheln(tafel);
  expect(mit.aufgabe).toEqual(vorher.aufgabe);
  expect(mit.gruppen).toEqual(vorher.gruppen);
  expect(mit.timer).not.toEqual(vorher.timer);

  await lehrkraft.keyboard.press("Escape");
  await lehrkraft.locator('.stage-item[data-tool="wuerfel"]').hover();
  await lehrkraft.getByRole("button", { name: "Würfel von der Tafel nehmen" }).click();
  await expect.poll(() => kacheln(tafel)).toEqual(vorher);
});

test("Hineingezogenes Werkzeug überdeckt nichts", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await anmelden(lehrkraft, server.adresse);
  await lehrkraft.getByRole("button", { name: "Demo-Tafel starten" }).click();
  const code = lehrkraft.locator("#roomCode");
  await expect(code).toHaveText(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
  const tafel = await geraet();
  await tafelOeffnen(tafel, server.adresse, await code.textContent());
  await expect(tafel.locator(".stage-slot[data-tool]")).toHaveCount(3);

  // Auf die Ecke ziehen, an der sich alle drei Kacheln treffen.
  const buehne = await lehrkraft.locator("#stage").boundingBox();
  await (await werkzeugKnopf(lehrkraft, "meldungen")).hover();
  await lehrkraft.mouse.down();
  await lehrkraft.mouse.move(buehne.x + buehne.width * 0.42, buehne.y + buehne.height * 0.52, { steps: 5 });
  await lehrkraft.mouse.up();
  await expect(tafel.locator(".stage-slot[data-tool]")).toHaveCount(4);
  await expect.poll(async () => ueberdeckt(await kacheln(tafel))).toEqual([]);
});

test("Doppelklick legt jedes Werkzeug auf die Tafel", async ({ server, geraet }) => {
  const lehrkraft = await geraet();
  await tafelAnlegen(lehrkraft, server.adresse);
  await lehrkraft.locator("#allToolsBtn").click();
  const knoepfe = lehrkraft.locator("#allToolsList .tool-btn");
  await expect(knoepfe).toHaveCount(17);
  const ids = await knoepfe.evaluateAll((els) => els.map((el) => el.dataset.tool));
  await lehrkraft.keyboard.press("Escape");

  // Ein einzelner Klick zeigt bei Werkzeugen mit Namen nur die Einstellungen.
  await werkzeugOeffnen(lehrkraft, "zufall");
  await expect(lehrkraft.locator("#toolPanelOn")).not.toBeChecked();
  await lehrkraft.keyboard.press("Escape");

  for (const id of ids) {
    await (await werkzeugKnopf(lehrkraft, id)).dblclick();
    await expect(lehrkraft.locator(`.stage-item[data-tool="${id}"]`), id).toHaveCount(1);
    await expect(lehrkraft.locator(`#toolPanelBody [data-tool="${id}"]`), id).toBeVisible();
    await lehrkraft.keyboard.press("Escape");
  }
});
