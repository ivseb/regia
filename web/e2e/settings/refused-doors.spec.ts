// Le porte della configurazione che non si aprono per tutti: chi non può entrare legge il motivo e chi può farlo, senza
// pulsanti che finirebbero in un rifiuto; lo strumento dei test si collega con uno qualsiasi dei due moduli che lo usano.
import { test, expect } from "@playwright/test";
import { call, createTenant, login, uniq } from "../fixtures";

const TOOLS = ["github", "gitlab", "gitea", "sonar", "servicenow", "alm"];

test("chi non amministra legge perché non può importare né collegare strumenti", async ({ page }) => {
  test.setTimeout(90_000);
  await login(page, "revisore");
  await page.goto("/settings/import");
  const denied = page.getByTestId("import-denied");
  await expect(denied).toContainText("Con i tuoi permessi qui non puoi importare niente");
  await expect(denied).toContainText("chi gestisce il catalogo delle applicazioni");
  const refused: string[] = [];
  page.on("response", (r) => {
    if (r.status() === 403 && r.url().includes("/api/v1/")) refused.push(new URL(r.url()).pathname);
  });
  for (const tool of TOOLS) {
    await page.goto(`/settings/integrations/${tool}`);
    await expect(page.locator("main")).toContainText("li collega chi amministra l'organizzazione");
    await expect(page.locator("main").getByRole("button")).toHaveCount(0);
  }
  expect(
    refused.filter((p) => p.includes("integrations")),
    "nessuna domanda destinata al rifiuto",
  ).toEqual([]);
});

test("con il solo modulo Test si collega lo strumento dei test, non gli altri", async ({ page }) => {
  await login(page, "admin");
  const slug = uniq("prove")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-");
  await createTenant(page.request, slug, slug);
  await login(page, "admin", slug);
  await call(page.request, "PUT", "/api/v1/tenant/modules", { modules: { devsecops: false, testing: true } });
  await page.goto("/settings/integrations/alm");
  await expect(page.getByRole("button", { name: /Nuova integrazione/ })).toBeVisible();
  await page.goto("/settings/integrations/sonar");
  await expect(page.locator("main")).toContainText(/spento/);
  await expect(page.getByRole("button", { name: /Nuova integrazione/ })).toHaveCount(0);
});

test("il percorso in alto di ogni pagina è in italiano", async ({ page }) => {
  await login(page, "admin");
  for (const [path, crumb] of [
    ["/architecture/settings", "architettura / impostazioni"],
    ["/settings/import", "configurazione / importazione"],
  ]) {
    await page.goto(path);
    await expect(page.locator("main")).toContainText(crumb);
  }
});
