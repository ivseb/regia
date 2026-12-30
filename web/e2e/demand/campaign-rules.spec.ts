// Le regole facoltative di una campagna: chi la gestisce le accende, chi prepara una richiesta legge quando può inviarla
// e chi prepara un budget legge che cosa aspetta, senza un pulsante che poi rifiuta.
import { test, expect } from "@playwright/test";
import { apiAs, call, createTenant, login } from "../fixtures";

test("campagna: invii nella raccolta e budget dopo la chiusura", async ({ page, playwright, baseURL }) => {
  test.setTimeout(90_000);
  const slug = `regole-${Date.now().toString(36)}`;
  const root = await apiAs(playwright, baseURL!, "admin");
  await createTenant(root.req, slug, slug);
  await root.req.dispose();
  const { req } = await apiAs(playwright, baseURL!, "admin", slug);
  const year = await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
    name: "2031",
    start_date: "2031-01-01",
    end_date: "2031-12-31",
  });
  const campaign = await call<{ id: string }>(req, "POST", "/api/v1/demand/campaigns", {
    fiscal_year_id: year.id,
    title: "Campagna 2031",
    phases: [{ key: "collect", label: "Raccolta idee", starts_on: "2030-09-01", ends_on: "2030-10-31" }],
  });
  await call(req, "POST", `/api/v1/demand/campaigns/${campaign.id}/open`);
  const r = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", { title: "Registro dei fornitori" });

  await login(page, "admin", slug);
  await page.goto(`/campaigns/${campaign.id}`);
  await page
    .getByRole("tab", { name: "Fasi e scadenze" })
    .or(page.getByRole("button", { name: "Fasi e scadenze" }))
    .or(page.getByRole("link", { name: "Fasi e scadenze" }))
    .first()
    .click();
  const rules = page.getByTestId("campaign-rules");
  for (const name of [/si inviano solo durante la raccolta/, /si approvano dopo il confronto/]) {
    const box = rules.getByRole("checkbox", { name });
    await expect(box).not.toBeChecked();
    await box.click();
    await expect(box).toBeChecked();
  }
  await page.screenshot({ path: test.info().outputPath("regole.png"), fullPage: true });

  await page.goto("/portal");
  await expect(page.getByTestId("fascia-invii")).toContainText("Le richieste si inviano dal");
  await page.screenshot({ path: test.info().outputPath("portale.png") });

  await page.goto(`/e/${r.key}?tab=details`);
  await expect(page.getByTestId("budget-waits")).toContainText("quando si chiude la campagna Campagna 2031");
  await expect(page.getByRole("button", { name: "Manda in approvazione" })).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("budget.png"), fullPage: true });
});
