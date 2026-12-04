// Portafoglio: il cursore del budget sposta la linea di taglio e aggiorna dentro, impegnato
// e residuo; la simulazione si annulla senza salvare. Il vecchio indirizzo /graduatoria porta qui.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq, unitaRichiedente } from "./fixtures";

// Le due prove usano lo stesso tenant «altro»: una dopo l'altra, per non contarsi le richieste a vicenda.
test.describe.configure({ mode: "serial" });

const keur = (s: string) => Number(s.replace(/[^\d,]/g, "").replace(",", "."));

// La classifica è del tenant intero: nel tenant «demo» gli altri test creano richieste con stime
// di ogni cifra mentre questo gira. Qui si usa il tenant «altro» (solo di pochi test, che non
// creano richieste) con tre richieste proprie, di costo noto: 100, 250 e 150 k€.
test("portafoglio: cursore del budget e linea di taglio", async ({ page, playwright, baseURL }) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin", "altro");
  // L'unità richiedente serve per inviare nelle organizzazioni nuove.
  const unitId = await unitaRichiedente(req);
  for (const [name, cents] of [["Prima", 10_000_000], ["Seconda", 25_000_000], ["Terza", 15_000_000]] as const) {
    const c = await call<{ id: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(`${name} richiesta in classifica`), description: "Richiesta creata dai test end-to-end.", requesting_unit_id: unitId, sponsor_id: me.active_tenant!.member_id, fields: { urgenza: "Media" },
    });
    await call(req, "PATCH", `/api/v1/demand/requests/${c.id}`, { estimate_low_cents: cents, estimate_high_cents: cents });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  }
  // Cumulata delle prime due richieste, nell'ordine della classifica (k€).
  const cab = await call<{ ranking: { items: { estimate_cents: number | null }[] } }>(req, "GET", "/api/v1/portfolio/cabina");
  const est = cab.ranking.items.map((i) => (i.estimate_cents ?? 0) / 100_000);
  const cum1 = est[0];
  const cum2 = est[0] + est[1];
  await req.dispose();
  expect(cum2).toBeGreaterThan(cum1);

  await login(page, "admin", "altro");
  await page.goto("/graduatoria");
  await expect(page).toHaveURL(/\/cabina$/);
  await expect(page.getByRole("heading", { level: 1, name: "Portafoglio" })).toBeVisible();
  const panel = page.getByRole("region", { name: "Budget disponibile" });
  const slider = panel.getByRole("slider", { name: "Budget disponibile (cursore)" });
  const inside = panel.getByRole("definition").nth(0);
  const committed = panel.getByRole("definition").nth(1);
  const residual = panel.getByRole("definition").nth(2);
  const saved = await slider.inputValue();

  // Con un budget molto alto entrano tutte; a zero nessuna.
  await slider.fill("100000000");
  await expect(inside).toHaveText(new RegExp(`^${est.length} di ${est.length}$`));
  await slider.fill("0");
  await expect(inside).toHaveText(new RegExp(`^0 di ${est.length}$`));
  await expect(panel.getByText("Simulazione")).toBeVisible();

  // Budget tra la prima e la seconda cumulata: entra solo la prima, residuo coerente.
  const mid = Math.round((cum1 + (cum2 - cum1) / 2) * 100_000);
  await slider.fill(String(mid));
  await expect(inside).toHaveText(new RegExp(`^1 di ${est.length}$`));
  expect(keur(await committed.innerText())).toBeCloseTo(cum1, 0);
  expect(keur(await residual.innerText())).toBeCloseTo(mid / 100_000 - cum1, 0);
  await expect(panel.getByText("dopo la posizione 1")).toBeAttached();

  // Con la casella del budget si ottiene lo stesso effetto (in k€).
  await panel.getByRole("textbox", { name: /Budget disponibile/ }).fill(String(cum2));
  await expect(inside).toHaveText(new RegExp(`^2 di ${est.length}$`));
  await expect(slider).toHaveValue(String(cum2 * 100_000));

  // Annullando si torna al budget salvato: la simulazione non tocca il server.
  await panel.getByRole("button", { name: /^(Torna a|Annulla)/ }).click();
  await expect(slider).toHaveValue(saved);
  await expect(panel.getByText("Simulazione")).toHaveCount(0);
});

// Le richieste si spostano a mano dalla classifica del Portafoglio, con una motivazione.
test("portafoglio: sposta una richiesta di una posizione con motivazione", async ({ page, playwright, baseURL }) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin", "altro");
  // L'unità richiedente serve per inviare nelle organizzazioni nuove.
  const unitId = (await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/org/units")).items[0]?.id;
  for (const name of ["Alfa", "Beta"]) {
    const c = await call<{ id: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(`${name} da spostare`), description: "Richiesta creata dai test end-to-end.", requesting_unit_id: unitId, sponsor_id: me.active_tenant!.member_id, fields: { urgenza: "Media" },
    });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  }
  const before = await call<{ ranking: { items: { key: string }[] } }>(req, "GET", "/api/v1/portfolio/cabina");
  await req.dispose();
  await login(page, "admin", "altro");
  await page.goto("/cabina");
  const second = before.ranking.items[1].key;
  await page.getByRole("button", { name: new RegExp(`Sposta ${second} più in alto`) }).click();
  await page.getByLabel(/Motivazione/).fill("Priorità decisa dal comitato");
  await page.getByRole("button", { name: /Conferma/ }).click();
  await expect(page.getByLabel(/Motivazione/)).toHaveCount(0);
  const rows = page.locator("[data-cabina-ranking] tbody tr[data-pos]");
  await expect(rows.first()).toContainText(second);
});
