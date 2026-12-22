// Migrazione da ALM con lo storico (docs/development/test-management.md) contro il finto ALM di
// sviluppo (regia dev fake-alm, dati inventati, con il Test Plan): anteprima con le persone da
// abbinare, migrazione in background fino a «Completata», casi con i passi nello spazio scelto,
// annullamento. Le regole le prova internal/itest/testmgmt_management_test.go.
import { test, expect } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { createConnection } from "node:net";
import { resolve } from "node:path";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

const root = resolve(import.meta.dirname, "..", "..", "..");
// Una porta tutta sua (alm.spec.ts usa 8200-8209, sonar.spec.ts 8220-8229: con la stessa di Sonar le due prove,
// in parallelo, si rubavano la porta): E2E_PORT 8140-8149 → 8230-8239.
const port = Number(process.env.E2E_TM_ALM_PORT || 8230 + (Number(process.env.E2E_PORT || 8140) - 8140));
const server = `http://127.0.0.1:${port}/qcbin`;

function listening(): Promise<boolean> {
  return new Promise((ok) => {
    const s = createConnection({ host: "127.0.0.1", port }, () => {
      s.destroy();
      ok(true);
    });
    s.on("error", () => ok(false));
  });
}

let fake: ChildProcess | null = null;
test.describe.configure({ mode: "serial" });

test.beforeAll(async () => {
  if (await listening()) throw new Error(`la porta ${port} è occupata: usa E2E_TM_ALM_PORT`);
  const bin = resolve(root, process.env.E2E_BIN || "bin/regia-dev");
  fake = spawn(bin, ["dev", "fake-alm", "--addr", `127.0.0.1:${port}`], { cwd: root, stdio: "ignore" });
  const until = Date.now() + 15_000;
  while (!(await listening())) {
    if (fake.exitCode !== null || Date.now() > until) throw new Error("il finto ALM non è partito");
    await new Promise((r) => setTimeout(r, 150));
  }
});

test.afterAll(async () => {
  if (fake && fake.exitCode === null) {
    fake.kill("SIGTERM");
    await new Promise((r) => fake!.once("exit", r));
  }
});

test("migrazione da ALM: anteprima, persone, avanzamento, casi con i passi, annullamento", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("ALM da migrare");
  await call(page.request, "POST", "/api/v1/devsecops/alm/integrations", {
    name,
    base_url: server,
    auth: "apikey",
    client_id: "regia-finto",
    client_secret: "finto-segreto-sviluppo",
    private_network: true,
    projects: [{ domain: "QUALITA", project: "Pagamenti" }],
  });
  await page.goto("/test/migration");
  await expect(page.getByRole("heading", { name: "Migrazione da ALM", level: 1 })).toBeVisible();
  const form = page.getByRole("region", { name: "Nuova migrazione" });
  await form.getByRole("combobox", { name: "Integrazione ALM" }).click();
  await page.getByRole("option", { name }).click();
  await form.getByRole("combobox", { name: "Spazio dei casi" }).click();
  await page.getByRole("option", { name: /\(INT\)/ }).click();
  await form.getByRole("button", { name: "Anteprima" }).click();
  const preview = form.getByRole("region", { name: "Cosa c'è nel progetto" });
  await expect(preview).toBeVisible({ timeout: 20_000 });
  await expect(preview.getByText("tester.finto")).toBeVisible();
  await form.getByRole("button", { name: "Avvia la migrazione" }).click();

  const row = page.getByRole("listitem").filter({ hasText: "QUALITA/Pagamenti" }).first();
  await expect(row.getByRole("status")).toHaveText(/Completata/, { timeout: 30_000 });
  const plan = await call(page.request, "GET", "/api/v1/testing/plan?space=INT&q=Login");
  expect(plan.total).toBeGreaterThan(0);
  const c = await call(page.request, "GET", `/api/v1/testing/cases/${plan.items[0].key}`);
  expect(c.imported).toBe(true);
  expect(c.step_list.length).toBe(2);

  await row.getByRole("button", { name: "Annulla la migrazione" }).click();
  await row.getByRole("button", { name: /Conferma: togli/ }).click();
  await expect(row.getByRole("status")).toHaveText(/Annullata/);
  const after = await call(page.request, "GET", "/api/v1/testing/plan?space=INT&q=Login");
  expect(after.total).toBe(0);
});

test("a 375 px: la pagina della migrazione non scorre in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/test/migration");
  await expect(page.getByRole("region", { name: "Migrazioni" })).toBeVisible();
  await networkStalled(page);
  await expectNoHorizontalScroll(page);
});
