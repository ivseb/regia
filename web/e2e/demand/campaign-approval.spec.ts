// Una sola approvazione per tutta la campagna: chi la chiude sceglie chi firma, chi firma legge l'elenco e decide una volta, e
// le richieste partono. In un'organizzazione nuova: la campagna è una per esercizio.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { axeSevere, newOrganization } from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true, actionTimeout: 15_000 });

const day = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10);

test("una firma sola avvia le richieste della campagna", async ({ page, playwright, baseURL }) => {
  test.setTimeout(120_000);
  const look = async (name: string) => {
    await page.screenshot({ path: test.info().outputPath(`${name}.png`), fullPage: true });
    expect(await axeSevere(page)).toEqual([]);
    await page.setViewportSize({ width: 375, height: 812 });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${name}-375.png`), fullPage: true });
    await page.setViewportSize({ width: 1400, height: 900 });
  };
  const first = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(first.req);
  await first.req.dispose();
  const { req } = await apiAs(playwright, baseURL!, "admin", org.slug);
  const unit = await call<{ id: string }>(req, "POST", "/api/v1/org/units", { name: "Clienti", kind: "department" });
  const year = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: "2031",
    start_date: "2031-01-01",
    end_date: "2031-12-31",
    envelope_cents: 100_000_000,
  });
  const { items: periods } = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/budget/periods");
  await call(req, "PUT", `/api/v1/budget/periods/${periods[0].id}/areas`, {
    envelope_cents: 100_000_000,
    assign: true,
    areas: [{ org_unit_id: unit.id, amount_cents: 100_000_000 }],
  });
  const campaign = await call<{ id: string }>(req, "POST", "/api/v1/demand/campaigns", {
    fiscal_year_id: year.id,
    title: "Campagna 2031",
    phases: [{ key: "consolidate", label: "Consolidamento", starts_on: day(-5), ends_on: day(30) }],
  });
  await call(req, "PATCH", `/api/v1/demand/campaigns/${campaign.id}`, { hold_budgets: true });
  await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/open`);
  const { categories } = await call<{ categories: { id: string }[] }>(req, "GET", "/api/v1/finance/overview");
  const me = await call<{ active_tenant: { member_id: string } }>(req, "GET", "/api/v1/me");
  await call(req, "POST", "/api/v1/governance/bodies", {
    name: "Comitato del budget",
    kind: "steering",
    chair_id: me.active_tenant.member_id,
    members: [{ member_id: me.active_tenant.member_id }],
  });
  const keys: string[] = [];
  for (const [title, budget] of [
    ["Rinnovo dell'app", 4_000_000],
    ["Archivio digitale", 3_500_000],
    ["Nuovo centralino", 0],
  ] as const) {
    const r = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
      title,
      description: "Serve a chi lavora con i clienti.",
      requesting_unit_id: unit.id,
    });
    await call(req, "PATCH", `/api/v1/demand/requests/${r.id}`, {
      estimate_low_cents: 4_000_000,
      estimate_high_cents: 4_000_000,
    });
    await call(req, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Inviata" });
    await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/candidates`, { refs: [r.key] });
    if (budget)
      await call(req, "PUT", `/api/v1/demand/requests/${r.key}/budget`, {
        fiscal_year_id: year.id,
        action: "save",
        lines: [{ cost_category_id: categories[0].id, amount_cents: budget }],
      });
    keys.push(r.key);
  }

  await login(page, "admin", org.slug);
  await page.goto(`/campaigns/${campaign.id}`);
  await page.getByTestId("chiudi-campagna").click();
  const close = page.getByTestId("chiudi-dialogo");
  // Di partenza ogni richiesta fa per conto suo: la firma unica è una scelta.
  await expect(close.getByRole("radio", { name: "Ogni richiesta per conto suo" })).toBeChecked();
  await close.getByRole("radio", { name: "Una sola approvazione per tutte" }).check();
  await scegli(close.getByRole("combobox", { name: "Un organo" }), "Comitato del budget");
  await look("1-chiusura");
  await close.getByTestId("conferma-chiusura").click();
  const waiting = page.getByTestId("campagna-in-approvazione");
  await expect(waiting).toContainText("Aspetta l'approvazione di");
  await expect(page.getByRole("button", { name: "Riapri la campagna…" })).toHaveCount(0);
  await look("2-in-attesa");

  // Il budget di una richiesta dentro non si manda per conto suo, e la pagina dice perché.
  await page.goto(`/e/${keys[0]}?tab=details`);
  await expect(page.getByTestId("budget-waits")).toContainText("si approva insieme alle altre richieste");

  // Ritirata la domanda la campagna resta chiusa, e si può chiedere di nuovo anche dopo.
  await page.goto(`/campaigns/${campaign.id}`);
  await waiting.getByRole("button", { name: "Ritira la richiesta di approvazione" }).click();
  await waiting.getByLabel("Perché").fill("Manca un allegato");
  await waiting.getByRole("button", { name: /^Ritira/ }).click();
  await page.getByRole("button", { name: "Approva tutte insieme…" }).click();
  const ask = page.getByTestId("approva-dialogo");
  await expect(ask).toContainText("firma una volta");
  await scegli(ask.getByRole("combobox", { name: "Un organo" }), "Comitato del budget");
  await look("3-approva-dopo");
  await ask.getByRole("button", { name: "Manda in approvazione" }).click();
  await expect(waiting).toBeVisible();

  await page.goto("/todo");
  const card = page.getByTestId("decisione-campagna");
  await expect(card).toContainText(/3 richieste, 115\.000\s€ nel 2031/);
  await expect(card).toContainText("senza altre firme");
  await look("4-chi-decide");
  await page.getByRole("button", { name: "Approva", exact: true }).click();
  await page.getByRole("button", { name: "Invia", exact: true }).click();
  await expect(card).toHaveCount(0);

  await page.goto(`/campaigns/${campaign.id}`);
  const done = page.getByTestId("campagna-approvata");
  await expect(done).toContainText("I budget delle richieste dentro sono approvati");
  await expect(done).toContainText("richieste aspettano ancora qualcosa");
  await expect(done.getByRole("listitem").filter({ hasText: "Nuovo centralino" })).toContainText(
    "budget non è ancora scritto",
  );
  await look("5-approvata");
  await page.goto(`/requests/${keys[0]}`);
  await expect(page.getByTestId("esito-campagna")).toContainText("La campagna è approvata");
  await look("6-richiesta");
});
