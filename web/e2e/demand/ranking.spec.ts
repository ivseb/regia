// Portafoglio: il cursore del budget sposta la linea di taglio e aggiorna dentro, impegnato
// e residuo; la simulazione si annulla senza salvare. Il vecchio indirizzo /ranking porta qui.
import { test, expect } from "@playwright/test";
import { apiAs, call, openSimulate, login, uniq, requesterUnit } from "../fixtures";

// Le due prove usano lo stesso tenant «altro»: una dopo l'altra, per non contarsi le richieste a vicenda.
test.describe.configure({ mode: "serial" });

const keur = (s: string) => Number(s.replace(/[^\d,]/g, "").replace(",", "."));

// La classifica è del tenant intero: nel tenant «demo» gli altri test creano richieste con stime
// di ogni cifra mentre questo gira. Qui si usa il tenant «altro» (solo di pochi test, che non
// creano richieste) con tre richieste proprie, di costo noto: 100, 250 e 150 k€.
test("portafoglio: cursore del budget e linea di taglio", async ({ page, playwright, baseURL }) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin", "altro");
  // L'unità richiedente serve per inviare nelle organizzazioni nuove.
  const unitId = await requesterUnit(req);
  for (const [name, cents] of [
    ["Prima", 10_000_000],
    ["Seconda", 25_000_000],
    ["Terza", 15_000_000],
  ] as const) {
    const c = await call<{ id: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(`${name} richiesta in classifica`),
      description: "Richiesta creata dai test end-to-end.",
      requesting_unit_id: unitId,
      sponsor_id: me.active_tenant!.member_id,
      fields: { urgenza: "Media" },
    });
    await call(req, "PATCH", `/api/v1/demand/requests/${c.id}`, {
      estimate_low_cents: cents,
      estimate_high_cents: cents,
    });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  }
  // Cumulata delle prime due richieste, nell'ordine della classifica (k€).
  const cab = await call<{ ranking: { items: { estimate_cents: number | null }[] } }>(
    req,
    "GET",
    "/api/v1/portfolio/control-room",
  );
  const est = cab.ranking.items.map((i) => (i.estimate_cents ?? 0) / 100_000);
  const cum1 = est[0];
  const cum2 = est[0] + est[1];
  await req.dispose();
  expect(cum2).toBeGreaterThan(cum1);

  await login(page, "admin", "altro");
  await page.goto("/ranking");
  await expect(page).toHaveURL(/\/control-room$/);
  await expect(page.getByRole("heading", { level: 1, name: "Portafoglio" })).toBeVisible();
  const panel = page.getByRole("region", { name: "Budget disponibile" });
  await openSimulate(page);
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
      title: uniq(`${name} da spostare`),
      description: "Richiesta creata dai test end-to-end.",
      requesting_unit_id: unitId,
      sponsor_id: me.active_tenant!.member_id,
      fields: { urgenza: "Media" },
    });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  }
  const before = await call<{ ranking: { items: { key: string }[] } }>(req, "GET", "/api/v1/portfolio/control-room");
  await req.dispose();
  await login(page, "admin", "altro");
  await page.goto("/control-room");
  const second = before.ranking.items[1].key;
  await page.getByRole("button", { name: new RegExp(`Sposta ${second} più in alto`) }).click();
  await page.getByLabel(/Motivazione/).fill("Priorità decisa dal comitato");
  await page.getByRole("button", { name: /Conferma/ }).click();
  await expect(page.getByLabel(/Motivazione/)).toHaveCount(0);
  const rows = page.locator("[data-cabina-ranking] tbody tr[data-pos]");
  await expect(rows.first()).toContainText(second);
});

