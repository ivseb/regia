// La fine di una campagna: prima di chiudere si legge che cosa è rimasto a metà, ciò che si è deciso arriva a chi scrive il
// budget dopo, e una chiusura fatta troppo presto si può disfare. In un'organizzazione nuova: la campagna è una per esercizio.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { axeSevere, newOrganization } from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true, actionTimeout: 15_000 });

const day = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10);

test("chiudere la campagna: gli avvisi, la decisione che resta e la riapertura", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const shot = (name: string) => page.screenshot({ path: test.info().outputPath(`${name}.png`), fullPage: true });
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
    phases: [
      { key: "collect", label: "Raccolta idee", starts_on: day(-20), ends_on: day(9) },
      { key: "consolidate", label: "Consolidamento", starts_on: day(10), ends_on: day(30) },
    ],
  });
  await call(req, "PATCH", `/api/v1/demand/campaigns/${campaign.id}`, { hold_budgets: true });
  await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/open`);
  const keys: string[] = [];
  for (const title of ["Rinnovo dell'app", "Archivio digitale"]) {
    const r = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
      title,
      description: "Serve a chi lavora con i clienti.",
      requesting_unit_id: unit.id,
    });
    await call(req, "PATCH", `/api/v1/demand/requests/${r.id}`, {
      estimate_low_cents: 6_000_000,
      estimate_high_cents: 6_000_000,
    });
    await call(req, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Inviata" });
    await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/candidates`, { refs: [r.key] });
    await call(req, "PUT", `/api/v1/demand/campaigns/${campaign.id}/proposals/${r.id}`, {
      amount_cents: keys.length ? 0 : 4_000_000,
      note: keys.length ? "Aspetta il nuovo archivio" : "",
    });
    keys.push(r.key);
  }

  // Prima del consolidamento chi amministra può chiudere, scrivendo perché; prima vede che cosa è rimasto a metà.
  await login(page, "admin", org.slug);
  // Con una campagna il Portafoglio ne riporta l'esito, senza una linea di taglio che direbbe altro.
  const portfolio = async (name: string, decided: string) => {
    await page.goto("/control-room");
    await expect(page.getByTestId("portafoglio-campagna")).toContainText(decided);
    await expect(page.getByRole("row").filter({ hasText: "Rinnovo dell'app" })).toContainText("40.000");
    await expect(page.getByRole("row").filter({ hasText: "Archivio digitale" })).toContainText("Non ora");
    await expect(page.getByRole("slider")).toHaveCount(0);
    await shot(name);
    expect(await axeSevere(page)).toEqual([]);
    await page.setViewportSize({ width: 375, height: 812 });
    await expectNoHorizontalScroll(page);
    await shot(`${name}-375`);
    await page.setViewportSize({ width: 1400, height: 900 });
  };
  await portfolio("0-portafoglio-aperta", "Chi entra lo decide «Campagna 2031», ancora aperta.");
  await page.goto(`/campaigns/${campaign.id}`);
  await page.getByTestId("scheda-censimento").click();
  const line = (title: string) => page.locator(`[data-testid="riga-censimento"][data-title="${title}"]`);
  await expect(line("Rinnovo dell'app").getByTestId("stima-importo")).toContainText("mai verificata");
  await expect(line("Rinnovo dell'app").getByTestId("sotto-la-minima")).toContainText("il lavoro sia stato ridotto");
  await expect(line("Archivio digitale").getByTestId("sotto-la-minima")).toHaveCount(0);
  await page.getByTestId("chiudi-campagna").click();
  const close = page.getByTestId("chiudi-dialogo");
  const gaps = close.getByTestId("prima-di-chiudere");
  await expect(gaps.locator('[data-gap="noBudget"]')).toContainText("Rinnovo dell'app");
  await expect(gaps.locator('[data-gap="noReason"]')).toContainText("Rinnovo dell'app");
  // 40.000 € su un lavoro stimato 60.000 €, e nessuno ha guardato la stima: si legge e non ferma. Chi è «non ora» non c'entra.
  await expect(gaps.locator('[data-gap="belowMin"]')).toContainText(/40\.000\s€, minimo 60\.000\s€/);
  await expect(gaps.locator('[data-gap="unverified"]')).toContainText("Rinnovo dell'app");
  await expect(gaps).not.toContainText("Archivio digitale");
  await shot("1-prima-di-chiudere");
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await shot("1-prima-di-chiudere-375");
  await page.setViewportSize({ width: 1400, height: 900 });
  await expect(close.getByTestId("conferma-chiusura")).toBeDisabled();
  await close.getByLabel("Perché chiudi prima").fill("La seduta è finita");
  await scegli(close.getByRole("combobox"), "In esecuzione");
  await close.getByTestId("conferma-chiusura").click();
  // Il passaggio scelto non c'è per chi è rimasto fuori: la pagina lo dice invece di tacere.
  await expect(close).toContainText(`${keys[1]} è rimasta dov'era`);
  await shot("2-rimasta-dov-era");
  await close.getByRole("button", { name: "Chiudi" }).click();
  await expect(page.getByTestId("stato-campagna")).toContainText("Chiusa");

  await portfolio("3-portafoglio-chiusa", "Chi entra lo ha deciso «Campagna 2031».");
  await page.goto(`/portal/requests/${keys[1]}`);
  await expect(page.getByTestId("esito-campagna")).toContainText("Perché: Aspetta il nuovo archivio");
  await shot("3-portale-esito");
  await page.goto(`/requests/${keys[0]}`);
  await expect(page.getByTestId("esito-campagna")).toContainText("ottenuti 40.000 € su 60.000 € richiesti");
  await shot("3-richiesta-esito");

  // Il budget scritto adesso parte da quanto è stato deciso; chiedere di più si può, e si vede.
  await page.goto(`/e/${keys[0]}?tab=details`);
  const sheet = page.getByRole("form", { name: "Budget 2031" });
  await expect(sheet.getByTestId("budget-decided")).toContainText(/Campagna 2031 sono stati decisi 40\.000\s€/);
  const amount = sheet.getByLabel("Quanto costa");
  await expect(amount).toHaveValue("40.000");
  await shot("3-budget-deciso");
  await amount.fill("60.000");
  await expect(sheet.getByTestId("budget-decided")).toContainText(/20\.000\s€ in più di quanto deciso/);
  expect(await axeSevere(page)).toEqual([]);
  await amount.fill("40.000");
  await page.goto(`/e/${keys[1]}?tab=details`);
  await expect(page.getByTestId("budget-decided")).toContainText("rimasta fuori. Il perché: Aspetta il nuovo archivio");

  // Chiusa troppo presto: si riapre con il perché, e la decisione torna in discussione.
  await page.goto(`/campaigns/${campaign.id}`);
  await page.getByRole("button", { name: "Riapri la campagna…" }).click();
  const reopen = page.getByTestId("riapri-dialogo");
  await expect(reopen.getByRole("button", { name: "Riapri" })).toBeDisabled();
  await reopen.getByLabel("Perché la riapri").fill("Mancava una richiesta");
  await shot("4-riapri");
  await reopen.getByRole("button", { name: "Riapri" }).click();
  await expect(page.getByTestId("stato-campagna")).toContainText("Aperta");
  await expect(page.getByTestId("chiudi-campagna")).toBeVisible();
});
