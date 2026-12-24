// «Come un'altra mia organizzazione»: chi amministra già un'organizzazione porta la sua configurazione in una nuova, dopo
// averla vista; l'origine resta com'è e la scelta non c'è dove la copia coprirebbe del lavoro.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

type Items = { items: { name: string }[] };

test("un'organizzazione nuova parte dalla configurazione di un'altra che si amministra già", async ({ page }) => {
  await login(page, "admin", "regolato");
  const source = await call<Items>(page.request, "GET", "/api/v1/governance/bodies");
  expect(source.items.length).toBeGreaterThan(0);

  const slug = `copia-${Date.now().toString(36)}`;
  const org = await call<{ tenant_id: string }>(page.request, "POST", "/api/v1/platform/tenants", {
    name: uniq("Org copia"),
    slug,
  });
  await call(page.request, "POST", "/api/v1/me/tenant", { tenant_id: org.tenant_id });

  await page.goto("/settings/setup");
  await page.getByTestId("avvio-scelta-copy").check();
  await expect(page.getByTestId("avvio-finanza")).toHaveCount(0);
  await expect(page.getByTestId("avvio-copia-campi")).toContainText("Non arrivano persone, permessi");
  await scegli(page.getByRole("combobox", { name: "Organizzazione da cui copiare" }), "Esempio regolato");
  await page.screenshot({ path: "test-results/copia-domanda.png", fullPage: true });
  await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();

  const preview = page.getByTestId("modello-anteprima");
  await expect(preview).toBeVisible({ timeout: 20_000 });
  await expect(page.getByTestId("avvio-anteprima")).toContainText("quelle di Esempio regolato, che resta com'è");
  await preview.locator("summary").filter({ hasText: "Vedi l'elenco completo" }).click();
  await preview.locator("summary").filter({ hasText: "Comitati e gruppi di persone" }).click();
  await expect(preview.locator("[data-kind='body']")).toBeVisible();
  await page.screenshot({ path: "test-results/copia-anteprima.png", fullPage: true });
  // Guardare non scrive.
  await expect(call(page.request, "GET", "/api/v1/setup")).resolves.toMatchObject({ fresh: true });

  await page.getByTestId("avvio-applica").click();
  await expect(page.getByTestId("modello-applicato")).toContainText("Fatto", { timeout: 30_000 });
  await page.screenshot({ path: "test-results/copia-fatto.png", fullPage: true });
  const copied = await call<Items>(page.request, "GET", "/api/v1/governance/bodies");
  expect(copied.items.map((b) => b.name).sort()).toEqual(source.items.map((b) => b.name).sort());

  await page.getByRole("link", { name: "Vai ai prossimi passi" }).click();
  await expect(page.getByTestId("passo-start")).toHaveAttribute("data-done", "true");
  await expect(page.getByTestId("passo-people")).toHaveAttribute("data-done", "false");
  await page.screenshot({ path: "test-results/copia-elenco.png", fullPage: true });
  await page.goto("/settings/setup?tab=applied");
  await expect(page.locator("[data-testid^='processo-'][data-state='modified']")).toHaveCount(0);
});

test("dove c'è già del lavoro la copia non si offre e il server la rifiuta", async ({ page }) => {
  const me = await login(page, "admin", "demo");
  await page.goto("/settings/setup?tab=start");
  await expect(page.getByTestId("avvio-scelta-regulated")).toBeVisible();
  await expect(page.getByTestId("avvio-scelta-copy")).toHaveCount(0);
  const other = me.tenants.find((t) => t.slug === "regolato")!;
  const r = await page.request.post(`/api/v1/setup/copy/${other.tenant_id}`);
  expect(r.status()).toBe(422);
  expect((await r.json()).code).toBe("validation.setup.copy_not_empty");
});

test("a 375 px la scelta e l'anteprima non scorrono in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  const org = await call<{ tenant_id: string }>(page.request, "POST", "/api/v1/platform/tenants", {
    name: uniq("Org telefono"),
    slug: `copia-tel-${Date.now().toString(36)}`,
  });
  await call(page.request, "POST", "/api/v1/me/tenant", { tenant_id: org.tenant_id });
  await page.goto("/settings/setup");
  await page.getByTestId("avvio-scelta-copy").check();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/copia-telefono.png", fullPage: true });
  await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();
  await expect(page.getByTestId("modello-anteprima")).toBeVisible({ timeout: 20_000 });
  await expectNoHorizontalScroll(page);
});