// Riordino con il mouse: la riga si trascina dalla maniglia e porta allo stesso riquadro di conferma
// delle frecce; un rilascio che non rispetta gli obblighi normativi non sposta nulla e dice perché.
test("portafoglio: si riordina trascinando la riga, con gli stessi vincoli delle frecce", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin", "altro");
  const unitId = await requesterUnit(req);
  const mk = async (title: string, mandatory = false) => {
    const c = await call<{ id: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(title),
      description: "Richiesta creata dai test end-to-end.",
      requesting_unit_id: unitId,
      sponsor_id: me.active_tenant!.member_id,
      fields: { urgenza: "Media" },
    });
    if (mandatory)
      await call(req, "PATCH", `/api/v1/demand/requests/${c.id}`, {
        driver: "regulatory",
        is_mandatory: true,
        reason: "Obbligo di legge per la prova",
      });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
  };
  await mk("Trascina obbligo normativo", true);
  await mk("Trascina libera uno");
  await mk("Trascina libera due");
  type Item = { key: string; is_mandatory: boolean };
  const get = async () =>
    (await call<{ ranking: { items: Item[] } }>(req, "GET", "/api/v1/portfolio/control-room")).ranking.items;
  const before = await get();
  await req.dispose();
  const mandatory = before.filter((i) => i.is_mandatory);
  const free = before.filter((i) => !i.is_mandatory);
  expect(mandatory.length).toBeGreaterThan(0);
  expect(free.length).toBeGreaterThan(1);

  await login(page, "admin", "altro");
  await page.goto("/control-room");
  const rows = page.locator("[data-cabina-ranking] tbody tr[data-pos]");
  // Sotto la linea di taglio si vedono le prime cinque richieste: le altre dietro «Mostra tutte».
  await expect(rows.first()).toBeVisible();
  const tutte = page.getByTestId("graduatoria-tutte");
  if (await tutte.isVisible()) await tutte.click();
  const order = async () =>
    rows.evaluateAll((trs) =>
      trs.map(
        (r) => r.querySelector("a.font-medium")?.closest("td")?.querySelector("span.font-mono")?.textContent ?? "",
      ),
    );
  const rowOf = (key: string) => rows.filter({ has: page.locator(`a[href="/e/${key}"]`) });
  const handleOf = (key: string) => rowOf(key).locator("[data-drag-handle]");
  await expect(rows).toHaveCount(before.length);
  expect(await order()).toEqual(before.map((i) => i.key));

  // Rilascio non permesso: una richiesta non obbligatoria sopra un obbligo normativo.
  const mover = free[0];
  await handleOf(mover.key).dragTo(rowOf(mandatory[mandatory.length - 1].key));
  await expect(page.locator("[data-drag-refused]")).toContainText("non può salire sopra uno di essi");
  await expect(page.getByLabel(/Motivazione/)).toHaveCount(0);
  expect(await order()).toEqual(before.map((i) => i.key));

  // Rilascio permesso: una posizione più in basso, tra le non obbligatorie. Il riquadro è già compilato con le due posizioni.
  const target = free[1];
  await handleOf(mover.key).dragTo(rowOf(target.key));
  await expect(page.locator("[data-drag-refused]")).toHaveCount(0);
  const fromPos = before.findIndex((i) => i.key === mover.key) + 1;
  const toPos = before.findIndex((i) => i.key === target.key) + 1;
  const panel = page.locator("form").filter({ has: page.getByLabel(/Motivazione/) });
  await expect(panel).toContainText(mover.key);
  await expect(panel).toContainText(String(fromPos));
  await expect(panel).toContainText(String(toPos));
  await page.getByLabel(/Motivazione/).fill("Trascinata dal comitato");
  await page.getByRole("button", { name: /Conferma/ }).click();
  await expect(page.getByLabel(/Motivazione/)).toHaveCount(0);
  const after = before.map((i) => i.key).filter((k) => k !== mover.key);
  after.splice(toPos - 1, 0, mover.key);
  await expect.poll(order).toEqual(after);
});

// Con un'area scelta si sposta nella lista che si vede: la richiesta va accanto alle vicine a schermo e le richieste
// delle altre divisioni restano nel loro ordine.
test("portafoglio: con un'area scelta la richiesta va dove si legge", async ({ page, playwright, baseURL }) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin", "altro");
  const unit = async (name: string) =>
    (await call<{ id: string }>(req, "POST", "/api/v1/org/units", { name: uniq(name), kind: "division" })).id;
  const area = await unit("Zona scelta");
  const other = await unit("Zona vicina");
  const mk = async (title: string, unitId: string) => {
    const c = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
      title: uniq(title),
      description: "Richiesta creata dai test end-to-end.",
      requesting_unit_id: unitId,
      sponsor_id: me.active_tenant!.member_id,
      fields: { urgenza: "Media" },
    });
    await call(req, "POST", `/api/v1/elements/${c.id}/transitions`, { to: "Inviata" });
    return c.key;
  };
  await mk("Vicina uno", other);
  const first = await mk("Scelta uno", area);
  await mk("Vicina due", other);
  const second = await mk("Scelta due", area);
  const third = await mk("Scelta tre", area);
  const keys = async (query = "") =>
    (await call<{ items: { key: string }[] }>(req, "GET", `/api/v1/portfolio/ranking${query}`)).items.map((i) => i.key);
  const before = await keys();
  expect(await keys(`?unit=${area}`)).toEqual([first, second, third]);

  await login(page, "admin", "altro");
  await page.goto(`/control-room?unit=${area}`);
  await page.getByRole("button", { name: new RegExp(`Sposta ${third} più in alto`) }).click();
  await page.getByLabel(/Motivazione/).fill("Priorità della divisione");
  await page.getByRole("button", { name: /Conferma/ }).click();
  await expect(page.getByLabel(/Motivazione/)).toHaveCount(0);
  const rows = page.locator("[data-cabina-ranking] tbody tr[data-pos]");
  await expect(rows.nth(0)).toContainText(first);
  await expect(rows.nth(1)).toContainText(third);
  await expect(rows.nth(2)).toContainText(second);

  // Nella graduatoria completa la richiesta sta subito prima di quella che ha scavalcato; il resto non cambia.
  const want = before.filter((k) => k !== third);
  want.splice(want.indexOf(second), 0, third);
  expect(await keys()).toEqual(want);
  await req.dispose();
});
