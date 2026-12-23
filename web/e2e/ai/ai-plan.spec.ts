import { test, expect } from "@playwright/test";
import { call, createTenant, login } from "../fixtures";
import { misuraLeggibilita } from "../readability";

test("Piano · proposta, conferma atomica, ritardo e disattivazione per organizzazione", async ({ page }) => {
  const tenant = "piano-ai-" + Date.now().toString(36);
  const api = page.request;
  await login(page, "admin");
  await createTenant(api, tenant, tenant);
  await login(page, "admin", tenant);
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { projects: true } });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Modello di prova" });
  const settings = {
    enabled: true,
    fast: { provider_id: provider.id, model: "fake-fast" },
    deep: { provider_id: provider.id, model: "fake-deep" },
  };
  await call(api, "PUT", "/api/v1/ai/settings", settings);
  const project = await call(api, "POST", "/api/v1/projects", {
    title: "Gestione rinnovi",
    template: "waterfall",
    no_phases: true,
  });
  const path = `/api/v1/projects/${project.key}/plan`;
  const read = () => call(api, "GET", path);
  await page.goto(`/e/${project.key}?tab=plan`);
  const guide = page.getByTestId("ai-guide");
  await page.getByTestId("apri-assistente").first().click();
  await guide.locator("summary").click();
  await expect(guide.getByRole("link", { name: /Importa un BR/ })).toHaveAttribute("href", "/projects");
  await page.keyboard.press("Escape");
  const noConsent = await api.post(path + "/suggest", { data: { scenario: {}, consent: false } });
  expect(noConsent.ok()).toBeFalsy();
  const panel = page.getByTestId("plan-scenario");
  const button = (name: string) => panel.getByRole("button", { name, exact: true });
  const generate = button("Genera proposta");
  await button("Proponi piano").click();
  await expect(generate).toBeDisabled();
  await panel.getByLabel("Prima data utile").fill("2027-02-01");
  await panel.getByRole("checkbox").check();
  let unlock!: () => void;
  const waiting = new Promise<void>((resolve) => {
    unlock = resolve;
  });
  await page.route(
    "**/plan/suggest",
    async (route) => {
      await waiting;
      await route.continue();
    },
    { times: 1 },
  );
  // Con un modello della rete interna la barra dice anche quante richieste ci sono prima.
  await page.route("**/api/v1/ai/status", async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), local: true } });
  });
  let ahead = 2;
  await page.route("**/api/v1/ai/queue", (route) => route.fulfill({ json: { waiting: ahead >= 0, ahead } }));
  await page.reload();
  await button("Proponi piano").click();
  await panel.getByLabel("Prima data utile").fill("2027-02-01");
  await panel.getByRole("checkbox").check();
  await generate.click();
  const busy = page.getByTestId("ai-activity");
  try {
    await expect(busy).toHaveText("In coda: ci sono 2 richieste prima della tua");
    ahead = 0;
    await expect(busy).toHaveText("In coda: tocca a te appena il modello si libera");
    ahead = -1;
    await expect(busy).toHaveText("AI al lavoro");
    await expect(panel.locator('[data-ai-mark="busy"]')).toBeVisible();
  } finally {
    unlock();
  }
  await expect(busy).toHaveCount(0);
  await expect(panel.locator('input[value="Verificare i requisiti del progetto"]')).toBeVisible();
  expect((await read()).items).toHaveLength(0);
  await button("Calcola anteprima").click();
  const compare = page.getByTestId("plan-compare");
  await expect(compare).toBeVisible();
  await expect(compare).toContainText("2027-02-01");
  await panel.getByLabel("Giorni persona").first().fill("3");
  await expect(compare).toHaveCount(0);
  await button("Calcola anteprima").click();
  await expect(compare).toContainText("2027-02-03");
  for (const width of [1474, 1024, 768, 390, 350]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(compare).toBeVisible();
    expect(await page.evaluate(misuraLeggibilita)).toEqual([]);
  }
  await page.setViewportSize({ width: 1400, height: 900 });
  const apply = button("Conferma e applica al piano");
  const data = { from: "2027-02-01", steps: [{ title: "Da convalidare", effort: 2 }] };
  const draft = await call(api, "POST", path + "/scenario", { scenario: data });
  const tampered = await api.post(path + "/scenario", {
    data: { scenario: { ...data, from: "2027-02-02" }, confirm: draft.fingerprint },
  });
  expect(tampered.ok()).toBeFalsy();
  expect((await read()).items).toHaveLength(0);
  await apply.click();
  await expect(panel.getByRole("status")).toContainText("Piano aggiornato");
  const first = await read();
  expect(first.items).toHaveLength(3);
  const step = first.items.find((i: { title: string }) => i.title.startsWith("Verificare"));
  expect(step.end).toBe("2027-02-03");
  expect(step.delivery_mode).toBe("waterfall");
  const scenario = { move: step.id, days: 5 };
  const pending = await call(api, "POST", path + "/scenario", { scenario });
  expect(pending.lines).toHaveLength(3);
  await button("Simula ritardo").click();
  await button("Calcola anteprima").click();
  await expect(compare).toBeVisible();
  await page.setViewportSize({ width: 350, height: 800 });
  expect(await page.evaluate(misuraLeggibilita)).toEqual([]);
  await page.setViewportSize({ width: 1400, height: 900 });
  await panel.getByRole("checkbox").check();
  await button("Suggerisci come recuperare").click();
  await expect(panel).toContainText("Verificare la disponibilità");
  expect((await read()).items).toEqual(first.items);
  await apply.click();
  await expect(panel.getByRole("status")).toContainText("Piano aggiornato");
  const changed = await read();
  const stale = await api.post(path + "/scenario", { data: { scenario, confirm: pending.fingerprint } });
  expect(stale.ok()).toBeFalsy();
  expect((await read()).items).toEqual(changed.items);
  await call(api, "PUT", "/api/v1/ai/settings", { ...settings, routes: { plan: { disabled: true } } });
  expect((await call(api, "GET", "/api/v1/ai/status")).features.plan).toBeFalsy();
  await page.reload();
  await expect(button("Simula ritardo")).toBeVisible();
  await expect(button("Proponi piano")).toHaveCount(0);
  const off = await api.post(path + "/suggest", { data: { goal: "Test", consent: true, scenario: {} } });
  expect(off.ok()).toBeFalsy();
  await call(api, "PUT", "/api/v1/ai/settings", { ...settings, enabled: false });
  await page.reload();
  await expect(button("Simula ritardo")).toBeVisible();
  await expect(page.getByTestId("apri-assistente")).toHaveCount(0);
});
