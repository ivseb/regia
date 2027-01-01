// I soldi bastano al lavoro? Chi firma il budget lo legge prima di firmare, e chi guida il progetto lo legge accanto al piano.
// In un'organizzazione nuova: il budget dell'anno vale per tutti.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login } from "../fixtures";
import { axeSevere, newOrganization } from "../sdlc-regulated-helpers";

test.use({ bypassCSP: true, actionTimeout: 15_000 });

/** La schermata larga e stretta, chiara e scura: niente scorre di lato e niente manca a chi usa la tastiera o lo schermo letto. */
async function look(page: Page, name: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    for (const [width, height] of [
      [1400, 900],
      [375, 812],
    ]) {
      await page.setViewportSize({ width, height });
      await expectNoHorizontalScroll(page);
      await page.screenshot({
        path: test.info().outputPath(`${name}-${colorScheme}-${width}.png`),
        fullPage: true,
      });
    }
    expect(await axeSevere(page)).toEqual([]);
  }
  await page.emulateMedia({ colorScheme: "light" });
  await page.setViewportSize({ width: 1400, height: 900 });
}

test("i soldi bastano: chi firma legge la stima e il fondo, chi guida legge il costo del piano", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const first = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(first.req);
  await first.req.dispose();
  const { req, me } = await apiAs(playwright, baseURL!, "admin", org.slug);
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
  const { categories } = await call<{ categories: { id: string }[] }>(req, "GET", "/api/v1/finance/overview");
  const writeBudget = async (key: string, cents: number) => {
    const { budget } = await call<{ budget: { id: string } }>(req, "PUT", `/api/v1/demand/requests/${key}/budget`, {
      fiscal_year_id: year.id,
      action: "save",
      lines: [{ cost_category_id: categories[0].id, amount_cents: cents, later: [] }],
    });
    await call(req, "POST", `/api/v1/finance/budgets/${budget.id}/submit`);
  };

  // La richiesta: il lavoro è stimato almeno 92.000 €, il budget da firmare è di 90.000.
  const request = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
    title: "Rinnovo dell'app",
    description: "Serve a chi lavora con i clienti.",
    requesting_unit_id: unit.id,
    sponsor_id: me.active_tenant!.member_id,
  });
  await call(req, "PATCH", `/api/v1/demand/requests/${request.id}`, {
    estimate_low_cents: 9_200_000,
    estimate_high_cents: 12_000_000,
  });
  await writeBudget(request.key, 9_000_000);
  await login(page, "admin", org.slug);
  await page.goto(`/e/${request.key}?tab=approvals`);
  const facts = page.getByTestId("firma-fatti").first();
  await expect(facts).toContainText(/Stima 92\.000\s€ – 120\.000\s€ · mai verificata/);
  await expect(facts.getByTestId("sotto-la-minima")).toContainText("Sotto la stima minima");
  await expect(facts.getByTestId("firma-chi-paga")).toContainText(
    /In «Clienti» ci sono: 1\.000\.000\s€ liberi, qui ne servono 90\.000\s€/,
  );
  await look(page, "firma");

  // Il progetto: il piano costa 95.000 € più una parte senza stima, il budget approvato è di 90.000.
  const project = await call<{ key: string }>(req, "POST", "/api/v1/projects", { title: "App", template: "mixed" });
  await call(req, "PUT", `/api/v1/elements/${project.key}/stakeholders/sponsor`, {
    member_id: me.active_tenant!.member_id,
  });
  for (const cents of [9_500_000, 0]) {
    const part = await call<{ key: string }>(req, "POST", `/api/v1/projects/${project.key}/items`, {
      kind: "work_package",
      title: cents ? "Accesso" : "Archivio",
      delivery_mode: "waterfall",
    });
    if (cents) await call(req, "PUT", `/api/v1/plan-items/${part.key}/part`, { estimate_cost_cents: cents });
  }
  await page.goto(`/projects/${project.key}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByTestId("costo-del-piano")).toHaveCount(0);
  await writeBudget(project.key, 9_000_000);
  for (;;) {
    const el = await call<{ approvals: { status: string; steps: { id: string; decision: string }[] }[] }>(
      req,
      "GET",
      `/api/v1/elements/${project.key}`,
    );
    const step = el.approvals.find((a) => a.status === "pending")?.steps.find((s) => s.decision === "pending");
    if (!step) break;
    await call(req, "POST", `/api/v1/approvals/steps/${step.id}/decision`, { decision: "approved", comment: "Sì" });
  }
  await page.reload();
  const cost = page.getByTestId("costo-del-piano").first();
  await expect(cost).toContainText(/Il piano costa 95\.000\s€, ne hai 90\.000\s€\./);
  await expect(cost).toContainText("Manca la stima di una parte: il costo vero può essere più alto.");
  await expect(page.getByTestId("motivo-piano-oltre-budget").first()).toContainText(/5\.000\s€ più del budget/);
  await look(page, "progetto");
});
