// Installazioni e versioni nella scheda dell'applicazione (internal/modules/devsecops/devboard/installations.go,
// pages/devsecops/Installations.tsx): il deploy porta indirizzo, change e approvazione; il release manager
// segna l'esposizione, dismette un'installazione con un motivo e ne dichiara una a mano. Larga e stretta.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

test("scheda dell'applicazione: installazioni con change ed esposizione, dismissione, dichiarazione a mano, versioni", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const code = `IN${tag}`.toUpperCase();
  const svc = `sportello-${tag}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
    name: uniq("Sportello"),
    code,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const ago = (d: number) => new Date(Date.now() - d * 86_400_000).toISOString();
  const base = { format: "regia.devsecops/v1", service: { name: svc, application: code } };
  await call(ci, "POST", "/api/v1/devsecops/releases", { ...base, version: "2.0.0", at: ago(1) });
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...base,
    version: "1.0.0",
    environment: "staging",
    status: "succeeded",
    at: ago(6),
  });
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...base,
    version: "1.0.0",
    environment: "prod",
    status: "succeeded",
    at: ago(4),
    url: `https://${svc}.example`,
    change_number: `CHG-${code}`,
    approved_by: "Bruno Verdi",
    approved_at: ago(5),
  });

  await login(page, "admin");
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/e/${app.key}?tab=production`);
  const prod = page.getByTestId(`installazione-${svc}-prod`);
  await expect(prod).toContainText("1.0.0");
  await expect(prod).toContainText("approvata da Bruno Verdi");
  await expect(prod.getByRole("link", { name: `change CHG-${code}` })).toBeVisible();
  await expect(prod.getByRole("link", { name: `https://${svc}.example` })).toBeVisible();

  // --- Versioni: la 2.0.0 è solo pubblicata.
  const versioni = page.getByTestId("versioni");
  await expect(versioni.getByRole("listitem").filter({ hasText: "2.0.0" })).toContainText("non gira da nessuna parte");
  await expect(versioni.getByRole("listitem").filter({ hasText: "1.0.0" })).toContainText(
    "gira in staging, Produzione",
  );

  // --- Esposizione.
  await prod.getByRole("button", { name: "Modifica" }).click();
  await scegli(prod.getByRole("combobox", { name: "Esposizione" }), { value: "internet" });
  await page.screenshot({ path: "test-results/installazioni-modifica-1440.png", fullPage: true });
  await prod.getByRole("button", { name: "Salva" }).click();
  await expect(prod).toContainText("Su Internet");

  // --- «Qui non gira più» vuole un motivo; la matrice non mostra più staging.
  const staging = page.getByTestId(`installazione-${svc}-staging`);
  await staging.getByRole("button", { name: "Qui non gira più" }).click();
  await expect(staging.getByRole("button", { name: /^Conferma/ })).toBeDisabled();
  await staging.getByLabel("Perché qui non gira più").fill("Ambiente spento");
  await staging.getByRole("button", { name: /^Conferma/ }).click();
  await expect(staging).toContainText("Ambiente spento");
  await expect(versioni.getByRole("listitem").filter({ hasText: "1.0.0" })).toContainText("gira in Produzione");

  // --- Una dichiarata a mano.
  await page.getByRole("button", { name: "Aggiungi un'installazione" }).click();
  const nuova = page.getByTestId("nuova-installazione");
  await nuova.getByLabel("Ambiente").fill(`cliente-${tag}`);
  await nuova.getByLabel("Versione che ci gira").fill("2.0.0");
  await nuova.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByTestId(`installazione-${svc}-cliente-${tag}`)).toContainText("dichiarata a mano");
  await expect(versioni.getByRole("listitem").filter({ hasText: "2.0.0" })).toContainText(`gira in cliente-${tag}`);

  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await prod.scrollIntoViewIfNeeded();
    await expect(prod).toBeVisible();
    await page.screenshot({ path: `test-results/installazioni-${width}.png` });
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
    ).toBeLessThanOrEqual(0);
  }
  await ci.dispose();
  await req.dispose();
});
