import { anmelden, expect, tafelOeffnen, test } from "../hilfen/buehne.js";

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
  await lehrkraft.locator("#phaseList").getByRole("button", { name: "Gruppenarbeit" }).click();
  await expect(tafel.locator(".stage-slot[data-tool]")).toHaveCount(5);
  const vorher = await kacheln(tafel);
  expect(ueberdeckt(vorher)).toEqual([]);

  await lehrkraft.locator('#toolbar [data-tool="wuerfel"]').click();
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
